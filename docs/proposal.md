# LogQ: Parallel log analysis

> **Historical proposal.** This draft predates the implementation. Its commands, APIs, and timings illustrate the original plan. The PoC and topic decision were tracked in issues #6 and #7 of the team repository.
>
> Original document in Russian: [proposal-original.pdf](proposal-original.pdf).

## Idea

`logq` is a Linux CLI that searches and summarizes a directory of logs across CPU cores. Point it at a downloaded pipeline artifact to identify the files with errors and investigate what failed.

**Problem.** A failed pipeline can produce hundreds of logs, including small step logs and several files measured in gigabytes. Investigation often starts with `grep -r`, `zcat | grep`, and `sort | uniq -c`. When a single file dominates the input, a single-threaded search leaves the other cores idle.

**Proposed solution.** Use one tool to walk directories and archives, split large files, scan them in parallel, and surface the files worth opening first.

## Example scenarios

These examples illustrate the proposal. Their timings are illustrative.

**1. Overview of an archive**

```text
$ logq build-4812.tar.gz --overview
scanned 137 files, 6.4 GB in 3.1 s (8 threads, 2.1 GB/s)

FILE                           SIZE    LINES   ERROR   WARN   FIRST     LAST
integration-tests/runner.log   3.9 GB  41.2M     312   1840   10:02:11  11:47:30
services/payments.log          1.6 GB  17.0M      57    902   10:01:58  11:47:29
services/gateway.log.gz        410 MB   5.3M       9     44   10:01:58  11:47:30
build/compile.log               12 MB   140K       0      3   09:58:40  10:01:50
... 133 more files without errors (--all to show)
```

Files with the most suspicious log activity appear first.

**2. Parallel search across a directory**

```text
$ logq ./build-4812/ --grep 'Exception|timeout' -C 1 --since 11:30
services/payments.log
  17: 11:42:07 WARN retrying charge id=8812
  18: 11:42:09 ERROR TimeoutException: db pool exhausted after 30000 ms
  19: 11:42:09 INFO circuit breaker -> OPEN

integration-tests/runner.log
  2210931: 11:42:10 ERROR test_checkout_flow FAILED: upstream timeout

2 files, 58 matches, 1.2 s
```

**3. Most frequent errors**

```text
$ logq ./build-4812/ --level ERROR --group-by message --top 5
COUNT  MESSAGE
  201  TimeoutException: db pool exhausted after <N> ms
   88  test_* FAILED: upstream timeout
   41  connection reset by peer
   23  OutOfMemoryError in worker-<N>
   12  retry budget exceeded
```

**4. Comparison with existing tools**

```sh
hyperfine 'grep -rc ERROR ./build-4812/' 'logq ./build-4812/ --grep ERROR --count -j 8'
```

## Why the work can run in parallel

Scanning bytes, matching regular expressions, parsing fields, and counting results are CPU work that can be split among cores. The proposed design uses parallel computation alongside asynchronous input handling.

**Two levels of parallelism**

- **Across files.** Process different files concurrently.
- **Within a file.** Map a large file with `mmap` and divide it into chunks of 16 to 64 MB. Move the chunk boundaries to the nearest newline and scan different chunks on different threads.

**Load balancing.** A directory might contain a hundred files of 10 KB each and a single 4 GB file. With one file per task, most workers finish their small files quickly while one continues scanning the largest file. The proposed scheduler uses a shared set of file and byte-range tasks with work stealing.

**Aggregation.** Each thread keeps its own counters and hash tables. A final merge combines them after scanning.

**Output order.** Search results follow the original order even when tasks finish at different times. Each chunk buffers its own matches, and the engine emits them in chunk order.

**Limitations to investigate**

- Literal substring scanning may reach memory bandwidth limits at around four to six threads. A more expensive regular expression might scale further.
- Decompression of one `.gz` file is sequential in the proposed design. Different compressed files can be decompressed concurrently.
- Reads with a cold page cache can be limited by disk throughput. With a warm cache, computation can become the bottleneck.

## Architecture

Go handles the CLI and input preparation. The C++ engine handles parallel scanning. The two parts communicate through cgo.

![LogQ architecture showing the Go wrapper and C++ engine](architecture.png)

Go passes a batch of files in one call. This lets C++ distribute chunks across threads and amortizes the estimated cgo overhead of about 100 ns per call.

### Proposed Go and C++ interface

Both components depend on the result format and function signatures, so the original plan called for settling them first.

