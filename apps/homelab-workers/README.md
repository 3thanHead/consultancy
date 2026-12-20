# homelab-workers

Runs on a home lab worker, in front of Ollama, and serves the worker's models to the tunnel (#303), only to callers with the worker's token. Ollama has no authentication of its own, so both stay on the machine:

```
caller (agents service, #538) ─▶ relay VM ─▶ reverse SSH tunnel ─▶ 127.0.0.1:8084 homelab-workers ─▶ 127.0.0.1:11434 Ollama
                                                                     checks "Authorization: Bearer <token>"
```

- **Listens only on this machine,** on `127.0.0.1:8084`. It refuses to start on an address other machines could reach, and refuses an Ollama URL that isn't on this machine either.
- **Every call needs the token:** `Authorization: Bearer <token>`. Without it, or with the wrong one, the answer is 401. With no token set, every call gets 503. The token isn't passed on to Ollama.
- **Only model calls pass through,** unchanged and streamed as Ollama sends them:
  - OpenAI-compatible, which the agents service uses: `/v1/chat/completions`, `/v1/completions`, `/v1/embeddings`, `/v1/models`, and `GET /v1/models/{name}`;
  - Ollama's own: `/api/chat`, `/api/generate`, `/api/embed`, `/api/embeddings`, `/api/tags`, `/api/show`, `/api/ps` and `/api/version`.

  Managing models (`pull`, `push`, `create`, `copy`, `delete`, blobs) gets 404, so a caller can't fill the disk or remove a model. The worker's owner does that on the machine, with `ollama`.
- **Answers:** a call that takes longer than `HOMELAB_WORKERS_TIMEOUT` gets 504, Ollama being down gets 502, and a body over 32 MiB gets 413.
- `/healthz` and `/readyz` need no token. `/readyz` answers 503 while Ollama is down.

The first worker is the owner's laptop: an RTX 5070 Ti with 12 GB, running Ollama in WSL.

## Settings

| Variable | Default | What it is |
|---|---|---|
| `HOMELAB_WORKERS_TOKEN` | none | The bearer token callers send. A secret: never commit it. |
| `HOMELAB_WORKERS_OLLAMA_URL` | `http://127.0.0.1:11434` | Ollama's address, on this machine |
| `HOMELAB_WORKERS_TIMEOUT` | `5m` | The longest one call may take, including a streamed answer |
| `LISTEN_HOST` | `127.0.0.1` | A loopback address: `127.0.0.1`, `::1` or `localhost` |
| `PORT` | `8084` | The port the tunnel forwards to |

## Run it locally

`make dev` runs it with the other services, with the token from `.env`, in front of your local Ollama if you have one. To run it alone, use `make run-homelab-workers`. It isn't in docker-compose: it runs on a worker, not in the cloud, and inside a container it could only listen on the container's own loopback.

## Set up a worker

On the worker, in WSL (Ubuntu), from a checkout of this repo:

1. **Turn on systemd in WSL,** so Ollama and the proxy start by themselves. Put this in `/etc/wsl.conf`, then run `wsl.exe --shutdown` from Windows and open WSL again:
   ```ini
   [boot]
   systemd=true
   ```
2. **Check the GPU.** Install only the NVIDIA driver on Windows; WSL uses it, and needs no Linux driver. `nvidia-smi` in WSL should list the GPU.
3. **Install Ollama.** Its install script adds the `ollama` systemd service, listening on `127.0.0.1:11434`:
   ```sh
   curl -fsSL https://ollama.com/install.sh | sh
   ```
   Give the agents a long enough context (the agents README explains why). Run `sudo systemctl edit ollama`, add the lines below, then run `sudo systemctl restart ollama`. Never set `OLLAMA_HOST` there: Ollama would then listen on other addresses.
   ```ini
   [Service]
   Environment="OLLAMA_CONTEXT_LENGTH=32768"
   ```
4. **Pull the models.** #537 picks the agents' default. Until it does, pull the three candidates that fit 12 GB, about 30 GB of disk in all:
   ```sh
   ollama pull gpt-oss:20b
   ollama pull qwen3:14b
   ollama pull gemma3:12b
   ```
5. **Install the proxy, with a new token:**
   ```sh
   make build-homelab-workers
   sudo install -m 755 bin/homelab-workers /usr/local/bin/homelab-workers
   sudo install -m 600 apps/homelab-workers/deploy/homelab-workers.env.example /etc/homelab-workers.env
   sudo sed -i "s/^HOMELAB_WORKERS_TOKEN=$/HOMELAB_WORKERS_TOKEN=$(openssl rand -hex 32)/" /etc/homelab-workers.env
   sudo install -m 644 apps/homelab-workers/deploy/homelab-workers.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now homelab-workers
   ```
   To update the proxy later, run the build and the first `install` line again, then `sudo systemctl restart homelab-workers`.
6. **Start it with Windows.** systemd starts Ollama and the proxy whenever WSL starts. WSL itself starts only when something runs in it, and stops a while after the last thing does. To start it at log on and keep it running, create a task, giving your distro's name from `wsl.exe -l`:
   ```bat
   schtasks /Create /TN "Home lab worker" /SC ONLOGON /TR "wsl.exe -d Ubuntu --exec sleep infinity"
   ```
   In Task Scheduler, pick "Run whether user is logged on or not" on the task to hide its window.

To give the token to a caller, read it with `sudo grep HOMELAB_WORKERS_TOKEN /etc/homelab-workers.env`. The agents service sends it as `AGENTS_OLLAMA_API_KEY` once it reaches the worker through the tunnel (#538). Locally, the agents call Ollama directly and need none. To change the token, edit the file, restart the service, and give callers the new one.

## Check a worker

```sh
T=$(sudo sed -n 's/^HOMELAB_WORKERS_TOKEN=//p' /etc/homelab-workers.env)

# Both listen on 127.0.0.1 only
ss -ltn | grep -E ':(11434|8084) '

# 401 without the token, 404 for managing models
curl -s -o /dev/null -w '%{http_code}\n' localhost:8084/v1/models
curl -s -o /dev/null -w '%{http_code}\n' -H "Authorization: Bearer $T" -X POST localhost:8084/api/pull -d '{}'

# The models answer with the token
curl -s -H "Authorization: Bearer $T" localhost:8084/v1/models
curl -s -H "Authorization: Bearer $T" localhost:8084/v1/chat/completions \
  -d '{"model":"gemma3:12b","messages":[{"role":"user","content":"Say hi in three words."}]}'

# Ready while Ollama is up
curl -s localhost:8084/readyz
```

From another machine on the home network, `curl -m 5 http://<worker-ip>:8084/healthz` and `curl -m 5 http://<worker-ip>:11434/api/version` both fail to connect.

Logs: `journalctl -u homelab-workers` (every request, with its status; never the token) and `journalctl -u ollama`.
