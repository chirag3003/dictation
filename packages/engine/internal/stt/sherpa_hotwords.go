//go:build cgo && (linux || windows)

package stt

/*
#include <stdlib.h>

struct SherpaOnnxOnlineRecognizer;
struct SherpaOnnxOnlineStream;

const struct SherpaOnnxOnlineStream *SherpaOnnxCreateOnlineStreamWithHotwords(
    const struct SherpaOnnxOnlineRecognizer *recognizer, const char *hotwords);
*/
import "C"

import (
	"unsafe"

	sherpa "github.com/chirag3003/dictation/internal/stt/sherpabind"
)

// The Go wrapper (v2.0.3) does not expose per-stream hotwords, which the
// C API has, and its types hide their C pointer in an unexported field.
// Both types hold that one pointer and nothing else; cPtr below relies on
// it, so check it at start-up rather than corrupt memory if a new wrapper
// version changes them.
type cPtr struct{ impl unsafe.Pointer }

func init() {
	if unsafe.Sizeof(sherpa.OnlineRecognizer{}) != unsafe.Sizeof(cPtr{}) ||
		unsafe.Sizeof(sherpa.OnlineStream{}) != unsafe.Sizeof(cPtr{}) {
		panic("stt: sherpa-onnx Go wrapper layout changed; update newStreamWithHotwords")
	}
}

// newStreamWithHotwords starts a stream that favours hotwords, in the
// format hotwordsBuf makes, on top of any the recognizer was loaded with.
// The recognizer must decode with modified_beam_search. Free the stream
// with sherpa.DeleteOnlineStream.
func newStreamWithHotwords(rec *sherpa.OnlineRecognizer, hotwords string) *sherpa.OnlineStream {
	cs := C.CString(hotwords)
	defer C.free(unsafe.Pointer(cs))
	r := (*cPtr)(unsafe.Pointer(rec)).impl
	p := C.SherpaOnnxCreateOnlineStreamWithHotwords((*C.struct_SherpaOnnxOnlineRecognizer)(r), cs)
	return (*sherpa.OnlineStream)(unsafe.Pointer(&cPtr{impl: unsafe.Pointer(p)}))
}
