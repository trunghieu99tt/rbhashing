package main

import (
	"fmt"
	"math/rand"
	"testing"
)

func newInt64Table(hint int) *table[int64, int64] {
	return newTable[int64, int64](int64(hint), 0.75, hashInt64)
}

func newStringTable(hint int) *table[string, int64] {
	return newTable[string, int64](int64(hint), 0.75, hashString)
}

func checkInvariants(t *testing.T, tab *table[int64, int64]) {
	t.Helper()
	entries := tab.entries
	n := len(entries) - 1

	if entries[n].dib != 0 {
		t.Errorf("sentinel.dib=%d, want 0", entries[n].dib)
	}

	count := int64(0)
	for i := 0; i < n; i++ {
		if !entries[i].IsEmpty() {
			count++
		}
	}
	if count != tab.numElements {
		t.Errorf("occupied count=%d != numElements=%d", count, tab.numElements)
	}

	for i := 0; i < n; i++ {
		e := &entries[i]
		if e.IsEmpty() {
			continue
	}
		home := tab.getBucket(tab.hasher(e.key))
		diff := int64(i) - home
		if diff < 0 {
			t.Errorf("entries[%d] key=%d: slot before home (diff=%d, home=%d)", i, e.key, diff, home)
			continue
		}
		if diff > 32 {
			t.Errorf("entries[%d] key=%d: offset %d from home does not fit int8 dib", i, e.key, diff)
			continue
		}
		expectedDib := int8(diff)
		if e.dib != expectedDib {
			t.Errorf("entries[%d] key=%d: dib=%d, want %d (home=%d)",
				i, e.key, e.dib, expectedDib, home)
		}
		if e.dib >= tab.maxLookup {
			t.Errorf("entries[%d] key=%d: dib=%d >= maxLookup=%d", i, e.key, e.dib, tab.maxLookup)
		}
	}

	for i := 0; i < n-1; i++ {
		if entries[i].IsEmpty() && !entries[i+1].IsEmpty() && entries[i+1].dib > 0 {
			t.Errorf("empty hole at slot %d but slot %d has dib=%d>0 (key=%d)",
				i, i+1, entries[i+1].dib, entries[i+1].key)
		}
	}

	for i := 0; i < n-1; i++ {
		if entries[i].IsEmpty() || entries[i+1].IsEmpty() {
			continue
		}
		if int(entries[i+1].dib) > int(entries[i].dib)+1 {
			t.Errorf("Robin Hood violated at slot %d→%d: dib %d→%d (gap>1)",
				i, i+1, entries[i].dib, entries[i+1].dib)
		}
	}
}

func TestInsertAndGet(t *testing.T) {
	tab := newInt64Table(8)

	tab.Insert(1, 100)
	tab.Insert(2, 200)
	tab.Insert(3, 300)

	for _, tc := range []struct{ k, want int64 }{{1, 100}, {2, 200}, {3, 300}} {
		ok, got := tab.Get(tc.k)
		if !ok || got != tc.want {
			t.Errorf("Get(%d) = (%v, %d), want (true, %d)", tc.k, ok, got, tc.want)
		}
	}
}

func TestGetMissingKey(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(1, 100)

	ok, got := tab.Get(999)
	if ok || got != 0 {
		t.Errorf("Get(missing) = (%v, %d), want (false, 0)", ok, got)
	}
}

func TestInsertUpdatesExistingKey(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(42, 1)
	tab.Insert(42, 2)
	tab.Insert(42, 3)

	if tab.numElements != 1 {
		t.Fatalf("numElements = %d, want 1 after overwriting the same key", tab.numElements)
	}
	ok, got := tab.Get(42)
	if !ok || got != 3 {
		t.Errorf("Get(42) = (%v, %d), want (true, 3)", ok, got)
	}
}

func TestDeleteExistingKey(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(10, 10)
	tab.Insert(20, 20)

	if !tab.Delete(10) {
		t.Fatal("Delete(10) returned false, want true")
	}
	if ok, _ := tab.Get(10); ok {
		t.Error("Get(10) returned true after deletion")
	}
	if tab.numElements != 1 {
		t.Errorf("numElements = %d, want 1 after delete", tab.numElements)
	}

	if ok, v := tab.Get(20); !ok || v != 20 {
		t.Errorf("Get(20) = (%v, %d), want (true, 20) after deleting sibling key", ok, v)
	}
}

