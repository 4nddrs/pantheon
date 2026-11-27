// Command pantheon is the entry point. It stays deliberately thin: version
// stamping and the process exit code are its only responsibilities.
package main

import (
	"os"

	"github.com/4nddrs/pantheon/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:], cli.DefaultContext()))
}
