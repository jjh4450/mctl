// mctl is a menu-driven manager for a Minecraft server running in Docker on AWS EC2.
// It shells out to the aws CLI, so it uses the same profiles and logins as everything else.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jjh4450/mctl/internal/aws"
	"github.com/jjh4450/mctl/internal/install"
	"github.com/jjh4450/mctl/internal/ui"
	"github.com/jjh4450/mctl/internal/update"
)

// version is set at release time with -ldflags "-X main.version=...". Local builds show "dev".
var version = "dev"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Println("mctl " + version)
			return
		}
	}
	ui.Version = version

	if version != "dev" {
		if latest := update.Latest(); latest != "" && latest != version {
			selfUpdate(latest)
		}
	}

	// aws CLI 는 모든 기능에 필요하다. Session Manager 플러그인은 서버 켜기와 끄기 말고는 다 필요하지만,
	// 없어도 켜고 끌 수는 있으므로 실행은 하고, 필요한 메뉴를 고를 때 알려 준다.
	if _, err := exec.LookPath("aws"); err != nil {
		fmt.Fprintln(os.Stderr, install.Hint("aws", runtime.GOOS))
		if _, err := exec.LookPath("session-manager-plugin"); err != nil {
			fmt.Fprintln(os.Stderr, install.Hint("session-manager-plugin", runtime.GOOS))
		}
		fmt.Fprintln(os.Stderr, "\n설치 후 터미널을 새로 열고 다시 실행하세요.")
		os.Exit(1)
	}

	state := ui.State{Profile: strings.TrimSpace(os.Getenv("AWS_PROFILE"))}
	for {
		res, next, err := ui.Run(state)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		state = next

		switch res.Action {
		case ui.Quit:
			return

		case ui.Login:
			fmt.Printf("\n프로필 %s 로 AWS 에 로그인합니다 (로그인 리전 %s).\n", res.Profile, aws.LoginRegion())
			fmt.Println("브라우저에서 로그인한 뒤, 계정을 고르는 화면이 나오면 서버를 만든 프로젝트를 선택하세요.")
			fmt.Println("주소(URL)와 코드 입력 안내가 나오면 주소를 브라우저에 붙여 넣고, 화면의 코드를 여기에 붙여 넣습니다.")
			fmt.Println()
			if err := runInteractive(aws.LoginCmd(res.Profile)); err != nil {
				fmt.Fprintf(os.Stderr, "로그인에 실패했습니다: %v\n", err)
				pause()
			}

		case ui.Console:
			if !havePlugin() {
				continue
			}
			fmt.Println("\n서버 콘솔을 엽니다. 마인크래프트 명령을 입력하세요 (예: list). 나올 때는 Ctrl+C 를 누릅니다.")
			fmt.Println()
			if err := runInteractive(aws.ConsoleCmd(res.Profile, res.Server.ID)); err != nil {
				fmt.Fprintf(os.Stderr, "콘솔이 닫혔습니다: %v\n", err)
				pause()
			}

		case ui.Shell:
			if !havePlugin() {
				continue
			}
			fmt.Println("\n서버 컴퓨터에 접속합니다. 나올 때는 exit 를 입력합니다.")
			fmt.Println()
			if err := runInteractive(aws.ShellCmd(res.Profile, res.Server.ID)); err != nil {
				fmt.Fprintf(os.Stderr, "접속이 끊겼습니다: %v\n", err)
				pause()
			}
		}
	}
}

// selfUpdate offers the newer release and runs the README's update command for how mctl was
// installed. It exits once the update has run, so the new version is what starts next time.
func selfUpdate(latest string) {
	fmt.Printf("새 버전 %s 이 있습니다 (지금 %s). 업데이트할까요? [Y/n] ", latest, version)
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
			fmt.Println("mctl 을 닫고 업데이트합니다. 끝나면 mctl 을 다시 실행하세요.")
			os.Exit(0)
		}
	} else if err := cmd.Run(); err == nil {
		fmt.Println("\n업데이트했습니다. mctl 을 다시 실행하세요.")
		os.Exit(0)
	}
	fmt.Fprintln(os.Stderr, "업데이트하지 못했습니다. 지금 버전으로 계속합니다.")
}

// havePlugin reports whether the Session Manager plugin is installed, explaining how to get it
// when it is not.
func havePlugin() bool {
	if _, err := exec.LookPath("session-manager-plugin"); err == nil {
		return true
	}
	fmt.Fprintln(os.Stderr, "\n"+install.Hint("session-manager-plugin", runtime.GOOS))
	fmt.Fprintln(os.Stderr, "설치 후 터미널을 새로 열고 다시 실행하세요. 서버 켜기와 끄기는 플러그인 없이도 쓸 수 있습니다.")
	pause()
	return false
}

func pause() {
	fmt.Print("\nEnter 를 누르면 메뉴로 돌아갑니다.")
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