func TestDeleteMissingKey(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(1, 1)

	if tab.Delete(999) {
		t.Error("Delete(missing) returned true, want false")
	}
	if tab.numElements != 1 {
		t.Error("numElements changed after failed delete")
	}
}

func TestDeleteAllKeys(t *testing.T) {
	const n = 64
	tab := newInt64Table(n)
	for i := int64(0); i < n; i++ {
		tab.Insert(i, i*10)
	}
	for i := int64(0); i < n; i++ {
		if !tab.Delete(i) {
			t.Fatalf("Delete(%d) returned false", i)
		}
	}
	if tab.numElements != 0 {
		t.Errorf("numElements = %d, want 0 after deleting everything", tab.numElements)
	}
	for i := int64(0); i < n; i++ {
		if ok, _ := tab.Get(i); ok {
			t.Errorf("Get(%d) still returns true after deletion", i)
		}
	}
}

func TestDeletePreservesProbeChain(t *testing.T) {
	tab := newTable[int64, int64](4, 0.99, hashInt64)
	keys := []int64{0, 1, 2, 3, 4, 5, 6, 7}
	for _, k := range keys {
		tab.Insert(k, k*100)
	}

	tab.Delete(3)

	for _, k := range keys {
		ok, v := tab.Get(k)
		if k == 3 {
			if ok {
				t.Errorf("Get(%d) returned true after delete", k)
			}
		} else {
			if !ok || v != k*100 {
				t.Errorf("Get(%d) = (%v, %d), want (true, %d) after deleting neighbour", k, ok, v, k*100)
			}
		}
	}
}

func TestClear(t *testing.T) {
	tab := newInt64Table(32)
	for i := int64(0); i < 20; i++ {
		tab.Insert(i, i)
	}

	tab.Clear()

	if tab.numElements != 0 {
		t.Errorf("numElements = %d after Clear, want 0", tab.numElements)
	}
	for i := int64(0); i < 20; i++ {
		if ok, _ := tab.Get(i); ok {
			t.Errorf("Get(%d) returned true after Clear", i)
		}
	}
	tab.Insert(99, 999)
	if ok, v := tab.Get(99); !ok || v != 999 {
		t.Errorf("Get(99) = (%v, %d) after Clear+Insert, want (true, 999)", ok, v)
	}
}

func TestGrowPreservesAllEntries(t *testing.T) {
	tab := newTable[int64, int64](2, 0.75, hashInt64)
	const n = 1024
	for i := int64(0); i < n; i++ {
		tab.Insert(i, i*7)
	}

	for i := int64(0); i < n; i++ {
		ok, v := tab.Get(i)
		if !ok || v != i*7 {
			t.Errorf("Get(%d) = (%v, %d) after grow, want (true, %d)", i, ok, v, i*7)
		}
	}
	if tab.numElements != n {
		t.Errorf("numElements = %d, want %d", tab.numElements, n)
	}
}

func runOracle(t *testing.T, tab *table[int64, int64], ops int, keyMax int64, seed int64) {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	ref := make(map[int64]int64)

	for i := 0; i < ops; i++ {
		k := rng.Int63n(keyMax)
		switch rng.Intn(3) {
		case 0:
			v := rng.Int63()
			ref[k] = v
			tab.Insert(k, v)
		case 1:
			wantOk, wantV := false, int64(0)
			if v, exists := ref[k]; exists {
				wantOk, wantV = true, v
			}
			ok, got := tab.Get(k)
			if ok != wantOk || got != wantV {
				t.Fatalf("op %d Get(%d): got (%v,%d), want (%v,%d)", i, k, ok, got, wantOk, wantV)
			}
		case 2:
			delete(ref, k)
			tab.Delete(k)
		}
	}

	for k, v := range ref {
		ok, got := tab.Get(k)
		if !ok || got != v {
			t.Errorf("final Get(%d) = (%v,%d), want (true,%d)", k, ok, got, v)
		}
	}
	if tab.numElements != int64(len(ref)) {
		t.Errorf("numElements=%d, want %d", tab.numElements, len(ref))
	}
}

func TestOracleSmallKeySpace(t *testing.T) {
	runOracle(t, newInt64Table(16), 100_000, 50, 1)
}

