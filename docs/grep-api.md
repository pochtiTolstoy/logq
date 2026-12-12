# Grep API

The C API is implemented in [lq_grep.cpp](../src/cppengine/lq_grep.cpp). See [lq_grep.h](../src/cppengine/lq_grep.h) for the C declarations and [grep_cgo_calls.go](../src/cppengine/grep_cgo_calls.go) for the Go types and wrapper. The Go API shares the `FileStatus` type with `overview` in the `cppengine` package.

```go
func GrepCall(paths []string, patterns []string, options GrepOptions) (GrepResult, error)
```

## Input and matching rules

| Parameter | Contract |
|---|---|
| `paths` | Resolved paths to regular files, in the caller's order |
| `patterns` | A nonempty list of literal byte strings. A line matches if it contains any pattern, with case-sensitive matching |
| `Workers` | At least 1. The C++ engine selects sequential or parallel processing |
| `CountOnly` | Count all matching lines without storing their text |
| `MaxMatches` | A positive limit when returning text. Ignored in count-only mode, where it may be zero |

Go parses the CLI arguments, walks directories, and extracts archives. The engine opens the paths provided by Go. Paths are NUL-terminated in the C ABI, and Go rejects paths with embedded NUL bytes. Patterns and returned text have explicit byte lengths and may contain NUL bytes.

An empty pattern matches every existing line, including empty lines. Patterns must fit on one line and may not contain LF. UTF-8 input is searched as bytes, with no case folding or Unicode normalization.

Options and patterns are validated even when the path list is empty. An empty path list with valid options and patterns returns an empty result. Input files must remain unchanged until the call returns, since the engine may read ranges more than once. Callers must provide stable input to get consistent results.

## Engine execution

With `Workers=1`, the engine scans files sequentially in one pass. With `Workers>1`, it shares the task scheduler in `file_tasks.cpp` with `overview`. Files larger than 1 MiB are split into byte ranges. OpenMP distributes tasks with `schedule(dynamic, 1)`. A range processes each complete line that starts within its bounds.

Parallel count-only mode scans once and collects only counts. In text mode, the first pass counts lines and matches for each range. The engine uses those counts to assign quotas in file and range order. A second pass visits ranges with a positive quota to collect the requested text. Files are collected in input order, with parallel work across ranges within each file. Line numbers are computed by adding the number of lines in earlier ranges.

On a file error, the engine discards that file's results and leaves its match budget available for later files.

Grep uses literal substring matching through `std::string_view::find`.

## CLI

```sh
./build/logq --grep ERROR logs.tar.gz
./build/logq --grep -n 'ERROR|timeout' logs.tar.gz
./build/logq --grep -c ERROR logs.tar.gz
./build/logq --grep -n --max-matches 50 ERROR logs.tar.gz
```

Options precede the pattern and the input directory or archive. Use `--` before the pattern if either positional argument starts with `-`. Go splits the pattern at `|` into literal alternatives. Escaping a literal `|` in the CLI pattern is unsupported.

Without `--max-matches`, the CLI uses the maximum `uint64` value. If text is truncated, the CLI prints a warning and reports the full matching-line count. Set the worker count with `--workers N` or `--workers=N`. The default is `runtime.GOMAXPROCS(0)`. Use `--workers 1` for a sequential run.

## Results

`Files` contains one entry per input path, with `Files[i]` corresponding to `paths[i]`. `Lines` counts physical lines. `MatchingLines` counts each matching line once, regardless of how many patterns or occurrences match. Empty files have zero lines. A nonempty last line counts even without LF, and a final LF adds no extra line.

`Files[i].Matches` contains matches from `paths[i]`, sorted by `LineNumber`. Line numbers start at 1. `Text` contains the original line without the trailing LF. A CR from CRLF is preserved. Native text uses explicit byte lengths and does not require a NUL terminator. Duplicate patterns yield one result per matching line. Repeated paths are processed as separate inputs with separate file indices.

