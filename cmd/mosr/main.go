// Command mosr manages AI agent skills across local directories, marketplaces, and GitHub branches.
package main

import (
	"context"
	"os"

	"github.com/theroich/mosr/internal/cli"
)

func main() {
	os.Exit(cli.Execute(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
