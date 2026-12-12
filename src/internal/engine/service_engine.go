package engine

func HandleHelp() string {
	return `LogQ analyzes CI logs in parallel.

Usage:
  logq --overview INPUT [--all] [--workers N]
  logq --grep [-n] [-c] [--max-matches N] [--workers N] [--] PATTERN INPUT
  logq --diagnose --config PROFILE.yaml [--workers N] [--timings] INPUT
  logq --help

INPUT is a directory (scanned recursively) or a .tar.gz archive.

Overview:
  Show file sizes, line counts and counts of lines with ERROR, WARN or WARNING.
  --all             Show all files. By default, show the first five.

Grep:
  Search for case-sensitive literal substrings. Use 'ERROR|WARN' to match either.
  Put options before PATTERN and INPUT. Use -- before a literal starting with -.
  -n                Show line numbers for matches.
  -c                Count matching lines per file.
  --max-matches N   Limit output to N matching lines across all files (N >= 1).
                    By default, show all matches. Counts always include omitted
                    matches. The limit is ignored with -c.

Diagnose:
  Apply a YAML profile and show matching rules with evidence from the logs.
  --config FILE     Path to the YAML profile (required).
  --timings         Show search time in milliseconds, excluding input preparation.

Workers:
  --workers N       Request a positive number of workers in any analysis command.
                    Both --workers N and --workers=N are accepted.
                    Defaults to GOMAXPROCS. Use --workers 1 for sequential analysis.

Examples:
  logq --overview ./logs --all --workers=4
  logq --grep -n --max-matches 10 --workers 4 'ERROR|WARN' logs.tar.gz
  logq --diagnose --config profile.yaml --workers 4 --timings ./logs`
}
