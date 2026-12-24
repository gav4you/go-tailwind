#!/usr/bin/env bash
# Builds the stylesheets of all projects in projects.csv with Tailwind, gotw and
# gotwjs, as they are and minified, and compares the results:
#
#	research/bench/run.sh /tmp/bench /tmp/results
#
# The second folder gets summary.md with the numbers, and what known.txt doesn't
# have: result.json for the issue of the nightly run, and differences.txt with
# the rules. This takes ten minutes on four cores and 6 GB in the first folder.
# It needs Linux, Go, Node, and root or sudo.
#
# Tailwind and gotwjs run the configs and plugins of the projects, and those are
# programs of people nobody here knows. So all builds have no network, no
# variables of this shell, and a user that can write to a few folders only.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$1/bin" "$2"
bench=$(cd "$1" && pwd)
results=$(cd "$2" && pwd)
sudo=
if [ "$(id -u)" != 0 ]; then sudo=sudo; fi

go -C "$root/research" build -o "$bench/bin/compare" ./compare
go -C "$root" build -o "$bench/bin/gotw" ./cmd/gotw
go -C "$root/gotwjs" build -o "$bench/bin/gotwjs" ./cmd/gotwjs

build() { # FOLDER TOOL PROGRAM
	$sudo unshare --net setpriv --reuid=65534 --regid=65534 --clear-groups --no-new-privs \
		env --ignore-environment PATH="$(dirname "$(command -v node)"):/usr/bin:/bin" HOME="$1/tmp" TMPDIR="$1/tmp" \
		"$bench/bin/compare" build -j "$(nproc)" -tool "$2" -program "$3" "$1"
}

for version in 3 4; do
	folder=$bench/$version
	reference=$root/reference
	cli=node_modules/tailwindcss/lib/cli.js
	if [ $version = 4 ]; then
		reference+=/tailwind4
		cli=node_modules/@tailwindcss/cli/dist/index.mjs
	fi

	mkdir -p "$folder"
	cp "$root/research/bench/v$version/"package*.json "$folder"
	npm --prefix "$folder" ci --ignore-scripts --no-audit --no-fund
	# Tailwind, daisyUI and the like in the versions that the engines are made for
	same=$(node -p '
		const [a, b] = process.argv.slice(1).map((folder) => require(folder + "/package.json").dependencies)
		Object.keys(a).filter((name) => b[name]).map((name) => name + "@" + b[name]).join(" ")' "$folder" "$reference")
	# shellcheck disable=SC2086 # each word is a package
	npm --prefix "$folder" install --no-save --ignore-scripts --no-audit --no-fund $same

	mkdir -p "$folder/out" "$folder/tmp"
	if [ $version = 4 ]; then
		# Projects take one stylesheet from each of these, and npm would install
		# 220 packages for them
		for package in shadcn@4.24.1 shadcn-svelte@1.8.2; do
			archive=$(cd "$folder/tmp" && npm pack --silent $package)
			mkdir "$folder/node_modules/${package%@*}"
			tar -xzf "$folder/tmp/$archive" -C "$folder/node_modules/${package%@*}" --strip-components=1
		done
	fi

	"$bench/bin/compare" fetch -tailwind $version "$root/research/bench/projects.csv" "$folder"
	$sudo chown 65534:65534 "$folder/out" "$folder/tmp"
	build "$folder" tailwind "node $folder/$cli"
	build "$folder" tailwind.min "node $folder/$cli --minify"
	# Tailwind doesn't look for classes in the Go modules that a project imports
	for program in gotw gotwjs; do
		build "$folder" $program "$bench/bin/$program -no-libraries"
		build "$folder" $program.min "$bench/bin/$program -no-libraries -minify"
	done
done

"$bench/bin/compare" report -known "$root/research/bench/known.txt" -least 900 -o "$results" "$bench/3" "$bench/4" | tee "$results/summary.md"
