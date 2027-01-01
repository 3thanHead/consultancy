// Command fakecomfyui serves comfyuitest.Server, a fake of ComfyUI's API,
// for the Playwright runs in CI, which have no GPU (playwright.config.ts
// starts it there). It listens on 127.0.0.1:8188, where the agents service
// looks for ComfyUI by default; -addr changes it. Never run it in place of
// ComfyUI for real work: its pictures are placeholders.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/3thanHead/consultancy/apps/agents/internal/comfyui/comfyuitest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8188", "where to listen")
	flag.Parse()
	srv := &http.Server{Addr: *addr, Handler: comfyuitest.Server(), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("fake ComfyUI on http://%s (tests only)", *addr)
	log.Fatal(srv.ListenAndServe())
}
