package ui

import (
	"fmt"
	"strings"

	"github.com/jjh4450/mctl/internal/core"
)

// messages is every text the menu shows, except the ones in package label. Texts with
// values in them are functions.
type messages struct {
	Title string
	Help  keys

	// Choosing a profile.
	ChooseProfile string
	OtherProfile  string
	TypeProfile   string
	ProfileRunes  string
	Loading       string

	// The menu. A row's Desc explains it to someone who has never used a terminal.
	Items          map[core.Action]row
	ConfigStopped  string // Desc of Config while the server is off
	Advanced       row
	Refresh        row
	RefreshWaiting string // Desc of Refresh while the state is changing
	Back           string
	Fields         fields
	Instance       func(kind, billing, account, profile string) string

	// Asking the user. secs is how long the players get to read the notice.
	Prompts  map[core.Action]prompt
	HasSpace string
	Confirm  map[core.Action]func(secs int) string

	// Running an action and showing its result.
	Busy        map[core.Action]string // until the first step
	Announcing  func(secs int) string
	Steps       map[core.Step]string // steps not listed keep the current text
	Titles      map[core.Action]func(core.Request) string
	Health      map[core.Health]string // health not listed needs no explanation
	Failed      func(reason string) string
	Done        string
	Lines       func(from, to, total int) string
	ConfigTitle string
	Config      func(url string, opened bool) string
	NoConfig    string

	// Failures.
	StateChanged func(state string) string
	NotFound     string
	NotDeployed  func(account, profile, region, name string) string
}

// row is a menu row, and prompt a text input screen.
type (
	row    struct{ Label, Desc string }
	prompt struct{ Title, Hint string }
	fields struct{ State, Address string }
)

// keys are the key hints at the bottom of each screen.
type keys struct {
	Choose, TypeProfile, Menu, Advanced, Input, Confirm string
	Output, LongOutput, NotDeployed, Error              string
}

// words is what the menu speaks.
var words = ko

