package main

// dib is the first field so the probe loop reads only the first byte of each
// entry on every step (same layout as ska::detailv3::sherwood_v3_entry).
type entry[K comparable, V any] struct {
	dib   int8 // distance-from-ideal-bucket; -1 = empty
	key   K
	value V
}

func (e *entry[K, V]) replace(key K, newValue V, newDIB int8) {
	e.dib = newDIB
	e.key = key
	e.value = newValue
}

func (e *entry[K, V]) IsEmpty() bool {
	return e.dib < 0
}

func (e *entry[K, V]) IsAtHomeBucket() bool {
	return e.dib == 0
}

func (e *entry[K, V]) Equal(key K) bool {
	return e.dib >= 0 && e.key == key
}
