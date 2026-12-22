package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jjh4450/mctl/internal/aws"
)

// fake records what the service did and reports states one per lookup; the last one repeats.
type fake struct {
	states    []string
	calls     []string
	timeouts  []time.Duration
	steps     []Step
	remoteErr error
}

func (f *fake) do(req Request) (Result, error) {
	s := NewWith(Backend{
		Find: func(string) (Server, error) {
			state := f.states[0]
			if len(f.states) > 1 {
				f.states = f.states[1:]
			}
			srv := Server{ID: "i-1", State: state}
			if state == Running {
				srv.IP = "1.2.3.4"
			}
			return srv, nil
		},
		Start: func(_, id string) error { f.calls = append(f.calls, "start "+id); return nil },
		Stop:  func(_, id string) error { f.calls = append(f.calls, "stop "+id); return nil },
		Remote: func(_, _, command string, timeout time.Duration) (string, error) {
			f.calls = append(f.calls, command)
			f.timeouts = append(f.timeouts, timeout)
			return "active\nUp 5 minutes (healthy)", f.remoteErr
		},
	})
	s.Poll = 0
	return s.Do("mc", req, func(st Step) { f.steps = append(f.steps, st) })
}

func TestAllowed(t *testing.T) {
	want := map[string][]Action{
		Running:  {Stop, Restart, Status, Who, Say, Op, Deop, Command, Logs, BootLog, Config, Console, Shell},
		Stopped:  {Start, Config},
		Pending:  nil,
		Stopping: nil,
	}
	for state, actions := range want {
		for a := None; a <= Shell; a++ {
			if got := Allowed(state, a); got != slices.Contains(actions, a) {
				t.Errorf("Allowed(%s, %d) = %v", state, a, got)
			}
		}
	}
}

func TestDoRefusesTheWrongState(t *testing.T) {
	for _, c := range []struct {
		a       Action
		state   string
		already bool
	}{
		{Start, Running, true}, {Start, Pending, true}, {Start, Stopping, false},
		{Stop, Stopped, true}, {Stop, Stopping, true}, {Stop, Pending, false},
		{Restart, Stopped, false}, {Who, Stopped, false},
	} {
		f := &fake{states: []string{c.state}}
		_, err := f.do(Request{Action: c.a})
		var se *StateError
		if !errors.As(err, &se) || se.Already() != c.already || len(f.calls) != 0 {
			t.Errorf("%d while %s: err %v, calls %q", c.a, c.state, err, f.calls)
		}
	}
}

func TestStopAndRestartAnnounceFirst(t *testing.T) {
	for _, c := range []struct {
		a       Action
		last    string
		step    Step
		timeout time.Duration
	}{
		{Stop, "stop i-1", PoweringOff, 40 * time.Second},
		{Restart, restartCommand, Restarting, 10 * time.Minute},
	} {
		f := &fake{states: []string{Running}}
		if _, err := f.do(Request{Action: c.a}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.calls, []string{announceCommand(c.a), c.last}) || !slices.Equal(f.steps, []Step{Announcing, c.step}) {
			t.Errorf("%d: calls %q, steps %v", c.a, f.calls, f.steps)
		}
		if f.timeouts[len(f.timeouts)-1] != c.timeout {
			t.Errorf("%d: timeouts %v", c.a, f.timeouts)
		}
		cmd := announceCommand(c.a)
		if !strings.HasPrefix(cmd, "docker exec mc rcon-cli 'say "+notices[c.a](10)+"'") ||
			!strings.HasSuffix(cmd, "&& sleep 10") || !strings.Contains(notices[c.a](10), "10초") {
			t.Errorf("announce = %q", cmd)
		}

		// 공지가 실패해도 끄기와 재시작은 한다.
		f = &fake{states: []string{Running}, remoteErr: errors.New("no game server")}
		_, _ = f.do(Request{Action: c.a})
		if len(f.calls) != 2 || f.calls[1] != c.last {
			t.Errorf("%d after a failed notice: calls %q", c.a, f.calls)
		}
	}
}

