#!/usr/bin/env bash
set -euo pipefail

worker=https://content-service-edge.manbuzhe2008.workers.dev
history=/blogs/00-global/essays/2025-Living-With-AI-Daily/
bilingual=/blogs/00-global/essays/2026-07-30-Why-I-Keep-Building-Xworkmate.zh/
edge_headers() {
  local headers
  headers="$(curl --fail --silent --show-error --head --retry 5 --retry-delay 2 --max-time 15 "$1")"
  grep -iq '^X-Content-Edge: cf-worker-pages' <<<"$headers"
  if [[ "$1" != "$worker/"* ]]; then
    grep -iq '^X-Fluxgate-Upstream: cf_content_edge' <<<"$headers"
  fi
}
health="$(curl -fsS --retry 8 --retry-delay 3 --retry-all-errors --max-time 15 "$worker/healthz")"
grep -q '"runtime":"cloudflare-worker"' <<<"$health"
for origin in "$worker" https://console.svc.plus https://xworktech.com; do
  for route in /docs/ /docs/index.md /docs/llms.txt /docs/sitemap.xml /blogs/ /blogs/sitemap.xml /blogs/en/ /blogs/llms.txt "$history" "$bilingual" "${bilingual}index.md"; do
    edge_headers "$origin$route"
  done
  headers="$(curl -fsSI --max-time 15 "$origin/blog")"
  grep -q '^HTTP/[^ ]* 301' <<<"$headers"
  tr -d '\r' <<<"$headers" | grep -ixq 'location: /blogs/'
  # The filenames come from the validated production bundle, including the hashes.
  for pattern in 'css/*.css' 'js/*.js' 'offline-search-index.*.json'; do
    while IFS= read -r file; do
      edge_headers "$origin/${file#dist-pages/}"
    done < <(compgen -G "dist-pages/blogs/$pattern")
  done
  printf '%s passed content edge checks\n' "$origin"
done
