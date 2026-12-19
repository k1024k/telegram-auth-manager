#!/usr/bin/env bash
# Build GitHub Release assets for telegram-auth-manager.
#
# Naming convention:
#   telegram-auth-manager_<version>_layer<tl_layer>_<os>_<arch>.tar.gz   (linux/darwin)
#   telegram-auth-manager_<version>_layer<tl_layer>_<os>_<arch>.zip      (windows)
#   telegram-auth-manager_<version>_layer<tl_layer>_checksums.txt
#   release-notes_<version>_layer<tl_layer>.md
#
# Usage:
#   ./scripts/build-release.sh 1.0.0
#   TARGETS="linux/amd64 windows/amd64" ./scripts/build-release.sh 1.0.0
#   DIST=/tmp/release ./scripts/build-release.sh 1.0.0
set -euo pipefail

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'
  exit 0
fi

VERSION="${1:-${VERSION:-}}"
if [[ -z "$VERSION" ]]; then
  echo "usage: $0 <version> [TARGETS='linux/amd64 linux/arm64 windows/amd64']" >&2
  echo "example: $0 1.0.0" >&2
  exit 1
fi
VERSION="${VERSION#v}"
if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$ ]]; then
  echo "invalid version: $VERSION (expected e.g. 1.0.0 or 1.0.0-rc.1)" >&2
  exit 1
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

LAYER_FILE="tg/tl_registry_gen.go"
LAYER="$(grep -m1 -E '^const Layer = [0-9]+' "$LAYER_FILE" | grep -oE '[0-9]+' || true)"
if [[ -z "$LAYER" ]]; then
  echo "failed to read const Layer from $LAYER_FILE" >&2
  exit 1
fi

PROJECT="telegram-auth-manager"
BASE="${PROJECT}_${VERSION}_layer${LAYER}"
DIST="${DIST:-$ROOT/dist}"
TARGETS="${TARGETS:-linux/amd64 linux/arm64 windows/amd64}"
GOCACHE="${GOCACHE:-$ROOT/.gocache}"
# GNU tar in Git Bash treats "D:/..." as a remote host; normalize to /d/... when possible.
if command -v cygpath >/dev/null 2>&1; then
  case "$DIST" in
    [A-Za-z]:*) DIST="$(cygpath -u "$DIST")" ;;
  esac
  case "$GOCACHE" in
    [A-Za-z]:*) GOCACHE="$(cygpath -u "$GOCACHE")" ;;
  esac
fi
export GOCACHE
GO_VERSION="$(go version | awk '{print $3}')"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# Optional ldflags injection for future version variables.
LDFLAGS="-s -w"
SERVICES=(register_service help_tool_service)

mkdir -p "$DIST"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    python3 -c 'import hashlib,sys; print(hashlib.sha256(open(sys.argv[1],"rb").read()).hexdigest())' "$1"
  fi
}

make_zip() {
  local src="$1" out="$2"
  if command -v zip >/dev/null 2>&1; then
    (cd "$src" && zip -qr "$out" .)
    return
  fi
  local py=""
  for c in python3 python; do
    if command -v "$c" >/dev/null 2>&1; then py="$c"; break; fi
  done
  if [[ -z "$py" ]]; then
    echo "zip or python is required to build Windows archives" >&2
    exit 1
  fi
  local win_src="$src" win_out="$out"
  if command -v cygpath >/dev/null 2>&1; then
    win_src="$(cygpath -w "$src")"
    win_out="$(cygpath -w "$out")"
  fi
  "$py" - "$win_src" "$win_out" <<'PY'
import os, sys, zipfile
src, out = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as zf:
    for root, _, files in os.walk(src):
        for name in sorted(files):
            full = os.path.join(root, name)
            zf.write(full, os.path.relpath(full, src))
PY
}

ASSETS=()
echo "Building ${PROJECT} v${VERSION} (TL Layer ${LAYER}) -> ${DIST}"

for target in $TARGETS; do
  GOOS="${target%%/*}"
  GOARCH="${target##*/}"
  if [[ -z "$GOOS" || -z "$GOARCH" || "$GOOS" == "$target" ]]; then
    echo "invalid target: $target (expected os/arch)" >&2
    exit 1
  fi
  ext=""
  if [[ "$GOOS" == "windows" ]]; then ext=".exe"; fi

  stage="$WORK/${GOOS}_${GOARCH}"
  mkdir -p "$stage"
  for svc in "${SERVICES[@]}"; do
    GOOS="$GOOS" GOARCH="$GOARCH" CGO_ENABLED=0 \
      go build -trimpath -ldflags="$LDFLAGS" -o "$stage/${svc}${ext}" "./core-server/${svc}"
  done

  cp README.md README.zh-CN.md LICENSE "$stage/"
  {
    echo "name=${PROJECT}"
    echo "version=${VERSION}"
    echo "tl_layer=${LAYER}"
    echo "os=${GOOS}"
    echo "arch=${GOARCH}"
    echo "go_version=${GO_VERSION}"
    echo "build_time=${BUILD_TIME}"
  } > "$stage/BUILD_INFO.txt"

  if [[ "$GOOS" == "windows" ]]; then
    asset="${BASE}_${GOOS}_${GOARCH}.zip"
    make_zip "$stage" "$DIST/$asset"
  else
    asset="${BASE}_${GOOS}_${GOARCH}.tar.gz"
    tar -C "$stage" -czf "$DIST/$asset" $(cd "$stage" && ls -A)
  fi
  ASSETS+=("$asset")
  echo "  built $asset"
done

CHECKSUMS="${BASE}_checksums.txt"
(
  cd "$DIST"
  : > "$CHECKSUMS"
  for asset in "${ASSETS[@]}"; do
    printf '%s  %s\n' "$(sha256_file "$asset")" "$asset" >> "$CHECKSUMS"
  done
)
echo "  built $CHECKSUMS"

NOTES="$DIST/release-notes_${VERSION}_layer${LAYER}.md"
{
  echo "# ${PROJECT} v${VERSION} — TL Layer ${LAYER}"
  echo
  echo "- Project version: \`${VERSION}\`"
  echo "- TL schema layer: **\`${LAYER}\`** (\`tg.Layer\`, from \`${LAYER_FILE}\`)"
  echo "- Go version: \`${GO_VERSION}\`"
  echo "- Build time (UTC): \`${BUILD_TIME}\`"
  echo "- Suggested tag: \`v${VERSION}-layer${LAYER}\`"
  echo
  echo "> Clients negotiate at most TL Layer ${LAYER}; higher \`layer\` values from callers are capped to ${LAYER}."
  echo
  echo "## Assets"
  echo
  for asset in "${ASSETS[@]}" "$CHECKSUMS"; do
    echo "- \`${asset}\`"
  done
  echo
  echo "## Checksums (SHA-256)"
  echo
  echo '```'
  cat "$DIST/$CHECKSUMS"
  echo '```'
  echo
  echo "## Verify"
  echo
  echo '```bash'
  echo "sha256sum -c ${CHECKSUMS}"
  echo '```'
} > "$NOTES"
echo "  built release-notes_${VERSION}_layer${LAYER}.md"

echo
echo "Release title : v${VERSION} — TL Layer ${LAYER}"
echo "Release tag   : v${VERSION}-layer${LAYER}"
echo "Artifacts dir : ${DIST}"
