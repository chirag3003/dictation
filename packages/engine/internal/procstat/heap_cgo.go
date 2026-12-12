//go:build linux && cgo

package procstat

/*
#include <malloc.h>
*/
import "C"

// TrimHeap hands memory the C allocator holds but no longer uses back to
// the kernel. glibc keeps what native libraries free, such as the
// scratch copies onnxruntime makes while loading a model, in per-thread
// arenas, where it still counts as resident; malloc_trim releases the
// free pages in every arena.
func TrimHeap() { C.malloc_trim(0) }
