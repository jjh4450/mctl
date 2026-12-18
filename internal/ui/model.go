// Package ui is the Bubble Tea front end. It never runs the interactive aws commands itself
// (login, console, shell); it returns a Result so the caller can hand them the terminal.
// Everything else runs as a command inside the TUI and shows its output there.
package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jjh4450/mctl/internal/aws"
)

type Action int

const (
	Quit Action = iota
	Login
	Console
	Shell
)

type Result struct {
	Action  Action
	Profile string
	Server  aws.Server
}

// State carries what the caller keeps between TUI runs.
type State struct {
	Profile string
	// LoginTried is set when mctl hands off to aws login, and stays set until an AWS call
	// works again, so a sign-in that does not help shows the error instead of looping.
	LoginTried bool
	// retry is the action that failed because the sign-in had lapsed. It runs once more
	// after the user signs in again.
	retry *retry
}

// retry is an action to run again after signing in.
type retry struct {
	power  bool // start or stop the instance, with on saying which
	on     bool
	kind   kind // otherwise a remote command
	remote remote
}

type stage int

const (
	stProfile stage = iota
	stProfileInput
	stChecking
	stMenu
	stInput
	stConfirm
	stBusy
	stOutput
	stError
)

type checkMsg struct {
	account string
	err     error
}
type serverMsg struct {
	server aws.Server
	err    error
}
type powerMsg struct {
	err error
	on  bool
}
type remoteMsg struct {
	kind   kind
	title  string
	text   string
	err    error
	remote remote
}
type tickMsg struct{}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	cursorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	onStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	offStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	waitStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
)

type model struct {
	state    State
	stage    stage
	profiles []string
	account  string
	server   aws.Server
	items    []item
	advanced bool
	cursor   int

	input    string
	inputFor kind
	inputMsg string
	confirm  kind
	busy     string

	// openURL opens a link in the browser. Tests replace it.
	openURL    func(string) error
	outTitle   string
	outSummary string
	outLines   []string
	outErr     error
	outTop     int

	width, height int
	err           error
	result        Result
}

func newModel(state State) model {
	m := model{state: state, profiles: aws.Profiles(), width: 80, height: 24, openURL: aws.OpenBrowser}
	switch {
	case state.Profile != "":
		m.stage = stChecking
	case len(m.profiles) == 0:
		m.stage = stProfileInput
	default:
		m.stage = stProfile
	}
	return m
}

// Run shows the TUI and returns what the user chose.
func Run(state State) (Result, State, error) {
	final, err := tea.NewProgram(newModel(state), tea.WithAltScreen()).Run()
	if err != nil {
		return Result{}, state, err
	}
	m := final.(model)
	return m.result, m.state, nil
}

func (m model) Init() tea.Cmd {
	if m.stage == stChecking {
		return checkCmd(m.state.Profile)
	}
	return nil
}

func checkCmd(profile string) tea.Cmd {
	return func() tea.Msg {
		account, err := aws.CheckCredentials(profile)
		return checkMsg{account, err}
	}
}

func findCmd(profile string) tea.Cmd {
	return func() tea.Msg {
		server, err := aws.FindServer(profile)
		return serverMsg{server, err}
	}
}

func powerCmd(profile, id string, on bool) tea.Cmd {
	return func() tea.Msg {
		if on {
			return powerMsg{aws.StartInstance(profile, id), true}
		}
		return powerMsg{aws.StopInstance(profile, id), false}
	}
}

