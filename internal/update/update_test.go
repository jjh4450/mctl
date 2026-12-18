package update

import (
	"strings"
	"testing"
)

func TestCommandMatchesInstallMethod(t *testing.T) {
	cases := map[string]string{
		"/opt/homebrew/Caskroom/mctl/v0.2.5/mctl/mctl": "brew upgrade",
		`C:\Users\a\scoop\apps\mctl\current\mctl.exe`:  "scoop update mctl",
		"/home/a/.local/bin/mctl":                      "install.sh",
	}
	for exe, want := range cases {
		if got := strings.Join(Command("linux", exe).Args, " "); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not contain %q", exe, got, want)
		}
	}
}
