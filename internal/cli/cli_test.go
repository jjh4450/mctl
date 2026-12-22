package cli

import (
	"bufio"
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jjh4450/mctl/internal/core"
)

// fake stands in for AWS and records what the commands did, in order.
type fake struct {
	states    []string // what find reports, one per call; the last one repeats
	findErr   error
	remoteOut string
	remoteErr error
	calls     []string
	profiles  []string
}

func (f *fake) find(profile string) (core.Server, error) {
	f.profiles = append(f.profiles, profile)
	if f.findErr != nil {
		return core.Server{}, f.findErr
	}
	state := f.states[0]
	if len(f.states) > 1 {
		f.states = f.states[1:]
	}
	srv := core.Server{ID: "i-1", State: state, Type: "t3.large"}
	if state == "running" {
		srv.IP = "1.2.3.4"
	}
	return srv, nil
}

// What stop and restart run on the server.
const (
	stopNotice     = "docker exec mc rcon-cli 'say 서버가 10초 뒤에 꺼집니다.' >/dev/null 2>&1 && sleep 10"
	restartNotice  = "docker exec mc rcon-cli 'say 서버가 10초 뒤에 재시작됩니다. 몇 분 뒤에 다시 접속해 주세요.' >/dev/null 2>&1 && sleep 10"
	restartCommand = "systemctl restart mc.service && docker ps --filter name=^mc$ --format '{{.Status}}'"
)

type result struct {
	code     int
	out, err string
}

// exec runs mctl with args. answer is what the user types; nil means stdin is not a terminal.
func (f *fake) exec(answer *string, args ...string) result {
	var in string
	if answer != nil {
		in = *answer
	}
	var out, errOut bytes.Buffer
	svc := core.NewWith(core.Backend{
		Account: func(string) (string, error) { return "123456789012", nil },
		Find:    f.find,
		Start:   func(_, id string) error { f.calls = append(f.calls, "start "+id); return nil },
		Stop:    func(_, id string) error { f.calls = append(f.calls, "stop "+id); return nil },
		Remote: func(_, _, command string, _ time.Duration) (string, error) {
			f.calls = append(f.calls, command)
			return f.remoteOut, f.remoteErr
		},
	})
	svc.Poll = 0
	r := &runner{
		svc:         svc,
		in:          bufio.NewReader(strings.NewReader(in)),
		out:         &out,
		errOut:      &errOut,
		interactive: answer != nil,
		profile:     "mc",
	}
	code := r.run(args)
	return result{code, out.String(), errOut.String()}
}

func on() *fake { return &fake{states: []string{"running"}} }

func ptr(s string) *string { return &s }

func TestHelpAndMistakes(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}, {"stop", "--help"}} {
		if res := on().exec(nil, args...); res.code != exitOK || !strings.Contains(res.out, "사용법") {
			t.Errorf("%v: %+v", args, res)
		}
	}
	mistakes := [][]string{
		{"nope"}, {"--profile", "mc"}, {"status", "--nope"}, {"status", "extra"}, {"who", "extra"},
		{"say"}, {"cmd"}, {"cmd", "/"}, {"op"}, {"op", "a", "b"}, {"deop", "two names"},
		{"logs", "-n", "0"}, {"logs", "50"},
	}
	for _, args := range mistakes {
		f := on()
		if res := f.exec(nil, args...); res.code != exitUsage || res.err == "" || len(f.calls) != 0 {
			t.Errorf("%v: %+v, calls %q", args, res, f.calls)
		}
	}
}

func TestProfile(t *testing.T) {
	for want, args := range map[string][]string{
		"mc": {"who"},
		"a":  {"--profile", "a", "who"},
		"b":  {"who", "--profile", "b"},
		"c":  {"--profile", "a", "who", "--profile=c"},
	} {
		f := on()
		if f.exec(nil, args...); !slices.Equal(f.profiles, []string{want}) {
			t.Errorf("%v used profiles %q, want %q", args, f.profiles, want)
		}
	}
	f := on()
	if res := f.exec(nil, "--profile", "", "who"); res.code != exitUsage || len(f.profiles) != 0 {
		t.Errorf("no profile: %+v", res)
	}
}

func TestRemoteCommands(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"who"}, `docker exec mc rcon-cli 'list'`},
		{[]string{"say", "10분", "뒤에", "재시작"}, `docker exec mc rcon-cli 'say 10분 뒤에 재시작'`},
		{[]string{"say", "a", "--profile", "x"}, `docker exec mc rcon-cli 'say a --profile x'`},
		{[]string{"op", "Steve"}, `docker exec mc rcon-cli 'op Steve'`},
		{[]string{"deop", "Steve"}, `docker exec mc rcon-cli 'deop Steve'`},
		{[]string{"cmd", "gamerule", "keepInventory", "true"}, `docker exec mc rcon-cli 'gamerule keepInventory true'`},
		{[]string{"cmd", "/say it's; $(id)"}, `docker exec mc rcon-cli 'say it'\''s; $(id)'`},
		{[]string{"logs"}, "docker logs --tail 200 mc 2>&1"},
		{[]string{"logs", "-n", "50"}, "docker logs --tail 50 mc 2>&1"},
		{[]string{"bootlog"}, "tail -n 80 /var/log/cloud-init-output.log"},
	}
	for _, c := range cases {
		f := on()
		f.remoteOut = "결과"
		res := f.exec(nil, c.args...)
		if res.code != exitOK || res.out != "결과\n" || !slices.Equal(f.calls, []string{c.want}) {
			t.Errorf("%v: %+v, calls %q, want %q", c.args, res, f.calls, c.want)
		}

		for _, state := range []string{"stopped", "stopping", "pending"} {
			off := &fake{states: []string{state}}
			if res := off.exec(nil, c.args...); res.code != exitFail || len(off.calls) != 0 {
				t.Errorf("%v while %s: %+v, calls %q", c.args, state, res, off.calls)
			}
		}
	}
}

