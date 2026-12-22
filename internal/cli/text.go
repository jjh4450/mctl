package cli

import (
	"errors"
	"strings"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/label"
)

// progress says what is going on. It returns "" for steps not worth a line.
func progress(a core.Action, s core.Step) string {
	switch s {
	case core.Announcing:
		return words.Announcing[a](int(core.NoticeDelay.Seconds()))
	case core.AlreadyStarting:
		return words.AlreadyStarting
	case core.Waiting:
		return words.Waiting
	}
	return ""
}

// done says what a finished action that printed nothing did.
func done(req core.Request, res core.Result) string {
	switch req.Action {
	case core.Start:
		if req.Wait {
			return words.Started(label.Address(res.Server))
		}
		return words.Starting
	case core.Stop:
		return words.Stopping
	case core.Restart:
		return "" // its health is printed instead
	}
	return words.Done
}

// already says that there was nothing to do.
func already(srv core.Server) string { return words.Already[srv.State](label.Address(srv)) }

// explain says what went wrong and what to do next, and gives the exit status.
func (r *runner) explain(err error) (string, int) {
	var (
		ue usageError
		ie *core.InputError
		se *core.StateError
		we *core.WaitError
		st *statusError
	)
	switch {
	case errors.As(err, &ue):
		return ue.Error(), exitUsage
	case errors.As(err, &ie):
		return badInput(ie), exitUsage
	case errors.Is(err, core.ErrNoProfile):
		if ps := core.Profiles(); len(ps) > 0 {
			return words.NoProfileOf(strings.Join(ps, ", ")), exitUsage
		}
		return words.NoProfile, exitUsage
	case errors.Is(err, errCanceled):
		return words.Canceled, exitFail
	case errors.Is(err, core.ErrLoginNeeded):
		return words.LoginNeeded(strings.Join(core.LoginCmd(r.profile).Args, " ")), exitFail
	case errors.Is(err, core.ErrNotDeployed):
		return words.NotDeployed(r.profile, core.Region(), core.ServerName()), exitFail
	case errors.As(err, &se):
		return wrongState(se), exitFail
	case errors.As(err, &we):
		if we.TimedOut > 0 {
			return words.WaitTimedOut(we.TimedOut), exitFail
		}
		return words.WaitFailed(label.State(we.State)), exitFail
	case errors.As(err, &st):
		return words.StatusFailed(label.Error(st.cause)), exitFail
	}
	return label.Error(err), exitFail
}

func wrongState(e *core.StateError) string {
	switch e.Action {
	case core.Start:
		return words.StartWhile
	case core.Stop:
		return words.StopWhile
	}
	return words.NeedsRunning[e.State]
}

func badInput(e *core.InputError) string {
	switch e.Reason {
	case core.BadLines:
		return words.BadLines
	case core.HasSpace:
		return words.HasSpace
	}
	return words.Empty[e.Action]
}
