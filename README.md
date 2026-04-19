# rbhashing

A generic **Robin Hood** open-addressing hash table in Go. Each slot stores a distance-from-ideal-bucket (`dib`); lookups walk the probe sequence with bounded steps, and inserts evict entries with smaller `dib` (classic Robin Hood). Table capacity is a **power of two**, and the bucket index is `hash & (size-1)`.

The repo includes a full test suite and benchmarks that compare this table to the built-in `map` (`bench_test.go`).

## Requirements

- [Go](https://go.dev/dl/) 1.25 or newer (`go.mod`).

## API

You pass a capacity **hint**, a **load factor**, and a function `func(key K) int64` that hashes keys. The implementation rounds the number of slots up to the nearest power of two so the load factor is honored.

```go
t := newTable[string, int](100, 0.75, func(k string) int64 {
	return myHashAsInt64(k)
})
t.Insert("a", 1)
ok, v := t.Get("a")
t.Delete("a")
t.Clear()
```

Supported operations: `Insert`, `Get`, `Delete`, `Clear`.

Benchmarks use **splitmix64** for `int64` keys and **FNV-1a** for `string` keys (see `bench_test.go`).

## Tests

```bash
go test ./...
```

## Benchmarks

```bash
go test -bench=. -benchmem -benchtime=5s ./...
```

Sub-benchmark names look like `rb/int64/<n>` or `gomap/string/<n>`: Robin Hood table vs `map`, with sizes from `benchSizes` (4 through 4_194_304 keys).

Compare multiple runs with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat):

```bash
go install golang.org/x/perf/cmd/benchstat@latest
go test -bench=. -benchmem -benchtime=5s -count=6 ./... | tee results.txt
benchstat results.txt
```

Optional HTML line charts from the same output:

```bash
python3 tools/plot_bench_html.py results.txt bench_charts.html
```

## Layout

| File                       | Purpose                                     |
| -------------------------- | ------------------------------------------- |
| `table.go`                 | `table[K,V]`, grow/rehash, probes           |
| `entry.go`                 | `entry[K,V]` (`dib`, key, value)            |
| `utils.go`                 | `NearestPowerOfTwo`, helpers                |
| `table_test.go`            | Unit and property tests                     |
| `bench_test.go`            | Benchmarks vs `map`                         |
| `tools/plot_bench_html.py` | Build `bench_charts.html` from bench output |

`main.go` is a placeholder; import the package from tests or your own `main` if you split the module later.

## Benchmark Results

Charts below are line plots of **mean time** over **6** benchmark runs (`go test -bench=. -benchmem -benchtime=5s -count=6 ./...`), same data as `results.txt` / `bench_charts.html`. **rb** is this Robin Hood table; **gomap** is Go’s built-in `map`. The Y-axis is logarithmic. Table sizes on the X-axis are **4, 64, 1,024, 16,384, 262,144,** and **4,194,304** keys.

- **Insert:** nanoseconds **per inserted key** (batch build: `ns/op ÷ items/op` for each run, then mean).
- **HitLookup, MissLookup, Delete, CacheMiss:** nanoseconds **per operation**.

### Insert

| int64 keys                                            | string keys                                             |
| ----------------------------------------------------- | ------------------------------------------------------- |
| ![Insert — int64 keys](images/insert_int64_chart.png) | ![Insert — string keys](images/insert_string_chart.png) |

### HitLookup (successful `Get`)

| int64 keys                                                  | string keys                                                   |
| ----------------------------------------------------------- | ------------------------------------------------------------- |
| ![HitLookup — int64 keys](images/hitlookup_int64_chart.png) | ![HitLookup — string keys](images/hitlookup_string_chart.png) |

### MissLookup (absent key)

| int64 keys                                                    | string keys                                                     |
| ------------------------------------------------------------- | --------------------------------------------------------------- |
| ![MissLookup — int64 keys](images/misslookup_int64_chart.png) | ![MissLookup — string keys](images/misslookup_string_chart.png) |

### Delete (`Delete` + re-insert to keep occupancy stable; see `bench_test.go`)

| int64 keys                                            | string keys                                             |
| ----------------------------------------------------- | ------------------------------------------------------- |
| ![Delete — int64 keys](images/delete_int64_chart.png) | ![Delete — string keys](images/delete_string_chart.png) |

### CacheMiss (successful `Get` in random key order; stresses cache behavior)

| int64 keys                                                  | string keys                                                   |
| ----------------------------------------------------------- | ------------------------------------------------------------- |
| ![CacheMiss — int64 keys](images/cachemiss_int64_chart.png) | ![CacheMiss — string keys](images/cachemiss_string_chart.png) |
