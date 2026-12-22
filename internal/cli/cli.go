// Package cli is the command line front end: it runs one action through core and exits, for
// scripts and for terminals the menu cannot draw in. It only reads the command line, asks
// before disruptive actions and puts core's results into words.
//
// Results go to stdout; progress, questions and errors go to stderr. The exit status is 0
// when the action succeeded, 1 when it failed and 2 when the command line was wrong.
package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/label"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

// actions maps the command names to what they do.
var actions = map[string]core.Action{
	"status":  core.Status,
	"start":   core.Start,
	"stop":    core.Stop,
	"restart": core.Restart,
	"who":     core.Who,
	"say":     core.Say,
	"op":      core.Op,
	"deop":    core.Deop,
	"cmd":     core.Command,
	"logs":    core.Logs,
	"bootlog": core.BootLog,
}

type runner struct {
	svc         *core.Service
	in          *bufio.Reader
	out, errOut io.Writer
	// interactive is true when stdin is a terminal, so stop and restart can ask first.
	interactive bool
	profile     string
}

// Run runs the command in args (os.Args without the program name) and returns the exit status.
func Run(svc *core.Service, args []string) int {
	r := &runner{
		svc:         svc,
		in:          bufio.NewReader(os.Stdin),
		out:         os.Stdout,
		errOut:      os.Stderr,
		interactive: isTerminal(os.Stdin),
		profile:     strings.TrimSpace(os.Getenv("AWS_PROFILE")),
	}
	return r.run(args)
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// usageError is a mistake on the command line. It exits with status 2.
type usageError string

func (e usageError) Error() string { return string(e) }

// statusError means the instance was found but the game server could not be asked.
type statusError struct{ cause error }

func (e *statusError) Error() string { return "game server status: " + e.cause.Error() }
func (e *statusError) Unwrap() error { return e.cause }

var (
	errHelp     = errors.New("help")
	errCanceled = errors.New("canceled")
)

func (r *runner) run(args []string) int {
	err := r.dispatch(args)
	if err == nil {
		return exitOK
	}
	if errors.Is(err, errHelp) {
		fmt.Fprint(r.out, words.Usage)
		return exitOK
	}
	text, code := r.explain(err)
	fmt.Fprintln(r.errOut, "mctl: "+text)
	if code == exitUsage {
		fmt.Fprintln(r.errOut, words.SeeHelp)
	}
	return code
}

func (r *runner) dispatch(args []string) error {
	rest, err := r.parse("mctl", args, nil)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return usageError(words.NoCommand)
	}
	name, args := rest[0], rest[1:]
	if name == "help" {
		return errHelp
	}
	action, ok := actions[name]
	if !ok {
		return usageError(words.UnknownCommand(name))
	}

	req := core.Request{Action: action, Lines: core.DefaultLines(action)}
	var yes bool
	rest, err = r.parse(name, args, func(fs *flag.FlagSet) {
		switch {
		case action == core.Start:
			fs.BoolVar(&req.Wait, "wait", false, "")
		case core.Disruptive(action):
			fs.BoolVar(&yes, "yes", false, "")
			fs.BoolVar(&yes, "y", false, "")
		case req.Lines > 0:
			fs.IntVar(&req.Lines, "n", req.Lines, "")
		}
	})
	if err != nil {
		return err
	}
	switch action {
	case core.Say, core.Command:
		req.Text = strings.Join(rest, " ")
	case core.Op, core.Deop:
		if len(rest) != 1 {
			return &core.InputError{Action: action, Reason: core.Empty}
		}
		req.Text = rest[0]
	default:
		if len(rest) > 0 {
			return usageError(words.NoArgs(name, strings.Join(rest, " ")))
		}
	}

	if action == core.Status {
		return r.status(req)
	}
	return r.do(req, yes)
}

// parse reads the flags at the front of args, --profile and those define adds, and returns
// the arguments after them.
func (r *runner) parse(name string, args []string, define func(*flag.FlagSet)) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.StringVar(&r.profile, "profile", r.profile, "")
	if define != nil {
		define(fs)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, errHelp
		}
		return nil, usageError(words.BadOption(err))
	}
	r.profile = strings.TrimSpace(r.profile)
	return fs.Args(), nil
}

func (r *runner) do(req core.Request, yes bool) error {
	if core.Disruptive(req.Action) && !yes {
		// 할 수 없는 일이면 묻기 전에 알린다.
		srv, err := r.svc.Check(r.profile, req.Action)
		if err != nil {
			return r.unlessAlready(srv, err)
		}
		if err := r.confirm(words.Confirm[req.Action]); err != nil {
			return err
		}
	}
	res, err := r.svc.Do(r.profile, req, func(s core.Step) {
		if text := progress(req.Action, s); text != "" {
			fmt.Fprintln(r.errOut, text)
		}
	})
	if text := strings.Trim(res.Output, "\n"); strings.TrimSpace(text) != "" {
		fmt.Fprintln(r.out, text)
	} else if err == nil {
		if text := done(req, res); text != "" {
			fmt.Fprintln(r.out, text)
		}
	}
	if err != nil {
		return r.unlessAlready(res.Server, err)
	}
	if req.Action == core.Restart {
		fmt.Fprintln(r.out, words.Restarted(words.Health[res.Health]))
	}
	return nil
}

// unlessAlready turns err into a note when the server already is as the user wants it.
func (r *runner) unlessAlready(srv core.Server, err error) error {
	var se *core.StateError
	if !errors.As(err, &se) || !se.Already() {
		return err
	}
	fmt.Fprintln(r.out, already(srv))
	return nil
}

// confirm asks question when stdin is a terminal. Elsewhere it refuses without --yes, since
// nobody is there to answer. /dev/null looks like a terminal to isTerminal, so input that
// ends without an answer counts as nobody there too.
func (r *runner) confirm(question string) error {
	noAnswer := usageError(words.NoAnswer)
	if !r.interactive {
		return noAnswer
	}
	fmt.Fprint(r.errOut, question+words.YesNo)
	line, err := r.in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(r.errOut)
		return noAnswer
	}
	if a := strings.ToLower(strings.TrimSpace(line)); a == "y" || a == "yes" {
		return nil
	}
	return errCanceled
}

// status prints the instance in any state, and the game server too when it can be asked.
func (r *runner) status(req core.Request) error {
	srv, err := r.svc.Find(r.profile)
	if err != nil {
		return err
	}
	account, err := r.svc.Account(r.profile)
	if err != nil {
		return err
	}
	f := words.Fields
	fmt.Fprintln(r.out, f.State+label.State(srv.State))
	fmt.Fprintln(r.out, f.Address+label.Address(srv))
	fmt.Fprintln(r.out, f.Instance+words.Instance(srv.ID, srv.Type, label.Billing(srv), account, r.profile))
	if url := core.ConfigURL(srv); url != "" {
		fmt.Fprintln(r.out, f.Config+url)
	}
	if !core.Allowed(srv.State, req.Action) {
		return nil
	}

	res, err := r.svc.Do(r.profile, req, nil)
	if err != nil {
		return &statusError{err}
	}
	fmt.Fprintln(r.out, f.Game+words.Health[res.Health])
	for _, line := range strings.Split(strings.Trim(res.Output, "\n"), "\n") {
		fmt.Fprintln(r.out, f.More+line)
	}
	return nil
}
