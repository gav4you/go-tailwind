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
date='[0-9]{4}-[0-9]{2}-[0-9]{2}'
broke_off= # what to say when "prepare" ends before it is done
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"; [ -z "$broke_off" ] || echo "$broke_off" >&2' EXIT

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
	if grep -qE "^## $version \($date\)$" CHANGELOG.md; then
		stop "$version has a date in CHANGELOG.md, so it has been prepared already."
	fi
	grep -qxF "## $version (not released yet)" CHANGELOG.md || stop "CHANGELOG.md has no line \"## $version (not released yet)\"."
	go run ./tools/api
	git diff --quiet || stop "tools/api/v1.txt lacks names. Every later version has to keep them, so read what \"git diff\" shows, and commit it."

	broke_off="The preparation broke off. This removes what it has made: git reset --hard $(git rev-parse HEAD)"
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
	broke_off=
	git log --oneline -3 | cat
}

# The newest commit with this first line, or nothing
commit_of() {
	git log --format='%H %s' | awk -v line="$1" 'substr($0, 42) == line && !found { print $1; found = 1 }'
}

# Says what is wrong. GitHub shows the kind of it as a title
problem() { # kind, text
	problems+=("$1")
	if [ -n "${GITHUB_ACTIONS-}" ]; then echo "::error title=$1::$2"; else echo "$1: $2" >&2; fi
}

refuse() {
	echo "Nothing was published, because of what it says above (${#problems[@]})." >&2
	exit 1
}

# The versions in CHANGELOG.md for which its line ends like this
versions_with() {
	sed -nE "s/^## (v[0-9]+\.[0-9]+\.[0-9]+) \($1\)$/\1/p" CHANGELOG.md | sort -V
}

has_tag() { git rev-parse -q --verify "refs/tags/$1" > /dev/null; }

# What the workflow says about a commit: "passed", or what it did in place of that
outcome() { # workflow, commit
	gh api "repos/$GITHUB_REPOSITORY/actions/workflows/$1.yml/runs?head_sha=$2&per_page=100" --jq '.workflow_runs |
		if any(.conclusion == "success") then "passed"
		elif length == 0 then "has not run"
		elif .[0].status == "completed" then "ended with \"\(.[0].conclusion)\", see \(.[0].html_url)"
		else "is not finished, see \(.[0].html_url)" end'
}

