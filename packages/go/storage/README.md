# storage

One interface for files that services keep: the images and clips the agents make, uploaded documents, exports (#213). A `storage.Store` puts, gets, stats, deletes and lists objects by key.

| Backend | Where | Use it for |
|---|---|---|
| [`storage.Local`](local.go) | A folder: each object is a file at its key's path, so `social/images/a.png` opens as it is | `make dev` and tests |
| [`gcs.Store`](gcs/gcs.go) | A Cloud Storage bucket, through GCS's JSON API, with the standard library only | The cloud (Cloud Run) |

Both pass the same contract tests, [`storagetest`](storagetest/storagetest.go). Why GCS has no SDK here: `docs/decisions.md`, 2026-12-30.

## Keys and metadata

- A key is a slash-separated path, 1 to 1024 bytes: `social/images/2026/12/abc.png`. No empty segments, no segment starting with `.`, no backslashes or control characters (`storage.ValidKey`). So a key can't climb out of the local folder.
- `PutOptions` takes a content type, a well-formed media type such as `image/png` (default `application/octet-stream`), and metadata: up to 32 entries, keys of lower case letters, digits, `-` and `_`, such as `{"ai_generated": "true"}`.
- `Get`, `Stat` and `Delete` return `storage.ErrNotFound` for a missing object, and every method returns `storage.ErrInvalidKey` for a bad key. `List` returns objects sorted by key.
- A folder can't hold both an object `a` and an object `a/b` (a bucket can); `Local` refuses the second. Keys that end in a file name never meet this.

## Use it in a service

Pick the backend from env vars in the service's `main.go`, with the local folder as the default (the local-first rule in `CLAUDE.md`), and add the vars to `.env.example`:

```go
var store storage.Store
switch config.String("AGENTS_STORAGE", "local") {
case "local":
	store, err = storage.NewLocal(config.String("AGENTS_STORAGE_DIR", ".data/agents"))
case "gcs":
	store, err = gcs.New(gcs.Config{Bucket: config.String("AGENTS_STORAGE_BUCKET", "")})
}
```

The `gcs` backend gets its access token from the metadata server of the Cloud Run service it runs on, so it works only on Google Cloud. The bucket and the service account's access to it come from Terraform (#216).

## Test it

`make go-test` runs the contract on the local folder and on an in-process fake of GCS. To run it on the [fake-gcs-server](https://github.com/fsouza/fake-gcs-server) emulator too, as CI does:

```sh
docker run -d --rm --name gcs-emulator -p 127.0.0.1:4443:4443 fsouza/fake-gcs-server:1.56.1 -scheme http -port 4443 -backend memory
TEST_GCS_EMULATOR_URL=http://localhost:4443 go test ./packages/go/storage/...
docker rm -f gcs-emulator
```

Use `-backend memory`: the emulator's default disk backend keeps a folder after its last object is deleted, which a bucket doesn't.