func TestOracleMediumKeySpace(t *testing.T) {
	runOracle(t, newInt64Table(64), 100_000, 500, 2)
}

func TestOracleLargeKeySpace(t *testing.T) {
	runOracle(t, newInt64Table(512), 100_000, 100_000, 3)
}

func TestOracleMultipleSeeds(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		tab := newInt64Table(8)
		runOracle(t, tab, 5_000, 100, seed)
	}
}

func TestInsertDeleteInsertCycle(t *testing.T) {
	const (
		n      = 64
		cycles = 20
	)
	tab := newInt64Table(n)
	for c := 0; c < cycles; c++ {
		for i := int64(0); i < n; i++ {
			tab.Insert(i, i+int64(c))
		}
		for i := int64(0); i < n; i++ {
			ok, v := tab.Get(i)
			if !ok || v != i+int64(c) {
				t.Fatalf("cycle %d Get(%d)=(%v,%d), want (true,%d)", c, i, ok, v, i+int64(c))
			}
		}
		for i := int64(0); i < n; i++ {
			tab.Delete(i)
		}
		if tab.numElements != 0 {
			t.Fatalf("cycle %d: numElements=%d after full delete", c, tab.numElements)
		}
	}
}

func TestInvariantAfterEveryOp(t *testing.T) {
	const n = 200
	tab := newInt64Table(n)
	rng := rand.New(rand.NewSource(99))

	for i := 0; i < n; i++ {
		k := rng.Int63n(100)
		tab.Insert(k, k)
		checkInvariants(t, tab)
		if t.Failed() {
			t.Fatalf("invariant broken after Insert(%d) (iteration %d)", k, i)
		}
	}
	for i := 0; i < n; i++ {
		k := rng.Int63n(100)
		tab.Delete(k)
		checkInvariants(t, tab)
		if t.Failed() {
			t.Fatalf("invariant broken after Delete(%d) (iteration %d)", k, i)
		}
	}
}

func constantHasher(_ int64) int64 { return 0 }

func twoHasher(k int64) int64 { return k & 1 }

func TestAdversarialConstantHash(t *testing.T) {
	tab := newTable[int64, int64](4, 0.75, constantHasher)
	const n = 10
	for i := int64(0); i < n; i++ {
		tab.Insert(i, i*3)
	}
	for i := int64(0); i < n; i++ {
		ok, v := tab.Get(i)
		if !ok || v != i*3 {
			t.Errorf("Get(%d)=(%v,%d), want (true,%d)", i, ok, v, i*3)
		}
	}

	last := &tab.entries[len(tab.entries)-1]
	if last.dib != 0 {
		t.Errorf("sentinel.dib=%d after adversarial inserts", last.dib)
	}
	if tab.numElements != n {
		t.Errorf("numElements=%d, want %d", tab.numElements, n)
	}
}

func TestAdversarialTwoBucketHash(t *testing.T) {
	const keyMax = 10
	tab := newTable[int64, int64](keyMax, 0.75, twoHasher)
	ref := make(map[int64]int64, keyMax)
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 60; i++ {
		k := rng.Int63n(keyMax)
		v := rng.Int63()
		ref[k] = v
		tab.Insert(k, v)
	}
	for k, v := range ref {
		ok, got := tab.Get(k)
		if !ok || got != v {
			t.Errorf("Get(%d)=(%v,%d), want (true,%d)", k, ok, got, v)
		}
	}
	if tab.numElements != int64(len(ref)) {
		t.Errorf("numElements=%d, want %d", tab.numElements, len(ref))
	}
}

func TestZeroKey(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(0, 42)

	ok, v := tab.Get(0)
	if !ok || v != 42 {
		t.Errorf("Get(0) = (%v, %d), want (true, 42)", ok, v)
	}
	tab.Delete(0)
	if ok, _ := tab.Get(0); ok {
		t.Error("Get(0) returned true after deletion")
	}
}

func TestZeroValue(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(1, 0)

	ok, v := tab.Get(1)
	if !ok || v != 0 {
		t.Errorf("Get(1)=(%v,%d), want (true,0)", ok, v)
	}
}

func TestZeroKeyZeroValue(t *testing.T) {
	tab := newInt64Table(8)
	tab.Insert(0, 0)

	ok, v := tab.Get(0)
	if !ok || v != 0 {
		t.Errorf("Get(0)=(%v,%d), want (true,0)", ok, v)
	}
	if tab.numElements != 1 {
		t.Errorf("numElements=%d, want 1", tab.numElements)
	}
}

