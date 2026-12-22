// Package core is the backend the menu (ui) and the command line (cli) share. It decides
// what can be done in which state, checks input, and runs actions in the right order with
// their time limits.
//
// It does not talk to the user: it reports results as values, failures as typed errors and
// progress as Steps. The front ends put those into words, ask before Disruptive actions and
// handle signing in.
package core

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"github.com/jjh4450/mctl/internal/aws"
	"github.com/jjh4450/mctl/internal/install"
)

type Server = aws.Server

var (
	ErrLoginNeeded = aws.ErrLoginNeeded
	ErrNotDeployed = aws.ErrNotDeployed
	ErrNoResult    = aws.ErrNoResult
	ErrNoProfile   = errors.New("no AWS profile")
)

// Failures of the calls to AWS and of the commands on the server.
type (
	LoginError   = aws.LoginError
	TimeoutError = aws.TimeoutError
	ExitError    = aws.ExitError
)

// ToolError means a program mctl needs is not installed.
type ToolError struct{ Tool string }

func (e *ToolError) Error() string { return e.Tool + " is not installed" }

// Guide is the address of the tool's install guide for this computer.
func (e *ToolError) Guide() string { return install.Guide(e.Tool, runtime.GOOS) }

// The programs mctl runs. Only the AWS CLI is needed to start.
const (
	AWSCLI        = "aws"
	SessionPlugin = "session-manager-plugin"
)

// CheckTool returns a *ToolError when tool is not installed.
func CheckTool(tool string) error {
	if _, err := exec.LookPath(tool); err != nil {
		return &ToolError{tool}
	}
	return nil
}

// WaitError means the instance did not turn on while Start waited for it. TimedOut is zero
// when it went to State instead of turning on.
type WaitError struct {
	State    string
	TimedOut time.Duration
}

func (e *WaitError) Error() string { return "the server did not turn on: " + e.State }

// Step is a stage of a running action.
type Step int

const (
	Announcing      Step = iota // telling the players and giving them NoticeDelay
	PoweringOff                 // the instance is told to stop
	Restarting                  // the game server is restarting
	PoweringOn                  // the instance is told to start
	AlreadyStarting             // the instance was already turning on
	Waiting                     // waiting for the instance to be on
)

// Backend is what core needs from the outside. Tests replace it.
type Backend struct {
	Account func(profile string) (string, error)
	Find    func(profile string) (Server, error)
	Start   func(profile, id string) error
	Stop    func(profile, id string) error
	Remote  func(profile, id, command string, timeout time.Duration) (string, error)
	OpenURL func(url string) error
}

// Service runs actions.
type Service struct {
	b Backend
	// Poll is how often a waiting Start looks at the server, and WaitFor how long it waits.
	Poll, WaitFor time.Duration
}

// New returns a Service that works on the user's AWS account.
func New() *Service {
	return NewWith(Backend{
		Account: aws.CheckCredentials,
		Find:    aws.FindServer,
		Start:   aws.StartInstance,
		Stop:    aws.StopInstance,
		Remote: func(profile, id, command string, timeout time.Duration) (string, error) {
			for _, tool := range []string{AWSCLI, SessionPlugin} {
				if err := CheckTool(tool); err != nil {
					return "", err
				}
			}
			return aws.RunRemote(profile, id, command, timeout)
		},
		OpenURL: aws.OpenBrowser,
	})
}

// NewWith returns a Service on b.
func NewWith(b Backend) *Service {
	return &Service{b: b, Poll: 5 * time.Second, WaitFor: 5 * time.Minute}
}

// Account returns the account ID profile is signed in to.
func (s *Service) Account(profile string) (string, error) {
	if profile == "" {
		return "", ErrNoProfile
	}
	return s.b.Account(profile)
}

// Find looks the server up.
func (s *Service) Find(profile string) (Server, error) {
	if profile == "" {
		return Server{}, ErrNoProfile
	}
	return s.b.Find(profile)
}

// Check looks the server up and returns a *StateError when a cannot be done now.
func (s *Service) Check(profile string, a Action) (Server, error) {
	srv, err := s.Find(profile)
	if err != nil {
		return srv, err
	}
	return srv, checkState(a, srv.State)
}

// Result is what an action found or left behind.
type Result struct {
	Server Server
	Output string // what the command on the server printed; also set when it failed
	Health Health // Status and Restart
}

