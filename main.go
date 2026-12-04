// Command sprout browses the elaborated instance hierarchy of a
// SystemVerilog design.
package main

import (
	"fmt"
	"os"

	"github.com/jfetkotto/sprout/internal/cli"
	"github.com/jfetkotto/sprout/internal/gui"
	"github.com/jfetkotto/sprout/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "init":
			os.Exit(cli.Init(os.Args[2:], os.Stdout, os.Stderr))
		case "gui":
			os.Exit(gui.Run(os.Args[2:], os.Stdout, os.Stderr))
		case "version":
			fmt.Println("sprout", version.String())
			os.Exit(0)
		}
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