func remoteCmd(profile, id string, k kind, r remote) tea.Cmd {
	return func() tea.Msg {
		text, err := aws.RunRemote(profile, id, r.command, r.timeout)
		return remoteMsg{k, r.title, text, err, r}
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case checkMsg:
		if msg.err == nil {
			// LoginTried stays set until the server lookup works too: STS can accept a
			// profile whose credentials EC2 still refuses.
			m.account = msg.account
			return m, findCmd(m.state.Profile)
		}
		if next, ok := m.relogin(nil); ok {
			return next, tea.Quit
		}
		m.err, m.stage = msg.err, stError
		return m, nil

	case serverMsg:
		// 자동 새로고침 결과가 다른 화면을 덮어쓰지 않게 한다.
		if m.stage != stChecking && m.stage != stMenu {
			return m, nil
		}
		if msg.err != nil {
			if aws.NeedsLogin(msg.err) {
				if next, ok := m.relogin(nil); ok {
					return next, tea.Quit
				}
			}
			if errors.Is(msg.err, aws.ErrNotDeployed) {
				m.state.LoginTried = false // AWS accepted the sign-in; there is just no server.
			}
			m.err, m.stage = msg.err, stError
			return m, nil
		}
		changed := m.stage != stMenu || msg.server.State != m.server.State
		m.server, m.stage = msg.server, stMenu
		if changed {
			m.items, m.advanced, m.cursor = mainMenu(m.server.State), false, 0
		}
		if r := m.state.retry; r != nil {
			m.state.retry = nil
			if next, cmd, ok := m.resume(r); ok {
				return next, cmd
			}
		}
		m.state.LoginTried = false
		if transitioning(m.server.State) {
			return m, tickCmd()
		}
		return m, nil

	case tickMsg:
		if m.stage == stMenu && transitioning(m.server.State) {
			return m, findCmd(m.state.Profile)
		}
		return m, nil

	case powerMsg:
		if msg.err != nil {
			if aws.NeedsLogin(msg.err) {
				if next, ok := m.relogin(&retry{power: true, on: msg.on}); ok {
					return next, tea.Quit
				}
			}
			m.err, m.stage = msg.err, stError
			return m, nil
		}
		m.state.LoginTried = false
		m.stage = stChecking
		return m, findCmd(m.state.Profile)

	case remoteMsg:
		if aws.NeedsLogin(msg.err) {
			if next, ok := m.relogin(&retry{kind: msg.kind, remote: msg.remote}); ok {
				return next, tea.Quit
			}
		}
		if msg.err == nil {
			m.state.LoginTried = false
		}
		m.stage = stOutput
		m.outTitle, m.outErr = msg.title, msg.err
		m.outSummary = ""
		if msg.err == nil {
			m.outSummary = summarize(msg.kind, msg.text)
		}
		m.outLines = nil
		if strings.TrimSpace(msg.text) != "" {
			m.outLines = strings.Split(strings.ReplaceAll(msg.text, "\t", "    "), "\n")
		}
		m.outTop = m.maxTop() // 최신 줄이 보이도록 맨 아래에서 시작한다.
		if msg.kind == kConfig {
			m.outTop = 0 // 안내문은 처음부터 읽는다.
		}
		return m, nil

	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.stage == stBusy || m.stage == stChecking {
		return m, nil
	}
	if m.stage == stProfileInput || m.stage == stInput {
		return m.onTyping(msg)
	}
	if key == "q" {
		return m, tea.Quit
	}
	if m.stage == stOutput {
		return m.scroll(key)
	}

	switch key {
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < m.listLen()-1 {
			m.cursor++
		}
	case "esc":
		return m.back()
	case "enter":
		return m.enter()
	}
	return m, nil
}

// onTyping handles keys on a text input screen. Every letter goes into the text, including
// j, k and q, which move the cursor or quit only on the other screens.
func (m model) onTyping(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.back()
	case "enter":
		return m.enter()
	case "backspace":
		if m.input != "" {
			r := []rune(m.input)
			m.input = string(r[:len(r)-1])
		}
		return m, nil
	}
	if msg.Type != tea.KeyRunes && msg.Type != tea.KeySpace {
		return m, nil
	}
	m.inputMsg = ""
	if m.stage == stProfileInput {
		// 프로필 이름은 영어로만 받는다. 한글 입력 상태로 치는 실수를 바로 알려 준다.
		kept := profileRunes(msg.Runes)
		if len(kept) != len(msg.Runes) {
			m.inputMsg = "프로필 이름에는 영어, 숫자, - _ . 만 쓸 수 있습니다. 한/영 키를 확인하세요."
		}
		m.input += string(kept)
		return m, nil
	}
	m.input += string(msg.Runes)
	return m, nil
}

// profileRunes keeps only the characters allowed in a profile name: ASCII letters, digits, - _ .
func profileRunes(in []rune) []rune {
	out := make([]rune, 0, len(in))
	for _, r := range in {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out = append(out, r)
		}
	}
	return out
}

