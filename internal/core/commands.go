package core

import (
	"fmt"
	"strings"

	"github.com/jjh4450/mctl/internal/aws"
)

// The shell commands below run as root on the instance.

const (
	containerCommand = "docker ps --filter name=^mc$ --format '{{.Status}}'"
	statusCommand    = "systemctl is-active mc.service; " + containerCommand
	restartCommand   = "systemctl restart mc.service && " + containerCommand
)

// rcon passes command to the server console as it is, as one argument.
func rcon(command string) string { return "docker exec mc rcon-cli " + aws.Quote(command) }

// announceCommand posts the notice for a in the game chat and then waits NoticeDelay. When
// the notice cannot be sent the game server is not up, so nobody is playing and it does not
// wait.
func announceCommand(a Action) string {
	secs := int(NoticeDelay.Seconds())
	return fmt.Sprintf("%s >/dev/null 2>&1 && sleep %d", rcon("say "+notices[a](secs)), secs)
}

// remoteCommand is the shell command for an action that is a single command on the server.
// It is empty for the others. req must be normalized.
func remoteCommand(req Request) string {
	switch req.Action {
	case Status:
		return statusCommand
	case Who:
		return rcon("list")
	case Say:
		return rcon("say " + req.Text)
	case Op:
		return rcon("op " + req.Text)
	case Deop:
		return rcon("deop " + req.Text)
	case Command:
		return rcon(req.Text)
	case Logs:
		return fmt.Sprintf("docker logs --tail %d mc 2>&1", req.Lines)
	case BootLog:
		return fmt.Sprintf("tail -n %d /var/log/cloud-init-output.log", req.Lines)
	}
	return ""
}

// Health is what Status and Restart found out about the game server.
type Health int

const (
	HealthUnknown Health = iota
	Healthy              // ready for players
	Loading              // still starting up
	Unhealthy            // up but failing its health check
	Down                 // not running
)

func readHealth(out string) Health {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "unhealthy"):
		return Unhealthy
	case strings.Contains(lower, "health: starting"), strings.Contains(lower, "restarting"):
		return Loading
	case strings.Contains(lower, "(healthy)"):
		return Healthy
	case !strings.Contains(lower, "up "):
		return Down
	}
	return HealthUnknown
}
