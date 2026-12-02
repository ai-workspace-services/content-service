#!/usr/bin/env bash
set -euo pipefail

version=0.170.0
asset="hugo_extended_${version}_linux-amd64.tar.gz"
sha256=0930754ec22ad2dd1a252f8c31a5e57faccc9d15f1c3d381ddafcb96eeb8aef0
download="$(mktemp -d)"
trap 'rm -rf "$download"' EXIT

curl --fail --silent --show-error --location --retry 3 \
  "https://github.com/gohugoio/hugo/releases/download/v${version}/${asset}" \
  -o "$download/$asset"
(cd "$download" && printf '%s  %s\n' "$sha256" "$asset" | sha256sum --check)
mkdir -p "${RUNNER_TEMP:?}/content-hugo"
tar -xzf "$download/$asset" -C "$RUNNER_TEMP/content-hugo" hugo
printf '%s\n' "$RUNNER_TEMP/content-hugo" >> "${GITHUB_PATH:?}"
"$RUNNER_TEMP/content-hugo/hugo" version
