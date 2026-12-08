# Offline speech-to-text engines for push-to-talk dictation (Linux, Go)

Retrieved: 2026-12-08. Every claim links to the page it comes from. Sources are first-party (model cards, the official repo of each runtime, papers, the Hugging Face Open ASR Leaderboard, release notes) unless marked otherwise. Three markers are used:

- **[third-party]**: a measurement one project made of another project's model, such as a runtime author benchmarking an NVIDIA model.
- **Estimate.**: my own extrapolation to the target laptop. Nobody measured it.
- **Not verified.**: I could not confirm the claim from a primary source.

Target machine: Ryzen 7 7840HS (Zen 4, 8 cores / 16 threads, AVX-512), Radeon 780M iGPU (Vulkan), RTX 4060 Mobile 8 GB (NVIDIA driver currently not loaded), 14 GB RAM. **No source below benchmarks this exact CPU or iGPU.** Every latency figure for it is an estimate built from the nearest measured hardware.

---

## 0. Summary

- **Biggest 2026 changes.**
  - NVIDIA shipped cache-aware streaming English models: [Nemotron Speech Streaming EN 0.6B](https://huggingface.co/nvidia/nemotron-speech-streaming-en-0.6b) (Jan/Mar 2026) and [Parakeet Unified EN 0.6B](https://huggingface.co/nvidia/parakeet-unified-en-0.6b) (Apr 2026). It also shipped multilingual ones: [Nemotron 3.5 ASR Streaming](https://huggingface.co/nvidia/nemotron-3.5-asr-streaming-0.6b) (Jun 2026) and [Nemotron-Labs Unified ASR](https://huggingface.co/nvidia/nemotron-labs-unified-asr-0.6b) (Oct 2026).
  - NVIDIA also released an official ggml C++ runtime, [NeMo-Speech.cpp](https://github.com/NVIDIA/NeMo-Speech.cpp) (Jul 2026).
  - Third parties post-trained Parakeet v3 into better models: [fluid-speech-pro](https://huggingface.co/FluidVoice-Labs/fluid-speech-pro) and [parakeet-ultra](https://huggingface.co/moondream/parakeet-ultra).
  - Cohere released [Cohere Transcribe 2.0 Nano](https://huggingface.co/CohereLabs/cohere-transcribe-2.0-nano) on 2026-12-04. At 450M parameters and Apache-2.0, it is now the most accurate open model under 1B on the leaderboard.
- **Recommended default for English, CPU, under 300 ms after key release:** Nemotron Speech Streaming EN 0.6B with 560 ms chunks, run through **sherpa-onnx-go**, with hotwords turned on.
  - It is true streaming, so after key release only the last chunk is left to decode. That costs roughly 30–45 ms of compute on an 8-thread desktop CPU ([NeMo-Speech.cpp benchmark](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/BENCHMARK.md)), however long the user spoke.
  - The cost is accuracy: 7.47 average WER on the leaderboard, against 6.06 for the best offline 0.6B model.
- **Accuracy upgrade (phase 2):** a second pass with **fluid-speech-pro** (6.06 WER, CC-BY-4.0) or **parakeet-ultra** (6.56). Both are offline TDT models in the Parakeet v3 family that load through the same sherpa-onnx-go API.
  - Re-decode each segment in the background at speech pauses while the key is still held.
  - On release, re-decode only the tail segment, and only when it fits the latency budget.
- **Multilingual pick:** **fluid-speech-pro**, run offline per VAD segment through sherpa-onnx-go. It covers 25 European languages with automatic language detection.
  - If CJK, Arabic or Vietnamese is needed, use **Cohere Transcribe 2.0 Nano** through transcribe.cpp. It is offline only and has no vocabulary biasing.
  - For streaming in many languages, use Nemotron 3.5 streaming (40 locales), which is much less accurate.
- **Go integration:** sherpa-onnx-go (official, cgo, ships prebuilt Linux x86_64 libraries) as the main backend. Put it behind an engine interface, so that a cgo wrapper over a ggml C API can be added later for Vulkan on the 780M and for models sherpa lacks. Candidate C APIs: transcribe.cpp, NeMo-Speech.cpp or parakeet.cpp.
  - **ONNX Runtime has no Vulkan path in sherpa-onnx.** Its Go config lists only `cpu`, `cuda` and `coreml` providers, so on this laptop sherpa-onnx runs on the CPU only ([sherpa_onnx.go](https://github.com/k2-fsa/sherpa-onnx/blob/master/scripts/go/sherpa_onnx.go)).
- **Whisper is not viable for under 300 ms on this CPU.** [transcribe.cpp's catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog) measures whisper-large-v3-turbo at about 9.8 s for an 11 s clip on a Ryzen 4750U CPU, and 4.4 s on its Vulkan iGPU. Parakeet v2 takes 0.7 s on the same CPU **[third-party]**.

---

## 1. How to read the numbers

**Open ASR Leaderboard ([space](https://huggingface.co/spaces/hf-audio/open_asr_leaderboard)), version v1.18.1, updated 7 Dec 2026**

- The default English "Average WER" now covers **9 sets**: AMI-Cleaned, Earnings22-Cleaned-AA-chunked, GigaSpeech-Cleaned, SPGISpeech, URGENT24, Voice Arena Monsoon (Indian English), VoxPopuli-AA-Cleaned, and two **private** sets (scripted and conversational).
- LibriSpeech was dropped from the default average in v1.14.0 (2026-11-02), and TED-LIUM in v1.1.0 (2026-05-20). LibriSpeech numbers below come from leaderboard version v1.13.2 (2026-10-30), loaded through the space's version selector.
- **These averages cannot be compared with the "average WER" on most model cards.** Cards use the older sets, which include LibriSpeech and TED-LIUM. Parakeet TDT 0.6B v2, for example, scores 6.05 on its card's classic average but 6.93 on the current 9-set board.
  - In this document, "card average" means the number a model card reports for itself.
  - "Leaderboard avg" means the current 9-set v1.18.1 number unless another version is named.
- **RTFx on the leaderboard is measured on an NVIDIA H200 GPU** (since v1.2.0), with batching. It says nothing about CPU latency for a single utterance.

**CPU numbers.** I found four kinds of CPU measurement. None is on a 7840HS.

- [transcribe.cpp's per-model catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog) **[third-party]**: an 11.0 s "JFK" clip on a **Ryzen 7 4750U**, CPU and Vulkan on its Vega iGPU. This is the closest hardware match: same vendor, also 8 cores / 16 threads, but older Zen 2, a 15 W part, without AVX-512.
- [NeMo-Speech.cpp BENCHMARK.md](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/BENCHMARK.md): Intel i7-11700K, 8 threads, per-chunk streaming cost.
- The [parakeet-redux card](https://huggingface.co/moondream/parakeet-redux) **[third-party for the runtimes it compares]**: AMD EPYC 9575F (Zen 5), 8 cores, comparing sherpa-onnx, parakeet.cpp and onnx-asr.
- [parakeet.cpp BENCHMARK.md](https://github.com/mudler/parakeet.cpp/blob/master/benchmarks/BENCHMARK.md) **[third-party]**: 8 threads on a 20-core host, plus a Ryzen 9 9950X3D for Nemotron 3.5.

**Estimate.** The 7840HS should be roughly 1.5–2× faster per thread than the 4750U: it is Zen 4, boosts higher, runs at a 35–54 W envelope, and has AVX-512. It should be in the same class as the i7-11700K.

---

## 2. What sets latency after key release

For push-to-talk, key release is the endpoint, so the app does not need to detect end of speech. What counts is how much compute is left after release:

| Approach | Work left after release | Scales with utterance length? |
|---|---|---|
| True streaming (cache-aware, or sliding-window encoder) | The final partial chunk, plus any tail padding, plus finalizing the hypothesis | **No** |
| Buffered/chunked streaming (Parakeet Unified, NeMo buffered) | The final window (left context + chunk + right context) | No, but each step costs more than cache-aware |
| Offline model, run once on release | The whole utterance | **Yes, linearly** (quadratically in attention for long audio) |
| Offline model with VAD-segmented pre-transcription while held | Only the audio since the last pause | Only with the length of the last phrase |

---

## 3. Engines

### 3.1 NVIDIA Nemotron Speech Streaming EN 0.6B (2026)

- **What it is:** a 600M cache-aware FastConformer-RNNT. Chunk sizes are 80, 160, 560 and 1120 ms, set by `att_context_size` [70,0], [70,1], [70,6] and [70,13]. One checkpoint serves every latency without retraining. Output has punctuation and capitalization ([card](https://huggingface.co/nvidia/nemotron-speech-streaming-en-0.6b)).
  - Released January 2026. An updated checkpoint came out on 2026-03-13 ([card](https://huggingface.co/nvidia/nemotron-speech-streaming-en-0.6b)).
- **Accuracy**
  - Card average (classic sets): 6.93 at 1.12 s, 7.07 at 0.56 s, 7.67 at 0.16 s, 8.43 at 0.08 s ([card](https://huggingface.co/nvidia/nemotron-speech-streaming-en-0.6b)).
  - Leaderboard v1.18.1 avg: **7.47**, RTFx 1116. LibriSpeech clean/other: 1.89 / 4.35 (leaderboard v1.13.2). Which chunk size the leaderboard used is not stated. **Not verified.**
- **CPU speed:** NeMo-Speech.cpp Q8_0 on an i7-11700K with 8 threads, LibriSpeech subset ([BENCHMARK.md](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/BENCHMARK.md)):
  - **1.12 s chunk: 42.7 ms per chunk** (p99 56.4), 19.2× real time, WER 3.10%.
  - **160 ms chunk: 27.0 ms per chunk** (p99 28.9), 5.6× real time.
  - NeMo PyTorch FP32 on the same CPU: 187.9 ms and 103.5 ms per chunk.
  - transcribe.cpp **[third-party]**, run in offline mode over the 11 s clip on a Ryzen 4750U: 743 ms on CPU (Q8_0), 424 ms on Vulkan ([catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)).
- **Size and RAM:** sherpa-onnx int8 archive about 464 MB per chunk size ([sherpa-onnx asr-models release](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)). GGUF Q8_0 730 MB, Q4_K_M 475 MB ([transcribe.cpp catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)). Resident memory for the quantized model was not measured anywhere I found. **Estimate:** about 1 GB.
- **License:** NVIDIA Open Model License. The card says commercial use is allowed ([card](https://huggingface.co/nvidia/nemotron-speech-streaming-en-0.6b)).
- **Biasing**
  - NeMo-Speech.cpp: word boosting works on cache-aware RNNT, including this model ([customization matrix](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/docs/asr/customization.md)).
  - sherpa-onnx: `modified_beam_search` with hotwords for streaming NeMo transducers, added in [PR #3895](https://github.com/k2-fsa/sherpa-onnx/pull/3895) and shipped in v2.0.0.
  - transcribe.cpp: ignores vocabulary in streaming mode and logs a warning ([prompting.md](https://github.com/handy-computer/transcribe.cpp/blob/main/docs/prompting.md)).
- **Go paths**
  - sherpa-onnx-go `OnlineRecognizer`, with int8 assets for 80/160/560/1120 ms dated 2026-04-25 ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)).
  - The NeMo-Speech.cpp C ABI (`nemo_speech/asr.h`) through cgo.
  - The transcribe.cpp or parakeet.cpp C API through cgo.

### 3.2 NVIDIA Parakeet Unified EN 0.6B (2026-04-07)

- **What it is:** one RNNT checkpoint for both offline and buffered streaming. Output has punctuation and capitalization ([card](https://huggingface.co/nvidia/parakeet-unified-en-0.6b)).
- **Card averages** (classic sets): **offline 5.91**. Streaming: 6.14 at 2.08 s, 6.29 at 1.12 s, **6.52 at 0.56 s**, 6.70 at 0.40 s, 6.92 at 0.32 s, 7.35 at 0.24 s, 8.44 at 0.16 s. LibriSpeech 1.63 / 3.11 ([card](https://huggingface.co/nvidia/parakeet-unified-en-0.6b)).
  - At equal latency this beats Nemotron Speech Streaming on the card numbers: 6.52 vs 7.07 at 0.56 s, and 6.29 vs 6.93 at 1.12 s.
  - It is not in the current leaderboard table, so there is no comparison on the 2026 sets.
- **Speed:** I found no CPU numbers. Buffered streaming recomputes over left context on every step, so each step should cost more than cache-aware streaming. **Not verified.**
- **License:** NVIDIA Open Model License.
- **Go path:** sherpa-onnx-go. int8 assets: streaming at 240, 560 and 1120 ms, plus a non-streaming build, each about 501 MB, dated April–May 2026 ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)). Also transcribe.cpp ([README](https://github.com/handy-computer/transcribe.cpp)) and parakeet.cpp C ABI v11, which added buffered streaming for unified checkpoints ([README](https://github.com/mudler/parakeet.cpp)).
- **Biasing:** sherpa's streaming NeMo-transducer hotwords should apply because the model is RNNT. **Not verified.**

### 3.3 Parakeet TDT 0.6B v2 / v3 and the 2026 derivatives

All of these are 0.6B FastConformer-TDT offline models with punctuation and capitalization. They are non-autoregressive in practice (transducer greedy), so they decode fast on CPU.

| Model | Released | Languages | Leaderboard avg (v1.18.1) | LibriSpeech clean / other | License | Notes |
|---|---|---|---|---|---|---|
| [parakeet-tdt-0.6b-v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) | 2025-05 | en | 6.93 (RTFx 6148) | 1.28 / 2.73 | CC-BY-4.0 | Card average 6.05 on classic sets |
| [parakeet-tdt-0.6b-v3](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3) | 2025-08-14 | 25 European | 7.04 (RTFx 6322) | 1.52 / 3.13 | CC-BY-4.0 | Automatic language detection |
| [moondream/parakeet-ultra](https://huggingface.co/moondream/parakeet-ultra) | 2026-09-22 | 25 | **6.56** | n/a | CC-BY-4.0 | Post-trained v3, same architecture. 7-set English 5.80 vs 6.26 for v3. FLEURS-25 9.55 vs 11.62 |
| [moondream/parakeet-redux](https://huggingface.co/moondream/parakeet-redux) | 2026-09-18 | 25 | n/a (card: English 6.55) | 1.94 (Photon runtime) | CC-BY-4.0 | 1.58-bit ternary encoder, 178 MB. CPU only, offline only |
| [FluidVoice-Labs/fluid-speech-pro](https://huggingface.co/FluidVoice-Labs/fluid-speech-pro) | 2026-11 | 25 | **6.06** (RTFx 3690) | n/a | CC-BY-4.0 | v3 plus one extra block (0.63B). Card: 12% fewer errors than v3 on the multilingual track, about 20% fewer on FLEURS. Optional "clean mode" drops fillers and repeats |
| [FermionResearch/Phonon-2.5-English](https://huggingface.co/FermionResearch/Phonon-2.5-English) | 2026-10 | en (a 25-language version also exists) | 7.05 | n/a | see card | Retrained v3. Runs in parakeet.cpp ([README](https://github.com/mudler/parakeet.cpp)) |

- **Leaderboard detail for v2:** AMI 9.09, Earnings22 6.76, GigaSpeech 8.15, SPGI 1.94, URGENT 11.42, Monsoon 3.89, VoxPopuli 3.78, private scripted 3.63, private conversational 13.7 ([leaderboard](https://huggingface.co/spaces/hf-audio/open_asr_leaderboard)).
- **Long-form average WER** (leaderboard long-form tab): v3 12.6, v2 13.08.
- **CPU speed**
  - EPYC 9575F (Zen 5), 8 cores, AVX-512, LibriSpeech test-clean one utterance at a time, Parakeet v3 family ([parakeet-redux card](https://huggingface.co/moondream/parakeet-redux)):

    | Runtime | Weights | Size | Speed | WER |
    |---|---|---|---|---|
    | Photon (Redux) | ternary | | 113× real time | 1.94 |
    | parakeet.cpp | q8_0 | 0.94 GB | 45× | 1.51 |
    | **sherpa-onnx** | int8 | 0.67 GB | **42×** | 1.97 |
    | onnx-asr | int8 | | 28× | 1.93 |

  - Ryzen 4750U, 11 s clip, Q8_0, through transcribe.cpp **[third-party]**:

    | Model | CPU | Vulkan |
    |---|---|---|
    | v2 | 696 ms | 416 ms |
    | v3 | 729 ms | 453 ms |
    | ultra | 733 ms | 455 ms |

    On CPU, Q4_K_M was *slower* than Q8_0 ([catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)).
  - parakeet.cpp, 8 threads: tdt-0.6b-v2 at 34.7× real time (q8_0) and v3 at 34.4×. Resident memory at f32 is about 2.5 GB, against about 5.5 GB for NeMo ([BENCHMARK.md](https://github.com/mudler/parakeet.cpp/blob/master/benchmarks/BENCHMARK.md)).
  - **Estimate.** On the 7840HS CPU with sherpa-onnx int8, decoding should run at about 25–40× real time. That is about 120–200 ms for a 5 s utterance and 250–400 ms for 10 s. So running offline once on release fits under 300 ms only for short phrases, unless pre-transcription at pauses is added (section 7).
- **Size:** sherpa-onnx int8 archives are about 482–487 MB for v2, v3 and ultra, and 328 MB for redux (2026-11) ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)). GGUF Q8_0 is 730–740 MB.
- **Biasing**
  - sherpa-onnx `modified_beam_search` with hotwords on offline NeMo TDT is usable since [PR #4084](https://github.com/k2-fsa/sherpa-onnx/pull/4084) (merged 2026-10-23), which fixed beam search dropping speech ([issue #3267](https://github.com/k2-fsa/sherpa-onnx/issues/3267)).
  - Three hotword fixes were still **open** on 2026-12-08:
    - [#4193](https://github.com/k2-fsa/sherpa-onnx/pull/4193): incomplete hotword matches drop speech in offline transducers
    - [#4276](https://github.com/k2-fsa/sherpa-onnx/pull/4276): prefix phrases block longer phrases
    - [#4278](https://github.com/k2-fsa/sherpa-onnx/pull/4278): bonus applied more than once per frame
  - transcribe.cpp has phrase boosting for offline Parakeet: a logit bonus of 3.0 per matched token, ignored in streaming mode ([prompting.md](https://github.com/handy-computer/transcribe.cpp/blob/main/docs/prompting.md)).
  - NeMo-Speech.cpp has **no** boosting for Parakeet TDT v3 ([customization](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/docs/asr/customization.md)).
- **Go paths**
  - sherpa-onnx-go `OfflineRecognizer` with `OfflineTransducerModelConfig`. Official assets exist for v2, v3, ultra and redux.
  - fluid-speech-pro publishes its own ONNX export, which its card says works with sherpa-onnx and onnx-asr ([card](https://huggingface.co/FluidVoice-Labs/fluid-speech-pro), [ONNX repo](https://huggingface.co/FluidVoice-Labs/fluid-speech-pro-onnx)). Compatibility with sherpa's NeMo transducer loader, given the extra block, is the card's claim. **Not verified.**
  - Also transcribe.cpp and parakeet.cpp through cgo.
- **Precedent:** [Handy](https://github.com/cjpais/Handy), an MIT open-source dictation app that runs on Linux, uses Parakeet V3 on CPU as its fast model, with Silero VAD and a custom dictionary. Every model in Handy runs through transcribe.cpp 0.6.0 ([Cargo.toml](https://github.com/cjpais/Handy/blob/main/src-tauri/Cargo.toml)).

### 3.4 Cohere Transcribe 2.0 Nano (2026-12-04) and siblings

- **What it is:** a 456M AED model (FastConformer encoder plus a light transformer decoder). It covers 14 languages: ar, de, el, en, es, fr, it, ja, ko, nl, pl, pt, vi, zh. It has language detection, verbatim and clean modes, and word timestamps. License Apache-2.0 ([card](https://huggingface.co/CohereLabs/cohere-transcribe-2.0-nano)). Tech report: [Cohere Transcribe 2.0](https://cohere.com/research/papers/cohere-transcribe-2-0-robust-speech-recognition-with-timestamps-2026-12-07).
- **Accuracy**
  - Leaderboard avg **5.77**, RTFx 20471, private scripted 3.10, private conversational 12.26. The card's 7-public-set average is 5.22, and its FLEURS 14-language average is 4.51.
  - Long-form 9.48, the best among small models.
  - Multilingual track, partial coverage: zh 5.49, de 3.42, fr 4.94, it 3.49, es 3.11, pt 3.82, nl 5.0 ([leaderboard](https://huggingface.co/spaces/hf-audio/open_asr_leaderboard)).
- **Limits, per the card:**
  - "No native streaming."
  - "Free-form text prompts and custom vocabulary lists are not supported." That means **no personal-dictionary biasing**.
- **CPU speed:** transcribe.cpp on a Ryzen 4750U, 11 s clip **[third-party]**, measured 2026-11-29: Q8_0 528 ms on CPU and 339 ms on Vulkan; Q4_K_M 472 ms on CPU. On that machine it is *faster* than Parakeet (696 ms CPU) ([catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)).
  - **Estimate.** About 260–350 ms for 11 s on the 7840HS CPU.
- **Size:** GGUF Q8_0 528 MB, Q4_K_M 335 MB.
- **Go path**
  - transcribe.cpp ([GGUF](https://huggingface.co/handy-computer/cohere-transcribe-2.0-nano-gguf)) or CrispASR ([GGUF](https://huggingface.co/cstr/cohere-transcribe-2.0-nano-GGUF)) through cgo.
  - sherpa-onnx-go has a `CohereTranscribe` config and an int8 asset, but only for the **earlier** [cohere-transcribe-03-2026](https://huggingface.co/CohereLabs/cohere-transcribe-03-2026): leaderboard 6.72, about a 1.7 GB int8 archive dated 2026-04-01. Its Go config exposes `UsePunct` and `UseInverseTextNormalization` ([sherpa_onnx.go](https://github.com/k2-fsa/sherpa-onnx/blob/master/scripts/go/sherpa_onnx.go)).
- **Sibling:** the 2B [cohere-transcribe-2.0](https://huggingface.co/CohereLabs/cohere-transcribe-2.0) is the best open model on the board at 4.97. It is too heavy for this latency budget on CPU. **Estimate.**
- **Caveat:** the model was 4 days old at retrieval, so runtime support is still settling.

### 3.5 Multilingual streaming: Nemotron 3.5 ASR Streaming 0.6B and Nemotron-Labs Unified ASR 0.6B

- **[nemotron-3.5-asr-streaming-0.6b](https://huggingface.co/nvidia/nemotron-3.5-asr-streaming-0.6b)** (2026-06-04, OpenMDW-1.1)
  - 40 locales: 19 transcription-ready, 13 broad-coverage, 8 adaptation-ready. Language is set by a language-ID prompt or detected automatically. Cache-aware chunks of 80/160/320/560/1120 ms. Punctuation and capitalization.
  - Accuracy is weak: **leaderboard English avg 11.09**, LibriSpeech 2.83 / 6.79, multilingual-track avg 10.89.
  - CPU: parakeet.cpp offline 30.8× real time (q8_0) on a Ryzen 9 9950X3D with 8 threads. Its cache-aware streaming path ran at a compute RTFx of 3.80 at f32 ([BENCHMARK.md](https://github.com/mudler/parakeet.cpp/blob/master/benchmarks/BENCHMARK.md)) **[third-party]**.
  - Go: sherpa-onnx int8 assets for every chunk size, about 475 MB ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)). NeMo-Speech.cpp, which supports word boosting and language metadata for this model ([customization](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/docs/asr/customization.md)). parakeet.cpp.
- **[nemotron-labs-unified-asr-0.6b](https://huggingface.co/nvidia/nemotron-labs-unified-asr-0.6b)** (released 2026-10-27, OpenMDW-1.1)
  - The multilingual version of Parakeet Unified: 25 European languages, offline plus buffered streaming. Latency is configurable from 2080 ms down to **160 ms** in 80 ms steps. Language-ID prompt or `auto`. Punctuation and capitalization.
  - The card claims it beats parakeet-tdt-0.6b-v3 offline, and beats Nemotron 3.5 streaming "in most streaming scenarios". It is not on the leaderboard.
  - Go: parakeet.cpp supports it, including `--stream` ([README](https://github.com/mudler/parakeet.cpp)). I found no sherpa-onnx asset. **Not verified.**

### 3.6 NVIDIA Canary family

| Model | Leaderboard avg | LibriSpeech | Languages | License | Go path |
|---|---|---|---|---|---|
| [canary-1b-flash](https://huggingface.co/nvidia/canary-1b-flash) | 6.71 (v1.5.0, 9 sets incl. LibriSpeech; RTFx 2126) | 1.20 / 2.52 | en, de, es, fr (+ translation) | CC-BY-4.0 | transcribe.cpp |
| [canary-180m-flash](https://huggingface.co/nvidia/canary-180m-flash) | 7.23 (v1.5.0; RTFx 2484) | 1.52 / 3.41 | en, de, es, fr | CC-BY-4.0 | **sherpa-onnx-go** (`Canary` config, `UsePnc`); int8 archive 154 MB ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)) |
| [canary-1b-v2](https://huggingface.co/nvidia/canary-1b-v2) | 8.43 (v1.18.1; RTFx 1854) | 1.76 / 3.07 | 25 European | CC-BY-4.0 | transcribe.cpp |
| [canary-qwen-2.5b](https://huggingface.co/nvidia/canary-qwen-2.5b) | 6.92 (v1.18.1; RTFx 882) | 1.23 / 2.63 | en | CC-BY-4.0 | sidecar (NeMo) |

- All are offline AED models with an autoregressive decoder. Punctuation and capitalization can be toggled ([canary-180m-flash card](https://huggingface.co/nvidia/canary-180m-flash)).
- transcribe.cpp supports a transcript prefix for Canary but no vocabulary ([prompting.md](https://github.com/handy-computer/transcribe.cpp/blob/main/docs/prompting.md)).
- I found no CPU latency numbers. canary-qwen-2.5b has an LLM decoder and is unlikely to fit the budget on CPU. **Estimate.**
- For this app, Canary is superseded by the Parakeet derivatives and Cohere Nano.

### 3.7 Whisper large-v3-turbo and distil-whisper (whisper.cpp)

- **Accuracy**
  - [whisper-large-v3-turbo](https://huggingface.co/openai/whisper-large-v3-turbo): leaderboard avg 8.75 (RTFx 809), LibriSpeech 2.13 / 3.71, multilingual-track 9.94. Whisper-large-v3: 8.24.
  - [distil-large-v3.5](https://huggingface.co/distil-whisper/distil-large-v3.5): 6.79 on the 11-set v1.13.2 average (not shown in the v1.18.1 table), LibriSpeech 1.94 / 4.52, long-form 13.31.
  - [TheStageAI/thewhisper-large-v3-turbo](https://huggingface.co/TheStageAI/thewhisper-large-v3-turbo) scores 5.65 on the current board, under CC-BY-4.0. Its engines come through TheStage's SDKs, and the card says an API token is needed for engine download. It is not a whisper.cpp drop-in. **Not verified** for offline Linux use.
- **Streaming:** none native. Whisper encodes fixed 30 s windows. Streaming is emulated by re-running on chunks.
- Punctuation and capitalization: yes. Languages: 99. License: MIT.
- **CPU speed:** transcribe.cpp on a Ryzen 4750U, 11 s clip, turbo Q8_0 **[third-party]**: **9,850 ms on CPU, 4,401 ms on Vulkan**. Even an M4 Max CPU takes 2.85 s ([catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)). Moonshine's comparison puts Whisper Large v3 at 16.9 s response latency on Linux x86 ([moonshine-vs-whisper](https://github.com/moonshine-ai/moonshine/blob/main/docs/moonshine-vs-whisper.md)). Shrinking `audio_ctx` (exposed as `SetAudioCtx` in the Go binding) cuts encoder work for short clips, at some accuracy cost.
- **Biasing:** an initial prompt, a soft bias (`SetInitialPrompt`).
- **Go path:** official [whisper.cpp Go bindings](https://github.com/ggml-org/whisper.cpp/tree/master/bindings/go), maintained, whisper.cpp v1.9.6 (2026-11-23). The binding exposes `SetInitialPrompt`, `SetVAD`/`SetVADModelPath`, `SetAudioCtx`, `SetThreads` and `SetBeamSize`. sherpa-onnx also has a `Whisper` config, without a prompt field ([sherpa_onnx.go](https://github.com/k2-fsa/sherpa-onnx/blob/master/scripts/go/sherpa_onnx.go)).
- **Verdict:** not viable under 300 ms on this CPU. It might become viable with CUDA on the RTX 4060.

### 3.8 Moonshine v2 / Moonshine Streaming (2026)

- **What it is:** a sliding-window-attention streaming encoder ("ergodic streaming encoder", [arXiv 2602.12241](https://arxiv.org/abs/2602.12241), 2026-02-12) plus an autoregressive decoder. Most work is done while the user speaks ([transcription docs](https://github.com/moonshine-ai/moonshine/blob/main/docs/using/transcription.md)).
- **Models:** [Tiny 34M / Small 123M / Medium 245M](https://huggingface.co/UsefulSensors/moonshine-streaming-medium), English. Separate models exist for ar, de, es, ja, zh, vi and others, some under a community license ([Moonshine repo](https://github.com/moonshine-ai/moonshine)). Code and the English models are MIT.
- **Accuracy**
  - Moonshine's own classic 8-set average: Medium 6.65%, Small 7.84%, Tiny 12.00% ([moonshine-vs-whisper](https://github.com/moonshine-ai/moonshine/blob/main/docs/moonshine-vs-whisper.md)).
  - Leaderboard v1.5.0 (9 sets incl. LibriSpeech): streaming-medium 7.69 (LibriSpeech 1.67 / 4.6), streaming-small 8.46, streaming-tiny 13.22. The models are not in the v1.18.1 table.
- **Latency:** time from end of phrase to final text ([moonshine-vs-whisper](https://github.com/moonshine-ai/moonshine/blob/main/docs/moonshine-vs-whisper.md)). The x86 machine is not specified. **Not verified** how it compares with the 7840HS.

  | Model | Linux x86 | MacBook Pro |
  |---|---|---|
  | Medium | 269 ms | 59 ms |
  | Small | 165 ms | 38 ms |
  | Tiny | 69 ms | 18 ms |

  transcribe.cpp on a 4750U, 11 s clip in offline mode: Medium 817 ms on CPU, 560 ms on Vulkan **[third-party]**.
- **Punctuation:** believed yes. The card does not state it. **Not verified.**
- **Biasing:** `moonshine_transcriber_set_keyterms`, default boost 2.0. Moonshine says it removes about a quarter of term errors ([domain customization](https://github.com/moonshine-ai/moonshine/blob/main/docs/models/domain-customization.md)).
- **Go path**
  - The Moonshine C API (`moonshine-c-api.h`: `create_stream`, `add_audio_to_stream`, `transcribe_stream`, `set_keyterms`) through cgo ([C API docs](https://github.com/moonshine-ai/moonshine/blob/main/docs/api/c-api.md)). Moonshine's core uses ONNX Runtime.
  - sherpa-onnx-go runs Moonshine **offline only** (`Moonshine` config with `MergedDecoder` for v2). Its assets are tiny/base quantized builds dated 2026-02-27. Whether those are the streaming checkpoints is **not verified**.
  - Moonshine Streaming is also in transcribe.cpp.
- **Verdict:** the best fit if the app has to be tiny. Medium is less accurate than Nemotron or Parakeet on comparable averages, but it has a native streaming API and keyterm biasing.

### 3.9 Qwen3-ASR 0.6B / 1.7B (created 2026-01-28)

- **What it is:** an LLM-style ASR covering 30 languages plus 22 Chinese dialects. Apache-2.0. Streaming exists only through the vLLM backend ([card](https://huggingface.co/Qwen/Qwen3-ASR-0.6B)).
- **Accuracy:** leaderboard avg 0.6B **7.07**, 1.7B **6.15**. LibriSpeech 1.70 / 4.01 and 1.26 / 2.94. Multilingual track: 1.7B 5.94 (best), 0.6B 9.37.
  - The card reports 0.6B LibriSpeech at 2.11 / 4.55 offline and 2.54 / 6.27 streaming.
- **CPU speed:** 0.6B on a Ryzen 4750U, 11 s clip, Q8_0 **[third-party]**: **1,860 ms on CPU** (decode 1,279 ms) and 1,025 ms on Vulkan ([catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog)). The autoregressive decoder dominates.
  - **Estimate.** Too slow on this CPU for under 300 ms on anything but very short phrases. 1.7B is slower still.
- **Biasing:** a `Hotwords` field in sherpa-onnx-go's `Qwen3ASR` config, injected into the prompt ([sherpa_onnx.go](https://github.com/k2-fsa/sherpa-onnx/blob/master/scripts/go/sherpa_onnx.go)). Vocabulary and context prompt in transcribe.cpp.
- **Go path:** sherpa-onnx-go (0.6B int8, 879 MB). transcribe.cpp.

### 3.10 IBM Granite Speech

- **[granite-speech-5.0-470m-turboctc](https://huggingface.co/ibm-granite/granite-speech-5.0-470m-turboctc)** (Apache-2.0; English 2026-08-25, multilingual update 2026-10-21)
  - CTC, non-autoregressive. 7 languages (en, fr, de, es, pt, it, ja). Native punctuation and capitalization.
  - Leaderboard avg **7.41** (RTFx 21435). LibriSpeech 1.48 / 2.71.
  - The `-nc` variant scores 6.98 but is CC-BY-NC-SA ([card](https://huggingface.co/ibm-granite/granite-speech-5.0-470m-turboctc-nc)).
  - CPU on a 4750U, 11 s clip: 615 ms (Q8_0), with almost all of it in the encoder; 589 ms on Vulkan **[third-party]**.
  - Go: transcribe.cpp or audio.cpp through cgo. No sherpa-onnx support found.
- **[granite-speech-5.0-2b](https://huggingface.co/ibm-granite/granite-speech-5.0-2b)** (6.68, LibriSpeech 0.99 / 2.21) and granite 4.x 1–2B: LLM-based and too heavy for CPU in this budget. **Estimate.** transcribe.cpp supports vocabulary for Granite 4.x.

### 3.11 Mistral Voxtral

- **[Voxtral-Mini-4B-Realtime-2602](https://huggingface.co/mistralai/Voxtral-Mini-4B-Realtime-2602)** (Apache-2.0)
  - Natively streaming: about a 3.4B LM plus a 970M encoder. 13 languages. Configurable delay from 80 ms to 2.4 s, with 480 ms recommended. FLEURS average 8.72 at 480 ms ([card](https://huggingface.co/mistralai/Voxtral-Mini-4B-Realtime-2602); [arXiv 2602.11298](https://arxiv.org/abs/2602.11298)).
  - Leaderboard English avg **9.72** (RTFx 103 on H200). LibriSpeech 1.62 / 4.94.
  - Runs in vLLM, transformers and transcribe.cpp. A 4B dense model will not stream in real time with headroom on this CPU. **Estimate.**
- **[Voxtral-Mini-3B-2507](https://huggingface.co/mistralai/Voxtral-Mini-3B-2507)**: offline, 8.32 (RTFx 180).
- **Verdict:** not a fit for CPU-first. It could be a sidecar on the RTX 4060.

### 3.12 Kyutai STT

- **Models**
  - [stt-1b-en_fr](https://huggingface.co/kyutai/stt-1b-en_fr): about 1B, 0.5 s delay, semantic VAD.
  - [stt-2.6b-en](https://huggingface.co/kyutai/stt-2.6b-en): 2.5 s delay. Leaderboard v1.5.0 6.97 (RTFx 133), LibriSpeech 1.37 / 3.99.
- Both are delayed-streams models with punctuation and capitalization ("The model produces transcripts with capitalization and punctuation"), under CC-BY-4.0.
- **I found no new Kyutai ASR models since June 2025.**
- Runtimes are PyTorch, MLX and Kyutai's Rust server. None of them is a Go-friendly C API, and I found no documented CPU real-time numbers. **Not verified.** Only a sidecar would work.
- **Verdict:** skip for this app.

### 3.13 Older or Asian-focused options: sherpa-onnx Zipformer/Paraformer, SenseVoice, Fun-ASR-Nano, Vosk

- **Streaming Zipformer transducers in sherpa-onnx**
  - Kroko builds exist for en, de, es and fr, at about 57 MB for English, dated 2025-08 ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)).
  - The larger [Kroko-ASR-XL-EN-Offline](https://huggingface.co/Banafo/Kroko-ASR-XL-EN-Offline) scores 6.59 on the board (fast-gpu-asr runtime). Its repo is **gated**, and its license is "other". **Not verified** what the terms are.
  - [Zipformer-cr-ctc-transducer-XL-290M](https://huggingface.co/soundsgoodai/Zipformer-cr-ctc-transducer-XL-290M) scores 8.07 but is CC-BY-NC.
  - Zipformer transducers are where sherpa's hotword biasing is most mature ([hotwords docs](https://k2-fsa.github.io/sherpa/onnx/hotwords/index.html)). Most older English Zipformers output no punctuation; sherpa has separate punctuation models (`add-punctuation`, `add-punctuation-online` in [go-api-examples](https://github.com/k2-fsa/sherpa-onnx/tree/master/go-api-examples)).
  - Superseded on accuracy by Nemotron streaming.
- **Paraformer:** Chinese/English streaming. Not English-first.
- **[SenseVoice Small](https://huggingface.co/FunAudioLLM/SenseVoiceSmall)**
  - Non-autoregressive. zh, en, yue, ja, ko. ITN and punctuation through `use_itn`.
  - The card claims "70ms to process 10 seconds of audio", hardware unspecified.
  - License is the custom [FunASR MODEL_LICENSE](https://github.com/modelscope/FunASR/blob/main/MODEL_LICENSE), terms **not verified**. It is not on the current English board.
  - Go: sherpa-onnx-go (`SenseVoice` config).
- **[Fun-ASR-Nano-2512](https://huggingface.co/FunAudioLLM/Fun-ASR-Nano-2512):** leaderboard 8.54, LibriSpeech 1.47 / 4.07. LLM-style. Has `Hotwords` in sherpa-onnx-go.
- **Vosk (Kaldi)**
  - The best English model, vosk-model-en-us-0.22, is 1.8 GB and scores 5.69% on LibriSpeech test-clean. The 128 MB lgraph model scores 7.82% ([Vosk models](https://alphacephei.com/vosk/models)). Compare about 1.3% for Parakeet v2.
  - No punctuation. Apache-2.0. Streaming.
  - [vosk-api](https://github.com/alphacep/vosk-api) has a Go module. Its last tagged release is v0.3.50 (2024-04), although the repo is still active.
  - sherpa-onnx published ONNX conversions of the Vosk models in Dec 2026 ([asr-models](https://github.com/k2-fsa/sherpa-onnx/releases/tag/asr-models)).
  - Vosk supports a runtime grammar (phrase list). **Not verified** in this pass.
  - **Superseded.**

### 3.14 Other 2026 entries worth knowing (not recommended here)

- [Rumble-2-Flash](https://huggingface.co/Reson8/Rumble-2-Flash): Apache-2.0, 0.5B, LLM-style, 45 languages. Leaderboard 6.60. sherpa-onnx int8 build dated 2026-12-04, 560 MB. I found no CPU latency data. **Worth a later benchmark** if multilingual accuracy matters.
- Leaderboard entries with no Linux runtime path found:
  - [ARK-ASR-0.6B](https://huggingface.co/Edge0/ARK-ASR-0.6B) (6.75)
  - [SpeedASR-v1-65M](https://huggingface.co/SpeedAudio261119/SpeedASR-v1-65M) (7.38)
  - [asr4all-l](https://huggingface.co/futo-org/asr4all-l) (9.97)
  - [VibeVoice-ASR](https://huggingface.co/microsoft/VibeVoice-ASR) (9.54)
  - [Nemotron-3.5-Transcribe-30B-A4B](https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Transcribe-30B-A4B) (6.13, a 30B MoE, out of scope)
- [Cactus whistle](https://huggingface.co/Cactus-Compute/whistle): 16.9 MB, Apache-2.0. A curiosity for tiny footprints.
- [parakeet_realtime_eou_120m-v1](https://huggingface.co/nvidia/parakeet_realtime_eou_120m-v1): English streaming at 80–160 ms that emits an `<EOU>` end-of-utterance token. **No punctuation.** NVIDIA Open Model License. parakeet.cpp runs it at about 76× real time on CPU (q8_0) ([BENCHMARK.md](https://github.com/mudler/parakeet.cpp/blob/master/benchmarks/BENCHMARK.md)). Useful later as an endpointer for a hands-free mode, not as the main transcriber.

---

## 4. Runtimes and Go integration paths

### 4.1 sherpa-onnx with sherpa-onnx-go (recommended primary)

- **Version:** sherpa-onnx v2.0.3 (2026-11-22). Go module `github.com/k2-fsa/sherpa-onnx-go` v2.0.3. Prebuilt shared libraries ship in per-platform Go modules for x86_64, aarch64 and armhf Linux ([sherpa-onnx-go-linux](https://github.com/k2-fsa/sherpa-onnx-go-linux)). It is still cgo, but needs no C++ build of the engine.
- **Model configs exposed in Go** ([sherpa_onnx.go](https://github.com/k2-fsa/sherpa-onnx/blob/master/scripts/go/sherpa_onnx.go)):
  - **Online (streaming):** `Transducer` (Zipformer and **NeMo cache-aware transducers: Nemotron Speech Streaming, Nemotron 3.5, Parakeet Unified streaming**), `Paraformer`, `Zipformer2Ctc`, `NemoCtc`, `ToneCtc`.
  - **Offline:** `Transducer` (**Parakeet TDT v2/v3/ultra/redux, Parakeet Unified offline**), `Paraformer`, `NemoEncDecCtc`, `Whisper`, `Canary`, `CohereTranscribe` (03-2026 model), `Moonshine` (v1/v2), `Qwen3ASR` (+`Hotwords`), `FunASRNano` (+`Hotwords`), `SenseVoice`, `Dolphin`, `FireRedAsr`, `FireRedAsrCtc`, `OmnilingualAsrCtc`, `MedAsrCtc`, `W2vBertCtc`, `ZipformerCtc`, `WenetCtc`, `Tdnn`.
  - **Recognizer:** `DecodingMethod` (`greedy_search` or `modified_beam_search`), `HotwordsFile`/`HotwordsBuf`/`HotwordsScore`, `ModelingUnit`.
  - **VAD:** `SileroVadModelConfig` and `TenVadModelConfig`.
  - **Also included:** punctuation models, spoken-language ID, speaker ID, and speech enhancement (GTCRN, DPDFNet).
- **Execution providers:** `cpu`, `cuda`, `coreml`, per the Go struct comment. **There is no Vulkan or ROCm path for the 780M**, so sherpa-onnx is CPU-only on this laptop while the NVIDIA driver is unloaded. Whether the prebuilt Go libraries include CUDA is **not verified**; probably not, which would mean a custom build.
- **Examples:** [go-api-examples](https://github.com/k2-fsa/sherpa-onnx/tree/master/go-api-examples) includes `real-time-speech-recognition-from-microphone`, `streaming-decode-files`, `vad-asr-*`, `non-streaming-qwen3-asr-decode-files`, `non-streaming-moonshine-v2-decode-files` and `non-streaming-cohere-transcribe-decode-files`.
- **Downsides**
  - Support for new models lags by weeks. Cohere 2.0 Nano was not supported yet.
  - Offline TDT hotword bugs were still open (section 3.3).
  - It bundles its own `libonnxruntime.so`. Do not also load a different ORT version through onnxruntime_go in the same process. **General caution, not verified for specific versions.**

### 4.2 NVIDIA NeMo-Speech.cpp (C ABI via cgo)

- [Repo](https://github.com/NVIDIA/NeMo-Speech.cpp): Apache-2.0, created 2026-07-15, ggml-based. Backends: CPU, CUDA, **Vulkan**, Metal.
- **ASR models:** Nemotron 3.5 streaming, Nemotron Speech Streaming 0.6B, Parakeet TDT 0.6B v3 (offline), Parakeet CTC 1.1B. Also built in: Silero VAD, punctuation, endpointing, ITN, live microphone.
- **C ABI** (`include/nemo_speech/asr.h`, CMake target `NeMoSpeech::ASR`):
  - `nemo_speech_asr_create`, `..._recognize_f32`
  - Streaming: `..._streaming_recognize`, `..._stream_push_f32`, `..._stream_next`, **`..._stream_finish`**, **`..._stream_force_endpoint`**, `..._result_is_final`, `..._stream_close`
  - Biasing: `nemo_speech_asr_speech_context { phrase, boost }`
- **Word boosting:** works on cache-aware RNNT (Nemotron) and CTC with the Flashlight decoder. Not on Parakeet TDT ([customization](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/docs/asr/customization.md)).
- **CPU benchmark:** section 3.1. Quantization options: q8_0 (default), q6_k, q5_k, q4_k.
- **Downsides:** a narrow model set, and no official Go binding (a cgo wrapper is needed). Whether its Vulkan backend works well on the 780M is **not verified**.

### 4.3 transcribe.cpp (C API via cgo)

- [Repo](https://github.com/handy-computer/transcribe.cpp): MIT, created 2026-04-07. One C header (`include/transcribe.h`) covers 16 model families, including:
  - Parakeet v2/v3/ultra/unified, Nemotron streaming
  - Cohere 2 / 2 Nano, Moonshine Streaming
  - Qwen3-ASR, Granite TurboCTC, Voxtral Realtime
  - Whisper, SenseVoice, Canary
- It also includes Silero VAD v6.2 and Smart Turn. Backends: **Vulkan**, CUDA, HIP, CPU.
- Official bindings are Python, TypeScript, Rust and Swift. **There is no Go binding.**
- It is the engine inside [Handy](https://github.com/cjpais/Handy), a Linux dictation app.
- Vocabulary support by family ([prompting.md](https://github.com/handy-computer/transcribe.cpp/blob/main/docs/prompting.md)):
  - Parakeet phrase boosting, offline only
  - Whisper and Qwen3: vocabulary plus context prompt
  - Granite 4.x and Fun-ASR-Nano: vocabulary
  - Canary: prefix only
  - Cohere: none
- Its catalog JSON publishes per-machine speed and WER for each GGUF (the source for the 4750U numbers in this document).

### 4.4 parakeet.cpp (mudler) (C API via cgo or dlopen)

- [Repo](https://github.com/mudler/parakeet.cpp): MIT, ggml, active (last push 2026-11-25).
- **Models:** Parakeet CTC/RNNT/TDT, v2, v3, ultra, redux, Phonon-2.5, the EOU 120M model, Nemotron 3.5 streaming, and **Nemotron-Labs Unified** (buffered streaming).
- **Also included:** VAD, diarization and sound events.
- **API:** `include/parakeet_capi.h` is a flat, exception-free C API "for dlopen, FFI and LocalAI", at ABI version 11. Because it is designed for dlopen, a pure-Go loader such as purego might work without cgo. **Not verified.**
- **Backends:** CPU, CUDA, Vulkan, Metal.

### 4.5 Moonshine Voice C API

- `moonshine-c-api.h` through cgo: streaming, keyterms, and line events (`LineStarted`, `LineTextChanged`, `LineCompleted`).
- It runs on ONNX Runtime. MIT ([docs](https://github.com/moonshine-ai/moonshine/blob/main/docs/api/c-api.md)).
- It only makes sense if Moonshine is the chosen model.

### 4.6 whisper.cpp Go bindings

- Official, in-tree ([bindings/go](https://github.com/ggml-org/whisper.cpp/tree/master/bindings/go)), maintained (v1.9.6, 2026-11-23).
- The right path only for Whisper models, which are too slow here on CPU (section 3.7).

### 4.7 onnxruntime_go

- [yalue/onnxruntime_go](https://github.com/yalue/onnxruntime_go): MIT, latest tag v1.38.0. The README says it targets the ONNX Runtime 1.31.0 C API headers "at the time of writing".
- It loads the ORT shared library dynamically.
- It is fine for Silero VAD alone. For ASR you would rewrite the feature extraction (log-mel), the transducer or AED decode loop, the tokenizer and hotword biasing yourself, which sherpa-onnx already does. **Not recommended for ASR.**

### 4.8 Sidecar process

- Needed only for Python-only stacks: NeMo for canary-qwen, vLLM for Voxtral Realtime or Qwen3 streaming, and the Kyutai server.
- It adds IPC, a Python runtime and GPU dependence.
- **Not recommended** for the CPU-first default. A local socket API for an optional GPU sidecar is a reasonable later extension.

### 4.9 GPU notes for this laptop

- **780M (Vulkan):** usable only through ggml runtimes (NeMo-Speech.cpp, transcribe.cpp, parakeet.cpp, whisper.cpp).
  - On a 4750U's older Vega iGPU, Vulkan was about 1.7× faster than its CPU for Parakeet and Nemotron, and 1.6× for Cohere Nano (transcribe.cpp catalog).
  - The 780M (RDNA3, 12 CUs) should do better. **Not verified.**
  - Vulkan model load was slower: 253 ms vs 56 ms for Cohere Nano on the 4750U. That is one more reason to keep the model warm.
- **RTX 4060 (CUDA):** when the driver is loaded, every runtime above gets much faster. RTX 4090 Nemotron streaming takes 2.3–3.4 ms per chunk ([BENCHMARK.md](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/BENCHMARK.md)). Treat CUDA as an optional accelerator, not the baseline.

---

## 5. CPU speed evidence in one place

**11 s clip, one shot, Q8_0, transcribe.cpp on a Ryzen 7 4750U (Zen 2, 8c/16t, 15 W)** **[third-party]**, from the [transcribe.cpp catalog](https://github.com/handy-computer/transcribe.cpp/tree/main/catalog). Measured 2026-09-14, except Cohere (2026-11-29) and ultra (2026-10-05).

| Model | CPU total | Vulkan (Vega iGPU) | CPU ×RT |
|---|---|---|---|
| Cohere Transcribe 2.0 Nano | **528 ms** | 339 ms | 20.8× |
| Granite 5.0 470m TurboCTC | 615 ms | 589 ms | 17.9× |
| Parakeet TDT 0.6B v2 | 696 ms | 416 ms | 15.8× |
| Parakeet TDT 0.6B v3 | 729 ms | 453 ms | 15.1× |
| parakeet-ultra | 733 ms | 455 ms | 15.0× |
| Nemotron Speech Streaming (offline mode) | 743 ms | 424 ms | 14.8× |
| Moonshine Streaming Medium (offline mode) | 817 ms | 560 ms | 13.5× |
| Qwen3-ASR 0.6B | 1,860 ms | 1,025 ms | 5.9× |
| Whisper large-v3-turbo | 9,850 ms | 4,401 ms | 1.1× |

**Streaming per-chunk cost.** NeMo-Speech.cpp, Nemotron Speech Streaming Q8_0, i7-11700K, 8 threads ([BENCHMARK.md](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/BENCHMARK.md)):

| Chunk | ms per chunk (avg / p99) | ×RT |
|---|---|---|
| 1.12 s | 42.7 / 56.4 | 19.2× |
| 160 ms | 27.0 / 28.9 | 5.6× |

**Runtime comparison.** Parakeet v3 family, EPYC 9575F, 8 cores ([parakeet-redux card](https://huggingface.co/moondream/parakeet-redux)):

| Runtime | ×RT |
|---|---|
| Photon (Redux) | 113× |
| parakeet.cpp q8_0 | 45× |
| sherpa-onnx int8 | 42× |
| onnx-asr int8 | 28× |

**Time from end of phrase to final text, Moonshine Streaming, Linux x86** (machine unspecified): Medium 269 ms, Small 165 ms, Tiny 69 ms ([moonshine-vs-whisper](https://github.com/moonshine-ai/moonshine/blob/main/docs/moonshine-vs-whisper.md)).

**Estimate for the 7840HS after key release** (CPU only; Vulkan should be lower):

| Setup | Post-release compute |
|---|---|
| Nemotron streaming, 560 ms chunk | about 35–45 ms for the last chunk, plus tail padding: **about 50–100 ms total** |
| Parakeet-family offline, sherpa int8 | about 120–200 ms per 5 s of audio |
| Cohere Nano offline, transcribe.cpp | about 120–160 ms per 5 s |
| Qwen3-ASR 0.6B offline | about 0.5–1 s per 5 s |

---

## 6. Voice activity detection

For push-to-talk, VAD is **not** on the endpointing path, because key release ends the utterance. It still helps in three ways:

- It trims leading and trailing silence, so offline decode has less audio and fewer hallucinations.
- It splits held audio at pauses so segments can be decoded early (section 7).
- It enables a future hands-free mode.

**Silero VAD v6.3** (2026-11-23, MIT) ([release notes](https://github.com/snakers4/silero-vad/releases/tag/v6.3))

- New 16 kHz and 8 kHz models, drop-in replacements with the same file names, inputs and outputs. The release notes claim:
  - 160–256 ms pauses inside speech are detected 91% of the time, up from 82%. 96–128 ms pauses: 62%, up from 38%.
  - "Faster end-of-speech detection. The median delay drops from 64 ms to near zero."
  - Fewer false positives. It is slightly stricter than v6.2 at the same threshold, so re-tune.
- `silero_vad.onnx` was re-exported with a much simpler graph: 163 nodes instead of 689, opset 16 unchanged.
- sherpa-onnx-go loads Silero through `SileroVadModelConfig` (threshold, min silence and speech durations, window size, max speech duration).
- Pointing it at the v6.3 `silero_vad.onnx` should work because the inputs and outputs are unchanged. **Not verified** with sherpa. transcribe.cpp bundles v6.2.

**TEN VAD** (Agora; v1.0 released 2025-07, repo still active in Dec 2026) ([repo](https://github.com/TEN-framework/ten-vad))

- The README claims higher precision than WebRTC VAD and Silero, faster speech-to-non-speech transitions ("Silero VAD suffers from a delay of several hundred milliseconds"), and lower compute and library size.
- Those comparisons predate Silero v6.3, whose release notes claim near-zero median end-of-speech delay. Treat the gap as **unverified** until both are measured on the app's own audio.
- It is integrated in sherpa-onnx (`TenVadModelConfig`).
- **License caveat:** "Apache 2.0 with additional conditions" ([LICENSE](https://github.com/TEN-framework/ten-vad/blob/main/LICENSE)). You may not deploy it "in a way that competes with Agora's offerings", and only "solely for your benefit and the benefit of your direct End Users". Get legal review before shipping. **Silero (MIT) is the simpler default.**

**Other options seen**

- NeMo-Speech.cpp has built-in Silero VAD and endpointing.
- parakeet.cpp has a VAD built on the Ultra/Redux head, or Silero, with a streaming API.
- transcribe.cpp ships Smart Turn (semantic turn detection).
- Parakeet Realtime EOU 120M emits `<EOU>` tokens (section 3.14).

---

## 7. Techniques for low end-of-speech latency

1. **Keep everything warm in a long-lived daemon.**
   - Load the model once and run one dummy decode at startup. The first inference pays allocation and graph setup costs, and Vulkan pays shader setup on top.
   - Keep the PipeWire capture stream open rather than opening the device on key press.
   - For long idle periods, consider `mlock` or simply keeping the process resident. The 0.5–1 GB models fit easily in 14 GB.
2. **Stream while the key is held.** With a cache-aware model:
   - Feed 10–20 ms audio frames as they arrive.
   - Call decode whenever the recognizer reports it is ready (sherpa: `IsReady` then `Decode`).
   - On key release, signal end of input (sherpa: `InputFinished`, with some trailing silence as tail padding so the last words are flushed; NeMo-Speech.cpp: `stream_finish` or `stream_force_endpoint`), drain, and read the final result.
   - What remains after release is about one chunk of compute (section 3.1).
3. **Pick the chunk size for the trade-off.**
   - 560 ms keeps accuracy close to 1.12 s: 7.07 vs 6.93 on Nemotron's card.
   - 160 ms shows partial results sooner but costs accuracy (7.67) and more total compute (5.6× vs 19.2× real time on the i7).
   - For push-to-talk, partial results only feed a preview, so a larger chunk is fine.
4. **For offline models, pre-transcribe at pauses while the key is held.**
   - Run Silero VAD on the incoming stream. When it closes a speech segment (pause of at least about 250–300 ms), decode that segment in a background goroutine.
   - On release, decode only the tail since the last pause, then join the segment texts.
   - Compute after release is bounded by the last phrase rather than the whole dictation.
   - The cost is a little cross-segment context, plus possible capitalization or punctuation seams at the joins, which need a small join fix-up.
5. **Two-pass (streaming, then accurate).**
   - Use the streaming model for the live preview and as a guaranteed fallback.
   - In parallel, run the offline model per VAD segment.
   - On release, wait for the offline tail only if its predicted decode time fits the budget. The prediction can be learned from measured ×RT on the user's own machine. Otherwise commit the streaming text for the tail.
   - RAM: two int8 0.6B models come to about 1 GB of weights.
6. **Trim silence and cap segment length.** Shorter audio means faster offline decode. Splitting very long holds at about 20–30 s keeps attention cost linear.
7. **Threads and quantization.**
   - Start with 8 threads, one per physical core, and also test 4 and 6. The 7840HS is a laptop part that throttles.
   - On CPU, Q8_0 or int8 was as fast as or faster than Q4_K_M in transcribe.cpp's measurements, and the WER cost was negligible. parakeet.cpp reports zero agreement-WER difference against NeMo at f32 and tiny differences at q8_0.
8. **Pre-roll buffer (optional).** Keep a 200–300 ms ring buffer of microphone audio so the first syllable is not clipped when the user starts speaking at the same instant as the key press. This keeps a few hundred ms of audio in RAM at all times, so make it a setting.
9. **Inject text promptly.** Inject as soon as the final text is ready. Text injection latency is a separate budget, covered in other research.

---

## 8. Custom vocabulary and hotwords (the "personal dictionary")

| Engine / runtime | Mechanism | Applies to | Status |
|---|---|---|---|
| sherpa-onnx (online) | Hotword context graph (Aho-Corasick) from `HotwordsFile` or `HotwordsBuf`, with `HotwordsScore`; needs `modified_beam_search` ([docs](https://k2-fsa.github.io/sherpa/onnx/hotwords/index.html)) | Streaming Zipformer transducers; **streaming NeMo transducers (Nemotron Speech, Nemotron 3.5, probably Parakeet Unified)** since [#3895](https://github.com/k2-fsa/sherpa-onnx/pull/3895) | Shipped (v2.0.0+). How tokenization and `ModelingUnit` are set for NeMo models: check the PR. **Not verified** |
| sherpa-onnx (offline) | Same, on the offline transducer | Parakeet TDT v2/v3/ultra, fluid-speech-pro | Usable since [#4084](https://github.com/k2-fsa/sherpa-onnx/pull/4084). Fixes [#4193](https://github.com/k2-fsa/sherpa-onnx/pull/4193), [#4276](https://github.com/k2-fsa/sherpa-onnx/pull/4276), [#4278](https://github.com/k2-fsa/sherpa-onnx/pull/4278) still open |
| sherpa-onnx | `Hotwords` prompt string | Qwen3-ASR, Fun-ASR-Nano | Shipped |
| NeMo-Speech.cpp | `speech_context {phrase, boost}` (Riva-style boosted words) | Nemotron Speech, Nemotron 3.5, Parakeet CTC 1.1B. **Not Parakeet TDT** | Shipped ([customization](https://github.com/NVIDIA/NeMo-Speech.cpp/blob/main/docs/asr/customization.md)) |
| transcribe.cpp | `vocabulary` list | Parakeet offline (logit bonus 3.0; ignored when streaming), Whisper and Qwen3 (prompt), Granite 4.x, Fun-ASR-Nano | Shipped ([prompting.md](https://github.com/handy-computer/transcribe.cpp/blob/main/docs/prompting.md)) |
| Moonshine Voice | `set_keyterms` (default boost 2.0) | Moonshine streaming models | Shipped ([domain customization](https://github.com/moonshine-ai/moonshine/blob/main/docs/models/domain-customization.md)) |
| whisper.cpp | `initial_prompt` | Whisper | Soft bias only |
| Cohere Transcribe 2.0 Nano | none ("custom vocabulary lists are not supported") | | [card](https://huggingface.co/CohereLabs/cohere-transcribe-2.0-nano) |
| Kyutai, Voxtral Realtime, Granite 5.0 TurboCTC | none documented in the sources read | | **Not verified** |
| Vosk | Runtime grammar or phrase list (restricts rather than boosts) | Kaldi models | **Not verified** in this pass |

**App-level fallback that works with every engine:** after decoding, replace text against the user's dictionary using case-insensitive and phonetic or fuzzy matching, for example "kubectl" spoken as "cube cuddle". Combine it with engine biasing where that exists. This also covers engines without biasing, such as Cohere Nano.

---

## 9. Comparison table

### 9.1 Accuracy and capabilities

The leaderboard average is v1.18.1, 9 sets including 2 private, unless a version is named. LibriSpeech is from leaderboard v1.13.2 unless marked "card". RTFx is on an H200 GPU and is shown for relative throughput only.

| Model | Leaderboard avg | RTFx (H200) | LibriSpeech clean / other | Streaming | P&C | Languages |
|---|---|---|---|---|---|---|
| Cohere Transcribe 2.0 Nano (2026-12) | **5.77** | 20471 | n/a | No | believed yes (sherpa's config for the 03-2026 model has `UsePunct`; the nano card describes verbatim and clean modes) | 14 |
| fluid-speech-pro (2026-11) | **6.06** | 3690 | n/a | No | Yes | 25 EU |
| Qwen3-ASR-1.7B | 6.15 | 836 | 1.26 / 2.94 | vLLM only | believed yes | 30 + 22 dialects |
| parakeet-ultra (2026-09) | 6.56 | 1198 | n/a | No | Yes | 25 EU |
| canary-qwen-2.5b | 6.92 | 882 | 1.23 / 2.63 | No | Yes | en |
| Parakeet TDT 0.6B v2 | 6.93 | 6148 | 1.28 / 2.73 | No | Yes | en |
| Parakeet TDT 0.6B v3 | 7.04 | 6322 | 1.52 / 3.13 | No | Yes | 25 EU |
| Qwen3-ASR-0.6B | 7.07 | 750 | 1.70 / 4.01 | vLLM only | believed yes | 30 + 22 |
| Granite 5.0 470m TurboCTC | 7.41 | 21435 | 1.48 / 2.71 | No | Yes | 7 |
| **Nemotron Speech Streaming EN 0.6B** | **7.47** | 1116 | 1.89 / 4.35 | **Yes, cache-aware (80–1120 ms)** | Yes | en |
| Parakeet Unified EN 0.6B (2026-04) | not listed (card offline 5.91 classic) | n/a | 1.63 / 3.11 (card) | Yes, buffered (160 ms–2.08 s) | Yes | en |
| Nemotron-Labs Unified 0.6B (2026-10) | not listed | n/a | n/a | Yes, buffered (≥160 ms) | Yes | 25 EU |
| Moonshine Streaming Medium | 7.69 (v1.5.0) | 2681 | 1.67 / 4.6 (v1.5.0) | **Yes, sliding window** | believed yes | en |
| Moonshine Streaming Small | 8.46 (v1.5.0) | 3206 | 2.07 / 6.37 (v1.5.0) | Yes | believed yes | en |
| canary-1b-flash | 6.71 (v1.5.0) | 2126 | 1.20 / 2.52 | No | Yes | en, de, es, fr |
| canary-180m-flash | 7.23 (v1.5.0) | 2484 | 1.52 / 3.41 | No | Yes | en, de, es, fr |
| Kyutai stt-2.6b-en | 6.97 (v1.5.0) | 133 | 1.37 / 3.99 | Yes (2.5 s delay) | Yes | en |
| Kyutai stt-1b-en_fr | n/a | n/a | n/a | Yes (0.5 s delay) | Yes | en, fr |
| Whisper large-v3-turbo | 8.75 | 809 | 2.13 / 3.71 | Chunked only | Yes | 99 |
| distil-large-v3.5 | 6.79 (v1.13.2, 11 sets) | 887 | 1.94 / 4.52 | Chunked only | Yes | en |
| Voxtral Mini 4B Realtime | 9.72 | 103 | 1.62 / 4.94 | Yes (80 ms–2.4 s) | believed yes | 13 |
| Nemotron 3.5 ASR Streaming 0.6B | 11.09 | 1353 | 2.83 / 6.79 | Yes, cache-aware | Yes | 40 locales |
| SenseVoice Small | n/a | n/a | n/a | No (NAR) | via ITN | zh, en, yue, ja, ko |
| Vosk en-us-0.22 | n/a | n/a | 5.69 (Vosk page) | Yes | No | many |

### 9.2 Deployment

The "CPU evidence" column is the 11 s clip on a Ryzen 4750U through transcribe.cpp, unless noted.

| Model | Params / download | License | CPU evidence | Biasing | Go path |
|---|---|---|---|---|---|
| Nemotron Speech Streaming EN 0.6B | 0.6B / int8 464 MB, Q8 730 MB | NVIDIA Open Model License | **27–43 ms per chunk** (i7-11700K) | sherpa hotwords; NeMo-Speech.cpp boosting | **sherpa-onnx-go**; NeMo-Speech.cpp, transcribe.cpp or parakeet.cpp via cgo |
| Parakeet Unified EN 0.6B | 0.6B / int8 501 MB | NVIDIA Open Model License | none found | sherpa streaming hotwords (probable) | sherpa-onnx-go; transcribe.cpp; parakeet.cpp |
| fluid-speech-pro | 0.63B / ONNX from vendor | CC-BY-4.0 | same class as v3 (estimate) | sherpa TDT hotwords (open fixes) | sherpa-onnx-go (vendor ONNX, compatibility unverified); parakeet.cpp |
| parakeet-ultra | 0.6B / int8 487 MB, Q8 740 MB | CC-BY-4.0 | 733 ms | sherpa TDT hotwords; transcribe.cpp offline boost | sherpa-onnx-go; transcribe.cpp; parakeet.cpp |
| Parakeet TDT 0.6B v2 | 0.6B / int8 482 MB, Q8 730 MB | CC-BY-4.0 | 696 ms; sherpa int8 42× (Zen 5, v3 family) | same | sherpa-onnx-go; transcribe.cpp; parakeet.cpp |
| Parakeet TDT 0.6B v3 | 0.6B / int8 487 MB | CC-BY-4.0 | 729 ms | same | same |
| Cohere Transcribe 2.0 Nano | 456M / Q8 528 MB | Apache-2.0 | **528 ms** (339 ms Vulkan) | **none** | transcribe.cpp or CrispASR via cgo |
| Granite 5.0 470m TurboCTC | 473M / Q8 506 MB | Apache-2.0 (`-nc`: NC) | 615 ms | none found | transcribe.cpp via cgo |
| Qwen3-ASR-0.6B | 0.78B / int8 879 MB | Apache-2.0 | 1,860 ms | prompt hotwords | sherpa-onnx-go; transcribe.cpp |
| Moonshine Streaming Medium | 245M / Q8 296 MB | MIT | 269 ms after phrase end (Moonshine, Linux x86) | keyterms | Moonshine C API via cgo; transcribe.cpp |
| Nemotron 3.5 Streaming | 0.6B / int8 475 MB | OpenMDW-1.1 | 30.8× offline (9950X3D) | NeMo-Speech.cpp boosting; sherpa hotwords | sherpa-onnx-go; NeMo-Speech.cpp |
| Nemotron-Labs Unified | 0.6B | OpenMDW-1.1 | none found | not verified | parakeet.cpp via cgo |
| canary-180m-flash | 182M / int8 154 MB | CC-BY-4.0 | none found | none | sherpa-onnx-go |
| Whisper large-v3-turbo | 809M / Q8 886 MB | MIT | **9,850 ms** | initial prompt | whisper.cpp Go bindings |
| Voxtral Mini 4B Realtime | ~4.4B | Apache-2.0 | none (too big for CPU, estimate) | none | sidecar or transcribe.cpp |
| Kyutai STT | 1B / 2.6B | CC-BY-4.0 | none | none | sidecar |
| SenseVoice Small | ≈ Whisper-Small size | FunASR model license | card: 70 ms per 10 s (hardware unstated) | none | sherpa-onnx-go |
| Vosk en-us-0.22 | 1.8 GB (lgraph 128 MB) | Apache-2.0 | n/a | grammar (unverified) | vosk-api Go; sherpa (ONNX conversions) |

---

## 10. Recommendations

### 10.1 Default engine: English-first, CPU-first, under 300 ms after key release

**Nemotron Speech Streaming EN 0.6B, int8, 560 ms chunk, through sherpa-onnx-go `OnlineRecognizer` with `modified_beam_search` and hotwords.**

Why this one:

- **Latency is constant.** It is true cache-aware streaming, so only the last chunk is left after release. NeMo-Speech.cpp measured 27–43 ms per chunk on an 8-thread desktop CPU.
  - **Estimate:** about 50–100 ms of compute after release on the 7840HS, with room under 300 ms for audio buffering and text injection, even for a 60 s hold.
  - No offline model can promise that on CPU without segmenting.
- **It has what dictation needs.** Punctuation and capitalization are built in. The personal dictionary is supported through hotwords in sherpa (since v2.0.0) and through word boosting in NeMo-Speech.cpp.
- **It is easy to deploy.** One official Go module with prebuilt libraries. The int8 model is about 464 MB. The license allows commercial use.
- **The trade-off** is accuracy: 7.47 on the leaderboard against 6.06–6.93 for the best offline 0.6B models. That is about 8% more errors than Parakeet v2 and about 23% more than fluid-speech-pro.

**First A/B to run:** Parakeet Unified EN 0.6B streaming at 560 ms, using the same sherpa-onnx-go code path with a different asset. Its card claims 6.52 vs 7.07 at 0.56 s. Check three things: CPU cost per step, which is buffered rather than cache-aware; whether hotwords work; and post-release latency on this laptop.

**Phase-2 accuracy upgrade:** two-pass (section 7, item 5) with **fluid-speech-pro**, or **parakeet-ultra** if the vendor ONNX export gives trouble in sherpa. Both use sherpa-onnx-go `OfflineRecognizer`.

- Re-decode each VAD segment in the background while the key is held.
- On release, use the offline text for the tail only if it can finish within budget.
- Otherwise keep the streaming text.

**Single-model alternative**, if streaming quality disappoints: fluid-speech-pro offline with VAD pre-transcription at pauses (section 7, item 4). Expect under 300 ms whenever the last phrase is shorter than roughly 6–10 s on CPU. **Estimate; measure.** Expect better still on Vulkan through a ggml runtime.

**Not the default, and why:**

- **Cohere Transcribe 2.0 Nano:** the most accurate small model, but no streaming, **no vocabulary biasing**, no sherpa support yet, and only 4 days old.
- **Moonshine Medium:** less accurate, and needs its own C API.
- **Whisper and Qwen3:** too slow on this CPU.

### 10.2 Multilingual option

- **Default: fluid-speech-pro**, offline per VAD segment through sherpa-onnx-go.
  - 25 European languages, detected automatically. CC-BY-4.0.
  - The card claims 12% fewer errors than Parakeet v3 on the leaderboard's multilingual track and about 20% fewer on FLEURS.
  - Same code path and same speed class as the English offline pass.
  - Fallback if the vendor ONNX does not load: **parakeet-ultra**, which has an official sherpa asset (FLEURS-25 9.55 vs 11.62 for v3).
- **If CJK, Arabic, Korean or Vietnamese is needed: Cohere Transcribe 2.0 Nano** through transcribe.cpp via cgo. 14 languages, FLEURS-14 4.51, Apache-2.0. It is the fastest model measured on the 4750U, but has no biasing and no streaming.
  - Qwen3-ASR covers more languages and has prompt hotwords, but is 3–4× slower on CPU.
- **If multilingual *streaming* is required:**
  - **Nemotron 3.5 ASR Streaming** (40 locales) through sherpa-onnx-go or NeMo-Speech.cpp, with boosting. Expect noticeably worse accuracy: 11.09 English avg, 10.89 multilingual.
  - Or the newer **Nemotron-Labs Unified ASR** (25 European languages, down to 160 ms) through parakeet.cpp. It is not on the leaderboard; the vendor claims it beats Nemotron 3.5 streaming.

### 10.3 Go integration path

1. **sherpa-onnx-go** (`github.com/k2-fsa/sherpa-onnx-go` v2.0.3) as the only backend in v1. It provides:
   - streaming and offline recognizers
   - Silero VAD
   - hotwords
   - Nemotron, Parakeet-family, Canary, Moonshine (offline), Qwen3 and Cohere 03-2026 models
2. **Wrap the engine behind a small Go interface** so the app never imports sherpa types directly. Sketch: `NewStream()`, `Accept(pcm []float32)`, `Partial() string`, `Finish(ctx) (Result, error)`, `SetVocabulary([]Term)`.
3. **Second backend, when needed:** a thin cgo wrapper over one ggml C API, for Vulkan on the 780M, Cohere Nano or Nemotron-Labs Unified.
   - **transcribe.cpp** has the broadest model set, one header, MIT, and is already used by a Linux dictation app.
   - **NeMo-Speech.cpp** is NVIDIA-official and has the best Nemotron streaming features (boosting, `force_endpoint`).
   - **parakeet.cpp** has a dlopen-friendly C ABI and supports Unified models.
   - Link only one ggml-based library per process to avoid duplicate-symbol and version clashes. **General caution, not verified.**
4. **Avoid in v1:**
   - onnxruntime_go for ASR, since it means reimplementing decoders
   - whisper.cpp, which is too slow here
   - Python sidecars

### 10.4 First measurements to run on the 7840HS

These turn the estimates above into numbers.

1. sherpa-onnx-go, Nemotron streaming at 160, 560 and 1120 ms, 4 and 8 threads. Measure release-to-final-text for 2, 5, 10 and 30 s holds.
2. sherpa-onnx-go offline: parakeet-ultra, fluid-speech-pro ONNX and Parakeet v2. Measure decode time against audio length; this gives the ×RT for the two-pass budget.
3. transcribe.cpp CLI on **Vulkan (780M)** against CPU, for Parakeet v2 and Cohere 2.0 Nano. This decides whether a ggml backend is worth adding.
4. Hotword effect. Use 20–50 personal-dictionary terms and record about 50 phrases containing them. Score term recall and overall WER, with and without hotwords, for Nemotron streaming in sherpa and Parakeet TDT offline in sherpa.
5. Silero v6.3 against TEN VAD: segment boundaries on real dictation, measured as the pause-to-segment-close delay.

---

## 11. Unverified claims and open questions

- **No benchmark covers the 7840HS or the 780M.** All latency figures for the target machine are estimates scaled from the 4750U, i7-11700K, EPYC 9575F or 9950X3D.
- Which chunk size the leaderboard used for the Nemotron Speech Streaming (7.47) and Nemotron 3.5 (11.09) entries.
- Whether fluid-speech-pro's ONNX export, which has one extra block over v3, loads in sherpa-onnx-go's NeMo transducer path. Its card claims sherpa-onnx compatibility.
- Whether sherpa-onnx streaming hotwords (#3895) apply to Parakeet Unified streaming, and how NeMo BPE tokenization is set up for hotwords in Go (`ModelingUnit` and BPE vocabulary).
- How stable offline TDT hotwords are in sherpa-onnx while #4193, #4276 and #4278 are open.
- Whether Silero v6.3's `silero_vad.onnx` drops into sherpa-onnx unchanged. The release notes say inputs and outputs are unchanged.
- TEN VAD's claimed latency and precision advantage over Silero v6.3, which it was not compared against. TEN VAD's extra license conditions need legal review.
- Punctuation output for Moonshine, Qwen3-ASR and Voxtral is believed but not stated on the cards read.
- The license terms of Kroko (gated), SenseVoice (FunASR model license) and Phonon-2.5. The Photon runtime used for parakeet-redux's 113× figure.
- Whether the prebuilt sherpa-onnx-go Linux libraries include CUDA. Probably not.
- Whether parakeet.cpp's C API can be loaded with purego (no cgo).
- Vosk runtime grammar support (from prior knowledge; not re-checked).
- The hardware behind Moonshine's "Linux x86" latency figures.
- Cohere Transcribe 2.0 Nano is days old. Runtime support (sherpa-onnx, transcribe.cpp maturity) and real-world robustness are still settling.
