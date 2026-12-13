# Shared multi-stage build for every Go service.
# Build from the repo root:  docker build -f infra/docker/go.Dockerfile --build-arg SERVICE=workflows .
ARG GO_VERSION=1.27.5

FROM golang:${GO_VERSION}-alpine AS build
ARG SERVICE
WORKDIR /src

COPY go.work ./
COPY packages/go ./packages/go
COPY apps ./apps

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
      -o /out/app ./apps/${SERVICE}/cmd/${SERVICE}

# For a service that runs Bash scripts (the workflows service's `run:` steps):
# Alpine with Bash, curl and jq. Select it with --target scripts.
FROM alpine:3.22 AS scripts
RUN apk add --no-cache bash ca-certificates curl jq \
 && adduser -D -H -u 65532 nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
ENTRYPOINT ["/app"]

# The default, for every other service: no shell at all.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
ENTRYPOINT ["/app"]
