// Package label holds the words the menu and the command line both use: the names of the
// server's properties and what went wrong underneath. What to do next is up to each front
// end, which has its own messages.
package label

import (
	"errors"

	"github.com/jjh4450/mctl/internal/core"
)

// State names a power state.
func State(s string) string {
	if name, ok := words.State[s]; ok {
		return name
	}
	return s
}

// Address is where players connect.
func Address(s core.Server) string {
	if a := s.Address(); a != "" {
		return a
	}
	return words.NoAddress
}

// Billing names how the instance is paid for.
func Billing(s core.Server) string {
	if s.Lifecycle == "spot" {
		return words.Spot
	}
	return words.OnDemand
}

// Error puts a failure into words. Errors that come from AWS are shown as they are.
func Error(err error) string {
	var (
		login   *core.LoginError
		tool    *core.ToolError
		timeout *core.TimeoutError
		exit    *core.ExitError
	)
	switch {
	case errors.As(err, &login):
		return words.LoginNeededBecause(login.Cause)
	case errors.Is(err, core.ErrLoginNeeded):
		return words.LoginNeeded
	case errors.Is(err, core.ErrNotDeployed):
		return words.NotDeployed
	case errors.Is(err, core.ErrNoResult):
		return words.NoResult
	case errors.As(err, &tool):
		if tool.Tool == core.AWSCLI {
			return words.NeedAWSCLI(tool.Guide())
		}
		return words.NeedPlugin(tool.Guide())
	case errors.As(err, &timeout):
		return words.TimedOut(timeout.After)
	case errors.As(err, &exit):
		return words.Exited(exit.Code)
	}
	return err.Error()
}
