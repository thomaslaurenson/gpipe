// Command gpipe generates install scripts and checksums for a project's GitHub
// releases.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/thomaslaurenson/gpipe/cmd"
)

func main() {
	root := cmd.NewRootCmd(templateFS, os.Stdout, os.Stderr)
	if err := root.Execute(); err != nil {
		var ec *cmd.ExitCodeError
		if errors.As(err, &ec) {
			os.Exit(ec.Code)
		}
		fmt.Fprintf(os.Stderr, "[!] %v\n", err)
		os.Exit(1)
	}
}
