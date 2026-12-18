package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jjh4450/mctl/internal/aws"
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
	return update(m, serverMsg{server: aws.Server{ID: "i-1", State: state, IP: "1.2.3.4"}})
}

func pick(t *testing.T, m model, k kind) model {
	t.Helper()
	for i, it := range m.items {
		if it.kind == k {
			m.cursor = i
			return update(m, key("enter"))
		}
	}
	t.Fatalf("menu has no item of kind %d", k)
	return m
}

func has(items []item, k kind) bool {
	for _, it := range items {
		if it.kind == k {
			return true
		}
	}
	return false
}

func TestMenuFollowsPowerState(t *testing.T) {
	if m := menuModel("running"); !has(m.items, kStop) || has(m.items, kStart) {
		t.Error("a running server offers stop, not start")
	}
	if m := menuModel("stopped"); !has(m.items, kStart) || has(m.items, kStop) || has(m.items, kWho) {
		t.Error("a stopped server offers only start")
	}
	if m := menuModel("pending"); has(m.items, kStart) || has(m.items, kStop) {
		t.Error("a transitioning server offers no power action")
	}
}

func TestStopAsksFirst(t *testing.T) {
	m := pick(t, menuModel("running"), kStop)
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
	m := pick(t, menuModel("running"), kSay)
	for _, k := range []string{"hello", " ", "world"} {
		m = update(m, key(k))
	}
	if m.input != "hello world" {
		t.Fatalf("input = %q", m.input)
	}
	r, _, ok := inputRemote(kSay, m.input)
	if !ok || r.command != `docker exec mc rcon-cli 'say hello world'` {
		t.Errorf("command = %q", r.command)
	}
}

func TestInputIsQuotedForTheShell(t *testing.T) {
	r, _, ok := inputRemote(kCommand, `/say it's; rm -rf / $(id)`)
	want := `docker exec mc rcon-cli 'say it'\''s; rm -rf / $(id)'`
	if !ok || r.command != want {
		t.Errorf("command = %q, want %q", r.command, want)
	}
}

func TestOpAcceptsAnyNicknameWithoutSpaces(t *testing.T) {
	if _, msg, ok := inputRemote(kOp, "two names"); ok || msg == "" {
		t.Error("a nickname with a space must be rejected with a reason")
	}
	// 형식은 제한하지 않는다. 셸로 넘어갈 때는 따옴표로 감싸진다.
	for _, name := range []string{"Steve_01", ".BedrockUser", "ab", "한글닉네임"} {
		r, _, ok := inputRemote(kOp, " "+name+" ")
		if !ok || !strings.HasSuffix(r.command, "'op "+name+"'") {
			t.Errorf("%q: ok=%v command=%q", name, ok, r.command)
		}
	}
}

func TestAnyServerCommandPassesThrough(t *testing.T) {
	if !has(mainMenu("running"), kCommand) {
		t.Fatal("running a server command is on the main menu")
	}
	for _, c := range []string{"spark tps", "/lp user Steve permission set x true", `execute as @a run say "hi"`, "create:train list"} {
		r, _, ok := inputRemote(kCommand, c)
		want := "docker exec mc rcon-cli " + aws.Quote(strings.TrimPrefix(c, "/"))
		if !ok || r.command != want {
			t.Errorf("%q: ok=%v command=%q, want %q", c, ok, r.command, want)
		}
	}
}

func TestSummarize(t *testing.T) {
	cases := map[string]string{
		"active\nUp 5 minutes (healthy)":           "준비됐습니다",
		"active\nUp 20 seconds (health: starting)": "불러오는 중",
		"active\nUp 3 minutes (unhealthy)":         "문제가 있습니다",
		"inactive\n":                               "떠 있지 않습니다",
	}
	for out, want := range cases {
		if got := summarize(kStatus, out); !strings.Contains(got, want) {
			t.Errorf("summarize(%q) = %q, want it to contain %q", out, got, want)
		}
	}
	if got := summarize(kLogs, "Up 5 minutes (healthy)"); got != "" {
		t.Errorf("logs need no summary, got %q", got)
	}
}

func TestExpiredCredentialsAskForLoginOnce(t *testing.T) {
	m := model{state: State{Profile: "mc"}, stage: stChecking}
	m = update(m, checkMsg{err: aws.ErrLoginNeeded})
	if m.result.Action != Login || !m.state.LoginTried {
		t.Fatal("first failure must hand off to aws login")
	}
	m = update(m, checkMsg{err: aws.ErrLoginNeeded})
	if m.stage != stError {
		t.Error("a second failure shows the error instead of looping")
	}
}

func TestNotDeployedIsExplained(t *testing.T) {
	m := model{state: State{Profile: "mc"}, stage: stChecking, account: "123"}
	m = update(m, serverMsg{err: aws.ErrNotDeployed})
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
	m = update(m, remoteMsg{kind: kLogs, title: "logs", text: strings.Join(lines, "\n")})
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
		m.openURL = func(u string) error { opened = append(opened, u); return nil }

		for i, it := range m.items {
			if it.kind == kConfig {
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
		m.openURL = func(string) error { opened = true; return nil }
		if cmd := aws.BrowserCmd(bad, "linux", false); cmd != nil {
			t.Errorf("BrowserCmd(%q) should be nil", bad)
		}
		for i, it := range m.items {
			if it.kind == kConfig {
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
	if !strings.Contains(configGuide(url, false), "복사해") || !strings.Contains(configGuide(url, false), url) {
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
	m := pick(t, menuModel("running"), kOp)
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
	if !has(m.items, kOp) || !has(m.items, kDeop) {
		t.Fatal("giving and removing operator rights are both on the main menu")
	}
	m = pick(t, m, kDeop)
	for _, k := range []string{"jjh", "4450"} {
		m = update(m, key(k))
	}
	r, _, ok := inputRemote(kDeop, m.input)
	if !ok || r.command != `docker exec mc rcon-cli 'deop jjh4450'` {
		t.Errorf("ok=%v command=%q", ok, r.command)
	}
	if _, msg, ok := inputRemote(kDeop, "two names"); ok || msg == "" {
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
	m = update(m, serverMsg{err: aws.ErrLoginNeeded})
	if m.result.Action != Login {
		t.Error("an expired login session hands off to aws login")
	}
}

func TestStopAndRestartAnnounceFirst(t *testing.T) {
	for _, k := range []kind{kStop, kRestart} {
		cmd := announce(k)
		if !strings.HasPrefix(cmd, "docker exec mc rcon-cli 'say "+notices[k]+"'") || !strings.HasSuffix(cmd, "&& sleep 10") {
			t.Errorf("announce(%d) = %q", k, cmd)
		}
		if !strings.Contains(notices[k], "10초") || !strings.Contains(confirms[k], "10초") {
			t.Errorf("kind %d: notice and confirm must name the %s delay", k, noticeDelay)
		}
	}
	// 공지가 실패해도 재시작은 해야 하므로 && 로 잇지 않는다.
	restart := remotes[kRestart].command
	if !strings.HasPrefix(restart, announce(kRestart)+"\nsystemctl restart mc.service") {
		t.Errorf("restart command = %q", restart)
	}
}
