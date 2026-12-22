package ui

import (
	"slices"
	"testing"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/msgtest"
)

func TestMessagesAreComplete(t *testing.T) {
	msgtest.Complete(t, words)
	for _, a := range core.Actions() {
		msgtest.Covers(t, "Items", words.Items, a)
		if !slices.Contains(mainActions, a) && !slices.Contains(advancedActions, a) {
			t.Errorf("action %d is on no menu", a)
		}
		if core.NeedsText(a) {
			msgtest.Covers(t, "Prompts", words.Prompts, a)
		}
		if core.Disruptive(a) {
			msgtest.Covers(t, "Confirm", words.Confirm, a)
		}
		// 이 셋은 화면을 넘기거나 브라우저를 열 뿐이라 진행 화면과 결과 화면이 없다.
		if a != core.Config && a != core.Console && a != core.Shell {
			msgtest.Covers(t, "Busy", words.Busy, a)
			msgtest.Covers(t, "Titles", words.Titles, a)
		}
	}
	msgtest.Covers(t, "Health", words.Health, core.Healthy, core.Loading, core.Unhealthy, core.Down)
}
