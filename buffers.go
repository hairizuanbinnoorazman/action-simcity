package main

// resizeBuffer reuses storage without clearing it. Callers initialize every
// element they read; buffers never outlive their simulation operation.
func resizeBuffer[T any](old []T, n int) []T {
	if cap(old) >= n {
		return old[:n]
	}
	return make([]T, n)
}
