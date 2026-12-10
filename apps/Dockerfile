# Builds one static web app from apps/<APP> and serves it with nginx, for
# docker-compose. Build from the repo root, since the npm workspace and its
# lockfile live there: docker build -f apps/Dockerfile --build-arg APP=site .
# In the cloud, apps are static files on Cloud Storage, not this image.
FROM node:24-alpine AS build
ARG APP
WORKDIR /repo
COPY package.json package-lock.json ./
COPY apps/${APP}/package.json apps/${APP}/
RUN npm ci --workspace "apps/${APP}" --include-workspace-root=false
COPY apps/${APP} apps/${APP}
RUN npm run build --workspace "apps/${APP}"

FROM nginx:1.29-alpine
ARG APP
COPY apps/${APP}/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /repo/apps/${APP}/dist /usr/share/nginx/html
