// mctl is a menu-driven manager for a Minecraft server running in Docker on AWS EC2.
// It uses the same profiles and logins as the aws CLI. The work is done in internal/core;
// this file picks the front end, the menu (ui) or the command line (cli).
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jjh4450/mctl/internal/cli"
	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/label"
	"github.com/jjh4450/mctl/internal/ui"
	"github.com/jjh4450/mctl/internal/update"
)

// version is set at release time with -ldflags "-X main.version=...". Local builds show "dev".
var version = "dev"

func main() {
	svc := core.New()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Println("mctl " + version)
			return
		}
		// 인자가 있으면 메뉴를 열지 않고 명령 하나만 실행한다. 스크립트에서도 쓰므로 업데이트를 묻지 않는다.
		os.Exit(cli.Run(svc, os.Args[1:]))
	}
	ui.Version = version

	if version != "dev" {
		if latest := update.Latest(); latest != "" && latest != version {
			selfUpdate(latest)
		}
	}

	// aws CLI 는 모든 기능에 필요하다. Session Manager 플러그인은 서버 켜기와 끄기 말고는 다 필요하지만,
	// 없어도 켜고 끌 수는 있으므로 실행은 하고, 필요한 메뉴를 고를 때 알려 준다.
	if err := core.CheckTool(core.AWSCLI); err != nil {
		fmt.Fprintln(os.Stderr, label.Error(err))
		if err := core.CheckTool(core.SessionPlugin); err != nil {
			fmt.Fprintln(os.Stderr, label.Error(err))
		}
		fmt.Fprintln(os.Stderr, "\n"+words.AfterInstall)
		os.Exit(1)
	}

	state := ui.State{Profile: strings.TrimSpace(os.Getenv("AWS_PROFILE"))}
	for {
		res, next, err := ui.Run(svc, state)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		state = next

		switch res.Action {
		case ui.Quit:
			return

		case ui.Login:
			fmt.Printf("\n%s\n\n", words.Login(res.Profile, core.LoginRegion()))
			if err := runInteractive(core.LoginCmd(res.Profile)); err != nil {
				fmt.Fprintln(os.Stderr, words.LoginFailed(err))
				pause()
			}

		case ui.Console:
			openSession(svc, res.Profile, core.Console)

		case ui.Shell:
			openSession(svc, res.Profile, core.Shell)
		}
	}
}

// selfUpdate offers the newer release and runs the README's update command for how mctl was
// installed. It exits once the update has run, so the new version is what starts next time.
func selfUpdate(latest string) {
	fmt.Print(words.UpdateQuestion(latest, version))
	var ans string
	fmt.Scanln(&ans)
	if a := strings.ToLower(strings.TrimSpace(ans)); a != "" && a != "y" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	cmd := update.Command(runtime.GOOS, exe)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if runtime.GOOS == "windows" {
		if cmd.Start() == nil {
			fmt.Println(words.UpdateDetached)
			os.Exit(0)
		}
	} else if err := cmd.Run(); err == nil {
		fmt.Println("\n" + words.Updated)
		os.Exit(0)
	}
	fmt.Fprintln(os.Stderr, words.UpdateFailed)
}

// openSession hands the terminal to the console or a shell on the server.
func openSession(svc *core.Service, profile string, a core.Action) {
	cmd, err := svc.Interactive(profile, a)
	var tool *core.ToolError
	var state *core.StateError
	switch {
	case errors.Is(err, core.ErrLoginNeeded), errors.Is(err, core.ErrNotDeployed):
		return // 메뉴가 다시 열리면서 로그인하거나 이유를 보여 준다.
	case errors.As(err, &tool):
		fmt.Fprintf(os.Stderr, "\n%s\n", label.Error(err))
		fmt.Fprintln(os.Stderr, words.AfterInstallPlugin)
	case errors.As(err, &state):
		fmt.Fprintln(os.Stderr, "\n"+words.SessionOff)
	case err != nil:
		fmt.Fprintf(os.Stderr, "\n%s\n", words.SessionFailed(label.Error(err)))
	default:
		fmt.Printf("\n%s\n\n", words.SessionOpen[a])
		if err = runInteractive(cmd); err == nil {
			return
		}
		fmt.Fprintln(os.Stderr, words.SessionClosed[a](err))
	}
	pause()
}

func pause() {
	fmt.Print("\n" + words.PressEnter)
	fmt.Scanln()
}

// runInteractive hands the terminal to cmd. Ctrl+C reaches the child; this process ignores it
// so the menu comes back once the child exits.
func runInteractive(cmd *exec.Cmd) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)
	defer signal.Stop(sigs)
	go func() {
		for range sigs {
		}
	}()

	return cmd.Run()
}
