#!/usr/bin/env bash
# Builds go4wind and go4windjs for each system, as archives to download:
#
#	tools/programs/build.sh /tmp/programs
#
# Their version is the tag of the commit. .github/workflows/release.yml runs
# this for each release.
set -euo pipefail

mkdir -p "$1"
out=$(cd "$1" && pwd)
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The licences of all that is in the programs: this project, what it was ported
# from, Go, and the modules that go4windjs uses.
licences=$work/licences
mkdir "$licences"
cp LICENSE NOTICE CREDITS.md "$licences"
cp internal/lightningcss/LICENSE "$licences/lightningcss.txt"
cp "$(go env GOROOT)/LICENSE" "$licences/go.txt"
go -C go4windjs list -deps -f '{{with .Module}}{{if not (or .Main .Replace)}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/go4windjs | sort -u |
	while read -r module dir; do
		mkdir -p "$licences/modules/$module"
		(cd "$dir" && find . -path ./npm -prune -o \( -iname '*LICENSE*' -o -name ATTRIB \) -type f -print0 | xargs -0 cp --parents --no-preserve=mode -t "$licences/modules/$module")
	done

build() { # GOOS GOARCH name
	local folder=$work/go4wind-$3 ending=
	if [ "$1" = windows ]; then ending=.exe; fi
	mkdir "$folder"
	cp README.md "$folder"
	cp -r "$licences" "$folder/licences"
	export CGO_ENABLED=0 GOOS=$1 GOARCH=$2
	go build -trimpath -ldflags='-s -w' -o "$folder/go4wind$ending" ./cmd/go4wind
	# Go writes the version into go4wind. For go4windjs, a module of its own, it would
	# look for another tag, so that one gets the version of go4wind.
	local version
	version=$(go version -m "$folder/go4wind$ending" | awk '$1 == "mod" { print $3 }')
	go -C go4windjs build -trimpath -ldflags="-s -w -X github.com/gav4you/go4wind/internal/cli.version=$version" \
		-o "$folder/go4windjs$ending" ./cmd/go4windjs
	if [ "$1" = windows ]; then
		(cd "$work" && zip -qr "$out/go4wind-$3.zip" "go4wind-$3")
	else
		tar -C "$work" --owner=0 --group=0 -czf "$out/go4wind-$3.tar.gz" "go4wind-$3"
	fi
}

# The names that Tailwind's own programs have
build linux amd64 linux-x64
build linux arm64 linux-arm64
build darwin amd64 macos-x64
build darwin arm64 macos-arm64
build windows amd64 windows-x64
build windows arm64 windows-arm64

# Systems for which Tailwind has none
export GOARM=6 # the oldest Raspberry Pi
build linux arm linux-arm
build linux 386 linux-x86
build linux ppc64le linux-ppc64le
build linux riscv64 linux-riscv64
build linux s390x linux-s390x
for system in freebsd netbsd openbsd; do
	build $system amd64 $system-x64
	build $system arm64 $system-arm64
done

cd "$out"
sha256sum go4wind-* > SHA256SUMS
