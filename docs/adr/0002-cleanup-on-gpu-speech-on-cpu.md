# Cleanup on the GPU, speech recognition on the CPU

The user's priority is to keep models out of system RAM by holding them in GPU memory. We apply that to the Cleanup model, which is the heavy one: it runs on a discrete GPU and stays resident in GPU memory. NVIDIA (CUDA) is the primary target and benchmark reference, other discrete GPUs are supported through Vulkan, and CPU is a slow fallback. Integrated GPUs that share system RAM (e.g. Radeon 780M) don't count as "GPU" here. The default Cleanup model must fit in 3 GB of GPU memory, leaving room for games and other GPU work on an 8 GB card; larger models are opt-in.

Speech recognition deliberately runs on the CPU, which is a deviation from that priority. A streaming model (Nemotron Speech Streaming 0.6B, int8, via sherpa-onnx) decodes each 560 ms chunk while the user speaks, so only the last chunk remains after release. Measured on the maintainer's laptop (Ryzen 7 7840HS, 4 CPU threads, 560 ms chunk variant): each chunk decodes in about 65 ms (max 77 ms), the final chunk in about 60–90 ms, and release-to-text is about 165 ms including 100 ms of trailing audio. The cost is about 0.9 GB of resident memory with the model loaded (885–985 MB depending on thread count), more than the 0.5–0.8 GB first estimated. In return:

- recognition is instant even while the discrete GPU is asleep;
- sherpa-onnx's prebuilt CPU Go libraries need no custom CUDA build;
- streaming hotword biasing works, which the personal dictionary relies on;
- the whole GPU budget goes to Cleanup.

## Considered options

- **Speech recognition on the GPU too, via transcribe.cpp (ggml, CUDA/Vulkan).** It has a wider model catalogue, but needs a custom Go binding and a CUDA build, has no streaming hotword biasing, and its ggml copy could clash with llama.cpp's in one process.

## Consequences

- On hybrid-graphics laptops, keeping the Cleanup model resident keeps the discrete GPU awake. Default: stay resident on AC power; unload after 10 idle minutes on battery. Both timeouts are configurable, and the first Cleanup after an unload pays a reload of roughly 1–3 s. Speech recognition is unaffected.
- A resident model is not an awake GPU: a laptop GPU drops its clocks within seconds of idling. Measured on an RTX 4060 Laptop, the release request's prompt took 60 ms awake, 200 ms after 2 s idle and 1.3 s after 15 s, which made long Dictations miss their Cleanup deadline. So while a Dictation listens, the service re-sends the Style's cached prompt prefix every second (a token or two of work), keeping the GPU awake only for that time.
- If a future speech model needs a GPU, sherpa-onnx's CUDA provider (custom build) or a ggml runtime behind the same engine interface are the routes.
