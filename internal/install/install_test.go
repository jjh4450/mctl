package install

import (
	"strings"
	"testing"
)

func TestHintPointsAtTheRightGuide(t *testing.T) {
	cases := map[string]string{
		"windows": "install-plugin-windows.html",
		"darwin":  "install-plugin-macos-overview.html",
		"linux":   "install-plugin-linux-overview.html",
	}
	for goos, want := range cases {
		if got := Hint("session-manager-plugin", goos); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not mention %s", goos, got, want)
		}
	}
	if got := Hint("aws", "linux"); !strings.Contains(got, "getting-started-install.html") {
		t.Errorf("aws hint = %q", got)
	}
}
