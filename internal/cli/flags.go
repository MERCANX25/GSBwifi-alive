package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		if printCommandHelp(stderr, name) {
			return
		}
		fmt.Fprintf(stderr, "kullanım: gsbwifi-alive %s [seçenekler]\n", name)
		fs.PrintDefaults()
	}
	return fs
}

func addConfigFlag(fs *flag.FlagSet) *string {
	path := new(string)
	fs.StringVar(path, "config", "", "config.yaml yolu")
	fs.StringVar(path, "c", "", "config.yaml yolu (kısa)")
	return path
}

func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	return exitError
}