func TestNegativeKeys(t *testing.T) {
	tab := newInt64Table(16)
	for i := int64(-50); i < 50; i++ {
		tab.Insert(i, i*2)
	}
	for i := int64(-50); i < 50; i++ {
		ok, v := tab.Get(i)
		if !ok || v != i*2 {
			t.Errorf("Get(%d)=(%v,%d), want (true,%d)", i, ok, v, i*2)
		}
	}
}

func TestMinimumSizeTable(t *testing.T) {
	for _, hint := range []int{1, 2, 3} {
		tab := newInt64Table(hint)
		for i := int64(0); i < 100; i++ {
			tab.Insert(i, i)
		}
		for i := int64(0); i < 100; i++ {
			ok, v := tab.Get(i)
			if !ok || v != i {
				t.Errorf("hint=%d Get(%d)=(%v,%d), want (true,%d)", hint, i, ok, v, i)
			}
		}
		checkInvariants(t, tab)
	}
}

func TestHighLoadFactor(t *testing.T) {
	tab := newTable[int64, int64](256, 0.95, hashInt64)
	const n = 500
	for i := int64(0); i < n; i++ {
		tab.Insert(i, i+1)
	}
	for i := int64(0); i < n; i++ {
		ok, v := tab.Get(i)
		if !ok || v != i+1 {
			t.Errorf("Get(%d)=(%v,%d), want (true,%d)", i, ok, v, i+1)
		}
	}
	checkInvariants(t, tab)
}

func TestInsertGetDeleteInt64(t *testing.T) {
	const n = 4096
	tab := newInt64Table(n)
	keys := make([]int64, n)
	for i := range keys {
		keys[i] = int64(i)
	}
	rng := rand.New(rand.NewSource(42))
	rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })

	for _, k := range keys {
		tab.Insert(k, k+1)
	}
	if tab.numElements != n {
		t.Fatalf("numElements = %d after insert, want %d", tab.numElements, n)
	}

	for _, k := range keys {
		ok, v := tab.Get(k)
		if !ok || v != k+1 {
			t.Fatalf("Get(%d) = (%v, %d), want (true, %d)", k, ok, v, k+1)
		}
	}

	for i, k := range keys {
		if i%2 == 0 {
			if !tab.Delete(k) {
				t.Fatalf("Delete(%d) returned false", k)
			}
		}
	}
	if tab.numElements != n/2 {
		t.Fatalf("numElements = %d after half delete, want %d", tab.numElements, n/2)
	}

	for i, k := range keys {
		ok, v := tab.Get(k)
		if i%2 == 0 {
			if ok {
				t.Fatalf("Get(%d) returned true after delete", k)
			}
		} else {
			if !ok || v != k+1 {
				t.Fatalf("Get(%d) = (%v, %d), want (true, %d)", k, ok, v, k+1)
			}
		}
	}
}

func TestInsertGetDeleteString(t *testing.T) {
	const n = 512
	tab := newStringTable(n)
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%04d", i)
	}

	for i, k := range keys {
		tab.Insert(k, int64(i))
	}
	for i, k := range keys {
		ok, v := tab.Get(k)
		if !ok || v != int64(i) {
			t.Errorf("Get(%q) = (%v, %d), want (true, %d)", k, ok, v, i)
		}
	}
	for _, k := range keys {
		tab.Delete(k)
	}
	if tab.numElements != 0 {
		t.Errorf("numElements = %d after full delete, want 0", tab.numElements)
	}
}

func TestSentinelNeverCorrupted(t *testing.T) {
	tab := newInt64Table(8)
	checkSentinel := func(op string) {
		t.Helper()
		last := &tab.entries[len(tab.entries)-1]
		if last.dib != 0 {
			t.Errorf("sentinel corrupted after %s: dib = %d, want 0", op, last.dib)
		}
	}

	for i := int64(0); i < 100; i++ {
		tab.Insert(i, i)
		checkSentinel(fmt.Sprintf("Insert(%d)", i))
	}
	for i := int64(0); i < 100; i++ {
		tab.Delete(i)
		checkSentinel(fmt.Sprintf("Delete(%d)", i))
	}
	tab.Clear()
	checkSentinel("Clear")
}

