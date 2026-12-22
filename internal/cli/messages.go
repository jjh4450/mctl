package cli

import (
	"fmt"
	"time"

	"github.com/jjh4450/mctl/internal/core"
)

// messages is every text the command line shows, except the ones in package label. Texts
// with values in them are functions.
type messages struct {
	Usage   string
	SeeHelp string

	// Mistakes on the command line.
	NoCommand      string
	UnknownCommand func(name string) string
	NoArgs         func(name, args string) string
	BadOption      func(err error) string
	BadLines       string
	HasSpace       string
	Empty          map[core.Action]string
	NoProfile      string
	NoProfileOf    func(profiles string) string

	// Confirm holds the questions asked before disruptive actions.
	Confirm  map[core.Action]string
	YesNo    string
	NoAnswer string
	Canceled string

	// Progress and results.
	Announcing      map[core.Action]func(secs int) string // secs is core.NoticeDelay
	AlreadyStarting string
	Waiting         string
	Done            string
	Starting        string
	Started         func(address string) string
	Stopping        string
	Restarted       func(health string) string
	Already         map[string]func(address string) string // by power state
	Health          map[core.Health]string

	// Fields are the names in front of the lines of status, padded to the same width.
	Fields   fields
	Instance func(id, kind, billing, account, profile string) string

	// Failures.
	StatusFailed func(reason string) string
	LoginNeeded  func(command string) string
	NotDeployed  func(profile, region, name string) string
	StartWhile   string            // the server is turning off
	StopWhile    string            // the server is turning on
	NeedsRunning map[string]string // by power state
	WaitTimedOut func(time.Duration) string
	WaitFailed   func(state string) string
}

type fields struct{ State, Address, Instance, Config, Game, More string }

// words is what the command line speaks.
var words = ko

