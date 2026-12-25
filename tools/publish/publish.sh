#!/usr/bin/env bash
# Prepares and publishes versions of go4wind and of its add-on in go4windjs/:
#
#	tools/publish/publish.sh prepare v1.2.0   makes the commits of a version
#	tools/publish/publish.sh check            says whether all is there to publish
#	tools/publish/publish.sh tags             the same, and then tags the versions
#
# RELEASING.md says when to do what. .github/workflows/publish.yml does the last two.
# They are for each version that has a date in CHANGELOG.md and no tag yet. A version
# has two commits, which are found by their first lines: "Version 1.2.0", and after it
# "go4windjs v1.2.0", in which the add-on uses that version.
set -euo pipefail

module=github.com/gav4you/go4wind
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

stop() {
	echo "${GITHUB_ACTIONS+::error::}$1" >&2
	exit 1
}

# Makes a tag, but only in a copy of the repository: on GitHub nobody could take it back
tag_copy() { # name, commit
	if [ ! -d "$work/copy.git" ]; then
		git init -q --bare "$work/copy.git"
		git config -f "$work/gitconfig" "url.file://$work/copy.git.insteadOf" "https://$module"
	fi
	git push -q "$work/copy.git" "$2:refs/heads/for-$1"
	git -C "$work/copy.git" tag -a -m "$1" "$1" "$2"
}

# Runs a command for which the copy is what GitHub has, so that Go can install the
# version from it. What Go downloads there is kept apart from its cache.
with_copy() {
	GIT_CONFIG_GLOBAL=$work/gitconfig GOPRIVATE=$module GOMODCACHE=$work/modules GOFLAGS=-modcacherw GOBIN=$work/bin "$@"
}

