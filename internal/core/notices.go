package core

import "fmt"

// notices is what the players read in the game chat before a disruptive action. It is part
// of the action, not of a front end, so both send the same. secs is NoticeDelay in seconds.
var notices = map[Action]func(secs int) string{
	Stop: func(secs int) string {
		return fmt.Sprintf("서버가 %d초 뒤에 꺼집니다.", secs)
	},
	Restart: func(secs int) string {
		return fmt.Sprintf("서버가 %d초 뒤에 재시작됩니다. 몇 분 뒤에 다시 접속해 주세요.", secs)
	},
}
