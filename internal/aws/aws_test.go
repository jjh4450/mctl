package aws

import (
	"os/exec"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/google/shlex"
)

func TestToServer(t *testing.T) {
	s := toServer(types.Instance{
		InstanceId:        awssdk.String("i-1"),
		State:             &types.InstanceState{Name: types.InstanceStateNameRunning},
		PublicIpAddress:   awssdk.String("1.2.3.4"),
		InstanceLifecycle: types.InstanceLifecycleTypeSpot,
		Tags:              []types.Tag{{Key: awssdk.String("ConfigUrl"), Value: awssdk.String("https://github.com/a/b")}},
	})
	if s.ID != "i-1" || s.State != "running" || s.Address() != "1.2.3.4:25565" || s.Lifecycle != "spot" || s.ConfigURL != "https://github.com/a/b" {
		t.Errorf("got %+v", s)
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

func TestBrowserCmdRefusesUnsafeLinks(t *testing.T) {
	for _, bad := range []string{"", "http://github.com/a/b", "https://evil.example/a", "https://github.com/a/b & calc", "https://github.com/a/b?x=1"} {
		if cmd := BrowserCmd(bad, "linux", false); cmd != nil {
			t.Errorf("BrowserCmd(%q) should be nil", bad)
		}
	}
}