// Do runs req and reports its steps to progress, which may be nil. It looks the server up
// first, so it never acts on a state the front end saw earlier. Config, Console and Shell
// are not run here; see OpenConfig and Interactive.
func (s *Service) Do(profile string, req Request, progress func(Step)) (Result, error) {
	if progress == nil {
		progress = func(Step) {}
	}
	req, err := req.Normalize()
	if err != nil {
		return Result{}, err
	}
	srv, err := s.Check(profile, req.Action)
	res := Result{Server: srv}
	if err != nil {
		var se *StateError
		if req.Action == Start && req.Wait && errors.As(err, &se) && se.State == Pending {
			progress(AlreadyStarting)
			return s.waitOn(profile, progress)
		}
		return res, err
	}

	switch req.Action {
	case Start:
		progress(PoweringOn)
		if err := s.b.Start(profile, srv.ID); err != nil || !req.Wait {
			return res, err
		}
		return s.waitOn(profile, progress)

	case Stop:
		s.announce(profile, srv.ID, Stop, progress)
		progress(PoweringOff)
		return res, s.b.Stop(profile, srv.ID)

	case Restart:
		s.announce(profile, srv.ID, Restart, progress)
		progress(Restarting)
		res.Output, err = s.b.Remote(profile, srv.ID, restartCommand, 10*time.Minute)
		res.Health = readHealth(res.Output)
		return res, err
	}

	command := remoteCommand(req)
	if command == "" {
		return res, fmt.Errorf("core: action %d cannot be run with Do", req.Action)
	}
	res.Output, err = s.b.Remote(profile, srv.ID, command, time.Minute)
	if req.Action == Status {
		res.Health = readHealth(res.Output)
	}
	return res, err
}

// announce tells the players what is about to happen. 공지는 Session Manager 플러그인과 게임
// 서버가 있어야 하지만 끄기는 그렇지 않으므로, 공지가 실패해도 하던 일을 계속한다.
func (s *Service) announce(profile, id string, a Action, progress func(Step)) {
	progress(Announcing)
	_, _ = s.b.Remote(profile, id, announceCommand(a), NoticeDelay+30*time.Second)
}

func (s *Service) waitOn(profile string, progress func(Step)) (Result, error) {
	progress(Waiting)
	deadline := time.Now().Add(s.WaitFor)
	for {
		time.Sleep(s.Poll)
		srv, err := s.Find(profile)
		res := Result{Server: srv}
		switch {
		case err != nil:
			return res, err
		case srv.State == Running && srv.Address() != "":
			return res, nil
		case srv.State != Pending && srv.State != Running:
			return res, &WaitError{State: srv.State}
		case time.Now().After(deadline):
			return res, &WaitError{State: srv.State, TimedOut: s.WaitFor}
		}
	}
}

// Interactive returns the command for Console or Shell, which takes over the terminal.
func (s *Service) Interactive(profile string, a Action) (*exec.Cmd, error) {
	if err := CheckTool(SessionPlugin); err != nil {
		return nil, err
	}
	srv, err := s.Check(profile, a)
	if err != nil {
		return nil, err
	}
	switch a {
	case Console:
		return aws.ConsoleCmd(profile, srv.ID), nil
	case Shell:
		return aws.ShellCmd(profile, srv.ID), nil
	}
	return nil, fmt.Errorf("core: action %d is not interactive", a)
}

// ConfigURL returns the server's settings page, or "" when it has none that is safe to open.
func ConfigURL(srv Server) string {
	if !aws.ValidConfigURL(srv.ConfigURL) {
		return ""
	}
	return srv.ConfigURL
}

// OpenConfig opens the server's settings page in the browser and returns its address, as
// ConfigURL does. opened is false when the browser could not be started.
func (s *Service) OpenConfig(srv Server) (url string, opened bool) {
	url = ConfigURL(srv)
	return url, url != "" && s.b.OpenURL(url) == nil
}

// Profiles returns the named AWS profiles on this computer.
func Profiles() []string { return aws.Profiles() }

// LoginCmd returns the command that signs profile in. It needs the terminal.
func LoginCmd(profile string) *exec.Cmd { return aws.LoginCmd(profile) }

// LoginRegion, Region and ServerName are the settings in use, for messages.
func LoginRegion() string { return aws.LoginRegion() }
func Region() string      { return aws.Region() }
func ServerName() string  { return aws.ServerName() }
