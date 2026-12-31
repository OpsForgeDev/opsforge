#!/bin/sh
# The steps of a release, in order. Each says what it will do and asks first. It uses
# your own git and gh, and needs a Mac for the build.
#   sh scripts/publish.sh ready [BODY]   push the branch, have its pull request ready;
#                                        BODY is a file with the new description
#   sh scripts/publish.sh merge          squash-merge it and update main
#   sh scripts/publish.sh build          on main: verify, end to end, archives in dist/
#   sh scripts/publish.sh release        draft release from dist/, then tag and publish
#   sh scripts/publish.sh tap            pull request with the formula for the tap
set -eu
cd "$(dirname "$0")/.."
repo=${OPSFORGE_REPO:-OpsForgeDev/opsforge}
tap=${OPSFORGE_TAP:-OpsForgeDev/homebrew-tap}
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/buildinfo/buildinfo.go)
tag=v$version
notes=docs/release-notes/$version.md
stop() { echo "STOP: $1"; exit 1; }
ask() {
	printf '%s\nType yes to go on: ' "$1"
	read -r answer
	[ "$answer" = yes ] || stop "nothing further was done"
}
case $version in "" | *-dev) stop "the version is '$version', not a release" ;; esac
[ -f "$notes" ] || stop "$notes is missing"
[ -z "$(git status --porcelain --untracked-files=no)" ] || stop "there are uncommitted changes"
gh auth status >/dev/null 2>&1 || stop "gh is not signed in: gh auth login"
published() { [ "$(gh release view "$tag" --repo "$repo" --json isDraft --jq .isDraft 2>/dev/null)" = false ]; }
on_main() {
	git fetch -q origin main
	[ "$(git branch --show-current)" = main ] || stop "not on main: run the merge step first"
	[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/main)" ] || stop "main is not origin/main"
}

case ${1:-} in
ready)
	branch=$(git branch --show-current)
	[ "$branch" != main ] || stop "on main: switch to the branch of the release"
	body=${2:-}
	[ -z "$body" ] || [ -f "$body" ] || stop "$body is missing"
	ask "Push $branch and have a pull request in $repo ready for review."
	git push -u origin "$branch"
	if [ -z "$(gh pr list --repo "$repo" --head "$branch" --state open --json url --jq '.[].url')" ]; then
		gh pr create --repo "$repo" --base main --head "$branch" --title "$(git log -1 --format=%s)" --body "$(git log -1 --format=%b)"
	fi
	[ -z "$body" ] || gh pr edit "$branch" --repo "$repo" --body-file "$body"
	gh pr ready "$branch" --repo "$repo"
	gh pr view "$branch" --repo "$repo" --json url --jq .url
	;;
merge)
	branch=$(git branch --show-current)
	[ "$branch" != main ] || stop "on main: switch to the branch of the release"
	git fetch -q origin main "$branch"
	head=$(git rev-parse HEAD)
	[ "$head" = "$(git rev-parse "origin/$branch")" ] || stop "$branch is not pushed: run the ready step"
	git merge-base --is-ancestor origin/main HEAD || stop "main has moved: rebase $branch and check it again"
	ask "Squash-merge $branch at $head into main of $repo. The docs on main then name $tag, so publish soon after."
	if ! gh pr merge "$branch" --repo "$repo" --squash --match-head-commit "$head"; then
		ask "gh refused. Merge as repository admin, which the ruleset admins-only-branches allows? protect-main still applies."
		gh pr merge "$branch" --repo "$repo" --squash --match-head-commit "$head" --admin
	fi
	git switch main
	git pull --ff-only origin main
	git diff --quiet "$head" HEAD || stop "main differs from what was merged"
	echo "main is at $(git rev-parse HEAD)"
	;;
build)
	on_main
	sh scripts/verify.sh
	for arch in arm64 amd64; do
		sh scripts/e2e-linux.sh "$arch"
		sh scripts/e2e-upgrade.sh "$arch"
	done
	sh scripts/release.sh
	git rev-parse HEAD >dist/COMMIT
	echo "built $tag from $(cat dist/COMMIT). Install and check it: sh scripts/install.sh --from dist"
	;;
release)
	on_main
	head=$(git rev-parse HEAD)
	[ "$(cat dist/COMMIT 2>/dev/null)" = "$head" ] || stop "dist/ was not built from $head: run the build step"
	(cd dist && shasum -a 256 -c SHA256SUMS) || stop "dist/ does not match its checksums"
	set -- "dist/opsforge_${version}_darwin_arm64.tar.gz" "dist/opsforge_${version}_linux_amd64.tar.gz" \
		"dist/opsforge_${version}_linux_arm64.tar.gz" dist/SHA256SUMS
	for f in "$@"; do [ -f "$f" ] || stop "$f is missing"; done
	! published || stop "$tag is already published; a published version is never replaced"
	[ -z "$(git ls-remote --tags origin "refs/tags/$tag")" ] || stop "the tag $tag exists"
	if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
		stop "a draft of $tag exists: look at it, then: gh release delete $tag --repo $repo"
	fi
	cat dist/SHA256SUMS
	gh release create "$tag" --repo "$repo" --draft --target "$head" --title "OpsForge $version" --notes-file "$notes" "$@"
	ask "The draft is made. Publish it? This creates the tag $tag at $head. It cannot be changed afterwards."
	gh release edit "$tag" --repo "$repo" --draft=false
	tmp=$(mktemp -d)
	trap 'rm -rf "${tmp:?}"' EXIT
	gh release download "$tag" --repo "$repo" --dir "$tmp"
	for f in "$@"; do cmp "$f" "$tmp/$(basename "$f")" || stop "a published file differs: $f"; done
	gh release verify "$tag" --repo "$repo"
	git fetch -q origin "refs/tags/$tag:refs/tags/$tag"
	[ "$(git rev-parse "$tag^{commit}")" = "$head" ] || stop "$tag is not at $head"
	echo "$tag is published, and its files are the ones in dist/"
	;;
tap)
	published || stop "$tag is not published"
	[ -f dist/opsforge.rb ] || stop "dist/opsforge.rb is missing: run the build step"
	want=$(awk '/darwin_arm64/{print $1}' dist/SHA256SUMS)
	grep -q "\"$want\"" dist/opsforge.rb && grep -q "/$tag/" dist/opsforge.rb || stop "the formula is not for these files"
	ask "Open a pull request in $tap with the formula and README for $version."
	tmp=$(mktemp -d)
	trap 'rm -rf "${tmp:?}"' EXIT
	gh repo clone "$tap" "$tmp/tap" -- -q
	cp dist/opsforge.rb "$tmp/tap/Formula/opsforge.rb"
	cp scripts/homebrew/README.md "$tmp/tap/README.md"
	name=$(git config user.name) email=$(git config user.email)
	(
		cd "$tmp/tap"
		git switch -q -c "opsforge-$version"
		git add Formula/opsforge.rb README.md
		git -c user.name="$name" -c user.email="$email" commit -q -m "opsforge $version"
		git push -q -u origin "opsforge-$version"
		gh pr create --repo "$tap" --base main --head "opsforge-$version" --title "opsforge $version" \
			--body "Formula for $version and a README. The archive's checksum is the one in the release."
	)
	echo "After it is merged: brew update && brew install OpsForgeDev/tap/opsforge && brew test opsforge"
	;;
*)
	sed -n '2,11s/^# \{0,1\}//p' "$0"
	exit 2
	;;
esac
