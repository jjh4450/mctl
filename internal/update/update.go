// Package update finds a newer release and the command that installs it the same way mctl was installed.
package update

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const repo = "https://github.com/jjh4450/mctl"

// Latest returns the newest release tag, or "" when it can't be checked quickly.
func Latest() string {
	c := http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := c.Head(repo + "/releases/latest")
	if err != nil {
		return ""
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location") // .../releases/tag/v0.2.5
	if !strings.Contains(loc, "/releases/tag/") {
		return ""
	}
	return path.Base(loc)
}

// Command returns the README's update command for how exe was installed:
// Homebrew and Scoop by their folders, otherwise the install script into exe's folder.
func Command(goos, exe string) *exec.Cmd {
	p := strings.ReplaceAll(strings.ToLower(exe), `\`, "/")
	switch {
	case strings.Contains(p, "/caskroom/"):
		return exec.Command("sh", "-c", "brew update && brew upgrade --cask jjh4450/mctl/mctl")
	case strings.Contains(p, "/scoop/"):
		return ps("scoop update; scoop update mctl")
	}
	dir := filepath.Dir(exe)
	if goos == "windows" {
		cmd := ps("irm " + repo + "/releases/latest/download/install.ps1 | iex")
		cmd.Env = append(cmd.Environ(), "INSTALL_DIR="+dir)
		return cmd
	}
	cmd := exec.Command("sh", "-c", "curl -fsSL "+repo+"/releases/latest/download/install.sh | sh")
	cmd.Env = append(cmd.Environ(), "INSTALL_DIR="+dir)
	return cmd
}

// ps runs script once this process has exited, because Windows can't replace a running mctl.exe.
func ps(script string) *exec.Cmd {
	wait := fmt.Sprintf("Wait-Process -Id %d -ErrorAction SilentlyContinue; ", os.Getpid())
	return exec.Command("powershell", "-NoProfile", "-Command", wait+script)
}
