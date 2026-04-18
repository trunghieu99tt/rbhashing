package main

import (
	"math"
)

const (
	MinProb = 4
)

type table[K comparable, V any] struct {
	entries      []entry[K, V]
	hasher       func(key K) int64
	sizeMinusOne int64
	numElements  int64
	size         int64
	loadFactor   float64
	maxLookup    int8
}

func newTable[K comparable, V any](size int64, loadFactor float64, hasher func(key K) int64) *table[K, V] {
	slots := int64(math.Ceil(float64(size) / loadFactor))
	size = NearestPowerOfTwo(slots)
	t := &table[K, V]{
		size:         size,
		loadFactor:   loadFactor,
		hasher:       hasher,
		sizeMinusOne: size - 1,
	}
	t.maxLookup = t.getMaxProb()
	t.allocEntries(size)
	return t
}

// allocEntries creates the flat entry slice and places the sentinel.
func (t *table[K, V]) allocEntries(size int64) {
	total := size + int64(t.maxLookup)
	t.entries = make([]entry[K, V], total)
	for i := range t.entries {
		t.entries[i].dib = -1
	}
	t.entries[total-1].dib = 0
}

func (t *table[K, V]) Insert(key K, value V) bool {
	if float64(t.numElements+1) > float64(t.size)*t.loadFactor {
		t.grow()
	}

	hash := t.hasher(key)
	i := t.getBucket(hash)
	dib := int8(0)

	for ; t.entries[i].dib >= dib; dib++ {
		if t.entries[i].Equal(key) {
			t.entries[i].value = value
			return true
		}
		i++
	}

	return t.insertSlowPath(i, dib, key, value)
}

//go:noinline
func (t *table[K, V]) insertSlowPath(i int64, dib int8, key K, value V) bool {
	for {
		if t.entries[i].IsEmpty() {
			t.entries[i].replace(key, value, dib)
			t.numElements++
			return true
		}

		key, t.entries[i].key = t.entries[i].key, key
		value, t.entries[i].value = t.entries[i].value, value
		dib, t.entries[i].dib = t.entries[i].dib, dib

		dib++
		if dib == t.maxLookup {
			t.grow()
			t.Insert(key, value)
			return true
		}
		i++
	}
}

func (t *table[K, V]) Get(key K) (bool, V) {
	if found, e := t.find(key); found {
		return true, e.value
	}

	var zero V
	return false, zero
}

func (t *table[K, V]) Delete(key K) bool {
	idx := t.findIdx(key)
	if idx < 0 {
		return false
	}

	t.numElements--

	for {
		next := idx + 1
		if t.entries[next].dib <= 0 {
			t.entries[idx].dib = -1
			break
		}
		t.entries[idx].key = t.entries[next].key
		t.entries[idx].value = t.entries[next].value
		t.entries[idx].dib = t.entries[next].dib - 1
		idx = next
	}

	return true
}

func (t *table[K, V]) findIdx(key K) int64 {
	hash := t.hasher(key)
	i := t.getBucket(hash)
	for dib := int8(0); t.entries[i].dib >= dib; dib++ {
		if t.entries[i].Equal(key) {
			return i
		}
		i++
	}
	return -1
}

func (t *table[K, V]) find(key K) (bool, *entry[K, V]) {
	if i := t.findIdx(key); i >= 0 {
		return true, &t.entries[i]
	}
	return false, nil
}

func (t *table[K, V]) grow() {
	t.rehash(MaxInt64(4, t.size*2))
}

func (t *table[K, V]) rehash(newSize int64) {
	needed := MaxInt64(newSize, int64(math.Round(float64(t.numElements)/t.loadFactor)))
	n := NearestPowerOfTwo(needed)

	oldEntries := t.entries
	t.size = n
	t.sizeMinusOne = n - 1
	t.maxLookup = t.getMaxProb()
	t.numElements = 0
	t.allocEntries(n)

	for i := range oldEntries[:len(oldEntries)-1] {
		if !oldEntries[i].IsEmpty() {
			t.Insert(oldEntries[i].key, oldEntries[i].value)
		}
	}
}

func (t *table[K, V]) Clear() {
	for i := range t.entries {
		t.entries[i] = entry[K, V]{dib: -1}
	}
	t.entries[len(t.entries)-1].dib = 0
	t.numElements = 0
}

func (t *table[K, V]) getBucket(hash int64) int64 {
	return hash & t.sizeMinusOne
}

func (t *table[K, V]) getMaxProb() int8 {
	v := int8(math.Log2(float64(t.size)))
	if v < MinProb {
		return MinProb
	}
	return v
}
