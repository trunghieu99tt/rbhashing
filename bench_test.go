// Run all benchmarks:
//   go test -bench=. -benchmem -benchtime=5s ./...
//
// Compare with benchstat (install: go install golang.org/x/perf/cmd/benchstat@latest):
//   go test -bench=. -benchmem -benchtime=5s -count=6 ./... | tee results.txt
//   benchstat results.txt
//
// Measurements
//   BenchmarkInsert      — time to build a full table of n items (ns/op ÷ items/op = ns/item)
//   BenchmarkHitLookup   — time per successful lookup (sequential key access)
//   BenchmarkMissLookup  — time per unsuccessful lookup
//   BenchmarkDelete      — time to delete all n items from a full table
//   BenchmarkCacheMiss   — time per lookup with random key order (cache-cold pattern)
//
// Sub-benchmark naming: <impl>/<key type>/<n>
//   impl:     rb (Robin Hood table) | gomap (built-in map)
//   key type: int64 | string

package main

import (
	"fmt"
	"math/rand"
	"testing"
)

const benchLoadFactor = 0.75

var benchSizes = []int{4, 64, 1_024, 16_384, 262_144, 4_194_304}

// ---------------------------------------------------------------------------
// Hashers
// ---------------------------------------------------------------------------

// splitmix64 — bijective, high-quality integer hash.
func hashInt64(k int64) int64 {
	x := uint64(k) + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return int64(x ^ (x >> 31))
}

// FNV-1a string hash.
func hashString(k string) int64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(k); i++ {
		h ^= uint64(k[i])
		h *= 1099511628211
	}
	return int64(h)
}

// ---------------------------------------------------------------------------
// Sinks — prevent dead-code elimination of benchmark reads.
// ---------------------------------------------------------------------------

var (
	sinkBool  bool
	sinkInt64 int64
)

// ---------------------------------------------------------------------------
// Key generators
// ---------------------------------------------------------------------------

func genInt64Keys(n int) []int64 {
	keys := make([]int64, n)
	for i := range keys {
		keys[i] = int64(i)
	}
	return keys
}

// Fixed-width 16-char decimal strings, e.g. "0000000000000042".
func genStringKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("%016d", i)
	}
	return keys
}

// genMissInt64Keys returns n keys guaranteed absent from a table built with
// genInt64Keys(n): values start at 2*n to avoid any overlap.
func genMissInt64Keys(n int) []int64 {
	keys := make([]int64, n)
	base := int64(n) * 2
	for i := range keys {
		keys[i] = base + int64(i)
	}
	return keys
}

// genMissStringKeys returns n strings absent from genStringKeys(n) by using
// a distinct prefix.
func genMissStringKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("miss-%016d", i)
	}
	return keys
}

// ---------------------------------------------------------------------------
// Table builders (setup helpers — not timed)
// ---------------------------------------------------------------------------

func buildRBInt64(n int) (*table[int64, int64], []int64) {
	keys := genInt64Keys(n)
	t := newTable[int64, int64](int64(n), benchLoadFactor, hashInt64)
	for _, k := range keys {
		t.Insert(k, k)
	}
	return t, keys
}

func buildGoMapInt64(n int) (map[int64]int64, []int64) {
	keys := genInt64Keys(n)
	m := make(map[int64]int64, n)
	for _, k := range keys {
		m[k] = k
	}
	return m, keys
}

func buildRBString(n int) (*table[string, int64], []string) {
	keys := genStringKeys(n)
	t := newTable[string, int64](int64(n), benchLoadFactor, hashString)
	for _, k := range keys {
		t.Insert(k, int64(len(k)))
	}
	return t, keys
}

func buildGoMapString(n int) (map[string]int64, []string) {
	keys := genStringKeys(n)
	m := make(map[string]int64, n)
	for _, k := range keys {
		m[k] = int64(len(k))
	}
	return m, keys
}

// ---------------------------------------------------------------------------
// BenchmarkInsert — build a fresh table of n items from scratch each iteration.
// ns/op ÷ items/op = ns per inserted item.
// ---------------------------------------------------------------------------

func BenchmarkInsert(b *testing.B) {
	for _, n := range benchSizes {
		n := n

		b.Run(fmt.Sprintf("rb/int64/%d", n), func(b *testing.B) {
			keys := genInt64Keys(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				t := newTable[int64, int64](int64(n), benchLoadFactor, hashInt64)
				for _, k := range keys {
					t.Insert(k, k)
				}
			}
			b.ReportMetric(float64(n), "items/op")
		})

		b.Run(fmt.Sprintf("gomap/int64/%d", n), func(b *testing.B) {
			keys := genInt64Keys(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m := make(map[int64]int64, n)
				for _, k := range keys {
					m[k] = k
				}
			}
			b.ReportMetric(float64(n), "items/op")
		})

		b.Run(fmt.Sprintf("rb/string/%d", n), func(b *testing.B) {
			keys := genStringKeys(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				t := newTable[string, int64](int64(n), benchLoadFactor, hashString)
				for _, k := range keys {
					t.Insert(k, int64(len(k)))
				}
			}
			b.ReportMetric(float64(n), "items/op")
		})

		b.Run(fmt.Sprintf("gomap/string/%d", n), func(b *testing.B) {
			keys := genStringKeys(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m := make(map[string]int64, n)
				for _, k := range keys {
					m[k] = int64(len(k))
				}
			}
			b.ReportMetric(float64(n), "items/op")
		})
	}
}

