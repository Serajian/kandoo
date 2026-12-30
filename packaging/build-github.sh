#!/bin/sh
# Has GitHub build the package and put it in a draft release, so that the big
# files never pass through the connection here. dist/github says what they are;
# release.sh goes on from there and only adds the signature for the updater.
# Usage: packaging/build-github.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/build-github.sh VERSION}
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "not a version: $version" >&2; exit 1; }
# The app carries the text about its own version, so it has to be there before the build.
[ "$version" = 0.0.0 ] || [ "$(plutil -extract 0.Version raw app/changes/changes.json)" = "$version" ] || { echo "write what is new in $version at the top of app/changes/changes.json first" >&2; exit 1; }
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
echo "Building: https://github.com/$repo/actions/runs/$run"
state=
until [ "${state%% *}" = completed ]; do # a bad connection only makes this look again
	sleep 10
	state=$(gh run view "$run" --repo "$repo" --json status,conclusion -q '"\(.status) \(.conclusion)"' || true)
done
[ "$state" = "completed success" ] || { echo "the build failed" >&2; exit 1; }

rm -rf dist
mkdir dist
echo "version $version" > dist/github
gh api "repos/$repo/releases" -q ".[] | select(.tag_name == \"$tag\" and .draft) | .assets[] | select(.state == \"uploaded\") | \"\(.name) \(.size) \(.digest | ltrimstr(\"sha256:\"))\"" >> dist/github
for file in Kandoo-Apple.dmg Kandoo-Apple.zip; do
	grep -Eq "^$file [0-9]+ [0-9a-f]{64}$" dist/github || { echo "$file is not in the draft" >&2; exit 1; }
done
cat dist/github
