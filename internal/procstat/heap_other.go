//go:build !(linux && cgo)

package procstat

// TrimHeap does nothing without glibc.
func TrimHeap() {}