`MaxMatches` limits the number of lines returned as text across the request, in the same file and line order. The counts still cover all files. `Truncated` is true if some matching lines were omitted because of the limit. When the number of matching lines equals the limit, `Truncated` is false.

In count-only mode, all `Files[i].Matches` are empty and `Truncated` is false. Go uses `-n` to decide whether to print the line numbers returned by the engine. The `-c` flag sets `CountOnly=true`.

## Errors

The API uses the Go `FileStatus` type and the C enums `lq_file_status` and `lq_call_status`.

| Condition | Result |
|---|---|
| The engine cannot open or read a file | The file reports an error status, zero counts, and no matches |
| Processing a range fails | The engine discards the whole file's result and continues processing other files |
| One or more files fail | The call succeeds and Go returns a nil error. Check each file's status |
| The request is invalid or the call fails internally | The native result is empty and Go returns a non-nil error |

A zero worker count, an empty pattern list, LF in a pattern, and a zero text limit outside count-only mode are call errors. The C ABI catches C++ exceptions at the boundary.

## C ABI and memory ownership

```c
int32_t lq_grep(const lq_grep_request* request, lq_grep_result* result);
void lq_grep_free(lq_grep_result* result);
```

| C type | Purpose |
|---|---|
| `lq_pattern` | Pattern data and length in bytes |
| `lq_grep_request` | Paths, patterns, worker count, and options for collecting text |
| `lq_grep_file_stats` | Total line count, matching-line count, and file status |
| `lq_grep_match` | File index, line number, text pointer, and text length in bytes |
| `lq_grep_result` | Read-only result arrays with lengths, a truncation flag, and an internal ownership pointer |

`request` and `result` must be non-null. When `file_count` is positive, `paths` and each path pointer must be non-null. `pattern_count` must be positive, and `patterns` must be non-null. Pattern data must be non-null when its length is positive. `count_only` accepts 0 or 1, and `truncated` returns 0 or 1. On success, the array lengths match the lengths of the Go slices. Arrays of length zero may use null pointers.

The Go wrapper:

1. Allocates the path and pattern buffers with `C.CString` and pins the request and its arrays with `runtime.Pinner` for the duration of the call.
2. Zero-initializes the native result and calls `lq_grep` synchronously.
3. Copies successful results into Go values using their explicit array and text lengths.
4. Frees the native result with `lq_grep_free` and frees the C input buffers.

The caller owns the input buffers, and C++ uses them for the duration of the call. C++ owns result memory until `lq_grep_free` runs. Go must copy any result data it needs before freeing it.

Treat `internal` as an opaque ownership handle. Keep a single owning result structure and release its memory with `lq_grep_free`. The function accepts a null pointer or a zero-initialized result and clears every field after freeing. Call it after success or failure, and free a result before reusing its structure.

## Example

```text
api.log                     worker.log
1: INFO ready               1: timeout retry
2: ERROR timeout            2: INFO done
3: ERROR repeated ERROR
```

For `patterns = ["ERROR", "timeout"]` and `Workers=2 CountOnly=false MaxMatches=2`:

```text
Files[0] = {
	Lines: 3, MatchingLines: 2, Status: FileOK,
	Matches: [
		{LineNumber: 2, Text: "ERROR timeout"},
		{LineNumber: 3, Text: "ERROR repeated ERROR"},
	],
}
Files[1] = {Lines: 2, MatchingLines: 1, Status: FileOK, Matches: []}

Truncated = true
```

The second file still reports its full counts. In count-only mode, the same counts are returned, all match lists are empty, and `Truncated` is false.

## Acceptance criteria

- Sequential and parallel runs yield identical counts and lines.
- File order, absolute line numbers, and the global text limit are preserved.
- Tests cover range boundaries, file errors, and memory ownership.
- Both C and C++ can include the C header. The project builds and its tests pass.
- The Go CLI calls the engine through cgo.