// ---------------------------------------------------------------------------
// BenchmarkHitLookup — single successful lookup per b.N iteration.
// Keys accessed in sequential order (cache-warm for the keys array).
// ---------------------------------------------------------------------------

func BenchmarkHitLookup(b *testing.B) {
	for _, n := range benchSizes {
		n := n

		b.Run(fmt.Sprintf("rb/int64/%d", n), func(b *testing.B) {
			t, keys := buildRBInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, v := t.Get(keys[i%n])
				sinkInt64 = v
			}
		})

		b.Run(fmt.Sprintf("gomap/int64/%d", n), func(b *testing.B) {
			m, keys := buildGoMapInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				sinkInt64 = m[keys[i%n]]
			}
		})

		b.Run(fmt.Sprintf("rb/string/%d", n), func(b *testing.B) {
			t, keys := buildRBString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, v := t.Get(keys[i%n])
				sinkInt64 = v
			}
		})

		b.Run(fmt.Sprintf("gomap/string/%d", n), func(b *testing.B) {
			m, keys := buildGoMapString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				sinkInt64 = m[keys[i%n]]
			}
		})
	}
}

// ---------------------------------------------------------------------------
// BenchmarkMissLookup — single unsuccessful lookup per b.N iteration.
// Miss keys are outside the range of keys stored in the table.
// ---------------------------------------------------------------------------

func BenchmarkMissLookup(b *testing.B) {
	for _, n := range benchSizes {
		n := n
		missInt64 := genMissInt64Keys(n)
		missStr := genMissStringKeys(n)

		b.Run(fmt.Sprintf("rb/int64/%d", n), func(b *testing.B) {
			t, _ := buildRBInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ok, _ := t.Get(missInt64[i%n])
				sinkBool = ok
			}
		})

		b.Run(fmt.Sprintf("gomap/int64/%d", n), func(b *testing.B) {
			m, _ := buildGoMapInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, ok := m[missInt64[i%n]]
				sinkBool = ok
			}
		})

		b.Run(fmt.Sprintf("rb/string/%d", n), func(b *testing.B) {
			t, _ := buildRBString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ok, _ := t.Get(missStr[i%n])
				sinkBool = ok
			}
		})

		b.Run(fmt.Sprintf("gomap/string/%d", n), func(b *testing.B) {
			m, _ := buildGoMapString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, ok := m[missStr[i%n]]
				sinkBool = ok
			}
		})
	}
}

// ---------------------------------------------------------------------------
// BenchmarkDelete — one delete+re-insert cycle per b.N iteration (no
// stop/start overhead). Keys rotate through all n slots so every delete
// exercises backward-shifting. The table stays at constant occupancy.
//
// ns/op ≈ delete + insert for one key. To isolate pure delete cost:
//   delete_ns = BenchmarkDelete_ns_per_op − BenchmarkInsert_ns_per_op/items_per_op
// ---------------------------------------------------------------------------

func BenchmarkDelete(b *testing.B) {
	for _, n := range benchSizes {
		n := n

		b.Run(fmt.Sprintf("rb/int64/%d", n), func(b *testing.B) {
			keys := genInt64Keys(n)
			t, _ := buildRBInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				k := keys[i%n]
				t.Delete(k)
				t.Insert(k, k)
			}
		})

		b.Run(fmt.Sprintf("gomap/int64/%d", n), func(b *testing.B) {
			keys := genInt64Keys(n)
			m, _ := buildGoMapInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				k := keys[i%n]
				delete(m, k)
				m[k] = k
			}
		})

		b.Run(fmt.Sprintf("rb/string/%d", n), func(b *testing.B) {
			keys := genStringKeys(n)
			t, _ := buildRBString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				k := keys[i%n]
				t.Delete(k)
				t.Insert(k, int64(len(k)))
			}
		})

		b.Run(fmt.Sprintf("gomap/string/%d", n), func(b *testing.B) {
			keys := genStringKeys(n)
			m, _ := buildGoMapString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				k := keys[i%n]
				delete(m, k)
				m[k] = int64(len(k))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// BenchmarkCacheMiss — single lookup per b.N iteration with keys accessed in
// a pre-shuffled random order. For large n the table exceeds L2/L3 cache
// capacity, so nearly every lookup incurs a cache miss. The same permutation
// is reused across iterations so the shuffle itself is not timed.
// ---------------------------------------------------------------------------

func BenchmarkCacheMiss(b *testing.B) {
	for _, n := range benchSizes {
		n := n
		perm := rand.Perm(n) // fixed random permutation, computed once

		b.Run(fmt.Sprintf("rb/int64/%d", n), func(b *testing.B) {
			t, keys := buildRBInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, v := t.Get(keys[perm[i%n]])
				sinkInt64 = v
			}
		})

		b.Run(fmt.Sprintf("gomap/int64/%d", n), func(b *testing.B) {
			m, keys := buildGoMapInt64(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				sinkInt64 = m[keys[perm[i%n]]]
			}
		})

		b.Run(fmt.Sprintf("rb/string/%d", n), func(b *testing.B) {
			t, keys := buildRBString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, v := t.Get(keys[perm[i%n]])
				sinkInt64 = v
			}
		})

		b.Run(fmt.Sprintf("gomap/string/%d", n), func(b *testing.B) {
			m, keys := buildGoMapString(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				sinkInt64 = m[keys[perm[i%n]]]
			}
		})
	}
}
