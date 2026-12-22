package label

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/msgtest"
)

func TestMessagesAreComplete(t *testing.T) {
	msgtest.Complete(t, words)
	msgtest.Covers(t, "State", words.State, core.Running, core.Stopped, core.Stopping, core.Pending)
}

func TestError(t *testing.T) {
	for want, err := range map[string]error{
		"종료 코드 3":    &core.ExitError{Code: 3},
		"1m0s 안에":    &core.TimeoutError{After: time.Minute},
		"결과를 받지 못":   core.ErrNoResult,
		"필요합니다: 만료":  &core.LoginError{Cause: errors.New("만료")},
		"aws CLI v2": &core.ToolError{Tool: core.AWSCLI},
		"플러그인":       &core.ToolError{Tool: core.SessionPlugin},
		"인스턴스가 없":    core.ErrNotDeployed,
		"as it is":   errors.New("as it is"),
	} {
		if got := Error(err); !strings.Contains(got, want) {
			t.Errorf("Error(%v) = %q, want it to contain %q", err, got, want)
		}
	}
	if !errors.Is(&core.LoginError{Cause: errors.New("x")}, core.ErrLoginNeeded) {
		t.Error("a LoginError must count as ErrLoginNeeded")
	}
}
