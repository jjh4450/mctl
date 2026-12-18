package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jjh4450/mctl/internal/aws"
)

type kind int

const (
	kStart kind = iota
	kStop
	kRestart
	kStatus
	kWho
	kSay
	kOp
	kDeop
	kCommand
	kLogs
	kAdvanced
	kConsole
	kShell
	kBootLog
	kRefresh
	kBack
	kConfig
)

// item is one menu row. desc explains it to someone who has never used a terminal.
type item struct {
	label string
	desc  string
	kind  kind
}

// mainMenu lists what can be done in the given power state. While the instance is switching
// on or off there is nothing to do but wait.
func mainMenu(state string) []item {
	switch state {
	case "running":
		return []item{
			{"서버 상태 확인", "게임 서버가 준비됐는지, 지금 접속할 수 있는지 봅니다.", kStatus},
			{"접속 중인 사람 보기", "지금 서버에 들어와 있는 사람 목록을 봅니다.", kWho},
			{"공지 보내기", "게임 채팅창에 서버 이름으로 글을 띄웁니다.", kSay},
			{"관리자 권한 주기", "닉네임을 입력하면 그 사람이 게임 안에서 명령어를 쓸 수 있게 됩니다.", kOp},
			{"관리자 권한 빼기", "닉네임을 입력하면 그 사람의 관리자 권한을 거둡니다. 접속 중이어도 바로 적용됩니다.", kDeop},
			{"서버 명령 실행", "모드가 추가한 명령을 포함해 서버의 모든 명령을 쓸 수 있습니다. 예: whitelist add 닉네임", kCommand},
			{"서버 기록 보기", "서버가 남긴 최근 기록입니다. 접속이 안 되거나 오류가 날 때 봅니다.", kLogs},
			{"서버 설정 바꾸기", "버전, 모드, 메모리 같은 설정 파일을 웹 브라우저에서 엽니다. 바꾼 뒤에는 서버 재시작이 필요합니다.", kConfig},
			{"서버 재시작", "모드나 설정을 바꾼 뒤에 누릅니다. 게임 채팅창에 먼저 공지하고, 접속 중인 사람은 잠시 끊깁니다.", kRestart},
			{"서버 끄기", "게임 채팅창에 먼저 공지하고, 월드를 저장한 뒤 끕니다. 꺼 둔 동안에는 요금이 거의 나오지 않습니다.", kStop},
			{"고급 메뉴", "서버 콘솔, 서버 컴퓨터 접속, 설치 기록.", kAdvanced},
			{"새로고침", "서버 상태를 다시 불러옵니다.", kRefresh},
		}
	case "stopped":
		return []item{
			{"서버 켜기", "켜고 나서 접속할 수 있을 때까지 2~3분 걸립니다. 켜져 있는 동안 요금이 나옵니다.", kStart},
			{"서버 설정 바꾸기", "버전, 모드, 메모리 같은 설정 파일을 웹 브라우저에서 엽니다. 다음에 켤 때 반영됩니다.", kConfig},
			{"새로고침", "서버 상태를 다시 불러옵니다.", kRefresh},
		}
	default:
		return []item{
			{"새로고침", "상태가 바뀌는 중입니다. 몇 초마다 자동으로 다시 확인합니다.", kRefresh},
		}
	}
}

func advancedMenu() []item {
	return []item{
		{"서버 콘솔 열기", "명령을 계속 입력하고 결과를 바로 보는 콘솔입니다. 나올 때는 Ctrl+C 를 누릅니다.", kConsole},
		{"서버 컴퓨터에 접속", "리눅스 셸을 엽니다. 나올 때는 exit 를 입력합니다.", kShell},
		{"설치 기록 보기", "서버를 처음 만들 때의 설치 기록입니다. 게임 서버가 아예 안 뜰 때 봅니다.", kBootLog},
		{"뒤로", "", kBack},
	}
}

