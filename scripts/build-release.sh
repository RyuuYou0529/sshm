#!/bin/sh
set -eu

BINARY="sshm"
DIST_DIR="${DIST_DIR:-dist}"
VERSION="${VERSION:-$(git describe --tags --exact-match 2>/dev/null || date +"%Y.%m.%d")}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo none)}"
DATE="${DATE:-$(date -u +"%Y-%m-%dT%H:%M:%SZ")}"
LDFLAGS="-s -w -X sshm/cmd.Version=${VERSION} -X sshm/cmd.Commit=${COMMIT} -X sshm/cmd.Date=${DATE}"

TARGETS="
darwin/arm64
darwin/amd64
linux/amd64
linux/arm64
"

rm -rf "${DIST_DIR}"
mkdir -p "${DIST_DIR}"

for target in ${TARGETS}; do
  GOOS="${target%/*}"
  GOARCH="${target#*/}"
  stage_dir="${DIST_DIR}/${BINARY}_${GOOS}_${GOARCH}"
  archive="${DIST_DIR}/${BINARY}_${GOOS}_${GOARCH}.tar.gz"

  echo "Building ${GOOS}/${GOARCH} (${VERSION})..."
  mkdir -p "${stage_dir}"
  CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" \
    go build -trimpath -ldflags "${LDFLAGS}" -o "${stage_dir}/${BINARY}" .

  tar -C "${stage_dir}" -czf "${archive}" "${BINARY}"
  rm -rf "${stage_dir}"
done

(
  cd "${DIST_DIR}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum *.tar.gz > checksums.txt
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 *.tar.gz > checksums.txt
  else
    echo "warning: neither sha256sum nor shasum found; skipping checksums.txt" >&2
  fi
)

echo "Release artifacts written to ${DIST_DIR}/:"
ls -lh "${DIST_DIR}"
