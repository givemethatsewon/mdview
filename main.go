package main

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

const defaultWidth = 80

var errUsage = errors.New("usage: mdview <markdown-file>")

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "mdview:", err)
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(args []string, output *os.File) error {
	if len(args) != 1 {
		return errUsage
	}

	markdownPath := args[0]
	source, err := os.ReadFile(markdownPath)
	if err != nil {
		return fmt.Errorf("read %q: %w", markdownPath, err)
	}

	rendered, err := renderMarkdown(source, markdownPath, terminalWidth(output))
	if err != nil {
		return err
	}
	if _, err := output.Write(rendered); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func terminalWidth(output *os.File) int {
	width, _, err := term.GetSize(int(output.Fd()))
	if err != nil || width <= 0 {
		return defaultWidth
	}
	if width > 120 {
		return 120
	}
	return width
}
