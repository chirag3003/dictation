//go:build !cgo || (!linux && !windows)

package stt

import "errors"

var errNoSherpa = errors.New("stt: local sherpa-onnx engine requires cgo on linux or windows")

func NewSherpa(SherpaConfig) (Engine, error)    { return nil, errNoSherpa }
func Load(LoadConfig) (Engine, error)           { return nil, errNoSherpa }
func NewSileroVAD(string) (func() VAD, error)   { return nil, errNoSherpa }

