// Package aws wraps the aws CLI so the TUI reuses the user's own profiles and credentials.
// It finds the server by its Name tag, so it needs neither Terraform nor its state.
package aws

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jjh4450/mctl/internal/install"
)

// Region is where the server runs. Override with MC_REGION.
func Region() string { return envOr("MC_REGION", "ap-northeast-2") }

// LoginRegion is the sign-in Region for `aws login`. It defaults to the server's Region.
// Override with MC_LOGIN_REGION when the organization's Region policy denies sign-in there;
// an account created with the new AWS sign-up can always sign in through its project's
// home Region.
func LoginRegion() string { return envOr("MC_LOGIN_REGION", Region()) }

// ServerName is the Name tag Terraform puts on the instance ("<name>-server").
// Override with MC_SERVER_NAME.
func ServerName() string { return envOr("MC_SERVER_NAME", "mc-server") }

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

type Server struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	IP        string `json:"ip"`
	Type      string `json:"type"`
	Lifecycle string `json:"lifecycle"` // "spot" for Spot instances, empty for on-demand
	// ConfigURL is the instance's ConfigUrl tag: the web page where the server's settings
	// file is edited. Empty when the tag is not set.
	ConfigURL string `json:"config"`
}

// Address is what players type into Minecraft. It is empty while the instance has no public IP.
func (s Server) Address() string {
	if s.IP == "" {
		return ""
	}
	return s.IP + ":25565"
}

// ErrNotDeployed means no instance carries the server's Name tag.
var ErrNotDeployed = errors.New("서버 인스턴스가 없습니다. 아직 배포하지 않았거나 다른 계정에 로그인했습니다")

// Profiles returns the named profiles in the AWS config file. The default profile is excluded
// because it can point at another account.
func Profiles() []string {
	path := os.Getenv("AWS_CONFIG_FILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		path = filepath.Join(home, ".aws", "config")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var profiles []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if name, ok := strings.CutPrefix(line, "[profile "); ok {
			if name, ok = strings.CutSuffix(name, "]"); ok {
				profiles = append(profiles, strings.TrimSpace(name))
			}
		}
	}
	return profiles
}