func TestNumElements(t *testing.T) {
	tab := newInt64Table(16)

	for i := int64(0); i < 10; i++ {
		tab.Insert(i, i)
	}
	if tab.numElements != 10 {
		t.Errorf("numElements = %d, want 10", tab.numElements)
	}

	tab.Insert(5, 999)
	if tab.numElements != 10 {
		t.Errorf("numElements = %d after overwrite, want 10", tab.numElements)
	}

	tab.Delete(0)
	tab.Delete(1)
	if tab.numElements != 8 {
		t.Errorf("numElements = %d after 2 deletes, want 8", tab.numElements)
	}
}

func TestRobinHoodDIBInvariant(t *testing.T) {
	tab := newInt64Table(64)
	for i := int64(0); i < 200; i++ {
		tab.Insert(i, i)
	}

	entries := tab.entries[:len(tab.entries)-1]
	for i := 1; i < len(entries); i++ {
		if entries[i].IsEmpty() {
			continue
		}
		prev := entries[i-1]
		curr := entries[i]
		if prev.IsEmpty() {
			if curr.dib != 0 {
				t.Errorf("slot %d starts a chain but dib = %d, want 0", i, curr.dib)
			}
		} else {
			if int(curr.dib) > int(prev.dib)+1 {
				t.Errorf("slot %d: dib jumped from %d to %d (gap > 1)", i, prev.dib, curr.dib)
			}
		}
	}
}

func TestDeleteRandomOrder(t *testing.T) {
	const n = 256
	tab := newInt64Table(n)
	keys := make([]int64, n)
	for i := range keys {
		keys[i] = int64(i)
		tab.Insert(keys[i], keys[i]*5)
	}

	rng := rand.New(rand.NewSource(77))
	rng.Shuffle(n, func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })

	for idx, k := range keys {
		if !tab.Delete(k) {
			t.Fatalf("Delete(%d) returned false (shuffle index %d)", k, idx)
		}
		for _, remaining := range keys[idx+1:] {
			ok, v := tab.Get(remaining)
			if !ok || v != remaining*5 {
				t.Fatalf("Get(%d)=(%v,%d) after deleting %d, want (true,%d)",
					remaining, ok, v, k, remaining*5)
			}
		}
	}
	if tab.numElements != 0 {
		t.Errorf("numElements=%d after full delete, want 0", tab.numElements)
	}
}

func TestRepeatedUpdate(t *testing.T) {
	const updates = 10_000
	tab := newInt64Table(4)
	for i := int64(0); i < updates; i++ {
		tab.Insert(1, i)
	}
	if tab.numElements != 1 {
		t.Errorf("numElements=%d, want 1 after %d updates", tab.numElements, updates)
	}
	ok, v := tab.Get(1)
	if !ok || v != updates-1 {
		t.Errorf("Get(1)=(%v,%d), want (true,%d)", ok, v, updates-1)
	}
}

func TestLargeScale(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping large-scale test in short mode")
	}
	const n = 1_000_000
	tab := newInt64Table(n)
	for i := int64(0); i < n; i++ {
		tab.Insert(i, i^0xdeadbeef)
	}
	if tab.numElements != n {
		t.Fatalf("numElements=%d, want %d", tab.numElements, n)
	}
	rng := rand.New(rand.NewSource(55))
	for i := 0; i < 10_000; i++ {
		k := rng.Int63n(n)
		ok, v := tab.Get(k)
		if !ok || v != k^0xdeadbeef {
			t.Fatalf("Get(%d)=(%v,%d), want (true,%d)", k, ok, v, k^0xdeadbeef)
		}
	}
	for i := int64(1); i < n; i += 2 {
		tab.Delete(i)
	}
	if tab.numElements != n/2 {
		t.Fatalf("numElements=%d after half delete, want %d", tab.numElements, n/2)
	}
	for i := int64(0); i < 10_000; i++ {
		k := rng.Int63n(n)
		ok, v := tab.Get(k)
		if k%2 == 0 {
			if !ok || v != k^0xdeadbeef {
				t.Fatalf("even Get(%d)=(%v,%d), want (true,%d)", k, ok, v, k^0xdeadbeef)
			}
		} else {
			if ok {
				t.Fatalf("odd Get(%d) returned true after delete", k)
			}
		}
	}
}
