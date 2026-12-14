//go:build windows && cgo

package sherpabind

import sherpa "github.com/k2-fsa/sherpa-onnx-go-windows/v2"

type (
	FeatureConfig               = sherpa.FeatureConfig
	OnlineRecognizer            = sherpa.OnlineRecognizer
	OnlineRecognizerConfig      = sherpa.OnlineRecognizerConfig
	OnlineStream                = sherpa.OnlineStream
	OnlineTransducerModelConfig = sherpa.OnlineTransducerModelConfig
	OfflineRecognizer           = sherpa.OfflineRecognizer
	OfflineRecognizerConfig     = sherpa.OfflineRecognizerConfig
	OfflineStream               = sherpa.OfflineStream
	VadModelConfig              = sherpa.VadModelConfig
	SileroVadModelConfig        = sherpa.SileroVadModelConfig
	VoiceActivityDetector       = sherpa.VoiceActivityDetector
)

var (
	NewOnlineRecognizer         = sherpa.NewOnlineRecognizer
	DeleteOnlineRecognizer      = sherpa.DeleteOnlineRecognizer
	NewOnlineStream             = sherpa.NewOnlineStream
	DeleteOnlineStream          = sherpa.DeleteOnlineStream
	NewOfflineRecognizer        = sherpa.NewOfflineRecognizer
	DeleteOfflineRecognizer     = sherpa.DeleteOfflineRecognizer
	NewOfflineStream            = sherpa.NewOfflineStream
	DeleteOfflineStream         = sherpa.DeleteOfflineStream
	NewVoiceActivityDetector    = sherpa.NewVoiceActivityDetector
	DeleteVoiceActivityDetector = sherpa.DeleteVoiceActivityDetector
)

