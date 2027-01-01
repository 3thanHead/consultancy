---
name: comfyui
description: Run ComfyUI headless on the home lab (WSL) for the agents' pictures and video, install its models, and add or change the workflow files (uses) the image agent runs. Use when asked to set up or fix ComfyUI, download an image or video model, export a ComfyUI workflow, add a new use such as image-to-image or a clip type, or change sizes, steps or models in a workflow.
---

# ComfyUI on the home lab

The agents make pictures (and, with #555, clips) with ComfyUI on the home lab's GPU, so each one costs nothing. The image agent ([apps/agents/README.md](../../../apps/agents/README.md), "The image agent") runs one ComfyUI **workflow per use**. Each use is a file in `apps/agents/internal/agents/images/workflows/`, and code in `apps/agents/internal/comfyui` loads, fills and queues it.

Nothing here costs money. Don't add a paid image or video API without the owner's approval (`CLAUDE.md`, "Cloud cost rule").

## What runs where

| Piece | Where |
|---|---|
| ComfyUI | `~/ComfyUI` in WSL: a git clone with its own `.venv` (PyTorch for CUDA 12.8) |
| The service | `~/.config/systemd/user/comfyui.service`, a systemd user service that starts with WSL and listens only on `127.0.0.1:8188` |
| Models | `~/ComfyUI/models/<kind>/`: `diffusion_models`, `text_encoders`, `vae`, `loras`... |
| Workflows the agents run | `apps/agents/internal/agents/images/workflows/<use>.json`, in the repo |
| The agents | `AGENTS_COMFYUI_URL=http://127.0.0.1:8188` (the default). The image agent always runs here: with no ComfyUI or a missing model, a run fails and says so |

```sh
systemctl --user status comfyui      # is it up?
systemctl --user restart comfyui     # after adding models or custom nodes
journalctl --user -u comfyui -f      # its log
curl -s 127.0.0.1:8188/system_stats  # version, GPU and free VRAM
```

The service runs with `--disable-smart-memory`, so ComfyUI moves models off the GPU after each job and Ollama can use the GPU in between. It runs with no browser window. To use ComfyUI's editor anyway, open http://localhost:8188 in a Windows browser: WSL forwards localhost.

## Install ComfyUI (once per worker)

Run these in WSL on the worker. They install only into `~/ComfyUI` and the user's systemd folder, with no `sudo`:

```sh
git clone https://github.com/comfyanonymous/ComfyUI ~/ComfyUI
cd ~/ComfyUI
python3 -m venv .venv
.venv/bin/pip install torch torchvision torchaudio --index-url https://download.pytorch.org/whl/cu128
.venv/bin/pip install -r requirements.txt "huggingface_hub[cli]"
```

Then write the service file, as above (`ExecStart=%h/ComfyUI/.venv/bin/python main.py --listen 127.0.0.1 --port 8188 --disable-auto-launch --disable-smart-memory --preview-method none`, `Restart=on-failure`), and start it with `systemctl --user daemon-reload && systemctl --user enable --now comfyui`. Check that `nvidia-smi` works in WSL first: the Windows NVIDIA driver provides CUDA to WSL.

Keep `--listen 127.0.0.1`. ComfyUI has no login, and anyone who can reach it can run code through custom nodes. The cloud reaches it only through the relay and the tunnel (#301).

## Install a model

Download with the `hf` CLI from the venv, straight into the model's folder:

```sh
cd ~/ComfyUI
HF_HUB_DISABLE_XET=1 .venv/bin/hf download black-forest-labs/flux-3-image-klein-comfy \
  diffusion_models/flux3-image-klein-int8-convrot.safetensors \
  text_encoders/qwen3vl_4b_int8_convrot.safetensors \
  vae/flux2-vae.safetensors --local-dir models
systemctl --user restart comfyui
```

- **Gated models** (FLUX is one) need the owner to accept the licence on the model's Hugging Face page, and to sign in once with a **Read** token: `! ~/ComfyUI/.venv/bin/hf auth login`, typed by the owner in the Claude Code prompt, so the token never passes through Claude. Never print, copy or commit `~/.cache/huggingface/token`.
- **`HF_HUB_DISABLE_XET=1`**: downloads through Xet stalled at 0 bytes on this worker, and plain HTTPS works. If a download stops, delete its `.incomplete` and `.lock` files under `models/.cache/huggingface/` and run it again: finished files are skipped.
- **Fit the GPU.** The worker has 12 GB. Pick int8 or fp8 builds: the FLUX 3 Image Klein int8 model (5.8 GB) and its text encoder (4.9 GB) fit, and ComfyUI loads them in turn. A bigger model needs the owner's OK, because it slows every job and leaves no room for Ollama.
- **Check ComfyUI sees it:** `curl -s 127.0.0.1:8188/models/diffusion_models` (or `text_encoders`, `vae`...) lists the files it found.
- **Custom nodes** (FramePack's `ComfyUI-FramePackWrapper` for #555): `git clone` them into `~/ComfyUI/custom_nodes/`, run `.venv/bin/pip install -r custom_nodes/<node>/requirements.txt`, and restart. Install only nodes the owner has agreed to: a node is code that runs with the worker's access. Check the log for `IMPORT FAILED` after the restart (`journalctl --user -u comfyui | grep -i "import failed"`).
- **FramePack** runs kijai's `ComfyUI-FramePackWrapper` at commit `a0eeaa6`, with `diffusers==0.43.0`. That commit imports `LayerNorm` from diffusers, which newer diffusers dropped, so patch `diffusers_helper/dit_common.py`: take `LayerNorm` out of the `diffusers.models.normalization` import and add `LayerNorm = torch.nn.LayerNorm` below it. Its models (about 27 GB):

  | File | From | Into `models/` |
  |---|---|---|
  | `FramePackI2V_HY_fp8_e4m3fn.safetensors` | `Kijai/HunyuanVideo_comfy` | `diffusion_models` |
  | `llava_llama3_fp8_scaled.safetensors`, `clip_l.safetensors` | `Comfy-Org/HunyuanVideo_repackaged`, `split_files/text_encoders/` | `text_encoders` |
  | `hunyuan_video_vae_bf16.safetensors` | `Comfy-Org/HunyuanVideo_repackaged`, `split_files/vae/` | `vae` |
  | `sigclip_vision_patch14_384.safetensors` | `Comfy-Org/sigclip_vision_384` | `clip_vision` |

  A file in a repo's subfolder downloads into that subfolder under `--local-dir`, so download into a staging folder and move it into place.

## Add or change a use

A use is one workflow file. Adding a file adds a use, with no code change. The agents chat app lists it in the image agent's "Use" menu.

1. **Build the graph.** Start from the model's official workflow (FLUX 3 Image Klein's is in `~/ComfyUI/flux3-klein/workflows/`) or an existing use. Open it in ComfyUI's editor, change it, and run it once there.
2. **Export it in API format.** In the editor: Workflow → Export (API). The API format is a flat map of node id to `{"class_type", "inputs"}`. The editor's normal save format (with `nodes` and `links`) won't load, and neither will a graph that uses subgraphs: expand them first. Without the editor, convert by hand: each node's widget values become named `inputs`, and each link becomes `["<node id>", <output index>]`.
3. **Wrap it in a workflow file** at `apps/agents/internal/agents/images/workflows/<use>.json`. The name is lower case letters, digits and dashes, and it is the use's name:

   ```json
   {
     "description": "What it makes and how long it takes, for staff picking a use.",
     "inputs": {
       "prompt": { "type": "string", "max_length": 1000, "targets": [{ "node": "104", "input": "text" }] },
       "width":  { "type": "integer", "default": 1024, "min": 256, "max": 2048, "multiple_of": 16,
                   "targets": [{ "node": "106", "input": "width" }, { "node": "132", "input": "width" }] },
       "seed":   { "type": "integer", "min": 0, "max": 9007199254740991, "targets": [{ "node": "107", "input": "seed" }] }
     },
     "output": "9",
     "graph": { "...": "the exported API graph" }
   }
   ```

   - `inputs` are what a run sets, each written into every node input in its `targets`: a size often goes into both the empty latent and the sampler's shift. The image agent sets `prompt` (which every image use needs), `width`, `height` and `seed`; a use can leave out any but `prompt`. An input with no `default` must be given, except `seed`, which the agent picks at random.
   - `output` is the node whose files are kept. Use a **PreviewImage** node, not SaveImage: it writes to ComfyUI's temp folder, so copies don't pile up in `~/ComfyUI/output`. The agent keeps the picture in storage.
   - Everything else (the model files, steps, sampler, cfg) stays fixed in `graph`. A new value staff should set, such as a style strength or an input image, needs a field in the image agent's `Input` (`images.go`), or a new agent for a new kind of job, such as a skit builder (#644).
4. **Check it:** `make test-agents` loads every workflow file and fails on a broken one: a target node or input that isn't in the graph, a missing output node, an unknown field, or a default outside its limits. The service also refuses to start with one.
5. **Run it for real** on ComfyUI, free on the worker, on a spare port so it doesn't clash with `make dev`:

   ```sh
   cd apps/agents && go build -o /tmp/agents ./cmd/agents
   PORT=18083 AGENTS_STORAGE_DIR=/tmp/media /tmp/agents &
   curl -s -X POST localhost:18083/v1/agents/images/runs -d '{"prompt": "a red door, no text", "use": "<use>", "seed": 1}'
   curl -s -o /tmp/out.png localhost:18083/v1/agents/files/<key from the reply>
   kill %1
   ```

   Look at the picture. If the use changes something staff see, update "The image agent" in the agents README.

## When it fails

| The run says | Fix |
|---|---|
| `ComfyUI isn't reachable at ...` | `systemctl --user start comfyui`; check `journalctl --user -u comfyui` |
| `ComfyUI refused the workflow ... Value not in list: unet_name: '...' (a model file is missing ...)` | That model file isn't in `~/ComfyUI/models/`: install it (above) or fix the name in the workflow |
| `ComfyUI refused the workflow ... node N (Class): ...` for an unknown class | A custom node is missing: install it, or the export came from a newer ComfyUI (`git pull` and reinstall the requirements) |
| `ComfyUI failed: node N (KSampler): CUDA out of memory` | Something else holds the GPU (`nvidia-smi`; often Ollama with a model loaded): wait, or unload it with `ollama stop <model>`. Or pick a smaller size |
| `ComfyUI didn't finish ... within 5m0s` | The queue was long or the job was slow; raise `AGENTS_COMFYUI_TIMEOUT`. A job still queued was taken off the queue |
