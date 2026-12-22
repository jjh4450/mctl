package main

import (
	"fmt"

	"github.com/jjh4450/mctl/internal/core"
)

// messages is every text shown outside the menu while the terminal is not the menu's:
// updating, installing what is missing, signing in and sessions on the server.
type messages struct {
	UpdateQuestion func(latest, current string) string
	UpdateDetached string // the update goes on after mctl has closed
	Updated        string
	UpdateFailed   string

	AfterInstall       string
	AfterInstallPlugin string

	Login       func(profile, region string) string
	LoginFailed func(err error) string

	SessionOpen   map[core.Action]string
	SessionClosed map[core.Action]func(err error) string
	SessionOff    string
	SessionFailed func(reason string) string
	PressEnter    string
}

var words = ko

var ko = messages{
	UpdateQuestion: func(latest, current string) string {
		return fmt.Sprintf("새 버전 %s 이 있습니다 (지금 %s). 업데이트할까요? [Y/n] ", latest, current)
	},
	UpdateDetached: "mctl 을 닫고 업데이트합니다. 끝나면 mctl 을 다시 실행하세요.",
	Updated:        "업데이트했습니다. mctl 을 다시 실행하세요.",
	UpdateFailed:   "업데이트하지 못했습니다. 지금 버전으로 계속합니다.",

	AfterInstall:       "설치 후 터미널을 새로 열고 다시 실행하세요.",
	AfterInstallPlugin: "설치 후 터미널을 새로 열고 다시 실행하세요. 서버 켜기와 끄기는 플러그인 없이도 쓸 수 있습니다.",

	Login: func(profile, region string) string {
		return fmt.Sprintf("프로필 %s 로 AWS 에 로그인합니다 (로그인 리전 %s).\n", profile, region) +
			"브라우저에서 로그인한 뒤, 계정을 고르는 화면이 나오면 서버를 만든 프로젝트를 선택하세요.\n" +
			"주소(URL)와 코드 입력 안내가 나오면 주소를 브라우저에 붙여 넣고, 화면의 코드를 여기에 붙여 넣습니다."
	},
	LoginFailed: func(err error) string { return fmt.Sprintf("로그인에 실패했습니다: %v", err) },

	SessionOpen: map[core.Action]string{
		core.Console: "서버 콘솔을 엽니다. 마인크래프트 명령을 입력하세요 (예: list). 나올 때는 Ctrl+C 를 누릅니다.",
		core.Shell:   "서버 컴퓨터에 접속합니다. 나올 때는 exit 를 입력합니다.",
	},
	SessionClosed: map[core.Action]func(error) string{
		core.Console: func(err error) string { return fmt.Sprintf("콘솔이 닫혔습니다: %v", err) },
		core.Shell:   func(err error) string { return fmt.Sprintf("접속이 끊겼습니다: %v", err) },
	},
	SessionOff:    "그사이 서버가 꺼졌거나 꺼지는 중이라 열지 못했습니다.",
	SessionFailed: func(reason string) string { return "열지 못했습니다: " + reason },
	PressEnter:    "Enter 를 누르면 메뉴로 돌아갑니다.",
}