func (m model) scroll(key string) (tea.Model, tea.Cmd) {
	page := m.outHeight()
	switch key {
	case "up", "k":
		m.outTop--
	case "down", "j":
		m.outTop++
	case "pgup":
		m.outTop -= page
	case "pgdown", " ":
		m.outTop += page
	case "home", "g":
		m.outTop = 0
	case "end", "G":
		m.outTop = m.maxTop()
	case "enter", "esc":
		return m.toMenu()
	}
	m.outTop = max(0, min(m.outTop, m.maxTop()))
	return m, nil
}

// outHeight is how many output lines fit under the header and above the help line.
func (m model) outHeight() int { return max(3, m.height-9) }

func (m model) maxTop() int { return max(0, len(m.outLines)-m.outHeight()) }

func (m model) listLen() int {
	switch m.stage {
	case stProfile:
		return len(m.profiles) + 1
	case stMenu:
		return len(m.items)
	}
	return 0
}

// toMenu returns to the main menu and reloads the server, since most actions change its state.
func (m model) toMenu() (tea.Model, tea.Cmd) {
	m.input, m.inputMsg, m.err = "", "", nil
	m.stage = stChecking
	return m, findCmd(m.state.Profile)
}

func (m model) back() (tea.Model, tea.Cmd) {
	m.err, m.input, m.inputMsg = nil, "", ""
	switch m.stage {
	case stInput, stConfirm:
		m.stage = stMenu
	case stMenu:
		if m.advanced {
			m.items, m.advanced, m.cursor = mainMenu(m.server.State), false, 0
			return m, nil
		}
		return m.toProfiles()
	case stError:
		return m.toProfiles()
	case stProfileInput:
		if len(m.profiles) > 0 {
			m.stage, m.cursor = stProfile, 0
		}
	}
	return m, nil
}

// relogin hands off to aws login, keeping r to run again once the user is signed in. It does
// nothing and returns false when a login was already tried and AWS calls still fail.
func (m model) relogin(r *retry) (model, bool) {
	if m.state.LoginTried {
		m.state.retry = nil
		return m, false
	}
	m.state.LoginTried, m.state.retry = true, r
	m.result = Result{Action: Login, Profile: m.state.Profile}
	return m, true
}

// resume runs r again after a new sign-in. It returns false when r no longer fits the
// server's power state, for example a remote command once the server is off.
func (m model) resume(r *retry) (model, tea.Cmd, bool) {
	if r.power {
		if (r.on && m.server.State != "stopped") || (!r.on && m.server.State != "running") {
			return m, nil, false
		}
		m.stage = stBusy
		m.busy = "서버를 켜는 중입니다..."
		if !r.on {
			m.busy = "서버를 끄는 중입니다..."
		}
		return m, powerCmd(m.state.Profile, m.server.ID, r.on), true
	}
	if m.server.State != "running" {
		return m, nil, false
	}
	m.stage, m.busy = stBusy, r.remote.busy
	return m, remoteCmd(m.state.Profile, m.server.ID, r.kind, r.remote), true
}

func (m model) toProfiles() (tea.Model, tea.Cmd) {
	m.state.Profile, m.state.LoginTried, m.state.retry = "", false, nil
	m.cursor = 0
	if len(m.profiles) == 0 {
		m.stage = stProfileInput
	} else {
		m.stage = stProfile
	}
	return m, nil
}

func (m model) enter() (tea.Model, tea.Cmd) {
	switch m.stage {
	case stProfile:
		if m.cursor == len(m.profiles) {
			m.stage, m.input = stProfileInput, ""
			return m, nil
		}
		return m.selectProfile(m.profiles[m.cursor])

	case stProfileInput:
		if name := strings.TrimSpace(m.input); name != "" {
			return m.selectProfile(name)
		}

	case stMenu:
		if len(m.items) == 0 {
			return m, nil
		}
		return m.choose(m.items[m.cursor].kind)

	case stInput:
		r, msg, ok := inputRemote(m.inputFor, m.input)
		if !ok {
			m.inputMsg = msg
			return m, nil
		}
		return m.runRemote(m.inputFor, r)

	case stConfirm:
		switch m.confirm {
		case kStop:
			m.stage, m.busy = stBusy, "서버를 끄는 중입니다..."
			return m, powerCmd(m.state.Profile, m.server.ID, false)
		case kRestart:
			return m.runRemote(kRestart, remotes[kRestart])
		}

	case stError:
		if errors.Is(m.err, aws.ErrNotDeployed) {
			return m.toMenu()
		}
		return m.toProfiles()
	}
	return m, nil
}

