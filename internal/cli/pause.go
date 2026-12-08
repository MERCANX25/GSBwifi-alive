package cli

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
)

func maybePauseBeforeExit(args []string, code int) {
	// No-args launch: keep a console window open when it would otherwise vanish.
	// - Windows: pause when this process is the only one attached to its console
	//   (typical Explorer double-click). Safe no-op in real terminals.
	// - Other OS: no reliable generic detector; terminals exit normally.
	if len(args) != 0 {
		return
	}
	if !shouldPauseOnExit() {
		return
	}
	fmt.Fprintln(os.Stderr)
	fmt.Fprint(os.Stderr, "Kapatmak için Enter'a basın...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	_ = code
}

func shouldPauseOnExit() bool {
	if !stdinIsTerminal() {
		return false
	}
	if runtime.GOOS == "windows" {
		// Double-click from Explorer usually leaves only this process attached
		// to the console. Pause so the window doesn't close immediately.
		return launchedFromExplorer()
	}
	// Linux/macOS: terminals should exit normally.
	return false
}
