//go:build !unix && !windows

package exec

import (
	"os"
	"os/exec"
)

func setProcAttr(cmd *exec.Cmd) {}

func killTree(process *os.Process) error {
	if process == nil {
		return nil
	}
	return process.Kill()
}