func (m model) choose(k kind) (tea.Model, tea.Cmd) {
	switch k {
	case kStart:
		m.stage, m.busy = stBusy, "서버를 켜는 중입니다..."
		return m, powerCmd(m.state.Profile, m.server.ID, true)
	case kStop, kRestart:
		m.stage, m.confirm = stConfirm, k
	case kSay, kOp, kDeop, kCommand:
		m.stage, m.inputFor, m.input, m.inputMsg = stInput, k, "", ""
	case kStatus, kWho, kLogs, kBootLog:
		return m.runRemote(k, remotes[k])
	case kAdvanced:
		m.items, m.advanced, m.cursor = advancedMenu(), true, 0
	case kBack:
		m.items, m.advanced, m.cursor = mainMenu(m.server.State), false, 0
	case kConsole:
		m.result = Result{Action: Console, Profile: m.state.Profile, Server: m.server}
		return m, tea.Quit
	case kShell:
		m.result = Result{Action: Shell, Profile: m.state.Profile, Server: m.server}
		return m, tea.Quit
	case kRefresh:
		return m.toMenu()
	case kConfig:
		url, open := m.server.ConfigURL, m.openURL
		return m, func() tea.Msg {
			opened := aws.ValidConfigURL(url) && open != nil && open(url) == nil
			return remoteMsg{kind: kConfig, title: "서버 설정 바꾸기", text: configGuide(url, opened)}
		}
	}
	return m, nil
}

func (m model) runRemote(k kind, r remote) (tea.Model, tea.Cmd) {
	m.stage, m.busy = stBusy, r.busy
	return m, remoteCmd(m.state.Profile, m.server.ID, k, r)
}

func (m model) selectProfile(name string) (tea.Model, tea.Cmd) {
	m.state.Profile, m.state.LoginTried, m.state.retry = name, false, nil
	m.stage, m.input = stChecking, ""
	return m, checkCmd(name)
}

// Version is shown next to the title. main sets it from the release tag.
var Version = "dev"

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("마인크래프트 서버 관리") + dimStyle.Render("  mctl "+Version) + "\n\n")

	switch m.stage {
	case stProfile:
		b.WriteString("어떤 AWS 프로필로 접속할까요? 서버를 만든 계정의 프로필을 고르세요.\n\n")
		for i, p := range m.profiles {
			b.WriteString(m.row(i, p))
		}
		b.WriteString(m.row(len(m.profiles), "직접 입력..."))
		b.WriteString(help("↑↓ 이동  Enter 선택  q 종료"))

	case stProfileInput:
		b.WriteString("프로필 이름을 영어로 입력하세요. 없는 이름이면 로그인하면서 새로 만듭니다.\n\n")
		b.WriteString("> " + m.input + "█\n")
		if m.inputMsg != "" {
			b.WriteString(errStyle.Render(m.inputMsg) + "\n")
		}
		b.WriteString(help("Enter 확인  Esc 뒤로  Ctrl+C 종료"))

	case stChecking:
		b.WriteString("서버 정보를 불러오는 중입니다...\n")

	case stMenu:
		b.WriteString(m.serverBlock())
		for i, it := range m.items {
			b.WriteString(m.row(i, it.label))
		}
		if desc := m.items[m.cursor].desc; desc != "" {
			b.WriteString("\n" + dimStyle.Render(desc) + "\n")
		}
		if m.advanced {
			b.WriteString(help("↑↓ 이동  Enter 실행  Esc 뒤로  q 종료"))
		} else {
			b.WriteString(help("↑↓ 이동  Enter 실행  Esc 프로필 변경  q 종료"))
		}

	case stInput:
		p := prompts[m.inputFor]
		b.WriteString(p.title + "\n" + dimStyle.Render(p.hint) + "\n\n")
		b.WriteString("> " + m.input + "█\n")
		if m.inputMsg != "" {
			b.WriteString("\n" + errStyle.Render(m.inputMsg) + "\n")
		}
		b.WriteString(help("Enter 확인  Esc 취소"))

	case stConfirm:
		b.WriteString(confirms[m.confirm] + "\n")
		b.WriteString(help("Enter 진행  Esc 취소"))

	case stBusy:
		b.WriteString(m.busy + "\n")

	case stOutput:
		b.WriteString(m.outputView())

	case stError:
		b.WriteString(m.errorView())
	}
	return b.String()
}

