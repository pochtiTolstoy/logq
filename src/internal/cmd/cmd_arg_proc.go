package cmd

import (
	"errors"
)

type Command string

const (
	HelpCommand     Command = "--help"
	GrepCommand     Command = "--grep"
	DiagnoseCommand Command = "--diagnose"
	OverviewCommand Command = "--overview"
)

const (
	ProgramName = "logq"
)

func ProcessArgs(args []string) (Command, error) {
	// With only the program name, there is no command
	if len(args) == 1 {
		return "", errors.New("Type \"" + ProgramName + " --help\" for more information\n")
	}

	commandName := args[1]
	switch commandName {
	case string(HelpCommand):
		return HelpCommand, nil
	case string(DiagnoseCommand):
		return DiagnoseCommand, nil
	case string(GrepCommand):
		// Grep requires a pattern and an input path
		if len(args) < 4 {
			return "", errors.New("Not enough arguments\n\"grep\" command usage:\n" +
				ProgramName + " --grep [PATTERN] [INPUT]")
		}

		return GrepCommand, nil
	case string(OverviewCommand):
		// Overview requires an input path
		if len(args) < 3 {
			return "", errors.New("Not enough arguments\n\"overview\" command usage:\n" +
				ProgramName + " --overview [INPUT]")
		}

		return OverviewCommand, nil
	default:
		if len(commandName) >= 2 && commandName[:2] == "--" {
			return "", errors.New("Unknown flag\n" +
				"Type \"" + ProgramName + " --help\" for more information\n")
		} else {
			return "", errors.New("Invalid usage\n" +
				"Type \"" + ProgramName + " --help\" for more information\n")
		}

	}
}
