package terminal

import (
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/creack/pty"
)

type shell struct {
	*os.File
	cmd *exec.Cmd
}

// start runs the command in a pseudo terminal; without one, a login shell of the server.
func start(command string, args []string) (process, error) {
	if command == "" {
		command, args = "bash", []string{"-l"}
		if _, err := exec.LookPath(command); err != nil {
			command = "sh"
		}
	}
	cmd := exec.Command(command, args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "PODMAN_COMPOSE_WARNING_LOGS=false")
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	} else if _, err := os.Stat("/root"); err == nil {
		// systemd sets no HOME for the service
		cmd.Dir = "/root"
		cmd.Env = append(cmd.Env, "HOME=/root")
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, err
	}
	return &shell{f, cmd}, nil
}

func (s *shell) Resize(cols, rows uint16) error {
	return pty.Setsize(s.File, &pty.Winsize{Cols: cols, Rows: rows})
}

// Close hangs up, then kills what is left of the process group of the shell.
func (s *shell) Close() error {
	// the command leads its own session: the negative id reaches the whole group
	syscall.Kill(-s.cmd.Process.Pid, syscall.SIGHUP)
	err := s.File.Close()
	done := make(chan struct{})
	go func() {
		s.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
		<-done
	}
	return err
}
