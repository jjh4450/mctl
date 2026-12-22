package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jjh4450/mctl/internal/core"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func update(m model, msg tea.Msg) model {
	next, _ := m.Update(msg)
	return next.(model)
}

func menuModel(state string) model {
	m := model{state: State{Profile: "mc"}, stage: stChecking, width: 80, height: 24}
	return update(m, serverMsg{server: core.Server{ID: "i-1", State: state, IP: "1.2.3.4"}})
}

func pick(t *testing.T, m model, k core.Action) model {
	t.Helper()
	for i, it := range m.items {
		if it.action == k {
			m.cursor = i
			return update(m, key("enter"))
		}
	}
	t.Fatalf("menu has no item for action %d", k)
	return m
}

func has(items []item, k core.Action) bool {
	for _, it := range items {
		if it.action == k {
			return true
		}
	}
	return false
}

func TestMenuFollowsPowerState(t *testing.T) {
	if m := menuModel("running"); !has(m.items, core.Stop) || has(m.items, core.Start) {
		t.Error("a running server offers stop, not start")
	}
	if m := menuModel("stopped"); !has(m.items, core.Start) || has(m.items, core.Stop) || has(m.items, core.Who) {
		t.Error("a stopped server offers only start")
	}
	if m := menuModel("pending"); has(m.items, core.Start) || has(m.items, core.Stop) {
		t.Error("a transitioning server offers no power action")
	}
}

func TestStopAsksFirst(t *testing.T) {
	m := pick(t, menuModel("running"), core.Stop)
	if m.stage != stConfirm {
		t.Fatalf("stop must ask for confirmation, got stage %d", m.stage)
	}
	if back := update(m, key("esc")); back.stage != stMenu {
		t.Error("esc cancels the stop")
	}
	next, cmd := m.Update(key("enter"))
	if next.(model).stage != stBusy || cmd == nil {
		t.Error("enter confirms the stop and starts it")
	}
}

func TestSayKeepsSpaces(t *testing.T) {
	m := pick(t, menuModel("running"), core.Say)
	for _, k := range []string{"hello", " ", "world"} {
		m = update(m, key(k))
	}
	if m.input != "hello world" {
		t.Fatalf("input = %q", m.input)
	}
}

func TestExpiredCredentialsAskForLoginOnce(t *testing.T) {
	m := model{state: State{Profile: "mc"}, stage: stChecking}
	m = update(m, checkMsg{err: core.ErrLoginNeeded})
	if m.result.Action != Login || !m.state.LoginTried {
		t.Fatal("first failure must hand off to aws login")
	}
	m = update(m, checkMsg{err: core.ErrLoginNeeded})
	if m.stage != stError {
		t.Error("a second failure shows the error instead of looping")
	}
}

func TestNotDeployedIsExplained(t *testing.T) {
	m := model{state: State{Profile: "mc"}, stage: stChecking, account: "123"}
	m = update(m, serverMsg{err: core.ErrNotDeployed})
	if m.stage != stError || !strings.Contains(m.View(), "서버를 찾지 못했습니다") {
		t.Errorf("view = %q", m.View())
	}
}

func TestLongOutputScrolls(t *testing.T) {
	m := menuModel("running")
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = "line"
	}
	m = update(m, doneMsg{req: core.Request{Action: core.Logs}, res: core.Result{Output: strings.Join(lines, "\n")}})
	if m.stage != stOutput || m.outTop != m.maxTop() || m.outTop == 0 {
		t.Fatalf("output starts at the newest lines: top=%d max=%d", m.outTop, m.maxTop())
	}
	m = update(m, key("g"))
	if m.outTop != 0 {
		t.Error("g jumps to the first line")
	}
	if strings.Count(m.View(), "line") != m.outHeight() {
		t.Error("only one screenful is drawn")
	}
}

func TestProfileNameAcceptsEnglishOnly(t *testing.T) {
	m := model{stage: stProfileInput}
	for _, k := range []string{"m", "ㅡㅊ", "c", " ", "-", "한글", "2", "_a.b", "!"} {
		m = update(m, key(k))
	}
	if m.input != "mc-2_a.b" {
		t.Fatalf("input = %q", m.input)
	}
	if m.inputMsg == "" {
		t.Error("rejected characters should explain why")
	}
	if !strings.Contains(m.View(), "한/영") {
		t.Error("the hint should be visible")
	}
	m = update(m, key("x"))
	if m.inputMsg != "" || m.input != "mc-2_a.bx" {
		t.Errorf("valid typing should clear the hint: %q %q", m.inputMsg, m.input)
	}
}

func TestConfigOpensTheTaggedPage(t *testing.T) {
	const url = "https://github.com/someone/server-repo/edit/main/server.yml"
	for _, state := range []string{"running", "stopped"} {
		var opened []string
		m := menuModel(state)
		m.server.ConfigURL = url
		m.svc = core.NewWith(core.Backend{OpenURL: func(u string) error { opened = append(opened, u); return nil }})

		for i, it := range m.items {
			if it.action == core.Config {
				m.cursor = i
			}
		}
		next, cmd := m.Update(key("enter"))
		if cmd == nil {
			t.Fatalf("%s: config menu did nothing", state)
		}
		m = update(next.(model), cmd())
		if len(opened) != 1 || opened[0] != url {
			t.Errorf("%s: opened = %v", state, opened)
		}
		view := m.View()
		for _, want := range []string{url, "pull request", "서버 재시작"} {
			if !strings.Contains(view, want) {
				t.Errorf("%s: guide is missing %q", state, want)
			}
		}
	}
}

