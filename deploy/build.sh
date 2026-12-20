#!/bin/sh
# Builds messwerk for Linux, web app included: deploy/out/messwerk
#   GOARCH=arm64 deploy/build.sh      for a Raspberry Pi and the like
set -eu
cd "$(dirname "$0")/.."
version=${VERSION:-$(git describe --always --dirty 2>/dev/null || echo dev)}
dist=backend/internal/platform/webui/dist

(cd webui && npm run build)
find "$dist" -mindepth 1 ! -name .gitkeep -delete
cp -R webui/build/. "$dist/"
# Development builds serve the API only.
trap 'find "$dist" -mindepth 1 ! -name .gitkeep -delete' EXIT

mkdir -p deploy/out
(cd backend && CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH:-amd64}" \
  go build -trimpath -ldflags="-s -w -X main.version=$version" -o ../deploy/out/messwerk ./cmd/messwerk)
ls -l deploy/out/messwerk
