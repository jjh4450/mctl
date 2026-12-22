// Package ui is the Bubble Tea front end. It never runs the interactive aws commands itself
// (login, console, shell); it returns a Result so the caller can hand them the terminal.
// Everything else runs through core inside the TUI and shows its output there.
package ui

import (
	"errors"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/label"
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
}

// State carries what the caller keeps between TUI runs.
type State struct {
	Profile    string
	LoginTried bool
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
	server core.Server
	err    error
}

// stepMsg is a step of the running action. next delivers the message after it.
type stepMsg struct {
	step core.Step
	next tea.Cmd
}

// doneMsg is the end of an action.
type doneMsg struct {
	req core.Request
	res core.Result
	err error
}
type configMsg struct {
	url    string
	opened bool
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
	svc      *core.Service
	state    State
	stage    stage
	profiles []string
	account  string
	server   core.Server
	items    []item
	advanced bool
	cursor   int

	input    string
	inputFor core.Action
	inputMsg string
	confirm  core.Action
	busy     string

	outTitle   string
	outSummary string
	outLines   []string
	outErr     error
	outTop     int

	width, height int
	err           error
	result        Result
}

func newModel(svc *core.Service, state State) model {
	m := model{svc: svc, state: state, profiles: core.Profiles(), width: 80, height: 24}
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
func Run(svc *core.Service, state State) (Result, State, error) {
	final, err := tea.NewProgram(newModel(svc, state), tea.WithAltScreen()).Run()
	if err != nil {
		return Result{}, state, err
	}
	m := final.(model)
	return m.result, m.state, nil
}

func (m model) Init() tea.Cmd {
	if m.stage == stChecking {
		return m.check()
	}
	return nil
}

func (m model) check() tea.Cmd {
	svc, profile := m.svc, m.state.Profile
	return func() tea.Msg {
		account, err := svc.Account(profile)
		return checkMsg{account, err}
	}
}

func (m model) find() tea.Cmd {
	svc, profile := m.svc, m.state.Profile
	return func() tea.Msg {
		server, err := svc.Find(profile)
		return serverMsg{server, err}
	}
}

// do runs req in the background. Its steps arrive as stepMsgs, then a doneMsg.
func (m model) do(req core.Request) tea.Cmd {
	svc, profile := m.svc, m.state.Profile
	return func() tea.Msg {
		msgs := make(chan tea.Msg)
		next := func() tea.Msg { return <-msgs }
		go func() {
			res, err := svc.Do(profile, req, func(s core.Step) { msgs <- stepMsg{s, next} })
			msgs <- doneMsg{req, res, err}
		}()
		return next()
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
			m.state.LoginTried = false
			m.account = msg.account
			return m, m.find()
		}
		return m.fail(msg.err)

	case serverMsg:
		// 자동 새로고침 결과가 다른 화면을 덮어쓰지 않게 한다.
		if m.stage != stChecking && m.stage != stMenu {
			return m, nil
		}
		if msg.err != nil {
			return m.fail(msg.err)
		}
		changed := m.stage != stMenu || msg.server.State != m.server.State
		m.server, m.stage = msg.server, stMenu
		if changed {
			m.items, m.advanced, m.cursor = mainMenu(m.server.State), false, 0
		}
		if core.Transitioning(m.server.State) {
			return m, tickCmd()
		}
		return m, nil

	case tickMsg:
		if m.stage == stMenu && core.Transitioning(m.server.State) {
			return m, m.find()
		}
		return m, nil

	case stepMsg:
		if text := stepText(msg.step); text != "" {
			m.busy = text
		}
		return m, msg.next

	case doneMsg:
		return m.finish(msg)

	case configMsg:
		guide := words.NoConfig
		if msg.url != "" {
			guide = words.Config(msg.url, msg.opened)
		}
		m = m.output(words.ConfigTitle, guide, nil)
		m.outTop = 0 // 안내문은 처음부터 읽는다.
		return m, nil

	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

// finish shows how an action ended. Turning the instance on or off has nothing to show but
// its new state, so the menu comes back.
func (m model) finish(msg doneMsg) (tea.Model, tea.Cmd) {
	var se *core.StateError
	changed := errors.As(msg.err, &se)
	power := msg.req.Action == core.Start || msg.req.Action == core.Stop
	switch {
	case errors.Is(msg.err, core.ErrLoginNeeded), errors.Is(msg.err, core.ErrNotDeployed):
		return m.fail(msg.err)
	case changed && se.Already(), power && msg.err == nil:
		return m.toMenu()
	case power && !changed:
		return m.fail(msg.err)
	}
	m = m.output(words.Titles[msg.req.Action](msg.req), msg.res.Output, msg.err)
	if msg.err == nil {
		m.outSummary = words.Health[msg.res.Health]
	}
	return m, nil
}

// output shows text on the output screen, starting at its newest lines.
func (m model) output(title, text string, err error) model {
	m.stage = stOutput
	m.outTitle, m.outErr, m.outSummary, m.outLines = title, err, "", nil
	if strings.TrimSpace(text) != "" {
		m.outLines = strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n")
	}
	m.outTop = m.maxTop()
	return m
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
			m.inputMsg = words.ProfileRunes
		}
		m.input += string(kept)
		return m, nil
	}
	m.input += string(msg.Runes)
	return m, nil
}