```c
// logq_engine.h defines the interface between Go and C++
typedef struct {
    const char* pattern;        // Literal substring or regular expression
    int          is_regex;
    int64_t      since_ts;      // 0 disables the lower time bound
    int64_t      until_ts;
    int          context_lines; // -C N
    int          threads;       // 0 selects all cores
} lq_query;

typedef struct lq_result lq_result; // Matches and per-file counts

// Map and split regular files in the engine
lq_result* lq_scan_files(const char** paths, int n, const lq_query* q);
// Scan data already decompressed by Go
lq_result* lq_scan_buffer(const char* name, const char* data, size_t len,
                          const lq_query* q);
void       lq_result_free(lq_result* r);
```

On the Go side:

```go
res := C.lq_scan_files(cPaths, C.int(len(paths)), &q)
defer C.lq_result_free(res)
printOverview(res) // Sort files by error count and print the overview
```

### Components

| Area | Go wrapper | C++ engine |
|---|---|---|
| Input | Directory traversal with goroutines, binary file detection, and support for `.gz`, `.tar.gz`, and `.zip` | Map regular files with `mmap` and split them at line boundaries |
| Parallelism | Decompress different archives and `.gz` files in parallel with goroutines | Thread pool, shared tasks, and work stealing |
| Query | Parse CLI options such as `--grep`, `--since`, and `--group-by` | Filter by substring, regular expression, or time range, count log levels, group results, and compute top-N summaries |
| Output | Ranked `--overview` results, tables, JSON, and color | Ordered matches and `-C N` context across chunk boundaries |
| Optional extensions | A `--follow` mode like `tail -f` and a pure Go scanner | SIMD search and sharded hash tables for grouping |

A pure Go scanner would also make it possible to measure how goroutines and C++ threads scale on the same workload.

## Proposed scope

Initial implementation:

- A shared Go and C++ interface and result format.
- Single-threaded C++ scanning with `mmap`, substring matching, and ERROR/WARN counts.
- Chunking, a thread pool, and a shared task scheduler in C++.
- Directory traversal, CLI parsing, cgo calls, and per-file output in Go.
- A Go `--overview` mode that sorts files by error count.
- Ordered output and `--group-by` in C++.
- A fixture generator that produces many small logs and a few large ones.
- Benchmarks and charts.

If time permits: `.gz` and `.tar.gz` input, `-C N` context, `--since/--until` filtering through a binary search on timestamps, a combined timeline, and `--follow`.

## Course requirements

| Requirement | Proposed approach |
|---|---|
| Describe the problem, inputs, outputs, and algorithm | Accept a directory or archive and a query. Return matches, counts, and summaries |
| Sequential version | Run the engine with `threads = 1` |
| Parallel version | Use a thread pool, split large files, and distribute work with work stealing |
| Correctness | Compare sequential and parallel output, then check counts against `grep -c` |
| Effect of input size and thread count | Measure several input sizes and run with 1, 2, 4, 8, and more threads |
| Speedup and efficiency | `Speedup = T_seq / T_par`, `Efficiency = Speedup / P` |
| Analysis and bottlenecks | Examine memory bandwidth, CPU work, Amdahl's law, load balancing, and the page cache |

## Planned experiments

1. Measure runtime and speedup with 1, 2, 4, 8, and more threads, then compare the results with Amdahl's law.
2. On inputs with uneven file sizes, compare one task per file, files plus ranges, and the same ranges with work stealing.
3. Compare memory-bound substring search with a more CPU-intensive regular expression.
4. For `--group-by`, compare thread-local hash tables with a shared table protected by a mutex.
5. Compare cold and warm page caches (`echo 3 > /proc/sys/vm/drop_caches` in the original benchmark plan).
6. Benchmark against `grep -r`, `rg`, and `awk` on the same data with `hyperfine`.
7. Optionally test CPU affinity with `taskset` and measure cache misses and thread migrations with `perf stat`.

## Open questions for the PoC

- **Scaling on our hardware.** On a four-core laptop, the proposal estimated a ceiling of around 3 to 3.5 times speedup for memory scanning, with limited gains from hyper-threading.
- **Page cache capacity.** If the inputs exceed available RAM, disk throughput may dominate and leave speedup close to one.
- **Substring search plateau.** If simple matching saturates early, measure more CPU-intensive operations such as regular expressions, parsing, and grouping.
- **Benchmark hardware.** Decide whether a faster machine is needed alongside the laptop.

## Team and roles

The original draft left the assignment of roles for the kickoff meeting.
