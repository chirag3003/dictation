# The Cleanup LLM runs in a llama-server child process

The background service supervises a `llama-server` child process (localhost only) for the Cleanup LLM. It does not embed llama.cpp and does not depend on Ollama. Inference speed is the same in all three, and a localhost round trip costs about 1 ms. What decides it is resources: only ending the process frees the CUDA context (about 200–400 MB of VRAM), so only a child process lets a hybrid laptop's discrete GPU sleep after the battery-idle unload in ADR 0002.

## Considered options

- **llama.cpp embedded through cgo.** It has no extra process, but the CUDA context stays allocated after the model is freed, a GPU driver crash takes speech recognition down with it, and the service would need a separate build for each GPU backend.
- **Ollama.** It is an extra system service for users to install, with its own residency policy that we can't control.

## Consequences

- Packaging ships `llama-server` builds for CUDA, Vulkan and CPU, and the service picks one at runtime.
- If the child crashes or misses the deadline, the Dictation gets the rules-only Cleanup text and the service restarts the child.
- Spawning the child adds about 100 ms to the 1–3 s model reload.