var ko = messages{
	Title: "마인크래프트 서버 관리",
	Help: keys{
		Choose:      "↑↓ 이동  Enter 선택  q 종료",
		TypeProfile: "Enter 확인  Esc 뒤로  Ctrl+C 종료",
		Menu:        "↑↓ 이동  Enter 실행  Esc 프로필 변경  q 종료",
		Advanced:    "↑↓ 이동  Enter 실행  Esc 뒤로  q 종료",
		Input:       "Enter 확인  Esc 취소",
		Confirm:     "Enter 진행  Esc 취소",
		Output:      "Enter 메뉴로 돌아가기  q 종료",
		LongOutput:  "↑↓ 한 줄  PgUp/PgDn 한 화면  Enter 메뉴로 돌아가기  q 종료",
		NotDeployed: "Enter 다시 확인  Esc 프로필 변경  q 종료",
		Error:       "Enter 또는 Esc 로 프로필 선택으로 돌아가기  q 종료",
	},

	ChooseProfile: "어떤 AWS 프로필로 접속할까요? 서버를 만든 계정의 프로필을 고르세요.",
	OtherProfile:  "직접 입력...",
	TypeProfile:   "프로필 이름을 영어로 입력하세요. 없는 이름이면 로그인하면서 새로 만듭니다.",
	ProfileRunes:  "프로필 이름에는 영어, 숫자, - _ . 만 쓸 수 있습니다. 한/영 키를 확인하세요.",
	Loading:       "서버 정보를 불러오는 중입니다...",

	Items: map[core.Action]row{
		core.Start:   {"서버 켜기", "켜고 나서 접속할 수 있을 때까지 2~3분 걸립니다. 켜져 있는 동안 요금이 나옵니다."},
		core.Status:  {"서버 상태 확인", "게임 서버가 준비됐는지, 지금 접속할 수 있는지 봅니다."},
		core.Who:     {"접속 중인 사람 보기", "지금 서버에 들어와 있는 사람 목록을 봅니다."},
		core.Say:     {"공지 보내기", "게임 채팅창에 서버 이름으로 글을 띄웁니다."},
		core.Op:      {"관리자 권한 주기", "닉네임을 입력하면 그 사람이 게임 안에서 명령어를 쓸 수 있게 됩니다."},
		core.Deop:    {"관리자 권한 빼기", "닉네임을 입력하면 그 사람의 관리자 권한을 거둡니다. 접속 중이어도 바로 적용됩니다."},
		core.Command: {"서버 명령 실행", "모드가 추가한 명령을 포함해 서버의 모든 명령을 쓸 수 있습니다. 예: whitelist add 닉네임"},
		core.Logs:    {"서버 기록 보기", "서버가 남긴 최근 기록입니다. 접속이 안 되거나 오류가 날 때 봅니다."},
		core.Config:  {"서버 설정 바꾸기", "버전, 모드, 메모리 같은 설정 파일을 웹 브라우저에서 엽니다. 바꾼 뒤에는 서버 재시작이 필요합니다."},
		core.Restart: {"서버 재시작", "모드나 설정을 바꾼 뒤에 누릅니다. 게임 채팅창에 먼저 공지하고, 접속 중인 사람은 잠시 끊깁니다."},
		core.Stop:    {"서버 끄기", "게임 채팅창에 먼저 공지하고, 월드를 저장한 뒤 끕니다. 꺼 둔 동안에는 요금이 거의 나오지 않습니다."},
		core.Console: {"서버 콘솔 열기", "명령을 계속 입력하고 결과를 바로 보는 콘솔입니다. 나올 때는 Ctrl+C 를 누릅니다."},
		core.Shell:   {"서버 컴퓨터에 접속", "리눅스 셸을 엽니다. 나올 때는 exit 를 입력합니다."},
		core.BootLog: {"설치 기록 보기", "서버를 처음 만들 때의 설치 기록입니다. 게임 서버가 아예 안 뜰 때 봅니다."},
	},
	ConfigStopped:  "버전, 모드, 메모리 같은 설정 파일을 웹 브라우저에서 엽니다. 다음에 켤 때 반영됩니다.",
	Advanced:       row{"고급 메뉴", "서버 콘솔, 서버 컴퓨터 접속, 설치 기록."},
	Refresh:        row{"새로고침", "서버 상태를 다시 불러옵니다."},
	RefreshWaiting: "상태가 바뀌는 중입니다. 몇 초마다 자동으로 다시 확인합니다.",
	Back:           "뒤로",
	Fields:         fields{State: "상태       ", Address: "접속 주소  "},
	Instance: func(kind, billing, account, profile string) string {
		return fmt.Sprintf("%s · %s · 계정 %s · 프로필 %s", kind, billing, account, profile)
	},

	Prompts: map[core.Action]prompt{
		core.Say:     {"게임 채팅창에 띄울 글을 입력하세요.", "예: 10분 뒤에 서버를 재시작합니다"},
		core.Op:      {"관리자 권한을 줄 사람의 마인크래프트 닉네임을 입력하세요.", "게임에 보이는 닉네임을 그대로 입력합니다"},
		core.Deop:    {"관리자 권한을 뺄 사람의 마인크래프트 닉네임을 입력하세요.", "게임에 보이는 닉네임을 그대로 입력합니다"},
		core.Command: {"실행할 서버 명령을 입력하세요. 모드 명령도 됩니다. 맨 앞의 / 는 빼도 됩니다.", "예: whitelist add 닉네임 · gamerule keepInventory true · spark tps"},
	},
	HasSpace: "닉네임에는 빈칸을 넣을 수 없습니다. 한 사람씩 입력하세요.",
	Confirm: map[core.Action]func(int) string{
		core.Stop: func(secs int) string {
			return fmt.Sprintf("서버를 끌까요? 접속 중인 사람은 모두 끊깁니다. 월드는 저장됩니다.\n게임 채팅창에 공지를 띄우고 %d초 뒤에 끕니다.", secs)
		},
		core.Restart: func(secs int) string {
			return fmt.Sprintf("서버를 재시작할까요? 접속 중인 사람은 몇 분 동안 끊깁니다.\n게임 채팅창에 공지를 띄우고 %d초 뒤에 재시작합니다.", secs)
		},
	},

	Busy: map[core.Action]string{
		core.Status:  "서버 상태를 확인하는 중입니다...",
		core.Who:     "접속 중인 사람을 확인하는 중입니다...",
		core.Say:     "공지를 보내는 중입니다...",
		core.Op:      "권한을 주는 중입니다...",
		core.Deop:    "권한을 빼는 중입니다...",
		core.Command: "명령을 실행하는 중입니다...",
		core.Logs:    "서버 기록을 가져오는 중입니다...",
		core.BootLog: "설치 기록을 가져오는 중입니다...",
		core.Start:   "서버를 켜는 중입니다...",
		core.Stop:    "서버를 끌 준비를 하는 중입니다...",
		core.Restart: "서버를 재시작할 준비를 하는 중입니다...",
	},
	Announcing: func(secs int) string {
		return fmt.Sprintf("접속 중인 사람에게 공지하고 %d초 기다리는 중입니다...", secs)
	},
	Steps: map[core.Step]string{
		core.PoweringOff: "서버를 끄는 중입니다...",
		core.Restarting:  "서버를 재시작하는 중입니다. 월드 저장과 모드 다운로드로 몇 분 걸릴 수 있습니다...",
	},
	Titles: map[core.Action]func(core.Request) string{
		core.Status:  func(core.Request) string { return "서버 상태" },
		core.Who:     func(core.Request) string { return "접속 중인 사람" },
		core.Say:     func(core.Request) string { return "공지 보내기" },
		core.Op:      func(core.Request) string { return "관리자 권한 주기" },
		core.Deop:    func(core.Request) string { return "관리자 권한 빼기" },
		core.Command: func(r core.Request) string { return "서버 명령: " + r.Text },
		core.Logs:    func(r core.Request) string { return fmt.Sprintf("서버 기록 (최근 %d줄)", r.Lines) },
		core.BootLog: func(r core.Request) string { return fmt.Sprintf("설치 기록 (최근 %d줄)", r.Lines) },
		core.Restart: func(core.Request) string { return "서버 재시작" },
		core.Start:   func(core.Request) string { return "서버 켜기" },
		core.Stop:    func(core.Request) string { return "서버 끄기" },
	},
	Health: map[core.Health]string{
		core.Healthy:   "게임 서버가 준비됐습니다. 지금 접속할 수 있습니다.",
		core.Loading:   "게임 서버를 불러오는 중입니다. 1~2분 뒤에 '서버 상태 확인'을 다시 눌러 보세요.",
		core.Unhealthy: "게임 서버에 문제가 있습니다. '서버 기록 보기'에서 원인을 확인하세요.",
		core.Down:      "게임 서버가 떠 있지 않습니다. '서버 재시작'을 눌러 보고, 그래도 안 되면 '서버 기록 보기'를 확인하세요.",
	},
	Failed:      func(reason string) string { return "실패했습니다: " + reason },
	Done:        "완료했습니다.",
	Lines:       func(from, to, total int) string { return fmt.Sprintf("%d-%d / %d줄", from, to, total) },
	ConfigTitle: "서버 설정 바꾸기",
	Config:      configGuide,
	NoConfig: strings.Join([]string{
		"이 서버에는 설정 페이지 주소가 등록돼 있지 않습니다.",
		"",
		"서버를 만든 사람에게 설정 파일(server.yml)이 있는 곳을 물어보세요.",
		"(서버 인스턴스의 ConfigUrl 태그에 GitHub 주소를 넣으면 이 메뉴가 그 주소를 엽니다.)",
	}, "\n"),

	StateChanged: func(state string) string {
		return "그사이 서버 상태가 바뀌어 실행하지 않았습니다. 지금 상태: " + state
	},
	NotFound: "서버를 찾지 못했습니다.",
	NotDeployed: func(account, profile, region, name string) string {
		return fmt.Sprintf("계정 %s (프로필 %s) 의 %s 리전에 %s 인스턴스가 없습니다.\n"+
			"아직 배포하지 않았거나, 다른 계정으로 로그인했을 수 있습니다.", account, profile, region, name)
	},
}

// configGuide is shown after the settings page is opened. opened says whether the browser
// could be started.
func configGuide(url string, opened bool) string {
	head := "웹 브라우저에 설정 파일을 열었습니다."
	if !opened {
		head = "브라우저를 자동으로 열지 못했습니다. 아래 주소를 복사해 브라우저에 붙여 넣으세요."
	}
	return strings.Join([]string{
		head,
		"",
		"  " + url,
		"",
		"바꾸는 순서",
		"  1. 열린 페이지에서 설정을 고칩니다. (GitHub 로그인이 필요합니다)",
		"  2. 오른쪽 위 Commit changes 를 누르고,",
		"     Create a new branch ... and start a pull request 를 고른 뒤 Propose changes 를 누릅니다.",
		"  3. Create pull request 를 누르고 1~2분 기다리면 검사 결과(plan)가 달립니다.",
		"  4. 검사가 초록색이면 Merge pull request 를 누릅니다.",
		"  5. 1~2분 뒤 이 프로그램에서 서버 재시작을 누르면 반영됩니다.",
		"",
		"서버 재시작 전까지는 지금 설정 그대로 돌아갑니다.",
		"검사가 빨간색이면 머지하지 말고, 고친 내용을 다시 확인하세요.",
	}, "\n")
}
