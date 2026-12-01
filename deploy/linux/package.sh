#!/usr/bin/env bash
# Builds the Linux packages of invocheck-server for one architecture:
#
#   deploy/linux/package.sh VERSION ARCH [OUTDIR]
#   deploy/linux/package.sh 0.1.0 amd64          # dist/ in the repository
#
# ARCH is a Go architecture (amd64, arm64). Writes to OUTDIR (default
# dist):
#   invocheck-server-VERSION-linux-ARCH.tar.gz   the static binary, the
#       systemd units, sysusers/tmpfiles files, the example configuration,
#       the install guide, README, LICENSE, THIRD_PARTY_NOTICES
#   invocheck-server_VERSION-1_ARCH.deb, invocheck-server-VERSION-1.ARCH.rpm
#       (rpm names arm64 aarch64 and amd64 x86_64)
#
# nfpm is taken from $NFPM, else from PATH, else run with go run in the
# pinned version below (installed into a temporary directory). Needs Go; no root, no Docker.
set -euo pipefail

NFPM_VERSION=v2.43.0

if [[ $# -lt 2 || $# -gt 3 ]]; then
	echo "usage: $0 VERSION ARCH [OUTDIR]" >&2
	exit 2
fi
version=${1#v}
arch=$2
root=$(cd "$(dirname "$0")/../.." && pwd)
out=$(mkdir -p "${3:-$root/dist}" && cd "${3:-$root/dist}" && pwd)
cd "$root"

# Reproducible: every timestamp in the archives is that of the last
# commit, unless SOURCE_DATE_EPOCH is set (nfpm reads it as well).
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

read -ra nfpm <<<"${NFPM:-}"
if [[ ${#nfpm[@]} -eq 0 ]]; then
	if command -v nfpm >/dev/null 2>&1; then
		nfpm=(nfpm)
	else
		# Built for this machine: go run would take GOARCH, which is set
		# to the package's architecture below, and build an nfpm that
		# cannot run here.
		GOBIN="$tmp" GOOS='' GOARCH='' go install "github.com/goreleaser/nfpm/v2/cmd/nfpm@$NFPM_VERSION"
		nfpm=("$tmp/nfpm")
	fi
fi

name="invocheck-server-$version-linux-$arch"
dir="$out/$name"
rm -rf "$dir"
mkdir -p "$dir"

# Static: no interpreter, no shared libraries, so one package fits every
# distribution of the architecture.
(cd server && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
	go build -trimpath -ldflags "-s -w -buildid=" -o "$dir/invocheck-server" ./cmd/invocheck-server)
if command -v file >/dev/null 2>&1; then
	file "$dir/invocheck-server" | grep -q "statically linked" ||
		{ echo "$dir/invocheck-server is not static" >&2; exit 1; }
fi

# The tarball.
cp README.md LICENSE THIRD_PARTY_NOTICES.md docs/install-linux.md deploy/server.example.yaml "$dir/"
mkdir -p "$dir/systemd"
cp deploy/linux/invocheck-server.service deploy/linux/invocheck-server.socket "$dir/systemd/"
cp deploy/linux/sysusers.conf "$dir/systemd/invocheck-server.sysusers.conf"
cp deploy/linux/tmpfiles.conf "$dir/systemd/invocheck-server.tmpfiles.conf"
tar -C "$out" --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner -cf - "$name" |
	gzip -n >"$out/$name.tar.gz"

# The packages. nfpm expands the environment in version and arch, not in
# the sources of the contents: the binary's path is filled in here.
cfg="$tmp/nfpm.yaml"
sed "s|\${BINARY}|$dir/invocheck-server|" deploy/linux/nfpm.yaml >"$cfg"
for packager in deb rpm; do
	VERSION=$version GOARCH=$arch \
		"${nfpm[@]}" package --config "$cfg" --packager "$packager" --target "$out/"
done
rm -rf "$dir"
ls -l "$out/$name.tar.gz" "$out"/invocheck-server[_-]*.{deb,rpm}
