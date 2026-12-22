package install

import (
	"strings"
	"testing"
)

func TestGuidePointsAtTheRightGuide(t *testing.T) {
	cases := map[string]string{
		"windows": "install-plugin-windows.html",
		"darwin":  "install-plugin-macos-overview.html",
		"linux":   "install-plugin-linux-overview.html",
	}
	for goos, want := range cases {
		if got := Guide("session-manager-plugin", goos); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not mention %s", goos, got, want)
		}
	}
	if got := Guide("aws", "linux"); !strings.Contains(got, "getting-started-install.html") {
		t.Errorf("aws guide = %q", got)
	}
}