func TestRemoteFailureKeepsOutput(t *testing.T) {
	f := on()
	f.remoteOut, f.remoteErr = "No such container: mc", errors.New("종료 코드 1")
	res := f.exec(nil, "who")
	if res.code != exitFail || !strings.Contains(res.out, "No such container") || !strings.Contains(res.err, "종료 코드 1") {
		t.Errorf("%+v", res)
	}
}

func TestStatus(t *testing.T) {
	f := on()
	f.remoteOut = "active\nUp 5 minutes (healthy)"
	res := f.exec(nil, "status")
	for _, want := range []string{"켜져 있음", "1.2.3.4:25565", "123456789012", "준비됐습니다", "Up 5 minutes"} {
		if res.code != exitOK || !strings.Contains(res.out, want) {
			t.Errorf("status lacks %q: %+v", want, res)
		}
	}

	off := &fake{states: []string{"stopped"}}
	if res := off.exec(nil, "status"); res.code != exitOK || !strings.Contains(res.out, "꺼져 있음") || len(off.calls) != 0 {
		t.Errorf("stopped: %+v, calls %q", res, off.calls)
	}
}

func TestStopAndRestartNeedAnAnswer(t *testing.T) {
	stop := []string{stopNotice, "stop i-1"}
	restart := []string{restartNotice, restartCommand}
	cases := []struct {
		answer *string
		args   []string
		code   int
		calls  []string
	}{
		{nil, []string{"stop"}, exitUsage, nil},
		{nil, []string{"restart"}, exitUsage, nil},
		{ptr("\n"), []string{"stop"}, exitFail, nil},
		{ptr("n\n"), []string{"restart"}, exitFail, nil},
		{ptr(""), []string{"stop"}, exitUsage, nil}, // stdin is /dev/null
		{ptr("y\n"), []string{"stop"}, exitOK, stop},
		{ptr("Y\n"), []string{"restart"}, exitOK, restart},
		{nil, []string{"stop", "--yes"}, exitOK, stop},
		{nil, []string{"stop", "-y"}, exitOK, stop},
		{nil, []string{"restart", "--yes"}, exitOK, restart},
	}
	for _, c := range cases {
		f := on()
		if res := f.exec(c.answer, c.args...); res.code != c.code || !slices.Equal(f.calls, c.calls) {
			t.Errorf("%v: %+v, calls %q, want %q", c.args, res, f.calls, c.calls)
		}
	}
}

func TestStopGoesAheadWhenTheNoticeFails(t *testing.T) {
	f := on()
	f.remoteErr = errors.New("no plugin")
	if res := f.exec(nil, "stop", "--yes"); res.code != exitOK || !slices.Contains(f.calls, "stop i-1") {
		t.Errorf("%+v, calls %q", res, f.calls)
	}
}

func TestPowerCommandsFollowTheState(t *testing.T) {
	cases := []struct {
		state string
		args  []string
		code  int
		calls []string
	}{
		{"stopped", []string{"start"}, exitOK, []string{"start i-1"}},
		{"running", []string{"start"}, exitOK, nil},
		{"pending", []string{"start"}, exitOK, nil},
		{"stopping", []string{"start"}, exitFail, nil},
		{"stopped", []string{"stop", "--yes"}, exitOK, nil},
		{"stopping", []string{"stop", "--yes"}, exitOK, nil},
		{"pending", []string{"stop", "--yes"}, exitFail, nil},
		{"stopped", []string{"restart", "--yes"}, exitFail, nil},
	}
	for _, c := range cases {
		f := &fake{states: []string{c.state}}
		if res := f.exec(nil, c.args...); res.code != c.code || !slices.Equal(f.calls, c.calls) {
			t.Errorf("%v while %s: %+v, calls %q", c.args, c.state, res, f.calls)
		}
	}
}

func TestStartWait(t *testing.T) {
	f := &fake{states: []string{"stopped", "pending", "pending", "running"}}
	res := f.exec(nil, "start", "--wait")
	if res.code != exitOK || !strings.Contains(res.out, "1.2.3.4:25565") || !slices.Equal(f.calls, []string{"start i-1"}) {
		t.Errorf("%+v, calls %q", res, f.calls)
	}
	f = &fake{states: []string{"stopped", "pending", "stopped"}}
	if res := f.exec(nil, "start", "--wait"); res.code != exitFail {
		t.Errorf("a server that goes back to stopped did not start: %+v", res)
	}
}

func TestLoginNeededNamesTheCommand(t *testing.T) {
	f := &fake{findErr: core.ErrLoginNeeded}
	if res := f.exec(nil, "status"); res.code != exitFail || !strings.Contains(res.err, "aws login --profile mc") {
		t.Errorf("%+v", res)
	}
}
