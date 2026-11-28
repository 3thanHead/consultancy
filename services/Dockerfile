# Shared multi-stage build for every Go service.
# Build from the repo root:  docker build -f services/Dockerfile --build-arg SERVICE=workflows .
ARG GO_VERSION=1.27

FROM golang:${GO_VERSION}-alpine AS build
ARG SERVICE
WORKDIR /src

COPY go.work ./
COPY pkg ./pkg
COPY services ./services

RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
      -o /out/app ./services/${SERVICE}/cmd/${SERVICE}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
ENTRYPOINT ["/app"]
