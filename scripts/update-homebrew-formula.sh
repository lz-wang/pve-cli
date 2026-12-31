#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: $0 <tag> [tap-repo-dir]" >&2
  exit 2
fi

tag="$1"
tap_dir="${2:-/Users/lzwang/projects/homebrew-tap}"
formula_dir="${tap_dir}/Formula"
formula_path="${formula_dir}/pve.rb"
release_base_url="https://github.com/lz-wang/pve-cli/releases/download/${tag}"

if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required" >&2
  exit 1
fi

if ! [[ "$tag" =~ ^v3[.][0-9]+[.][0-9]+$ ]]; then
  echo "Expected a stable v3 release" >&2
  exit 1
fi

if [[ -f "$formula_path" ]]; then
  current=$(awk -F'"' '/^  version "/ {print $2}' "$formula_path")
  if ! [[ "$current" =~ ^[0-9]+[.][0-9]+[.][0-9]+$ ]] ||
    ! awk -v old="$current" -v new="${tag#v}" 'BEGIN {
        split(old, a, "[.]"); split(new, b, "[.]")
        for (i = 1; i <= 3; i++) if (a[i]+0 != b[i]+0) exit (a[i]+0 > b[i]+0)
    }'; then
    echo "Cannot verify a non-decreasing Formula version" >&2
    exit 1
  fi
fi

fetch_sha256() {
  local artifact="$1"
  local declared actual
  declared=$(curl -fsSL "${release_base_url}/${artifact}.sha256") || return 1
  actual=$(curl -fsSL "${release_base_url}/${artifact}" | shasum -a 256 | awk '{print $1}') || return 1
  if [[ "$declared" != "$actual  $artifact" ]]; then
    echo "Release checksum mismatch for $artifact" >&2
    return 1
  fi
  echo "$actual"
}

darwin_amd64_sha="$(fetch_sha256 "pve-${tag}-darwin-amd64")"
darwin_arm64_sha="$(fetch_sha256 "pve-${tag}-darwin-arm64")"
linux_amd64_sha="$(fetch_sha256 "pve-${tag}-linux-amd64")"
linux_arm64_sha="$(fetch_sha256 "pve-${tag}-linux-arm64")"

for value in "$darwin_amd64_sha" "$darwin_arm64_sha" "$linux_amd64_sha" "$linux_arm64_sha"; do
  if ! [[ "$value" =~ ^[0-9a-fA-F]{64}$ ]]; then
    echo "invalid sha256 value: ${value}" >&2
    exit 1
  fi
done

mkdir -p "$formula_dir"

cat >"$formula_path" <<EOF
class Pve < Formula
  desc "Personal HomeLab Proxmox VE CLI"
  homepage "https://github.com/lz-wang/pve-cli"
  license :cannot_represent
  version "${tag#v}"

  on_macos do
    if Hardware::CPU.arm?
      url "${release_base_url}/pve-${tag}-darwin-arm64"
      sha256 "${darwin_arm64_sha}"
    else
      url "${release_base_url}/pve-${tag}-darwin-amd64"
      sha256 "${darwin_amd64_sha}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "${release_base_url}/pve-${tag}-linux-arm64"
      sha256 "${linux_arm64_sha}"
    else
      url "${release_base_url}/pve-${tag}-linux-amd64"
      sha256 "${linux_amd64_sha}"
    end
  end

  def install
    binary = Dir["pve-*"].first
    chmod 0755, binary
    bin.install binary => "pve"
  end

  test do
    assert_match "${tag}", shell_output("#{bin}/pve version -o json")
  end
end
EOF

echo "Updated ${formula_path}"