prepare() { # version
	local version=${1:-} major minor next
	[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || stop "Name the version like this: v1.2.0"
	[ -z "$(git status --porcelain)" ] || stop "Commit or remove your changes first."
	grep -qxF "## $version (not released yet)" CHANGELOG.md || stop "CHANGELOG.md has no line \"## $version (not released yet)\"."
	go run ./tools/api
	git diff --quiet || stop "tools/api/v1.txt lacks names. Every later version has to keep them, so read what \"git diff\" shows, and commit it."

	sed -i "s/^## $version (not released yet)$/## $version ($(date -u +%F))/" CHANGELOG.md
	sed -i "s,\($module/cmd/go4wind@\)v[0-9.]*,\1$version," README.md
	git commit -q -a -m "Version ${version#v}"

	# "go install" refuses a module with a "replace" in its go.mod. The add-on has one,
	# to be built with the code next to it, but not in this commit
	tag_copy "$version" "$(git rev-parse HEAD)"
	(
		cd go4windjs
		go mod edit "-dropreplace=$module" "-require=$module@$version"
		with_copy go mod tidy
		with_copy go test ./...
	)
	git commit -q -a -m "go4windjs $version"

	git checkout -q HEAD^ -- go4windjs/go.mod go4windjs/go.sum
	go mod edit "-require=$module@$version" go4windjs/go.mod
	if [ "$(grep -m 1 '^## ' CHANGELOG.md)" = "$(grep -m 1 "^## $version " CHANGELOG.md)" ]; then
		IFS=. read -r major minor _ <<< "${version#v}"
		next=v$major.$((minor + 1)).0
		sed -i "0,/^## /s/^## /## $next (not released yet)\n\nNothing yet.\n\n&/" CHANGELOG.md
	fi
	git commit -q -a -m "Go on after version ${version#v}"
	git log --oneline -3 | cat
}

# The newest commit with this first line, or nothing
commit_of() {
	git log --format='%H %s' | awk -v line="$1" 'substr($0, 42) == line && !found { print $1; found = 1 }'
}

problems=0
problem() {
	echo "${GITHUB_ACTIONS+::error::}$1"
	problems=$((problems + 1))
}

# Finds the versions to publish, and looks at each of them. It names all that is
# missing, not only the first thing.
check() {
	local dated version v j before='' workflow passed branch same
	versions=() refs=()
	mapfile -t dated < <(sed -nE 's/^## (v[0-9]+\.[0-9]+\.[0-9]+) \([0-9]{4}-[0-9]{2}-[0-9]{2}\)$/\1/p' CHANGELOG.md | sort -V)
	for version in "${dated[@]}"; do
		if git rev-parse -q --verify "refs/tags/$version" > /dev/null; then continue; fi
		versions+=("$version")
		v=$(commit_of "Version ${version#v}")
		j=$(commit_of "go4windjs $version")
		if [ -z "$v" ] || [ -z "$j" ]; then
			problem "$version has a date in CHANGELOG.md, but there is no commit \"Version ${version#v}\", or none \"go4windjs $version\"."
			continue
		fi
		echo "$version is ${v::10}, and the add-on ${j::10}"
		git grep -qE "^## $version \([0-9-]{10}\)$" "$v" -- CHANGELOG.md || problem "The notes for $version have no date in $v."
		if [ -n "$before" ] && ! git merge-base --is-ancestor "$before" "$v"; then
			problem "$version does not have the version before it in its history."
		fi
		before=$v
		if ! git merge-base --is-ancestor "$v" "$j" || [ "$(git diff --name-only "$v" "$j" | xargs)" != "go4windjs/go.mod go4windjs/go.sum" ]; then
			problem "$j is not $v with another go.mod and go.sum in go4windjs."
		fi
		git grep -qE "^(require)?\s*$module $version$" "$j" -- go4windjs/go.mod || problem "The add-on does not use $version in $j."

		# A workflow may only make a tag if a branch has the same workflows
		same=
		for branch in $(git for-each-ref --format='%(refname)' refs/remotes); do
			if [ "$(git rev-parse -q --verify "$branch:.github/workflows")" = "$(git rev-parse "$v:.github/workflows")" ]; then same=$branch; fi
		done
		[ -n "$same" ] || problem "No branch has the workflows of $version, so GitHub would refuse the tag."

		for workflow in test release; do
			passed=$(gh api "repos/$GITHUB_REPOSITORY/actions/workflows/$workflow.yml/runs?head_sha=$v&status=success&per_page=1" --jq .total_count)
			[ "$passed" -gt 0 ] || problem "The workflow $workflow has not passed for $v, which is $version."
		done
		tag_copy "$version" "$v"
		tag_copy "go4windjs/$version" "$j"
		refs+=("refs/tags/$version" "refs/tags/go4windjs/$version")
	done
	[ ${#versions[@]} -gt 0 ] || stop "There is nothing to publish: each version with a date in CHANGELOG.md has its tag."

	install_from_copy
	[ "github.com/$GITHUB_REPOSITORY" = "$module" ] ||
		problem "The repository is called $GITHUB_REPOSITORY. Go finds the versions only when it is ${module#github.com/}: rename it under Settings, General."
	[ "$problems" = 0 ] || stop "Nothing was published, because of what it says above ($problems)."
}

# Installs all versions as people will, and builds a stylesheet with each
install_from_copy() {
	local ref name version command
	mkdir -p "$work/page"
	echo '<p class="p-4">' > "$work/page/index.html"
	echo '@import "tailwindcss";' > "$work/page/input.css"
	for ref in "${refs[@]}"; do
		name=${ref#refs/tags/} version=${ref##*/}
		command=cmd/go4wind
		if [ "$name" != "$version" ]; then command=go4windjs/cmd/go4windjs; fi
		if (cd "$work/page" && with_copy go install "$module/$command@$version") &&
			(cd "$work/page" && "$work/bin/${command##*/}" -i input.css -o app.css && grep -F '.p-4' app.css) > "$work/log" 2>&1 &&
			[ "$("$work/bin/${command##*/}" -version 2>&1 | awk 'NR == 1 { sub(/,$/, "", $2); print $2 }')" = "$version" ]; then
			echo "$name can be installed and builds a stylesheet"
		else
			cat "$work/log" || true
			problem "$name can't be installed, or doesn't work."
		fi
	done
}

tags() {
	check
	git -C "$work/copy.git" push --atomic "$(git remote get-url origin)" "${refs[@]}"
	for version in "${versions[@]}"; do
		gh workflow run release.yml --repo "$GITHUB_REPOSITORY" -f "tag=$version" -f publish=true
	done
	echo "versions=${versions[*]}" >> "${GITHUB_OUTPUT:-/dev/null}"
	cat >> "${GITHUB_STEP_SUMMARY:-/dev/stdout}" <<EOF
Published: ${versions[*]}. Everybody can install them now:

    go install $module/cmd/go4wind@latest

[Each release](https://$module/releases) follows with its notes and the programs, when these have been built and tried, in about half an hour.
EOF
}

case ${1:-} in
prepare) prepare "${2:-}" ;;
check | tags) "$1" ;;
*) stop "Name a step: prepare, check or tags" ;;
esac