func TestConfigNeverOpensAnUnsafeLink(t *testing.T) {
	for _, bad := range []string{"", "http://github.com/a/b", "https://evil.example/a", "https://github.com/a/b & calc", "https://github.com/a/b?x=1"} {
		opened := false
		m := menuModel("running")
		m.server.ConfigURL = bad
		m.svc = core.NewWith(core.Backend{OpenURL: func(string) error { opened = true; return nil }})
		for i, it := range m.items {
			if it.action == core.Config {
				m.cursor = i
			}
		}
		next, cmd := m.Update(key("enter"))
		m = update(next.(model), cmd())
		if opened {
			t.Errorf("opened unsafe link %q", bad)
		}
		if !strings.Contains(m.View(), "등록돼 있지 않습니다") {
			t.Errorf("%q: should explain that no page is registered", bad)
		}
	}
}

func TestConfigShowsTheLinkWhenTheBrowserFails(t *testing.T) {
	const url = "https://github.com/someone/server-repo/edit/main/server.yml"
	if guide := words.Config(url, false); !strings.Contains(guide, "복사해") || !strings.Contains(guide, url) {
		t.Error("a failed open should ask the user to copy the link")
	}
}

func TestViewShowsVersion(t *testing.T) {
	old := Version
	defer func() { Version = old }()
	Version = "v9.8.7"
	for _, m := range []model{{stage: stProfile}, menuModel("running"), menuModel("stopped")} {
		if !strings.Contains(m.View(), "mctl v9.8.7") {
			t.Errorf("stage %v: version is not shown", m.stage)
		}
	}
}

// 메뉴에서 이동이나 종료에 쓰는 글자(j, k, q, g)도 입력 중에는 그대로 들어가야 한다.
func TestTypingKeepsMenuKeys(t *testing.T) {
	m := pick(t, menuModel("running"), core.Op)
	for _, k := range []string{"j", "j", "h", "k", "q", "g", "G"} {
		m = update(m, key(k))
	}
	if m.stage != stInput || m.input != "jjhkqgG" {
		t.Fatalf("stage = %v, input = %q", m.stage, m.input)
	}

	p := model{stage: stProfileInput}
	for _, k := range []string{"j", "k", "-", "q"} {
		p = update(p, key(k))
	}
	if p.stage != stProfileInput || p.input != "jk-q" {
		t.Fatalf("profile stage = %v, input = %q", p.stage, p.input)
	}
}

func TestDeopRemovesOperator(t *testing.T) {
	m := menuModel("running")
	if !has(m.items, core.Op) || !has(m.items, core.Deop) {
		t.Fatal("giving and removing operator rights are both on the main menu")
	}
	m = pick(t, m, core.Deop)
	for _, k := range []string{"jjh", "4450"} {
		m = update(m, key(k))
	}
	if next, cmd := m.Update(key("enter")); next.(model).stage != stBusy || cmd == nil {
		t.Error("enter runs it")
	}
	m.input = "two names"
	if m = update(m, key("enter")); m.stage != stInput || m.inputMsg == "" {
		t.Error("a nickname with a space must be rejected with a reason")
	}
}

func TestMenuStillMovesWithJK(t *testing.T) {
	m := menuModel("running")
	m = update(m, key("j"))
	m = update(m, key("j"))
	m = update(m, key("k"))
	if m.stage != stMenu || m.cursor != 1 {
		t.Fatalf("stage = %v, cursor = %d", m.stage, m.cursor)
	}
}

func TestLoginNeededMidSessionLogsIn(t *testing.T) {
	m := menuModel("running")
	m = update(m, serverMsg{err: core.ErrLoginNeeded})
	if m.result.Action != Login {
		t.Error("an expired login session hands off to aws login")
	}
}

// service runs on a server in state and records what is done to it.
func service(state string, calls *[]string) *core.Service {
	return core.NewWith(core.Backend{
		Find: func(string) (core.Server, error) { return core.Server{ID: "i-1", State: state}, nil },
		Stop: func(_, id string) error { *calls = append(*calls, "stop "+id); return nil },
		Remote: func(_, _, _ string, _ time.Duration) (string, error) {
			*calls = append(*calls, "remote")
			return "out", nil
		},
	})
}

func TestStopShowsItsSteps(t *testing.T) {
	var calls []string
	m := pick(t, menuModel(core.Running), core.Stop)
	m.svc = service(core.Running, &calls)
	next, cmd := m.Update(key("enter"))
	m = next.(model)
	var seen []string
	for {
		msg := cmd()
		next, cmd = m.Update(msg)
		m = next.(model)
		if _, ok := msg.(doneMsg); ok {
			break
		}
		seen = append(seen, m.busy)
	}
	if len(seen) != 2 || !strings.Contains(seen[0], "10초") || !strings.Contains(seen[1], "끄는 중") {
		t.Errorf("steps shown = %q", seen)
	}
	if !slices.Equal(calls, []string{"remote", "stop i-1"}) || m.stage != stChecking {
		t.Errorf("calls = %q, stage = %d", calls, m.stage)
	}
}

func TestStaleMenuDoesNotRun(t *testing.T) {
	var calls []string
	m := menuModel(core.Running)
	m.svc = service(core.Stopped, &calls)
	for i, it := range m.items {
		if it.action == core.Who {
			m.cursor = i
		}
	}
	next, cmd := m.Update(key("enter"))
	m = update(next.(model), cmd())
	if len(calls) != 0 || m.stage != stOutput || !strings.Contains(m.View(), "꺼져 있음") {
		t.Errorf("calls = %q, view = %q", calls, m.View())
	}
}

func TestLoginNeededDuringAnActionLogsIn(t *testing.T) {
	m := update(menuModel(core.Running), doneMsg{req: core.Request{Action: core.Who}, err: core.ErrLoginNeeded})
	if m.result.Action != Login {
		t.Error("an action that finds the login expired hands off to aws login")
	}
}
