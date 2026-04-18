package main

import "math"

func MaxInt(a, b int) int {
	if a < b {
		return b
	}

	return a
}

func MaxInt64(a, b int64) int64 {
	if a < b {
		return b
	}

	return a
}

func NearestPowerOfTwo(n int64) int64 {
	if n <= 0 {
		return 1
	}

	return 1 << uint64(math.Ceil(math.Log2(float64(n))))
}
