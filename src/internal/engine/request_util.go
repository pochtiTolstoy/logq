package engine

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

/*
--------
	call for checking flags
	for overview op
--------
	important rule: first 2 args from source cmd args slice
	should be thrown away
--------
*/

type OverviewRequest struct {
	ArchiveName string
	AllOption   bool
	Workers     uint32
}

const (
	MaxArgsOverviewAmount = 10
)

const (
	AllFlag = "--all"
)

func WorkerCount(requested uint32) uint32 {
	if requested != 0 {
		return requested
	}
	return uint32(runtime.GOMAXPROCS(0))
}

func parseWorkersFlag(args []string, index int) (uint32, int, error) {
	flag, value, inline := strings.Cut(args[index], "=")
	if flag != "--workers" {
		return 0, index, nil
	}

	next := index + 1
	if !inline {
		if next == len(args) {
			return 0, index, errors.New("--workers requires a value")
		}
		value = args[next]
		next++
	}
	workers, err := strconv.ParseUint(value, 10, 32)
	if err != nil || workers == 0 {
		return 0, index, fmt.Errorf("--workers must be an integer between 1 and 4294967295, got %q", value)
	}
	return uint32(workers), next, nil
}

func PrepareRequestForOverview(args []string) (*OverviewRequest, error) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return nil, errors.New("Overview requires INPUT before options")
	}
	var req OverviewRequest
	req.ArchiveName = args[0]

	if len(args) > MaxArgsOverviewAmount {
		return nil, fmt.Errorf("Too many arguments, you can add at most %d args\n", MaxArgsOverviewAmount)
	}

	for i := 1; i < len(args); {
		workers, next, err := parseWorkersFlag(args, i)
		if err != nil {
			return nil, err
		}
		if workers != 0 {
			req.Workers = workers
			i = next
			continue
		}
		if err := processOverviewFlag(&req, args[i]); err != nil {
			return nil, err
		}
		i++
	}

	return &req, nil
}

func processOverviewFlag(req *OverviewRequest, s string) error {
	switch s {
	case AllFlag:
		if req.AllOption {
			return errors.New("flag \"--all\" passed more than once\n")
		}
		req.AllOption = true
		return nil
	default:
		return fmt.Errorf("Unknown flag: %s\n"+
			"Type \"logq --help\" for more information\n", s)
	}
}

/*
---------
	call for checking flags
	for grep op
---------
	important rule: first 2 args from source cmd args slice
	should be thrown away
---------
example
./build/logq --grep ERROR logs.tar.gz
./build/logq --grep -n ERROR logs.tar.gz
./build/logq --grep -c ERROR logs.tar.gz
./build/logq --grep -n --max-matches 50 ERROR logs.tar.gz
*/

type GrepRequest struct {
	ArchiveNamePrepared bool
	ArchiveName         string
	PatternPrepared     bool
	PatternStrings      []string
	CountOnlyFlag       bool // -c
	LineNumFlag         bool // -n prints line numbers
	MaxMatchesPrepared  bool
	MaxMatchesFlag      int // --max-matches limits the number of matching lines printed
	Workers             uint32
}

const (
	MaxArgsGrepAmount = 10
)

const (
	PatternArgForMap = "match"
	ArchiveArgForMap = "archive_name"
	CntFlag          = "-c"
	NFlag            = "-n"
	MaxMatchesFlag   = "--max-matches"
)

func PrepareRequestForGrep(args []string) (*GrepRequest, error) {
	var req GrepRequest
	currArgI := 0
	var err error

	if len(args) > MaxArgsGrepAmount {
		return nil, fmt.Errorf("Too many arguments, you can add at most %d args\n", MaxArgsGrepAmount)
	}

	//map for tracking args in slice
	trackingMap := make(map[string]int, 2)

	for currArgI < len(args) {
		currArgI, err = processGrepArg(&req, args, currArgI, trackingMap)
		if err != nil {
			return nil, fmt.Errorf("Error while preparing request for grep: %w", err)
		}
	}

	if !req.PatternPrepared {
		return nil, errors.New("Grep pattern is required")
	}
	if !req.ArchiveNamePrepared {
		return nil, errors.New("Input path is required")
	}
	if trackingMap[PatternArgForMap] != len(args)-2 || trackingMap[ArchiveArgForMap] != len(args)-1 {
		return nil, errors.New("Pattern and input path must be last arguments")
	}
	if req.MaxMatchesPrepared && req.MaxMatchesFlag == 0 && !req.CountOnlyFlag {
		return nil, errors.New("Argument for \"--max-matches\" must be positive without -c")
	}

	return &req, nil
}

/*
processing args
it takes args slice, current index in args
processes flag and take argument for flag in source slice
return new index after processing
*/
func processGrepArg(req *GrepRequest, args []string, currI int, trackingMap map[string]int) (int, error) {
	if len(args) <= currI {
		return 0, errors.New("You can't pass index which is more than slice len")
	}
	workers, next, err := parseWorkersFlag(args, currI)
	if err != nil {
		return 0, err
	}
	if workers != 0 {
		req.Workers = workers
		return next, nil
	}

	switch args[currI] {
	case CntFlag:
		if req.CountOnlyFlag {
			return 0, errors.New("flag \"-c\" passed more than once\n")
		}
		req.CountOnlyFlag = true
		return currI + 1, nil
	case NFlag:
		if req.LineNumFlag {
			return 0, errors.New("flag \"-n\" passed more than once\n")
		}
		req.LineNumFlag = true
		return currI + 1, nil
	case MaxMatchesFlag:
		if req.MaxMatchesPrepared {
			return 0, errors.New("flag \"--max-matches\" passed more than once\n")
		}
		req.MaxMatchesPrepared = true
		currI++

		if len(args) <= currI {
			return 0, errors.New("Not enough arguments for \"--max-matches\" flag")
		}

		num, err := strconv.Atoi(args[currI])
		if err != nil {
			return 0, fmt.Errorf("Error while parsing arg: %w", err)
		}
		if num < 0 {
			return 0, errors.New("Argument for \"--max-matches\" can't be negative num")
		}
		req.MaxMatchesFlag = num

		return currI + 1, nil
	default:
		if req.ArchiveNamePrepared {
			return 0, errors.New("Input path must be last argument")
		}
		if req.PatternPrepared {
			trackingMap[ArchiveArgForMap] = currI
			req.ArchiveNamePrepared = true
			req.ArchiveName = args[currI]
			return currI + 1, nil
		}

		//processing pattern
		req.PatternPrepared = true
		req.PatternStrings = processGrepPattern(args[currI])
		trackingMap[PatternArgForMap] = currI

		return currI + 1, nil
	}
}

func processGrepPattern(pattern string) []string {
	return strings.Split(pattern, "|")
}