// profileRunes keeps only the characters allowed in a profile name.
func profileRunes(in []rune) []rune {
	out := make([]rune, 0, len(in))
	for _, r := range in {
		if core.ProfileRune(r) {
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
	return m, m.find()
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

// fail shows err, or hands off to aws login once when the profile needs signing in.
func (m model) fail(err error) (tea.Model, tea.Cmd) {
	if errors.Is(err, core.ErrLoginNeeded) && !m.state.LoginTried {
		m.state.LoginTried = true
		m.result = Result{Action: Login, Profile: m.state.Profile}
		return m, tea.Quit
	}
	m.err, m.stage = err, stError
	return m, nil
}

func (m model) toProfiles() (tea.Model, tea.Cmd) {
	m.state.Profile, m.state.LoginTried = "", false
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
		return m.choose(m.items[m.cursor])

	case stInput:
		req, err := core.Request{Action: m.inputFor, Text: m.input}.Normalize()
		if err != nil {
			m.inputMsg = inputProblem(err)
			return m, nil
		}
		return m.run(req)

	case stConfirm:
		return m.run(core.Request{Action: m.confirm})

	case stError:
		if errors.Is(m.err, core.ErrNotDeployed) {
			return m.toMenu()
		}
		return m.toProfiles()
	}
	return m, nil
}

func (m model) choose(it item) (tea.Model, tea.Cmd) {
	switch it.nav {
	case navAdvanced:
		m.items, m.advanced, m.cursor = advancedMenu(m.server.State), true, 0
		return m, nil
	case navBack:
		m.items, m.advanced, m.cursor = mainMenu(m.server.State), false, 0
		return m, nil
	case navRefresh:
		return m.toMenu()
	}

	a := it.action
	if core.Disruptive(a) {
		m.stage, m.confirm = stConfirm, a
		return m, nil
	}
	if core.NeedsText(a) {
		m.stage, m.inputFor, m.input, m.inputMsg = stInput, a, "", ""
		return m, nil
	}
	switch a {
	case core.Console, core.Shell:
		m.result = Result{Action: Console, Profile: m.state.Profile}
		if a == core.Shell {
			m.result.Action = Shell
		}
		return m, tea.Quit
	case core.Config:
		svc, srv := m.svc, m.server
		return m, func() tea.Msg {
			url, opened := svc.OpenConfig(srv)
			return configMsg{url, opened}
		}
	}
	return m.run(core.Request{Action: a, Lines: core.DefaultLines(a)})
}

// run starts req, which must not need anything more from the user.
func (m model) run(req core.Request) (tea.Model, tea.Cmd) {
	m.stage, m.busy = stBusy, words.Busy[req.Action]
	return m, m.do(req)
}

func (m model) selectProfile(name string) (tea.Model, tea.Cmd) {
	m.state.Profile, m.state.LoginTried = name, false
	m.stage, m.input = stChecking, ""
	return m, m.check()
}

// Version is shown next to the title. main sets it from the release tag.
var Version = "dev"

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(words.Title) + dimStyle.Render("  mctl "+Version) + "\n\n")

	switch m.stage {
	case stProfile:
		b.WriteString(words.ChooseProfile + "\n\n")
		for i, p := range m.profiles {
			b.WriteString(m.row(i, p))
		}
		b.WriteString(m.row(len(m.profiles), words.OtherProfile))
		b.WriteString(help(words.Help.Choose))

	case stProfileInput:
		b.WriteString(words.TypeProfile + "\n\n")
		b.WriteString("> " + m.input + "█\n")
		if m.inputMsg != "" {
			b.WriteString(errStyle.Render(m.inputMsg) + "\n")
		}
		b.WriteString(help(words.Help.TypeProfile))

	case stChecking:
		b.WriteString(words.Loading + "\n")

	case stMenu:
		b.WriteString(m.serverBlock())
		for i, it := range m.items {
			b.WriteString(m.row(i, it.Label))
		}
		if desc := m.items[m.cursor].Desc; desc != "" {
			b.WriteString("\n" + dimStyle.Render(desc) + "\n")
		}
		if m.advanced {
			b.WriteString(help(words.Help.Advanced))
		} else {
			b.WriteString(help(words.Help.Menu))
		}

	case stInput:
		p := words.Prompts[m.inputFor]
		b.WriteString(p.Title + "\n" + dimStyle.Render(p.Hint) + "\n\n")
		b.WriteString("> " + m.input + "█\n")
		if m.inputMsg != "" {
			b.WriteString("\n" + errStyle.Render(m.inputMsg) + "\n")
		}
		b.WriteString(help(words.Help.Input))

	case stConfirm:
		b.WriteString(words.Confirm[m.confirm](noticeSecs()) + "\n")
		b.WriteString(help(words.Help.Confirm))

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
	case m.server.State == core.Running:
		state = onStyle.Render("● " + label.State(m.server.State))
	case core.Transitioning(m.server.State):
		state = waitStyle.Render("◐ " + label.State(m.server.State))
	default:
		state = offStyle.Render("○ " + label.State(m.server.State))
	}

	var b strings.Builder
	b.WriteString(words.Fields.State + state + "\n")
	b.WriteString(words.Fields.Address + titleStyle.Render(label.Address(m.server)) + "\n")
	b.WriteString(dimStyle.Render(words.Instance(
		m.server.Type, label.Billing(m.server), m.account, m.state.Profile)) + "\n\n")
	return b.String()
}