func (m model) serverBlock() string {
	var state string
	switch {
	case m.server.State == "running":
		state = onStyle.Render("● " + stateLabel(m.server.State))
	case transitioning(m.server.State):
		state = waitStyle.Render("◐ " + stateLabel(m.server.State))
	default:
		state = offStyle.Render("○ " + stateLabel(m.server.State))
	}

	address := m.server.Address()
	if address == "" {
		address = "(아직 없음)"
	}
	billing := "온디맨드"
	if m.server.Lifecycle == "spot" {
		billing = "Spot"
	}

	var b strings.Builder
	b.WriteString("상태       " + state + "\n")
	b.WriteString("접속 주소  " + titleStyle.Render(address) + "\n")
	b.WriteString(dimStyle.Render(fmt.Sprintf("%s · %s · 계정 %s · 프로필 %s",
		m.server.Type, billing, m.account, m.state.Profile)) + "\n\n")
	return b.String()
}

func (m model) outputView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.outTitle) + "\n")
	if m.outErr != nil {
		b.WriteString(errStyle.Render("실패했습니다: "+m.outErr.Error()) + "\n")
	}
	if m.outSummary != "" {
		b.WriteString(m.outSummary + "\n")
	}
	b.WriteString("\n")

	if len(m.outLines) == 0 {
		if m.outErr == nil {
			b.WriteString(dimStyle.Render("완료했습니다.") + "\n")
		}
		return b.String() + help("Enter 메뉴로 돌아가기  q 종료")
	}

	clip := lipgloss.NewStyle().MaxWidth(max(20, m.width-1))
	end := min(len(m.outLines), m.outTop+m.outHeight())
	for _, line := range m.outLines[m.outTop:end] {
		b.WriteString(clip.Render(line) + "\n")
	}
	if len(m.outLines) > m.outHeight() {
		b.WriteString(dimStyle.Render(fmt.Sprintf("%d-%d / %d줄", m.outTop+1, end, len(m.outLines))) + "\n")
		return b.String() + help("↑↓ 한 줄  PgUp/PgDn 한 화면  Enter 메뉴로 돌아가기  q 종료")
	}
	return b.String() + help("Enter 메뉴로 돌아가기  q 종료")
}

func (m model) errorView() string {
	if errors.Is(m.err, aws.ErrNotDeployed) {
		return errStyle.Render("서버를 찾지 못했습니다.") + "\n\n" +
			fmt.Sprintf("계정 %s (프로필 %s) 의 %s 리전에 %s 인스턴스가 없습니다.\n",
				m.account, m.state.Profile, aws.Region(), aws.ServerName()) +
			"아직 배포하지 않았거나, 다른 계정으로 로그인했을 수 있습니다.\n" +
			help("Enter 다시 확인  Esc 프로필 변경  q 종료")
	}
	hint := ""
	if aws.NeedsLogin(m.err) {
		hint = "\n다시 로그인했는데도 이 오류가 나면, 이 프로필에 예전 액세스 키가 남아 로그인 정보를 가리고 있을 수 있습니다.\n" +
			"터미널에서 aws configure list --profile " + m.state.Profile + " 를 실행해 TYPE 이 login 인지 확인하세요.\n"
	}
	return errStyle.Render(m.err.Error()) + "\n" + hint +
		help("Enter 또는 Esc 로 프로필 선택으로 돌아가기  q 종료")
}

func (m model) row(i int, label string) string {
	if i == m.cursor {
		return cursorStyle.Render("> "+label) + "\n"
	}
	return "  " + label + "\n"
}

func help(s string) string { return "\n" + dimStyle.Render(s) + "\n" }
