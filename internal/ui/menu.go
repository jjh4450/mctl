package ui

import (
	"errors"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/label"
)

// nav is a menu row that only moves around in the menu.
type nav int

const (
	navNone nav = iota
	navAdvanced
	navRefresh
	navBack
)

// item is one menu row: an action, or a nav when action is core.None.
type item struct {
	row
	action core.Action
	nav    nav
}

// The actions on each menu, from top to bottom.
var (
	mainActions = []core.Action{
		core.Start, core.Status, core.Who, core.Say, core.Op, core.Deop,
		core.Command, core.Logs, core.Config, core.Restart, core.Stop,
	}
	advancedActions = []core.Action{core.Console, core.Shell, core.BootLog}
)

// allowed returns the rows of the actions core lets the user do in the given power state.
func allowed(actions []core.Action, state string) []item {
	var out []item
	for _, a := range actions {
		if !core.Allowed(state, a) {
			continue
		}
		r := words.Items[a]
		if a == core.Config && state == core.Stopped {
			r.Desc = words.ConfigStopped
		}
		out = append(out, item{row: r, action: a})
	}
	return out
}

func mainMenu(state string) []item {
	items := allowed(mainActions, state)
	if len(allowed(advancedActions, state)) > 0 {
		items = append(items, item{row: words.Advanced, nav: navAdvanced})
	}
	refresh := words.Refresh
	if core.Transitioning(state) {
		refresh.Desc = words.RefreshWaiting
	}
	return append(items, item{row: refresh, nav: navRefresh})
}

func advancedMenu(state string) []item {
	return append(allowed(advancedActions, state), item{row: row{Label: words.Back}, nav: navBack})
}

func noticeSecs() int { return int(core.NoticeDelay.Seconds()) }

// stepText says what a running action is doing. It returns "" to keep the current text.
func stepText(s core.Step) string {
	if s == core.Announcing {
		return words.Announcing(noticeSecs())
	}
	return words.Steps[s]
}

// inputProblem says why the typed text cannot be used. Empty input needs no explanation.
func inputProblem(err error) string {
	var ie *core.InputError
	if errors.As(err, &ie) && ie.Reason == core.HasSpace {
		return words.HasSpace
	}
	return ""
}

// errorText puts an error into words.
func errorText(err error) string {
	var se *core.StateError
	if errors.As(err, &se) {
		return words.StateChanged(label.State(se.State))
	}
	return label.Error(err)
}
