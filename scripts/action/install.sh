#!/usr/bin/env bash
# Install a verified agore-eval release binary for the composite GitHub Action.
set -euo pipefail

REQUESTED_VERSION="${AGORE_EVAL_VERSION:-latest}"
RELEASE_BASE="${AGORE_EVAL_RELEASE_BASE_URL:-https://github.com/agore-dev/agore-eval/releases/download}"
RELEASES_URL="${AGORE_EVAL_RELEASES_URL:-https://github.com/agore-dev/agore-eval/releases}"
RELEASE_BASE="${RELEASE_BASE%/}"
RELEASES_URL="${RELEASES_URL%/}"

log() { printf 'agore-eval-action: %s\n' "$*" >&2; }
die() { printf 'agore-eval-action: error: %s\n' "$*" >&2; exit 1; }

resolve_latest() {
  local effective tag
  effective="$(curl -fsSLI --connect-timeout 15 --max-time 30 -o /dev/null -w '%{url_effective}' "${RELEASES_URL}/latest")" || die "failed to resolve the latest agore-eval release"
  effective="${effective%/}"
  tag="${effective##*/}"
  case "$tag" in
    v[0-9]*) printf '%s' "$tag" ;;
    *) die "could not resolve the latest release tag from ${effective}" ;;
  esac
}

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported runner OS: $(uname -s) (supported: Linux, macOS)" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "unsupported runner architecture: $(uname -m) (supported: amd64, arm64)" ;;
esac

if [ -z "$REQUESTED_VERSION" ] || [ "$REQUESTED_VERSION" = "latest" ]; then
  tag="$(resolve_latest)"
elif [[ "$REQUESTED_VERSION" =~ ^v[0-9] ]]; then
  tag="$REQUESTED_VERSION"
elif [[ "$REQUESTED_VERSION" =~ ^[0-9] ]]; then
  tag="v${REQUESTED_VERSION}"
else
  die "invalid version '${REQUESTED_VERSION}': use a release tag such as v0.1.0 or latest"
fi

if [ -n "${RUNNER_TEMP:-}" ]; then
  tool_root="$RUNNER_TEMP"
else
  tool_root="$(mktemp -d)"
fi
install_dir="${tool_root}/agore-eval/${tag}/${os}-${arch}"
bin="${install_dir}/agore-eval"

if [ ! -x "$bin" ]; then
  version_num="${tag#v}"
  asset="agore-eval_${version_num}_${os}_${arch}.tar.gz"
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT

  download_base="${RELEASE_BASE}/${tag}"
  curl -fsSL --connect-timeout 15 --max-time 300 --retry 3 --retry-delay 1 -o "${tmp}/checksums.txt" "${download_base}/checksums.txt" \
    || die "failed to download checksums for ${tag}"
  curl -fsSL --connect-timeout 15 --max-time 300 --retry 3 --retry-delay 1 -o "${tmp}/${asset}" "${download_base}/${asset}" \
    || die "failed to download ${asset}"

  expected="$(awk -v file="$asset" '$2 == file { print $1; exit }' "${tmp}/checksums.txt")"
  [ -n "$expected" ] || die "checksum for ${asset} is missing from checksums.txt"

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "${tmp}/${asset}" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "${tmp}/${asset}" | awk '{ print $1 }')"
  else
    die "sha256sum or shasum is required to verify ${asset}"
  fi
  [ "$actual" = "$expected" ] || die "checksum mismatch for ${asset}: expected ${expected}, got ${actual}"

  mkdir -p "${tmp}/extract" "$install_dir"
  tar -xzf "${tmp}/${asset}" -C "${tmp}/extract" agore-eval || die "failed to extract agore-eval from ${asset}"
  cp "${tmp}/extract/agore-eval" "${bin}.new"
  chmod 0755 "${bin}.new"
  mv -f "${bin}.new" "$bin"
  log "installed agore-eval ${tag} (${os}/${arch})"
else
  log "using cached agore-eval ${tag} at ${bin}"
fi

"$bin" version >&2 || die "installed agore-eval binary could not run"

if [ -n "${GITHUB_PATH:-}" ]; then
  if ! grep -qxF "$install_dir" "$GITHUB_PATH" 2>/dev/null; then
    printf '%s\n' "$install_dir" >> "$GITHUB_PATH"
  fi
fi

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  {
    printf 'version=%s\n' "$tag"
    printf 'bin=%s\n' "$bin"
  } >> "$GITHUB_OUTPUT"
fi
