package main

import (
	"testing"

	"github.com/jjh4450/mctl/internal/core"
	"github.com/jjh4450/mctl/internal/msgtest"
)

func TestMessagesAreComplete(t *testing.T) {
	msgtest.Complete(t, words)
	msgtest.Covers(t, "SessionOpen", words.SessionOpen, core.Console, core.Shell)
	msgtest.Covers(t, "SessionClosed", words.SessionClosed, core.Console, core.Shell)
}
