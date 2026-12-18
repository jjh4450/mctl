package aws

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/google/shlex"
)

func TestParseServers(t *testing.T) {
	s, err := parseServers(`[{"id":"i-1","state":"running","ip":"1.2.3.4","type":"m7i-flex.large","lifecycle":"spot"}]`)
	if err != nil || s.ID != "i-1" || s.Address() != "1.2.3.4:25565" || s.Lifecycle != "spot" {
		t.Errorf("got %+v, %v", s, err)
	}

	// 꺼진 인스턴스는 공인 IP 가 null 로 올 수 있다.
	s, err = parseServers(`[{"id":"i-1","state":"stopped","ip":null,"type":"m7i-flex.large","lifecycle":null}]`)
	if err != nil || s.Address() != "" {
		t.Errorf("got %+v, %v", s, err)
	}

	if _, err := parseServers(`[]`); !errors.Is(err, ErrNotDeployed) {
		t.Errorf("an empty list means not deployed, got %v", err)
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"list":      `'list'`,
		"say it's":  `'say it'\''s'`,
		"a; b $(c)": `'a; b $(c)'`,
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv("MC_REGION", " us-west-2 ")
	t.Setenv("MC_LOGIN_REGION", "")
	if Region() != "us-west-2" || LoginRegion() != "us-west-2" {
		t.Errorf("login follows the server region: region=%q login=%q", Region(), LoginRegion())
	}
	t.Setenv("MC_LOGIN_REGION", "ap-southeast-2")
	if LoginRegion() != "ap-southeast-2" {
		t.Errorf("login=%q", LoginRegion())
	}
}

func TestParseServersReadsConfigTag(t *testing.T) {
	s, err := parseServers(`[{"id":"i-1","state":"running","ip":"1.2.3.4","type":"t3.large","lifecycle":"spot","config":"https://github.com/a/b/edit/main/server.yml"}]`)
	if err != nil || s.ConfigURL != "https://github.com/a/b/edit/main/server.yml" {
		t.Fatalf("server = %+v, err = %v", s, err)
	}
	s, err = parseServers(`[{"id":"i-1","state":"running","config":null}]`)
	if err != nil || s.ConfigURL != "" {
		t.Fatalf("missing tag: %+v, %v", s, err)
	}
}

func TestBrowserCmdPerPlatform(t *testing.T) {
	const url = "https://github.com/a/b/edit/main/server.yml"
	for _, c := range []struct {
		goos string
		wsl  bool
		bin  string
	}{{"linux", false, "xdg-open"}, {"darwin", false, "open"}, {"windows", false, "rundll32"}, {"linux", true, "cmd.exe"}} {
		cmd := BrowserCmd(url, c.goos, c.wsl)
		if cmd == nil || cmd.Args[0] != c.bin || cmd.Args[len(cmd.Args)-1] != url {
			t.Errorf("%s wsl=%v: %v", c.goos, c.wsl, cmd)
		}
	}
}

func TestSessionCommandRunsInBash(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not found")
	}
	script := `echo "a b"; echo 'it'"'"'s'; echo err >&2; exit 3`
	// 세션 에이전트와 같은 방식(google/shlex)으로 가른 뒤, sudo 만 빼고 그대로 실행한다.
	args, err := shlex.Split(sessionCommand(script))
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 4 || args[0] != "sudo" || args[1] != "bash" || args[2] != "-c" {
		t.Fatalf("args = %q", args)
	}
	out, err := exec.Command(args[1], args[2:]...).Output()
	if err != nil {
		t.Fatal(err)
	}
	text, code, ok := parseSessionOutput(string(out))
	if !ok || code != 3 || text != "a b\nit's\nerr" {
		t.Errorf("text = %q, code = %d, ok = %v", text, code, ok)
	}
}

func TestParseSessionOutput(t *testing.T) {
	out := "\r\nStarting session with SessionId: me-123\r\nactive\r\nUp 5 minutes (healthy)\r\n" +
		exitMarker + "0\r\n\r\n\r\nExiting session with sessionId: me-123.\r\n\r\n"
	text, code, ok := parseSessionOutput(out)
	if !ok || code != 0 || text != "active\nUp 5 minutes (healthy)" {
		t.Errorf("text = %q, code = %d, ok = %v", text, code, ok)
	}

	// 마지막 줄에 줄바꿈이 없어도 표식을 찾는다.
	if text, code, ok := parseSessionOutput("partial" + exitMarker + "1\n"); !ok || code != 1 || text != "partial" {
		t.Errorf("text = %q, code = %d, ok = %v", text, code, ok)
	}

	// 표식이 없으면 명령이 끝나지 않은 것이다.
	if _, _, ok := parseSessionOutput("Starting session with SessionId: x\nhalf"); ok {
		t.Error("missing marker must not count as finished")
	}
}

func TestNeedsLogin(t *testing.T) {
	expired := []string{
		"aws: [ERROR]: An error occurred (AuthFailure) when calling the DescribeInstances operation: AWS was not able to validate the provided access credentials",
		"An error occurred (ExpiredToken) when calling the GetCallerIdentity operation: The security token included in the request is expired",
		"An error occurred (ExpiredTokenException) when calling the StartSession operation: The security token included in the request is expired",
		"An error occurred (RequestExpired) when calling the StartInstances operation: Request has expired.",
		"Error when retrieving token from sso: Token has expired and refresh failed",
		"Unable to locate credentials. You can configure credentials by running \"aws login\".",
	}
	for _, msg := range expired {
		if !NeedsLogin(errors.New(msg)) {
			t.Errorf("NeedsLogin(%q) = false, want true", msg)
		}
	}

	others := []error{
		nil,
		ErrNotDeployed,
		errors.New("An error occurred (UnauthorizedOperation) when calling the StopInstances operation: You are not authorized to perform this operation."),
		errors.New("An error occurred (IncorrectInstanceState) when calling the StartInstances operation"),
		errors.New("명령이 종료 코드 1 로 끝났습니다"),
	}
	for _, err := range others {
		if NeedsLogin(err) {
			t.Errorf("NeedsLogin(%v) = true, want false", err)
		}
	}
}