func (m model) outputView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.outTitle) + "\n")
	if m.outErr != nil {
		b.WriteString(errStyle.Render(words.Failed(errorText(m.outErr))) + "\n")
	}
	if m.outSummary != "" {
		b.WriteString(m.outSummary + "\n")
	}
	b.WriteString("\n")

	if len(m.outLines) == 0 {
		if m.outErr == nil {
			b.WriteString(dimStyle.Render(words.Done) + "\n")
		}
		return b.String() + help(words.Help.Output)
	}

	clip := lipgloss.NewStyle().MaxWidth(max(20, m.width-1))
	end := min(len(m.outLines), m.outTop+m.outHeight())
	for _, line := range m.outLines[m.outTop:end] {
		b.WriteString(clip.Render(line) + "\n")
	}
	if len(m.outLines) > m.outHeight() {
		b.WriteString(dimStyle.Render(words.Lines(m.outTop+1, end, len(m.outLines))) + "\n")
		return b.String() + help(words.Help.LongOutput)
	}
	return b.String() + help(words.Help.Output)
}

func (m model) errorView() string {
	if errors.Is(m.err, core.ErrNotDeployed) {
		return errStyle.Render(words.NotFound) + "\n\n" +
			words.NotDeployed(m.account, m.state.Profile, core.Region(), core.ServerName()) + "\n" +
			help(words.Help.NotDeployed)
	}
	return errStyle.Render(errorText(m.err)) + "\n" +
		help(words.Help.Error)
}

func (m model) row(i int, text string) string {
	if i == m.cursor {
		return cursorStyle.Render("> "+text) + "\n"
	}
	return "  " + text + "\n"
}

func help(s string) string { return "\n" + dimStyle.Render(s) + "\n" }
