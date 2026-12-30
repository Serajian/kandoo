#!/bin/sh
# Has GitHub build the package, so that the big files do not have to go up from
# here. Leaves what build.sh leaves in dist, and the same files in a draft release:
# release.sh finds them there and only adds the signature for the updater.
# Usage: packaging/build-github.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/build-github.sh VERSION}
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "not a version: $version" >&2; exit 1; }
repo=Serajian/homebrew-tap
tag=kandoo-v$version

git fetch -q origin master
[ -z "$(git status --porcelain --untracked-files=no)" ] && git merge-base --is-ancestor HEAD origin/master || { echo "commit and push first, GitHub builds what is there" >&2; exit 1; }

last() { gh run list --repo "$repo" --workflow kandoo.yml --limit 1 --json databaseId -q '.[0].databaseId // 0'; }
before=$(last)
gh workflow run kandoo.yml --repo "$repo" -f version="$version" -f commit="$(git rev-parse HEAD)" >/dev/null
run=$before try=0
until [ "$run" != "$before" ]; do
	try=$((try + 1))
	[ "$try" -le 20 ] || { echo "the build does not show up on GitHub" >&2; exit 1; }
	sleep 3
	run=$(last || echo "$before")
done
echo "Allow the build here: https://github.com/$repo/actions/runs/$run"
state=
until [ "${state%% *}" = completed ]; do # a bad connection only makes this look again
	sleep 10
	state=$(gh run view "$run" --repo "$repo" --json status,conclusion -q '"\(.status) \(.conclusion)"' || true)
done
[ "$state" = "completed success" ] || { echo "the build failed" >&2; exit 1; }

rm -rf dist
mkdir dist
for file in Kandoo-Apple.dmg Kandoo-Apple.zip; do
	asset=$(gh api "repos/$repo/releases" -q ".[] | select(.tag_name == \"$tag\" and .draft) | .assets[] | select(.name == \"$file\") | \"\(.id) \(.digest)\"")
	[ -n "$asset" ] || { echo "$file is not in the draft" >&2; exit 1; }
	try=0
	until [ "sha256:$(shasum -a 256 "dist/$file" 2>/dev/null | cut -d' ' -f1)" = "${asset#* }" ]; do
		try=$((try + 1))
		[ "$try" -le 8 ] || { echo "$file does not get through" >&2; exit 1; }
		echo "download $file, try $try"
		# The token goes in through a pipe, so no other program sees it.
		printf 'header = "Authorization: Bearer %s"\n' "$(gh auth token)" | curl -fsSL -K - -C - -o "dist/$file" \
			--speed-limit 2000 --speed-time 25 -H "Accept: application/octet-stream" "https://api.github.com/repos/$repo/releases/assets/${asset%% *}" || true
	done
done
ditto -x -k dist/Kandoo-Apple.zip dist/Apple
ls -lh dist
