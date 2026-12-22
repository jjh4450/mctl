package label

import (
	"fmt"
	"time"

	"github.com/jjh4450/mctl/internal/core"
)

// messages is every text this package shows.
type messages struct {
	State                     map[string]string
	NoAddress, OnDemand, Spot string
	LoginNeeded, NotDeployed  string
	LoginNeededBecause        func(cause error) string
	NeedAWSCLI, NeedPlugin    func(guide string) string
	NoResult                  string
	TimedOut                  func(after time.Duration) string
	Exited                    func(code int) string
}

var words = ko

var ko = messages{
	State: map[string]string{
		core.Running:  "켜져 있음",
		core.Stopped:  "꺼져 있음",
		core.Stopping: "끄는 중",
		core.Pending:  "켜는 중",
	},
	NoAddress: "(아직 없음)",
	OnDemand:  "온디맨드",
	Spot:      "Spot",

	LoginNeeded:        "AWS 로그인이 필요합니다",
	LoginNeededBecause: func(cause error) string { return fmt.Sprintf("AWS 로그인이 필요합니다: %v", cause) },
	NotDeployed:        "서버 인스턴스가 없습니다. 아직 배포하지 않았거나 다른 계정에 로그인했습니다",
	NeedAWSCLI:         func(guide string) string { return "aws CLI v2 가 필요합니다.\n  설치 안내: " + guide },
	NeedPlugin: func(guide string) string {
		return "Session Manager 플러그인이 필요합니다.\n  설치 안내: " + guide
	},
	NoResult: "명령 결과를 받지 못했습니다. 연결이 중간에 끊겼을 수 있습니다",
	TimedOut: func(after time.Duration) string { return fmt.Sprintf("%s 안에 끝나지 않았습니다", after) },
	Exited:   func(code int) string { return fmt.Sprintf("명령이 종료 코드 %d 로 끝났습니다", code) },
}
