#!/usr/bin/env bash
# Moves the projects with Tailwind 3 that run.sh has downloaded to Tailwind 4 with
# `go4wind upgrade`, and says how many it can move and how they look then:
#
#	research/bench/run.sh /tmp/bench /tmp/results
#	research/bench/upgrade.sh /tmp/bench
#
# It changes none of them. What it finds is in /tmp/bench/3/out/upgrade.jsonl. If
# reference/tailwind4/upgrade-real.mjs and TestUpgradeTheirs ran before, it also says how
# they look after Tailwind's own tool. This takes ten minutes on four cores.
#
# With `upgrade.sh /tmp/bench go4windjs` the add-on does it, which runs the configs of the
# projects. So there is no network, and a user that can write to two folders only, as in run.sh.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
bench=$(cd "$1" && pwd)
folder=$bench/3
tool=${2:-go4wind}
sudo=
if [ "$(id -u)" != 0 ]; then sudo=sudo; fi

go -C "$root/research" build -o "$bench/bin/" ./compare
if [ "$tool" = go4windjs ]; then
	go -C "$root/go4windjs" build -o "$bench/bin/" ./cmd/go4windjs
else
	go -C "$root" build -o "$bench/bin/" ./cmd/go4wind
fi

options=(-program "$bench/bin/$tool" -j "$(nproc)")
theirs=$folder/out/upgrade-tailwind.looks.jsonl
if [ -f "$theirs" ]; then options+=(-theirs "$theirs"); fi

$sudo unshare --net setpriv --reuid=65534 --regid=65534 --clear-groups --no-new-privs \
	env --ignore-environment PATH="/usr/bin:/bin" HOME="$folder/tmp" TMPDIR="$folder/tmp" \
	"$bench/bin/compare" upgrade "${options[@]}" "$folder"
