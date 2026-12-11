#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 <tag> <checksums-file>" >&2
    exit 1
fi

TAG="$1"
CHECKSUMS_FILE="$2"

if [[ ! "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]]; then
    echo "Error: invalid tag format '$TAG' (expected vX.Y.Z)" >&2
    exit 1
fi

VERSION="${TAG#v}"

if [ ! -f "$CHECKSUMS_FILE" ]; then
    echo "Error: checksums file '$CHECKSUMS_FILE' not found" >&2
    exit 1
fi

get_sha() {
    local target="$1"
    local sha
    sha=$(grep -E "ghp_${TAG}_${target}\.tar\.gz$" "$CHECKSUMS_FILE" | awk '{print $1}')
    if [ -z "$sha" ]; then
        echo "Error: could not find checksum for target ${target}" >&2
        exit 1
    fi
    echo "$sha"
}

DARWIN_ARM64_SHA=$(get_sha "darwin_arm64")
DARWIN_AMD64_SHA=$(get_sha "darwin_amd64")
LINUX_ARM64_SHA=$(get_sha "linux_arm64")
LINUX_AMD64_SHA=$(get_sha "linux_amd64")

cat <<EOF
class Ghp < Formula
  desc "CWD-aware GitHub dashboard CLI/TUI built with Charm"
  homepage "https://github.com/gcg/ghp"
  version "${VERSION}"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/gcg/ghp/releases/download/${TAG}/ghp_${TAG}_darwin_arm64.tar.gz"
      sha256 "${DARWIN_ARM64_SHA}"
    else
      url "https://github.com/gcg/ghp/releases/download/${TAG}/ghp_${TAG}_darwin_amd64.tar.gz"
      sha256 "${DARWIN_AMD64_SHA}"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/gcg/ghp/releases/download/${TAG}/ghp_${TAG}_linux_arm64.tar.gz"
      sha256 "${LINUX_ARM64_SHA}"
    else
      url "https://github.com/gcg/ghp/releases/download/${TAG}/ghp_${TAG}_linux_amd64.tar.gz"
      sha256 "${LINUX_AMD64_SHA}"
    end
  end

  depends_on "gh"

  def install
    bin.install "ghp"
    generate_completions_from_executable(bin/"ghp", "completion")
  end

  test do
    assert_match "v#{version}", shell_output("#{bin}/ghp --version")
  end
end
EOF