# Finds the versions to publish, and looks at each of them. It names all that is
# missing, not only the first thing. There are five kinds: "Not prepared" and "Already
# published" when there is no version to look at, "Wrong preparation" for its commits,
# "Not verified" for what tests say about them, and "Wrong name" for the repository.
check() {
	local dated later odd version v j before='' workflow said branch same
	versions=() refs=() problems=()
	mapfile -t dated < <(versions_with "$date")
	later=$(versions_with 'not released yet' | paste -sd ' ')
	odd=$(grep '^## ' CHANGELOG.md | grep -vE "^## v[0-9]+\.[0-9]+\.[0-9]+ \(($date|not released yet)\)$" || true)
	[ -z "$odd" ] || problem "Wrong preparation" "CHANGELOG.md has a heading without \"(not released yet)\" or a date like (2026-12-31): ${odd//$'\n'/, }"
	for version in "${dated[@]}"; do
		if has_tag "$version" && has_tag "go4windjs/$version"; then continue; fi
		versions+=("$version")
		if has_tag "$version" || has_tag "go4windjs/$version"; then
			problem "Wrong preparation" "$version has only one of its tags $version and go4windjs/$version."
			continue
		fi
		v=$(commit_of "Version ${version#v}")
		j=$(commit_of "go4windjs $version")
		if [ -z "$v" ] || [ -z "$j" ]; then
			[ -n "$v" ] || problem "Wrong preparation" "$version has a date in CHANGELOG.md, but there is no commit \"Version ${version#v}\". A squash or a rebase makes other commits."
			[ -n "$j" ] || problem "Wrong preparation" "$version has a date in CHANGELOG.md, but there is no commit \"go4windjs $version\"."
			continue
		fi
		echo "$version is $v, and the add-on $j"
		git grep -qE "^## $version \($date\)$" "$v" -- CHANGELOG.md || problem "Wrong preparation" "The notes for $version have no date in $v."
		if [ -n "$before" ] && ! git merge-base --is-ancestor "$before" "$v"; then
			problem "Wrong preparation" "$version does not have the version before it, $before, in its history."
		fi
		before=$v
		if ! git merge-base --is-ancestor "$v" "$j" || [ "$(git diff --name-only "$v" "$j" | xargs)" != "go4windjs/go.mod go4windjs/go.sum" ]; then
			problem "Wrong preparation" "$j is not $v with another go.mod and go.sum in go4windjs."
		fi
		git grep -qE "^(require)?\s*$module $version$" "$j" -- go4windjs/go.mod || problem "Wrong preparation" "The add-on does not use $version in $j."

		# A workflow may only make a tag if a branch has the same workflows
		same=
		for branch in $(git for-each-ref --format='%(refname)' refs/remotes); do
			if [ "$(git rev-parse -q --verify "$branch:.github/workflows")" = "$(git rev-parse "$v:.github/workflows")" ]; then same=$branch; fi
		done
		[ -n "$same" ] || problem "Wrong preparation" "No branch has the workflows of $version, so GitHub would refuse the tag."

		for workflow in test release; do
			said=$(outcome "$workflow" "$v")
			[ "$said" = passed ] || problem "Not verified" "The workflow \"$workflow\" for $version ($v) $said."
		done
		tag_copy "$version" "$v"
		tag_copy "go4windjs/$version" "$j"
		refs+=("refs/tags/$version" "refs/tags/go4windjs/$version")
	done
	if [ ${#dated[@]} = 0 ]; then
		problem "Not prepared" "No version in CHANGELOG.md has a date, so there is none to publish. Not released yet: ${later:-none}. RELEASING.md says how to prepare a version."
	elif [ ${#versions[@]} = 0 ]; then
		problem "Already published" "Each version with a date in CHANGELOG.md has its tags: ${dated[*]}. Not released yet: ${later:-none}."
	fi
	[ ${#versions[@]} -gt 0 ] || refuse

	install_from_copy
	[ "github.com/$GITHUB_REPOSITORY" = "$module" ] ||
		problem "Wrong name" "The repository is called $GITHUB_REPOSITORY. Go finds the versions only when it is ${module#github.com/}: rename it under Settings, General."
	[ ${#problems[@]} = 0 ] || refuse
	echo "Everything is ready to publish ${versions[*]}."
}

# Installs all versions as people will, and builds a stylesheet with each
install_from_copy() {
	local ref name version command says
	mkdir -p "$work/page"
	echo '<p class="p-4">' > "$work/page/index.html"
	echo '@import "tailwindcss";' > "$work/page/input.css"
	for ref in "${refs[@]}"; do
		name=${ref#refs/tags/} version=${ref##*/}
		command=cmd/go4wind
		if [ "$name" != "$version" ]; then command=go4windjs/cmd/go4windjs; fi
		if ! (cd "$work/page" && with_copy go install "$module/$command@$version"); then
			problem "Not verified" "$name can't be installed. Go says why, above."
			continue
		fi
		says=$("$work/bin/${command##*/}" -version 2>&1 | awk 'NR == 1 { sub(/,$/, "", $2); print $2 }') || true
		[ "$says" = "$version" ] || problem "Not verified" "$name says that it is the version \"$says\"."
		rm -f "$work/page/app.css"
		if (cd "$work/page" && "$work/bin/${command##*/}" -i input.css -o app.css) > "$work/log" 2>&1 && grep -qF '.p-4' "$work/page/app.css"; then
			echo "$name can be installed and builds a stylesheet"
		else
			cat "$work/log"
			problem "Not verified" "$name can be installed, but does not build a stylesheet."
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
