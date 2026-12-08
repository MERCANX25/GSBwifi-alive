// Command gsbwifi-alive keeps a GSBWIFI captive-portal session alive.
package main

import (
	"os"

	cli "github.com/Mefamex/GSBwifi-alive/internal/cli"
)

// version is overridden at release time via -ldflags "-X main.version=...".
var version = "0.1.1"

func main() {
	os.Exit(cli.Main(version, os.Args[1:], os.Stdout, os.Stderr))
}