var ko = messages{
	Usage: `사용법: mctl [--profile 이름] <명령> [옵션] [인자]

명령 없이 mctl 만 실행하면 메뉴 화면이 열립니다.

명령:
  status              서버 상태와 접속 주소, 게임 서버가 준비됐는지 봅니다
  start [--wait]      서버를 켭니다. --wait 는 켜질 때까지 기다립니다
  stop [--yes]        게임 채팅창에 공지하고 10초 뒤에 서버를 끕니다
  restart [--yes]     게임 채팅창에 공지하고 10초 뒤에 게임 서버를 재시작합니다
  who                 접속 중인 사람을 봅니다
  say <글>            게임 채팅창에 공지를 띄웁니다
  op <닉네임>         관리자 권한을 줍니다
  deop <닉네임>       관리자 권한을 뺍니다
  cmd <서버 명령>     서버 명령을 그대로 실행합니다. 맨 앞의 / 는 빼도 됩니다
  logs [-n 줄수]      서버 기록을 봅니다 (기본 200줄)
  bootlog [-n 줄수]   설치 기록을 봅니다 (기본 80줄)
  version             버전을 봅니다
  help                이 안내를 봅니다

옵션:
  --profile 이름      쓸 AWS 프로필. 없으면 AWS_PROFILE 을 씁니다
  -y, --yes           stop, restart 를 묻지 않고 진행합니다. 입력을 받을 수 없는
                      곳(스크립트 등)에서 stop, restart 를 쓰려면 꼭 붙입니다

옵션은 명령 이름 바로 뒤에 씁니다. say, cmd 는 그 뒤의 글을 모두 그대로 보냅니다.
로그인이 만료됐으면 안내되는 aws login 명령으로 로그인한 뒤 다시 실행합니다.
`,
	SeeHelp: "명령 목록은 mctl help 로 봅니다.",

	NoCommand:      "명령이 없습니다. 메뉴 화면은 mctl 만 입력해 엽니다",
	UnknownCommand: func(name string) string { return "모르는 명령입니다: " + name },
	NoArgs: func(name, args string) string {
		return fmt.Sprintf("%s 에는 인자가 필요 없습니다: %s", name, args)
	},
	BadOption: func(err error) string { return fmt.Sprintf("옵션을 잘못 썼습니다: %v", err) },
	BadLines:  "-n 에는 1 이상의 줄 수를 씁니다",
	HasSpace:  "닉네임에는 빈칸을 넣을 수 없습니다. 한 사람씩 입력하세요",
	Empty: map[core.Action]string{
		core.Say:     "띄울 글을 입력하세요. 예: mctl say 10분 뒤에 재시작합니다",
		core.Command: "실행할 서버 명령을 입력하세요. 예: mctl cmd whitelist add 닉네임",
		core.Op:      "마인크래프트 닉네임을 하나만 입력하세요. 예: mctl op 닉네임",
		core.Deop:    "마인크래프트 닉네임을 하나만 입력하세요. 예: mctl deop 닉네임",
	},
	NoProfile: "AWS 프로필을 정하세요. --profile 이름 을 붙이거나 AWS_PROFILE 을 설정합니다",
	NoProfileOf: func(profiles string) string {
		return "AWS 프로필을 정하세요. --profile 이름 을 붙이거나 AWS_PROFILE 을 설정합니다. 이 컴퓨터의 프로필: " + profiles
	},

	Confirm: map[core.Action]string{
		core.Stop:    "서버를 끌까요? 접속 중인 사람은 모두 끊깁니다. 월드는 저장됩니다.",
		core.Restart: "서버를 재시작할까요? 접속 중인 사람은 몇 분 동안 끊깁니다.",
	},
	YesNo:    " [y/N] ",
	NoAnswer: "입력을 받을 수 없어 확인하지 못했습니다. 묻지 않고 진행하려면 --yes 를 붙이세요",
	Canceled: "취소했습니다",

	Announcing: map[core.Action]func(int) string{
		core.Stop: func(secs int) string {
			return fmt.Sprintf("게임 채팅창에 공지하고 %d초 뒤에 끕니다...", secs)
		},
		core.Restart: func(secs int) string {
			return fmt.Sprintf("게임 채팅창에 공지하고 %d초 뒤에 재시작합니다. 월드 저장과 모드 다운로드로 몇 분 걸릴 수 있습니다...", secs)
		},
	},
	AlreadyStarting: "이미 켜는 중입니다.",
	Waiting:         "서버가 켜지기를 기다리는 중입니다...",
	Done:            "완료했습니다.",
	Starting:        "서버를 켜는 중입니다. 접속할 수 있을 때까지 2~3분 걸립니다. mctl status 로 확인하세요.",
	Started: func(address string) string {
		return "켜졌습니다. 접속 주소: " + address +
			"\n게임 서버가 준비되기까지 1~2분 더 걸립니다. mctl status 로 확인하세요."
	},
	Stopping:  "서버를 끄는 중입니다. 월드는 저장됩니다. 꺼 둔 동안에는 요금이 거의 나오지 않습니다.",
	Restarted: func(health string) string { return "게임 서버 " + health },
	Already: map[string]func(string) string{
		core.Running: func(address string) string { return "이미 켜져 있습니다. 접속 주소: " + address },
		core.Pending: func(string) string {
			return "이미 켜는 중입니다. 접속할 수 있을 때까지 2~3분 걸립니다. mctl status 로 확인하세요."
		},
		core.Stopped:  func(string) string { return "이미 꺼져 있습니다." },
		core.Stopping: func(string) string { return "이미 끄는 중입니다." },
	},
	Health: map[core.Health]string{
		core.Healthy:       "준비됐습니다. 지금 접속할 수 있습니다.",
		core.Loading:       "불러오는 중입니다. 1~2분 뒤에 mctl status 로 다시 확인하세요.",
		core.Unhealthy:     "문제가 있습니다. mctl logs 로 원인을 확인하세요.",
		core.Down:          "떠 있지 않습니다. mctl restart 를 해 보고, 그래도 안 되면 mctl logs 를 확인하세요.",
		core.HealthUnknown: "함께 나온 내용을 확인하세요.",
	},

	Fields: fields{
		State:    "상태         ",
		Address:  "접속 주소    ",
		Instance: "인스턴스     ",
		Config:   "설정 페이지  ",
		Game:     "게임 서버    ",
		More:     "             ",
	},
	Instance: func(id, kind, billing, account, profile string) string {
		return fmt.Sprintf("%s · %s · %s · 계정 %s · 프로필 %s", id, kind, billing, account, profile)
	},

	StatusFailed: func(reason string) string { return "게임 서버 상태를 확인하지 못했습니다: " + reason },
	LoginNeeded: func(command string) string {
		return "AWS 로그인이 필요합니다. 아래 명령으로 로그인한 뒤 다시 실행하세요.\n  " + command
	},
	NotDeployed: func(profile, region, name string) string {
		return fmt.Sprintf("프로필 %s 의 %s 리전에 Name 태그가 %s 인 서버 인스턴스가 없습니다. "+
			"아직 배포하지 않았거나 다른 계정으로 로그인했을 수 있습니다", profile, region, name)
	},
	StartWhile: "서버를 끄는 중입니다. 다 꺼진 뒤에 다시 켜세요",
	StopWhile:  "서버를 켜는 중입니다. 다 켜진 뒤에 끄세요",
	NeedsRunning: map[string]string{
		core.Pending:  "서버를 켜는 중입니다. 다 켜진 뒤에 다시 실행하세요",
		core.Stopping: "서버를 끄는 중입니다",
		core.Stopped:  "서버가 꺼져 있습니다. mctl start 로 켜세요",
	},
	WaitTimedOut: func(d time.Duration) string {
		return fmt.Sprintf("%s 안에 켜지지 않았습니다. mctl status 로 확인하세요", d)
	},
	WaitFailed: func(state string) string {
		return fmt.Sprintf("서버가 켜지지 않고 %s 상태가 됐습니다", state)
	},
}
