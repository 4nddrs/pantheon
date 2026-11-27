//go:build windows

package exec

import (
	"os"
	"os/exec"
	"syscall"
)

// createNewProcessGroup is CREATE_NEW_PROCESS_GROUP.
const createNewProcessGroup = 0x00000200

func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
}

// killTree on Windows cannot signal a group without extra plumbing (job
// objects); this is a documented limitation, not an oversight. The child dies,
// its descendants may not.
func killTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	return process.Kill()
}
