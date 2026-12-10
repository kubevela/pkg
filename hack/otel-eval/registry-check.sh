#!/usr/bin/env bash
# Copyright 2026 The KubeVela Authors.
# Licensed under the Apache License, Version 2.0.
#
# Weaver registry checks for the OpenTelemetry KEP (R8):
#   1. `weaver registry check`      — static validation of pkg/semconv/registry
#   2. `weaver registry live-check` — validates recorded telemetry (file input)
# Downloads a pinned, checksum-verified Weaver into OTEL_TOOLS_DIR (outside
# the repo, per the program rules). Known gap (R8, phase-6 review): only
# attribute KEYS are live-checked; span names are not registry entries yet.
set -euo pipefail

WEAVER_VERSION="v0.29.0"
TOOLS_DIR="${OTEL_TOOLS_DIR:-$(cd "$(dirname "$0")/../../.." && pwd)/.otel/tools}"
REGISTRY_DIR="${1:-$(cd "$(dirname "$0")/../.." && pwd)/semconv/registry}"
SPANS_FILE="${2:-}"

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64)  ASSET="weaver-aarch64-apple-darwin.tar.xz";  SHA="ced60fe9bf254db9105687f43abe6cb6722c9c1dfe0e777f632a69a84a0fda20" ;;
  Darwin-x86_64) ASSET="weaver-x86_64-apple-darwin.tar.xz";   SHA="5b9d3ffdf8879b8a19d8d2310d8b3bac2d042ab792042e833721c616c72d32f4" ;;
  Linux-x86_64)  ASSET="weaver-x86_64-unknown-linux-gnu.tar.xz"; SHA="4d15f5cd47ff667b4a7b373c4c0ecfaeb1e8f4718a41e239ccae6a9833831da2" ;;
  *) echo "registry-check: unsupported platform $(uname -s)-$(uname -m)"; exit 2 ;;
esac

WEAVER="$TOOLS_DIR/weaver-$WEAVER_VERSION"
if [ ! -x "$WEAVER" ]; then
  mkdir -p "$TOOLS_DIR"
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT
  echo "registry-check: fetching weaver $WEAVER_VERSION ($ASSET)"
  curl -sSLo "$TMP/$ASSET" "https://github.com/open-telemetry/weaver/releases/download/$WEAVER_VERSION/$ASSET"
  echo "$SHA  $TMP/$ASSET" | shasum -a 256 -c - >/dev/null
  tar -xJf "$TMP/$ASSET" -C "$TMP"
  mv "$TMP"/weaver*/weaver "$WEAVER"
  chmod +x "$WEAVER"
fi

if [ ! -d "$REGISTRY_DIR" ]; then
  echo "FAIL registry check (R8): registry directory $REGISTRY_DIR does not exist —"
  echo "     the kubevela.* Weaver registry (manifest.yaml + model files) has not been created."
  exit 1
fi

"$WEAVER" registry check -r "$REGISTRY_DIR"

if [ -n "$SPANS_FILE" ]; then
  "$WEAVER" registry live-check -r "$REGISTRY_DIR" --input-source "$SPANS_FILE" --input-format text --no-stream
else
  echo "FAIL live-check (R8): no recorded-span input provided — the golden-trace run must export spans"
  echo "     for live-check to validate; it currently exports none."
  exit 1
fi