func TestStartWait(t *testing.T) {
	f := &fake{states: []string{Stopped, Pending, Running}}
	res, err := f.do(Request{Action: Start, Wait: true})
	if err != nil || res.Server.IP == "" || !slices.Equal(f.calls, []string{"start i-1"}) || !slices.Equal(f.steps, []Step{PoweringOn, Waiting}) {
		t.Errorf("%+v, %v, calls %q, steps %v", res, err, f.calls, f.steps)
	}

	f = &fake{states: []string{Pending, Pending, Running}}
	if _, err := f.do(Request{Action: Start, Wait: true}); err != nil || len(f.calls) != 0 {
		t.Errorf("already starting: %v, calls %q", err, f.calls)
	}

	f = &fake{states: []string{Stopped, Pending, Stopped}}
	var we *WaitError
	if _, err := f.do(Request{Action: Start, Wait: true}); !errors.As(err, &we) || we.State != Stopped || we.TimedOut != 0 {
		t.Errorf("a server that goes back to stopped: %v", err)
	}
}

func TestCommands(t *testing.T) {
	cases := []struct {
		req  Request
		want string
	}{
		{Request{Action: Who}, `docker exec mc rcon-cli 'list'`},
		{Request{Action: Say, Text: " hello world "}, `docker exec mc rcon-cli 'say hello world'`},
		{Request{Action: Deop, Text: "jjh4450"}, `docker exec mc rcon-cli 'deop jjh4450'`},
		{Request{Action: Command, Text: `/say it's; rm -rf / $(id)`}, `docker exec mc rcon-cli 'say it'\''s; rm -rf / $(id)'`},
		{Request{Action: Logs, Lines: 50}, "docker logs --tail 50 mc 2>&1"},
		{Request{Action: BootLog, Lines: 80}, "tail -n 80 /var/log/cloud-init-output.log"},
	}
	// 형식은 제한하지 않는다. 셸로 넘어갈 때는 따옴표로 감싸진다.
	for _, name := range []string{"Steve_01", ".BedrockUser", "ab", "한글닉네임"} {
		cases = append(cases, struct {
			req  Request
			want string
		}{Request{Action: Op, Text: " " + name + " "}, "docker exec mc rcon-cli 'op " + name + "'"})
	}
	for _, c := range []string{"spark tps", "/lp user Steve permission set x true", `execute as @a run say "hi"`, "create:train list"} {
		cases = append(cases, struct {
			req  Request
			want string
		}{Request{Action: Command, Text: c}, "docker exec mc rcon-cli " + aws.Quote(strings.TrimPrefix(c, "/"))})
	}
	for _, c := range cases {
		f := &fake{states: []string{Running}}
		if _, err := f.do(c.req); err != nil || !slices.Equal(f.calls, []string{c.want}) {
			t.Errorf("%+v: %v, calls %q, want %q", c.req, err, f.calls, c.want)
		}
	}
}

func TestBadInputRunsNothing(t *testing.T) {
	for req, want := range map[Request]Reason{
		{Action: Say, Text: "  "}:        Empty,
		{Action: Command, Text: " / "}:   Empty,
		{Action: Op, Text: "two names"}:  HasSpace,
		{Action: Deop, Text: "two\tnam"}: HasSpace,
		{Action: Logs}:                   BadLines,
	} {
		f := &fake{states: []string{Running}}
		_, err := f.do(req)
		var ie *InputError
		if !errors.As(err, &ie) || ie.Reason != want || len(f.calls) != 0 {
			t.Errorf("%+v: %v, calls %q", req, err, f.calls)
		}
	}
}

func TestReadHealth(t *testing.T) {
	for out, want := range map[string]Health{
		"active\nUp 5 minutes (healthy)":           Healthy,
		"active\nUp 20 seconds (health: starting)": Loading,
		"active\nUp 3 minutes (unhealthy)":         Unhealthy,
		"inactive\n":                               Down,
		"active\nUp 3 minutes":                     HealthUnknown,
	} {
		if got := readHealth(out); got != want {
			t.Errorf("readHealth(%q) = %d, want %d", out, got, want)
		}
	}
}

func TestNoProfile(t *testing.T) {
	if _, err := NewWith(Backend{}).Do("", Request{Action: Who}, nil); !errors.Is(err, ErrNoProfile) {
		t.Errorf("err = %v", err)
	}
}

func TestDisruptiveActionsHaveANotice(t *testing.T) {
	for _, a := range Actions() {
		if _, ok := notices[a]; ok != Disruptive(a) {
			t.Errorf("action %d: notice %v, disruptive %v", a, ok, Disruptive(a))
		}
	}
}
