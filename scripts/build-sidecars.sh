#!/usr/bin/env bash
# Build the bundled executables with the dependency versions locked in this repository.
set -euo pipefail

os=${1:?usage: build-sidecars.sh OS PLATFORM OUTPUT_DIR}
platform=${2:?missing platform}
out=${3:?missing output directory}
arch=$platform
ext=
mtg=true
case "$os-$platform" in
    linux-amd64|linux-arm64|linux-386) ;;
    linux-s390x) mtg=false ;;
    linux-armv[567])
        arch=arm
        export GOARM=${platform#armv}
        if [[ $platform == armv5 ]]; then mtg=false; fi
        ;;
    windows-amd64) ext=.exe ;;
    *) echo "Unsupported release target: $os-$platform" >&2; exit 1 ;;
esac

mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$(dirname "$0")/.."
export GOWORK=off GOOS=$os GOARCH=$arch CGO_ENABLED=0
suffix="$os-$platform$ext"

module_dir() {
    local dir
    dir=$(go list -mod=readonly -m -f '{{.Dir}}' "$1")
    dir=${dir%$'\r'}
    if command -v cygpath >/dev/null; then dir=$(cygpath -u "$dir"); fi
    [[ -d "$dir" ]] || return 1
    printf '%s\n' "$dir"
}

xray=github.com/xtls/xray-core
xray_version=$(go list -mod=readonly -m -f '{{.Version}}' "$xray")
xray_version=${xray_version%$'\r'}
go build -mod=readonly -trimpath -ldflags "-s -w -X $xray/core.build=${xray_version##*-}" \
    -o "$out/xray-$suffix" "$xray/main"
dir=$(module_dir "$xray")
cp "$dir/LICENSE" "$dir/README.md" "$out/"
govulncheck -mode=binary "$out/xray-$suffix"

if $mtg; then
    cd scripts/mtg
    mod=github.com/mhsanaei/mtg-multi
    version=$(go list -mod=readonly -m -f '{{.Version}}' "$mod")
    version=${version%$'\r'}
    go build -mod=readonly -trimpath -ldflags "-s -w -X main.version=$version" \
        -o "$out/mtg-$suffix" "$mod"
    dir=$(module_dir "$mod")
    cp "$dir/LICENSE" "$out/LICENSE.mtg"
    govulncheck -mode=binary "$out/mtg-$suffix"
fi