// configGuide is shown after the settings page is opened. url is empty or invalid when the
// server has no usable ConfigUrl tag; opened says whether the browser could be started.
func configGuide(url string, opened bool) string {
	if !aws.ValidConfigURL(url) {
		return strings.Join([]string{
			"이 서버에는 설정 페이지 주소가 등록돼 있지 않습니다.",
			"",
			"서버를 만든 사람에게 설정 파일(server.yml)이 있는 곳을 물어보세요.",
			"(서버 인스턴스의 ConfigUrl 태그에 GitHub 주소를 넣으면 이 메뉴가 그 주소를 엽니다.)",
		}, "\n")
	}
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

// prompt describes a text input screen.
type prompt struct {
	title string
	hint  string
}

var prompts = map[kind]prompt{
	kSay:     {"게임 채팅창에 띄울 글을 입력하세요.", "예: 10분 뒤에 서버를 재시작합니다"},
	kOp:      {"관리자 권한을 줄 사람의 마인크래프트 닉네임을 입력하세요.", "게임에 보이는 닉네임을 그대로 입력합니다"},
	kDeop:    {"관리자 권한을 뺄 사람의 마인크래프트 닉네임을 입력하세요.", "게임에 보이는 닉네임을 그대로 입력합니다"},
	kCommand: {"실행할 서버 명령을 입력하세요. 모드 명령도 됩니다. 맨 앞의 / 는 빼도 됩니다.", "예: whitelist add 닉네임 · gamerule keepInventory true · spark tps"},
}

// confirms holds the question shown before an action that interrupts players.
var confirms = map[kind]string{
	kStop:    "서버를 끌까요? 접속 중인 사람은 모두 끊깁니다. 월드는 저장됩니다.\n게임 채팅창에 공지를 띄우고 10초 뒤에 끕니다.",
	kRestart: "서버를 재시작할까요? 접속 중인 사람은 몇 분 동안 끊깁니다.\n게임 채팅창에 공지를 띄우고 10초 뒤에 재시작합니다.",
}

// noticeDelay is how long players get to read the notice before the server goes down.
// The confirm questions above name the same number.
const noticeDelay = 10 * time.Second

// notices is what the game chat shows before the server goes down.
var notices = map[kind]string{
	kStop:    "서버가 10초 뒤에 꺼집니다.",
	kRestart: "서버가 10초 뒤에 재시작됩니다. 몇 분 뒤에 다시 접속해 주세요.",
}

// announce is the shell command that posts the notice for k in the game chat and then waits
// noticeDelay. It prints nothing. When the notice cannot be sent the game server is not up,
// so nobody is playing and it does not wait.
func announce(k kind) string {
	return fmt.Sprintf("docker exec mc rcon-cli %s >/dev/null 2>&1 && sleep %d",
		aws.Quote("say "+notices[k]), int(noticeDelay.Seconds()))
}

// remote is a command run on the server whose output is shown in the TUI.
type remote struct {
	title   string
	busy    string
	command string
	timeout time.Duration
}

const container = "docker ps --filter name=^mc$ --format '{{.Status}}'"

var remotes = map[kind]remote{
	kStatus:  {"서버 상태", "서버 상태를 확인하는 중입니다...", "systemctl is-active mc.service; " + container, time.Minute},
	kWho:     {"접속 중인 사람", "접속 중인 사람을 확인하는 중입니다...", "docker exec mc rcon-cli list", time.Minute},
	kLogs:    {"서버 기록 (최근 200줄)", "서버 기록을 가져오는 중입니다...", "docker logs --tail 200 mc 2>&1", time.Minute},
	kBootLog: {"설치 기록 (최근 80줄)", "설치 기록을 가져오는 중입니다...", "tail -n 80 /var/log/cloud-init-output.log", time.Minute},
	kRestart: {"서버 재시작", "접속 중인 사람에게 공지한 뒤 서버를 재시작하는 중입니다. 월드 저장과 모드 다운로드로 몇 분 걸릴 수 있습니다...",
		announce(kRestart) + "\nsystemctl restart mc.service && " + container, 10 * time.Minute},
}

// 닉네임 형식은 서버 종류와 인증 방식에 따라 달라서 글자를 제한하지 않는다.
// 빈칸이 들어가면 명령의 인자가 갈라지므로 그것만 막는다.
var hasSpace = regexp.MustCompile(`\s`)

// inputRemote turns what the user typed into the command to run. ok is false when the text
// cannot be used; msg then says why.
func inputRemote(k kind, text string) (r remote, msg string, ok bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return remote{}, "", false
	}
	rcon := func(command string) string { return "docker exec mc rcon-cli " + aws.Quote(command) }

	switch k {
	case kSay:
		return remote{"공지 보내기", "공지를 보내는 중입니다...", rcon("say " + text), time.Minute}, "", true
	case kOp, kDeop:
		if hasSpace.MatchString(text) {
			return remote{}, "닉네임에는 빈칸을 넣을 수 없습니다. 한 사람씩 입력하세요.", false
		}
		if k == kDeop {
			return remote{"관리자 권한 빼기", "권한을 빼는 중입니다...", rcon("deop " + text), time.Minute}, "", true
		}
		return remote{"관리자 권한 주기", "권한을 주는 중입니다...", rcon("op " + text), time.Minute}, "", true
	case kCommand:
		text = strings.TrimSpace(strings.TrimPrefix(text, "/"))
		if text == "" {
			return remote{}, "", false
		}
		return remote{"서버 명령: " + text, "명령을 실행하는 중입니다...", rcon(text), time.Minute}, "", true
	}
	return remote{}, "", false
}

// summarize explains raw command output in plain words. It returns "" when the output
// needs no explanation.
func summarize(k kind, text string) string {
	if k != kStatus && k != kRestart {
		return ""
	}
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "unhealthy"):
		return "게임 서버에 문제가 있습니다. '서버 기록 보기'에서 원인을 확인하세요."
	case strings.Contains(lower, "health: starting"), strings.Contains(lower, "restarting"):
		return "게임 서버를 불러오는 중입니다. 1~2분 뒤에 '서버 상태 확인'을 다시 눌러 보세요."
	case strings.Contains(lower, "(healthy)"):
		return "게임 서버가 준비됐습니다. 지금 접속할 수 있습니다."
	case !strings.Contains(lower, "up "):
		return "게임 서버가 떠 있지 않습니다. '서버 재시작'을 눌러 보고, 그래도 안 되면 '서버 기록 보기'를 확인하세요."
	}
	return ""
}

func stateLabel(s string) string {
	switch s {
	case "running":
		return "켜져 있음"
	case "stopped":
		return "꺼져 있음"
	case "stopping":
		return "끄는 중"
	case "pending":
		return "켜는 중"
	default:
		return s
	}
}

func transitioning(state string) bool { return state == "pending" || state == "stopping" }
