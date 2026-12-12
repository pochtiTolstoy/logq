# LogQ

A parallel CI log analyzer with a Go CLI and a C++ engine.

## Build

You need Make, Go 1.22 or later, and GCC 14 or later with C++23 and OpenMP support. Run the commands below from the repository root.

```sh
make
```

## Quick start

These commands use the sample archive included in the repository.

```sh
./build/logq --help
./build/logq --overview res/archive_cpp2.tar.gz --all
./build/logq --grep -n --max-matches 3 'ERROR|WARN' res/archive_cpp2.tar.gz
./build/logq --diagnose --config examples/diagnose/sample-archive.yaml res/archive_cpp2.tar.gz
```

## Analyze your logs

- `overview` reports file sizes, line counts, error counts, and warning counts.
- `grep` finds lines that contain literal substrings.
- `diagnose` applies YAML rules and includes matching log lines as evidence in the report.

All three commands accept a directory or a `.tar.gz` archive. Set the worker count with `--workers N` or `--workers=N`. The default comes from `GOMAXPROCS`. Use `--workers 1` for sequential processing.

The exit status is `0` for a completed run, `1` for a processing error, and `2` for invalid command-line arguments. Errors go to stderr. If some files fail to scan, the command still prints the partial report when available.

```sh
./build/logq --overview ./logs --all --workers=4
./build/logq --grep -n --workers 4 ERROR ./logs
./build/logq --diagnose --config ./profile.yaml --workers=4 --timings ./logs
```

Use paths relative to the input root in a diagnostic profile. See [sample-archive.yaml](examples/diagnose/sample-archive.yaml) for example sources, signals, and rules. The `--timings` option reports search time separately.

### Benchmark with Hyperfine

Replace `./logs` with the path to your log directory. Hyperfine reports the mean runtime of the full command with one and four workers.

```sh
hyperfine --warmup 2 --runs 10 --shell=none --output=pipe \
  './build/logq --overview ./logs --all --workers=1' \
  './build/logq --overview ./logs --all --workers=4'
```

For the original course experiments, see the Russian-language [report](report.pdf) and [presentation](presentation.pdf).

## Tests

The C++ tests require GoogleTest and `pkg-config`.

```sh
make test     # C++ and Go
make cpp-test # C++ only
```

## Debug the CLI

Build the debug binary and stop at Go's `main`. This example runs `--grep` on the sample archive.

```sh
make debug
gdb -ex 'break main.main' -ex run --args ./build/logq-debug \
  --grep -n ERROR res/archive_cpp2.tar.gz
```

## C++ demos and benchmarks

Run or debug sequential file analysis.

```sh
make overview-demo
make overview-demo OVERVIEW_FILE=/path/to/file.log
make overview-demo-debug
```

Analyze a byte range and debug range boundaries.

```sh
make overview-range-demo OVERVIEW_BEGIN=0 OVERVIEW_END=20
make overview-range-demo-debug OVERVIEW_BEGIN=0 OVERVIEW_END=20
```

Run or debug the C API demo.

```sh
make overview-api-demo
make overview-api-demo-debug
```

Run or debug the native grep demo.

```sh
make grep-demo
make grep-demo-debug
```

Benchmark `overview` across worker counts. The benchmark warms up and takes seven measurements per configuration.

```sh
make overview-bench BENCH_WORKERS=1,2,4,8 BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_WORKERS=2
```

Compare scalar candidate scanning with the default tokenizer.

```sh
make overview-bench BENCH_ANALYZER=candidates BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_ANALYZER=candidates BENCH_WORKERS=2
```

The `literal_matcher` prepares patterns once and supports matching substrings or whole ASCII tokens. `overview` passes `ERROR`, `WARN`, and `WARNING` as tokens. The default `BENCH_ANALYZER=tokens` selects the original tokenizer. Each benchmark run checks its results against that sequential reference. Speedup is relative to the selected analyzer with one worker.

Benchmark AVX2 on the same tokens.

```sh
make overview-bench BENCH_ANALYZER=simd BENCH_FILES="/path/to/logs/*.txt"
make overview-bench-debug BENCH_ANALYZER=simd BENCH_WORKERS=2 BENCH_FILES=res/cpp/simd.log
```

AVX2 finds candidate positions by checking the first bytes of the patterns in blocks of 32 bytes. Both backends use the same check for a complete match. The `simd` benchmark requires AVX2 support and returns `LQ_CALL_UNSUPPORTED` otherwise. The `overview` C API selects AVX2 on supported CPUs and falls back to scalar candidate scanning.

### Show debug output in a separate terminal

Run `tty` in a second terminal and keep it open.

```sh
tty
```

In the project terminal, replace `/dev/pts/7` with the path returned by `tty`.

```sh
make overview-api-demo-debug GDB='gdb -tui -ex "set inferior-tty /dev/pts/7"'
```

## Contributing

Track tasks in [Issues](https://github.com/pochtiTolstoy/logq/issues). Start each task on a branch based on the latest `main` in this fork.

```sh
git switch main
git pull --ff-only origin main
git switch -c docs/update-readme
```

1. Run `make` and `make test` before opening a pull request.
2. Open the PR against `main` in `pochtiTolstoy/logq`. Describe the change and how you tested it. If the PR resolves an issue, add `Closes #<number>` to the description.

When GitHub Actions is enabled in the fork, CI builds the project and runs the tests for pull requests and pushes to `main`.

Start commit titles with the affected area, for example `docs: update the quickstart`. Include the issue number when one exists. To require an issue number in your local commits, install the optional hook with `make hooks`.

## License

The project code is available under the [MIT License](LICENSE).