// CheckCredentials returns the account ID the profile is signed in to. It fails when the
// profile has no valid temporary credentials.
func CheckCredentials(profile string) (string, error) {
	out, err := run("sts", "get-caller-identity", "--profile", profile, "--region", Region(),
		"--query", "Account", "--output", "text")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// loginErrors are parts of aws CLI error messages that mean the profile's sign-in has lapsed
// or its credentials are no longer accepted, so signing in again fixes it. Services word this
// differently: EC2 answers AuthFailure or RequestExpired, STS ExpiredToken, SSM
// ExpiredTokenException, and the CLI itself names the login command it wants.
var loginErrors = []string{
	"authfailure",
	"expiredtoken", // ExpiredToken, ExpiredTokenException
	"requestexpired",
	"invalidclienttokenid",
	"unrecognizedclientexception",
	"security token included in the request is expired",
	"provided token has expired",
	"token has expired",
	"session has expired",
	"session associated with this profile has expired",
	"unable to locate credentials",
	"reauthenticate",
	"aws login",
	"aws sso login",
}

// NeedsLogin reports whether err means the profile has to sign in again.
func NeedsLogin(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, s := range loginErrors {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// LoginCmd signs in through the browser. Under WSL, or when MC_LOGIN_REMOTE is set, it uses
// the paste-a-code flow because the browser cannot reach the CLI's local callback reliably.
func LoginCmd(profile string) *exec.Cmd {
	args := []string{"login", "--profile", profile, "--region", LoginRegion()}
	if os.Getenv("MC_LOGIN_REMOTE") != "" || os.Getenv("WSL_DISTRO_NAME") != "" {
		args = append(args, "--remote")
	}
	return exec.Command("aws", args...)
}

var configURL = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9._/-]+$`)

// ValidConfigURL reports whether a ConfigUrl tag value is safe to open. Only plain GitHub
// links pass, so a tag cannot make mctl open anything else or smuggle shell characters.
func ValidConfigURL(u string) bool { return configURL.MatchString(u) }

// BrowserCmd returns the command that opens url in the default browser on goos, or nil when
// the URL is not a valid config link.
func BrowserCmd(url, goos string, wsl bool) *exec.Cmd {
	if !ValidConfigURL(url) {
		return nil
	}
	switch {
	case wsl:
		return exec.Command("cmd.exe", "/c", "start", "", url)
	case goos == "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case goos == "darwin":
		return exec.Command("open", url)
	default:
		return exec.Command("xdg-open", url)
	}
}

// OpenBrowser opens url in the default browser. It does not wait for the browser.
func OpenBrowser(url string) error {
	cmd := BrowserCmd(url, runtime.GOOS, os.Getenv("WSL_DISTRO_NAME") != "")
	if cmd == nil {
		return errors.New("invalid config link")
	}
	return cmd.Start()
}

// FindServer looks the instance up by its Name tag. Terminated instances are left out.
func FindServer(profile string) (Server, error) {
	out, err := run("ec2", "describe-instances",
		"--filters", "Name=tag:Name,Values="+ServerName(),
		"Name=instance-state-name,Values=pending,running,stopping,stopped",
		"--query", "Reservations[].Instances[].{id:InstanceId,state:State.Name,ip:PublicIpAddress,type:InstanceType,lifecycle:InstanceLifecycle,config:Tags[?Key=='ConfigUrl']|[0].Value}",
		"--output", "json", "--region", Region(), "--profile", profile)
	if err != nil {
		return Server{}, err
	}
	return parseServers(out)
}

func parseServers(out string) (Server, error) {
	var list []Server
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return Server{}, err
	}
	if len(list) == 0 {
		return Server{}, ErrNotDeployed
	}
	return list[0], nil
}

// StartInstance powers the instance on. It returns once AWS accepts the request,
// not when the instance has reached the running state.
func StartInstance(profile, id string) error { return power(profile, id, "start-instances") }

// StopInstance powers the instance off. The OS shuts down cleanly, which saves the world.
func StopInstance(profile, id string) error { return power(profile, id, "stop-instances") }

func power(profile, id, action string) error {
	_, err := run("ec2", action, "--instance-ids", id, "--region", Region(), "--profile", profile)
	return err
}

// RunRemote runs a shell command as root on the instance and waits for it. The returned text
// is stdout and stderr together.
//
// It goes through a Session Manager session (AWS-StartNonInteractiveCommand), so it needs the
// Session Manager plugin. Run Command (ssm:SendCommand) is not used: in accounts created
// from an AWS Settings project it ends in AccessDenied even for administrators, most likely
// because of an organization policy, while sessions stay allowed.
func RunRemote(profile, id, command string, timeout time.Duration) (string, error) {
	if _, err := exec.LookPath("session-manager-plugin"); err != nil {
		return "", errors.New(install.Hint("session-manager-plugin", runtime.GOOS))
	}
	params, err := json.Marshal(map[string][]string{"command": {sessionCommand(command)}})
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "aws", "ssm", "start-session", "--target", id,
		"--document-name", "AWS-StartNonInteractiveCommand", "--parameters", string(params),
		"--region", Region(), "--profile", profile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// 플러그인은 입력이 닫혀 있으면 "Cannot perform start session: EOF" 로 바로 끝난다.
	// 비대화형 세션은 입력을 쓰지 않지만, 끝날 때까지 열린 파이프를 준다.
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer stdinW.Close()
	cmd.Stdin = stdinR
	runErr := cmd.Start()
	stdinR.Close()
	if runErr == nil {
		runErr = cmd.Wait()
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("%s 안에 끝나지 않았습니다", timeout)
	}

	text, code, ok := parseSessionOutput(stdout.String())
	if !ok {
		// 세션이 열리지 않았다 (서버가 꺼져 있거나 권한이 없다). aws CLI 의 설명을 그대로 보여 준다.
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", errors.New(msg)
		}
		if runErr != nil {
			return "", runErr
		}
		return text, errors.New("명령 결과를 받지 못했습니다. 연결이 중간에 끊겼을 수 있습니다")
	}
	if code != 0 {
		return text, fmt.Errorf("명령이 종료 코드 %d 로 끝났습니다", code)
	}
	return text, nil
}

// exitMarker is printed after the command with its exit status, because a session does not
// report the exit status of what it ran.
const exitMarker = "__MCTL_EXIT="

// sessionCommand turns a shell script into the command a session runs. The session agent
// splits the command with shlex (POSIX shell quoting) and runs it without a shell, so the
// script goes to bash as one single-quoted argument. It runs as root, like Run Command did,
// with stdin closed and stderr merged.
func sessionCommand(script string) string {
	return "sudo bash -c " + Quote("(\n"+script+"\n) </dev/null 2>&1\necho "+exitMarker+"$?")
}

// parseSessionOutput strips the plugin's own session lines from out and reads the exit
// status. ok is false when the marker is missing, meaning the command did not finish.
func parseSessionOutput(out string) (text string, code int, ok bool) {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Starting session with SessionId:") ||
			strings.HasPrefix(line, "Exiting session with sessionId:") {
			continue
		}
		kept = append(kept, line)
	}
	out = strings.Join(kept, "\n")

	i := strings.LastIndex(out, exitMarker)
	if i < 0 {
		return strings.Trim(out, "\n"), 0, false
	}
	rest := out[i+len(exitMarker):]
	if j := strings.IndexByte(rest, '\n'); j >= 0 {
		rest = rest[:j]
	}
	code, err := strconv.Atoi(strings.TrimSpace(rest))
	if err != nil {
		return strings.Trim(out[:i], "\n"), 0, false
	}
	return strings.Trim(out[:i], "\n"), code, true
}

// ShellCmd opens a shell on the instance. It needs the Session Manager plugin.
func ShellCmd(profile, id string) *exec.Cmd {
	return exec.Command("aws", "ssm", "start-session", "--target", id,
		"--region", Region(), "--profile", profile)
}

// ConsoleCmd opens the interactive Minecraft console (rcon-cli). It needs the Session Manager plugin.
func ConsoleCmd(profile, id string) *exec.Cmd {
	return exec.Command("aws", "ssm", "start-session", "--target", id,
		"--document-name", "AWS-StartInteractiveCommand",
		"--parameters", `{"command":["sudo docker exec -it mc rcon-cli"]}`,
		"--region", Region(), "--profile", profile)
}

// Quote wraps s in single quotes for a POSIX shell.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func run(args ...string) (string, error) {
	out, err := exec.Command("aws", args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if msg := strings.TrimSpace(string(ee.Stderr)); msg != "" {
				return "", errors.New(msg)
			}
		}
		return "", err
	}
	return string(out), nil
}
