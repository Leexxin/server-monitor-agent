#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then
    echo "Usage: $0 [version]" >&2
    exit 2
fi

version=${1:-0.1.0}
case "$version" in
    v*) version=${version#v} ;;
esac

project_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
release_dir="$project_dir/dist/packages"
stage_dir="$project_dir/dist/stage"
nfpm_bin=${NFPM_BIN:-nfpm}
go_cache=${SMA_GOCACHE:-/tmp/sma-go-cache}
revision=${SMA_REVISION:-unknown}
build_time=${SMA_BUILD_TIME:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}
source_epoch=${SOURCE_DATE_EPOCH:-$(date -u +%s)}
case "$version" in
    0.1.0) default_package_release=2 ;;
    *) default_package_release=1 ;;
esac
package_release=${SMA_PACKAGE_RELEASE:-$default_package_release}

if ! command -v "$nfpm_bin" >/dev/null 2>&1 && [ ! -x "$nfpm_bin" ]; then
    echo "ERROR: nfpm was not found. Set NFPM_BIN=/path/to/nfpm." >&2
    exit 1
fi

rm -rf "$release_dir" "$stage_dir"
mkdir -p "$release_dir" "$stage_dir"

build_arch() {
    goarch=$1
    package_arch=$2
    universal_arch=$3
    binary="$stage_dir/$goarch/sma"
    universal="$stage_dir/universal-$goarch"
    mkdir -p "$(dirname "$binary")" "$universal/docs" "$universal/discovery"

    CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOCACHE="$go_cache" \
        go build -trimpath \
        -ldflags "-s -w -X sma/internal/buildinfo.Version=v$version -X sma/internal/buildinfo.Revision=$revision -X sma/internal/buildinfo.BuildTime=$build_time" \
        -o "$binary" ./cmd/sma
    CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOCACHE="$go_cache" go build -trimpath -ldflags "-s -w" -o "$stage_dir/$goarch/sma-update-worker" ./cmd/sma-update-worker
    mkdir -p "$stage_dir/package"
    install -m 0755 "$binary" "$stage_dir/package/sma"
    install -m 0755 "$stage_dir/$goarch/sma-update-worker" "$stage_dir/package/sma-update-worker"
    printf '%s\n' "$version" > "$stage_dir/package/installed-version"

    NFPM_NAME=server-monitor-agent NFPM_ARCH="$package_arch" NFPM_VERSION="$version" NFPM_RELEASE="$package_release" SOURCE_DATE_EPOCH="$source_epoch" \
        "$nfpm_bin" package --config packaging/nfpm.yaml --packager deb \
        --target "$release_dir/server-monitor-agent_${version}_linux_${package_arch}.deb"

    if command -v ar >/dev/null 2>&1 && command -v tar >/dev/null 2>&1; then
        deb_package="$release_dir/server-monitor-agent_${version}_linux_${package_arch}.deb"
        deb_listing=$(ar p "$deb_package" data.tar.gz | tar -tzf -)
        deb_control=$(ar p "$deb_package" control.tar.gz | tar -xzOf - ./control)
        printf '%s\n' "$deb_control" | grep -Fxq 'Package: server-monitor-agent' || {
            echo "ERROR: DEB package identity must be server-monitor-agent" >&2
            exit 1
        }
        case "$deb_listing" in
            *etc/init.d/sma*)
                echo "ERROR: DEB package must not contain /etc/init.d/sma" >&2
                exit 1
                ;;
        esac
        case "$deb_listing" in
            *usr/lib/systemd/system/sma.service*) ;;
            *)
                echo "ERROR: DEB package is missing the systemd unit" >&2
                exit 1
                ;;
        esac
    fi

    NFPM_NAME=sma NFPM_ARCH="$package_arch" NFPM_VERSION="$version" NFPM_RELEASE="$package_release" SOURCE_DATE_EPOCH="$source_epoch" \
        "$nfpm_bin" package --config packaging/nfpm.yaml --packager rpm \
        --target "$release_dir/sma-${version}-${package_release}.${universal_arch}.rpm"
    NFPM_NAME=sma NFPM_ARCH="$package_arch" NFPM_VERSION="$version" NFPM_RELEASE="$package_release" SOURCE_DATE_EPOCH="$source_epoch" \
        "$nfpm_bin" package --config packaging/nfpm.yaml --packager apk \
        --target "$release_dir/sma_${version}_${universal_arch}.apk"

    install -m 0755 "$binary" "$universal/sma"
    install -m 0755 "$stage_dir/$goarch/sma-update-worker" "$universal/sma-update-worker"
    install -m 0644 packaging/systemd/sma-update-worker.* "$universal/"
    install -m 0644 docs/managed-linux-updates.md "$universal/docs/"
    install -m 0644 "$stage_dir/package/installed-version" "$universal/installed-version"
    install -m 0755 scripts/sma-ctl.sh "$universal/sma-ctl.sh"
    install -m 0755 packaging/universal/install.sh "$universal/install.sh"
    install -m 0755 packaging/universal/uninstall.sh "$universal/uninstall.sh"
    install -m 0644 packaging/config/sma.env "$universal/sma.env"
    install -m 0644 packaging/systemd/sma.service "$universal/sma.service"
    install -m 0755 packaging/openrc/sma "$universal/sma.openrc"
    install -m 0755 packaging/procd/sma "$universal/sma.procd"
    install -m 0644 README.md "$universal/README.md"
    install -m 0644 CHANGELOG.md "$universal/CHANGELOG.md"
    install -m 0644 docs/README.md docs/maintenance.md docs/troubleshooting.md "$universal/docs/"
    install -d -m 0755 "$universal/docs/releases"
    install -m 0644 docs/releases/*.md "$universal/docs/releases/"
    install -d -m 0755 "$universal/docs/windows"
    install -m 0644 docs/windows/README.md "$universal/docs/windows/README.md"
    install -m 0755 scripts/configure-center.sh "$universal/configure-center.sh"
    install -m 0644 docs/center-push.md "$universal/docs/center-push.md"
    install -m 0644 docs/api-integration.md "$universal/docs/api-integration.md"
    install -m 0644 docs/sma-center-version-metrics.md "$universal/docs/sma-center-version-metrics.md"
    install -m 0644 docs/server-monitor-agent-development.md "$universal/docs/server-monitor-agent-development.md"
    install -m 0644 docs/installation.md "$universal/docs/installation.md"
    install -m 0644 docs/automatic-installation.md "$universal/docs/automatic-installation.md"
    install -m 0644 docs/lifecycle.md "$universal/docs/lifecycle.md"
    install -m 0644 docs/discovery-api-integration.md "$universal/docs/discovery-api-integration.md"
    install -m 0755 packaging/discovery/common-services.sh "$universal/discovery/common-services.sh"
    tar -C "$universal" -czf "$release_dir/sma_${version}_linux_${universal_arch}.tar.gz" .
}

cd "$project_dir"
build_arch amd64 amd64 x86_64
build_arch arm64 arm64 aarch64

install -m 0755 scripts/install-sma.sh "$release_dir/install-sma.sh"
install -m 0755 scripts/sma-ctl.sh "$release_dir/sma-ctl.sh"
printf '%s\n' "$version" > "$release_dir/latest.txt"

(
    cd "$release_dir"
    sha256sum ./*.deb ./*.rpm ./*.apk ./*.tar.gz > checksums.txt
    sha256sum install-sma.sh > install-sma.sh.sha256
    sha256sum sma-ctl.sh > sma-ctl.sh.sha256
)

echo "Packages created in $release_dir"
