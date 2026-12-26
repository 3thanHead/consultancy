# Builds one static web app from apps/<APP> and serves it with nginx, for
# docker-compose and the Images workflow. Build from the repo root, since the npm workspace and its
# lockfile live there: docker build -f infra/docker/web.Dockerfile --build-arg APP=site .
# How each app is served in the cloud is still open (#48, #294); nginx.conf
# proxies /api to docker-compose's gateway.

# Picks out what the build needs from the repo: every workspace manifest
# (package.json), so the root lockfile matches the workspaces it lists, and
# the shared packages/ (an empty folder until the first one exists).
FROM node:24-alpine AS src
WORKDIR /src
COPY . .
RUN mkdir -p /manifests packages \
  && find . -name package.json -not -path "*/node_modules/*" \
    -exec sh -c 'mkdir -p "/manifests/$(dirname "$1")" && cp "$1" "/manifests/$1"' _ {} \; \
  && cp package-lock.json /manifests/

FROM node:24-alpine AS build
ARG APP
WORKDIR /repo
# Installing from the manifests alone keeps this layer cached until a
# dependency changes.
COPY --from=src /manifests ./
RUN npm ci --workspace "apps/${APP}" --include-workspace-root=false
COPY --from=src /src/packages packages
COPY --from=src /src/apps/${APP} apps/${APP}
RUN npm run build --workspace "apps/${APP}"

FROM nginx:1.29-alpine
ARG APP
COPY apps/${APP}/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /repo/apps/${APP}/dist /usr/share/nginx/html
