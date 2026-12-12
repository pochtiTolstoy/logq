package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"logq/src/internal/cmd"
	"logq/src/internal/engine"
	"logq/src/internal/engine/diagnose"
	"logq/src/internal/engine/grep"
	"logq/src/internal/engine/overview"
)

func main() {
	os.Exit(run(os.Args, os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	commandType, err := cmd.ProcessArgs(args)
	if err != nil {
		return reportError(stderr, err, 2)
	}

	var output string
	switch commandType {
	case cmd.HelpCommand:
		output = engine.HandleHelp()
	case cmd.DiagnoseCommand:
		output, err = diagnose.Run(args[2:])
		if errors.Is(err, diagnose.ErrUsage) {
			return reportError(stderr, err, 2)
		}
		if err == nil {
			fmt.Fprint(stdout, output)
			return 0
		}
	case cmd.GrepCommand:
		request, parseErr := engine.PrepareRequestForGrep(args[2:])
		if parseErr != nil {
			return reportError(stderr, parseErr, 2)
		}
		output, err = grep.HandleGrep(request)
	case cmd.OverviewCommand:
		request, parseErr := engine.PrepareRequestForOverview(args[2:])
		if parseErr != nil {
			return reportError(stderr, parseErr, 2)
		}
		output, err = overview.HandleOverview(request)
	}

	if err != nil {
		if output != "" {
			fmt.Fprintln(stdout, output)
		}
		return reportError(stderr, err, 1)
	}
	fmt.Fprintln(stdout, output)
	return 0
}

func reportError(stderr io.Writer, err error, code int) int {
	fmt.Fprintln(stderr, err)
	return code
}
