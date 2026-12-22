package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/msgtest"
)

func TestMessagesAreComplete(t *testing.T) {
	msgtest.Complete(t, words)
	for _, a := range core.Actions() {
		if core.NeedsText(a) {
			msgtest.Covers(t, "Empty", words.Empty, a)
		}
		if core.Disruptive(a) {
			msgtest.Covers(t, "Confirm", words.Confirm, a)
			msgtest.Covers(t, "Announcing", words.Announcing, a)
		}
	}
	msgtest.Covers(t, "Already", words.Already, core.Running, core.Pending, core.Stopped, core.Stopping)
	msgtest.Covers(t, "NeedsRunning", words.NeedsRunning, core.Pending, core.Stopped, core.Stopping)
	msgtest.Covers(t, "Health", words.Health, core.HealthUnknown, core.Healthy, core.Loading, core.Unhealthy, core.Down)
}

func TestUsageMatchesTheCommands(t *testing.T) {
	for name := range actions {
		if !strings.Contains(words.Usage, "\n  "+name+" ") {
			t.Errorf("usage does not explain %s", name)
		}
	}
	for _, want := range []string{
		fmt.Sprintf("기본 %d줄", core.DefaultLines(core.Logs)),
		fmt.Sprintf("기본 %d줄", core.DefaultLines(core.BootLog)),
		fmt.Sprintf("%d초 뒤", int(core.NoticeDelay.Seconds())),
	} {
		if !strings.Contains(words.Usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
}
