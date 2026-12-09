package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// errNotTerminal is returned when a secret has to be typed interactively but
// stdin is not a terminal.
var errNotTerminal = errors.New("şifre yalnızca terminalden ya da --password-stdin ile verilebilir")

// prompter reads lines and secret values from one input file.
type prompter struct {
	reader *bufio.Reader
	in     *os.File
	out    io.Writer
}

func newPrompter(in *os.File, out io.Writer) *prompter {
	return &prompter{reader: bufio.NewReader(in), in: in, out: out}
}

// line prints label and reads one line, trimming the trailing newline.
func (p *prompter) line(label string) (string, error) {
	fmt.Fprint(p.out, label)
	text, err := p.reader.ReadString('\n')
	if err != nil && text == "" {
		return "", err
	}
	return strings.TrimRight(text, "\r\n"), nil
}

// secret prints label, reads without echoing and returns the trimmed value.
// It refuses to run when stdin is not a terminal so that a password can never
// be left visible in a pipe or scrollback.
func (p *prompter) secret(label string) (string, error) {
	if !term.IsTerminal(int(p.in.Fd())) {
		return "", errNotTerminal
	}
	fmt.Fprint(p.out, label)
	data, err := term.ReadPassword(int(p.in.Fd()))
	fmt.Fprintln(p.out)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// secretConfirmed asks for the secret twice and retries up to three times when
// the values differ.
func (p *prompter) secretConfirmed(label, repeatLabel string) (string, error) {
	if !term.IsTerminal(int(p.in.Fd())) {
		return "", errNotTerminal
	}
	for attempt := 0; attempt < 3; attempt++ {
		first, err := p.secret(label)
		if err != nil {
			return "", err
		}
		second, err := p.secret(repeatLabel)
		if err != nil {
			return "", err
		}
		if first == second {
			return first, nil
		}
		fmt.Fprintln(p.out, "şifreler eşleşmedi; tekrar deneyin")
	}
	return "", errors.New("şifreler üç denemede de eşleşmedi")
}

// promptLine reads one line from the process terminal.
func promptLine(label string) (string, error) {
	return newPrompter(os.Stdin, os.Stdout).line(label)
}

// promptSecret reads one hidden line from the process terminal. It exists for
// callers that do not need a custom reader (tests and embedding).
func promptSecret(label string) (string, error) {
	return newPrompter(os.Stdin, os.Stdout).secret(label)
}

// stdinIsTerminal reports whether standard input is attached to a terminal.
func stdinIsTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}
