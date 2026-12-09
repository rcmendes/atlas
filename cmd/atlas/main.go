package main

import (
	"os"

	"github.com/apoema/atlas/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stderr)) }
