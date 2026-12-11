// Package aws wraps the aws CLI so the TUI reuses the user's own profiles and credentials.
// It finds the server by its Name tag, so it needs neither Terraform nor its state.
package aws

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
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

// RunRemote runs a shell command on the instance through SSM Run Command and waits for it.
// It needs no Session Manager plugin. The returned text is stdout followed by stderr.
func RunRemote(profile, id, command string, timeout time.Duration) (string, error) {
	params, err := json.Marshal(map[string][]string{"commands": {command}})
	if err != nil {
		return "", err
	}
	out, err := run("ssm", "send-command", "--instance-ids", id,
		"--document-name", "AWS-RunShellScript", "--parameters", string(params),
		"--query", "Command.CommandId", "--output", "text",
		"--region", Region(), "--profile", profile)
	if err != nil {
		return "", err
	}
	commandID := strings.TrimSpace(out)

	deadline := time.Now().Add(timeout)
	for {
		time.Sleep(2 * time.Second)
		inv, err := invocation(profile, id, commandID)
		// 호출 직후에는 조회가 아직 안 될 수 있다. 실패는 대기로 본다.
		if err == nil && !inv.pending() {
			text := strings.TrimRight(inv.Stdout+inv.Stderr, "\n")
			if inv.Status != "Success" {
				return text, fmt.Errorf("명령이 %s 상태로 끝났습니다", inv.Status)
			}
			return text, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("%s 안에 끝나지 않았습니다 (command id: %s)", timeout, commandID)
		}
	}
}

type invocationResult struct {
	Status string `json:"Status"`
	Stdout string `json:"StandardOutputContent"`
	Stderr string `json:"StandardErrorContent"`
}

func (r invocationResult) pending() bool {
	switch r.Status {
	case "Pending", "InProgress", "Delayed":
		return true
	}
	return false
}

func invocation(profile, id, commandID string) (invocationResult, error) {
	out, err := run("ssm", "get-command-invocation", "--command-id", commandID, "--instance-id", id,
		"--output", "json", "--region", Region(), "--profile", profile)
	if err != nil {
		return invocationResult{}, err
	}
	var r invocationResult
	return r, json.Unmarshal([]byte(out), &r)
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
