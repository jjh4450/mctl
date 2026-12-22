package core

import (
	"strings"
	"time"
	"unicode"
)

// Action is something mctl can do with the server.
type Action int

const (
	None Action = iota
	Start
	Stop
	Restart
	Status
	Who
	Say
	Op
	Deop
	Command
	Logs
	BootLog
	Config
	Console
	Shell

	actionCount // keep last
)

// Actions returns every action.
func Actions() []Action {
	var all []Action
	for a := None + 1; a < actionCount; a++ {
		all = append(all, a)
	}
	return all
}

// Power states of the instance, as EC2 names them.
const (
	Pending  = "pending"
	Running  = "running"
	Stopping = "stopping"
	Stopped  = "stopped"
)

// Transitioning reports whether the instance is on its way to another state.
func Transitioning(state string) bool { return state == Pending || state == Stopping }

// Allowed reports whether a can be done while the instance is in state.
func Allowed(state string, a Action) bool {
	switch a {
	case None:
		return false
	case Start:
		return state == Stopped
	case Config:
		return state == Running || state == Stopped
	}
	return state == Running
}

// Disruptive reports whether a cuts players off, so it must be confirmed first.
func Disruptive(a Action) bool { return a == Stop || a == Restart }

// NeedsText reports whether a needs a Text from the user.
func NeedsText(a Action) bool {
	switch a {
	case Say, Op, Deop, Command:
		return true
	}
	return false
}

// StateError means Action cannot be done because the instance is in State.
type StateError struct {
	Action Action
	State  string
}

func (e *StateError) Error() string { return "not possible while the server is " + e.State }

// Already reports whether the server is in, or on its way to, the state Action leads to.
func (e *StateError) Already() bool {
	switch e.Action {
	case Start:
		return e.State == Running || e.State == Pending
	case Stop:
		return e.State == Stopped || e.State == Stopping
	}
	return false
}

func checkState(a Action, state string) error {
	if Allowed(state, a) {
		return nil
	}
	return &StateError{a, state}
}

// Reason says what is wrong with the input of a Request.
type Reason int

const (
	Empty    Reason = iota // no text
	HasSpace               // a nickname with a space in it
	BadLines               // fewer than one line
)

// InputError means a Request cannot be run as it was written.
type InputError struct {
	Action Action
	Reason Reason
}

func (e *InputError) Error() string {
	return [...]string{"empty input", "space in nickname", "invalid line count"}[e.Reason]
}

// Request is an action and its input.
type Request struct {
	Action Action
	Text   string // Say, Op, Deop, Command
	Lines  int    // Logs, BootLog
	Wait   bool   // Start: return once the instance is on
}

// DefaultLines is how many lines Logs and BootLog show unless asked otherwise.
func DefaultLines(a Action) int {
	switch a {
	case Logs:
		return 200
	case BootLog:
		return 80
	}
	return 0
}

// Normalize checks the input and returns the request in the form it is run in.
func (r Request) Normalize() (Request, error) {
	switch {
	case NeedsText(r.Action):
		r.Text = strings.TrimSpace(r.Text)
		if r.Action == Command {
			r.Text = strings.TrimSpace(strings.TrimPrefix(r.Text, "/"))
		}
		if r.Text == "" {
			return r, &InputError{r.Action, Empty}
		}
		// 닉네임 형식은 서버 종류와 인증 방식에 따라 달라서 글자를 제한하지 않는다.
		// 빈칸이 들어가면 명령의 인자가 갈라지므로 그것만 막는다.
		if (r.Action == Op || r.Action == Deop) && strings.ContainsFunc(r.Text, unicode.IsSpace) {
			return r, &InputError{r.Action, HasSpace}
		}
	case r.Action == Logs || r.Action == BootLog:
		if r.Lines < 1 {
			return r, &InputError{r.Action, BadLines}
		}
	}
	return r, nil
}

// ProfileRune reports whether r may be typed in the name of a new profile.
func ProfileRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
}

// NoticeDelay is how long players get to read the notice before the server goes down.
const NoticeDelay = 10 * time.Second
