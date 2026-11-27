//go:build unix

package exec

import (
	"os"
	"os/exec"
	"syscall"
)

// setProcAttr puts the child in its own process group so that killing it also
// kills anything it spawned.
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killTree terminates the child's entire process group.
func killTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	pgid, err := syscall.Getpgid(process.Pid)
	if err != nil {
		return process.Kill()
	}
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil {
		return process.Kill()
	}
	return nil
}
