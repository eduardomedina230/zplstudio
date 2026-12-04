// Command zplstudio converts Zebra ZPL labels to PNG or PDF.
package main

import (
	"os"

	"github.com/eduardomedina230/zplstudio/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
