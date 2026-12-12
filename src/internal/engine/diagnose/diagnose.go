package diagnose

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"logq/src/cppengine"
	"logq/src/internal/archive"
)

const usage = "logq --diagnose --config PROFILE.yaml [--workers N] [--timings] INPUT"
const candidateLimit = 128

var ErrUsage = errors.New("usage")

type evidence struct {
	path string
	cppengine.Match
}

func Run(args []string) (output string, err error) {
	flags := flag.NewFlagSet("diagnose", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	config := flags.String("config", "", "diagnostic profile")
	workers := flags.Uint("workers", uint(runtime.GOMAXPROCS(0)), "number of scan workers")
	timings := flags.Bool("timings", false, "show time spent calling the search engine")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return usage + "\n", nil
		}
		return "", fmt.Errorf("%w: %w", ErrUsage, err)
	}
	if *config == "" || flags.NArg() != 1 || *workers == 0 || *workers > math.MaxUint32 {
		return "", fmt.Errorf("%w: %s", ErrUsage, usage)
	}

	p, err := loadProfile(*config)
	if err != nil {
		return "", fmt.Errorf("reading profile: %w", err)
	}
	input, err := archive.OpenInput(flags.Arg(0))
	if err != nil {
		return "", fmt.Errorf("opening input: %w", err)
	}
	defer func() {
		if closeErr := input.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("cleaning up input: %w", closeErr))
		}
	}()

	files := make(map[string]string, len(input.Files))
	for _, path := range input.Files {
		relative, err := filepath.Rel(input.Root, path)
		if err != nil {
			return "", err
		}
		files[filepath.ToSlash(relative)] = path
	}

	out, scanTime, err := diagnose(p, files, uint32(*workers))
	if err == nil && *timings {
		out += fmt.Sprintf("Search time: %.3f ms (workers requested: %d)\n", float64(scanTime)/float64(time.Millisecond), *workers)
	}
	return out, err
}

func diagnose(p profile, files map[string]string, workers uint32) (string, time.Duration, error) {
	var out strings.Builder
	fmt.Fprintf(&out, "Profile: %s\n", p.Name)
	missing := make(map[string]bool)
	var scanTime time.Duration

	scan := func(name string) (evidence, error) {
		s := p.Signals[name]
		path := p.Sources[s.Source]
		file, ok := files[path]
		if !ok {
			if !missing[path] {
				fmt.Fprintf(&out, "Missing source: %s\n", path)
				missing[path] = true
			}
			return evidence{}, nil
		}
		start := time.Now()
		match, incomplete, err := findSignal(file, s.ContainsAll, workers)
		scanTime += time.Since(start)
		if err != nil {
			return evidence{}, fmt.Errorf("signal %s in %s: %w", name, path, err)
		}
		if incomplete {
			fmt.Fprintf(&out, "Incomplete scan: %s (%s, candidate limit reached)\n", path, name)
		}
		return evidence{path, match}, nil
	}

	matched := false
	for _, r := range p.Rules {
		var lines []evidence
		for _, name := range r.Require {
			e, err := scan(name)
			if err != nil {
				return "", scanTime, err
			}
			if e.LineNumber == 0 {
				break
			}
			lines = append(lines, e)
		}
		if len(lines) != len(r.Require) {
			continue
		}
		for _, name := range r.Supporting {
			e, err := scan(name)
			if err != nil {
				return "", scanTime, err
			}
			if e.LineNumber > 0 {
				lines = append(lines, e)
			}
		}
		matched = true
		fmt.Fprintf(&out, "\nFinding: %s\nStage: %s\nFailure: %s\n", r.ID, r.Stage, r.Summary)
		for _, e := range lines {
			fmt.Fprintf(&out, "  %s:%d  %s\n", e.path, e.LineNumber, preview(e.Text))
		}
	}
	if !matched {
		fmt.Fprintln(&out, "Failure: undetermined")
	}
	fmt.Fprintln(&out, "Patch attribution: undetermined")
	return out.String(), scanTime, nil
}

func preview(text string) string {
	const maxLength = 220
	text = strings.TrimSuffix(text, "\r")
	for i := range text {
		if i >= maxLength {
			return text[:i] + "..."
		}
	}
	return text
}

func findSignal(path string, literals []string, workers uint32) (cppengine.Match, bool, error) {
	// Search for one required literal first to keep the candidate list small
	anchor := literals[0]
	for _, literal := range literals[1:] {
		if len(literal) > len(anchor) {
			anchor = literal
		}
	}
	result, err := cppengine.GrepCall([]string{path}, []string{anchor}, cppengine.GrepOptions{
		Workers:    workers,
		MaxMatches: candidateLimit,
	})
	if err != nil {
		return cppengine.Match{}, false, err
	}
	file := result.Files[0]
	if file.Status != cppengine.FileOK {
		return cppengine.Match{}, false, fmt.Errorf("could not scan source (file status %d)", file.Status)
	}
	for _, match := range file.Matches {
		matches := true
		for _, literal := range literals {
			if !strings.Contains(match.Text, literal) {
				matches = false
				break
			}
		}
		if matches {
			return match, false, nil
		}
	}
	return cppengine.Match{}, result.Truncated, nil
}
