#!/bin/sh
# Signs what build.sh made and publishes it. The repository it goes to is
# public and holds nothing but the app. Usage: packaging/release.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/release.sh VERSION}
repo=Serajian/kandoo-app
key=${KANDOO_KEY:-$HOME/.config/kandoo/update.key}

built=$(plutil -extract CFBundleShortVersionString raw dist/Kandoo.app/Contents/Info.plist)
[ "$built" = "$version" ] || { echo "dist holds version $built, build $version first" >&2; exit 1; }

go run ./cmd/kandoo-release -key "$key" -version "$version" \
	-url "https://github.com/$repo/releases/download/v$version/Kandoo.zip" dist/Kandoo.zip > dist/update.json

# A draft until every file is there, so nobody is offered half a release. Run
# the script again to go on after a bad connection.
gh release view "v$version" --repo "$repo" >/dev/null 2>&1 ||
	gh release create "v$version" --repo "$repo" --draft --title "کندو $version" --notes-file packaging/INSTALL.md
id=$(gh api "repos/$repo/releases" -q ".[] | select(.tag_name == \"v$version\" and .draft) | .id")
[ -n "$id" ] || { echo "version $version is out already" >&2; exit 1; }
for file in update.json Kandoo.zip Kandoo.dmg; do
	sum=sha256:$(shasum -a 256 "dist/$file" | cut -d' ' -f1)
	try=0
	until [ "$(gh api "repos/$repo/releases/$id/assets" -q ".[] | select(.name == \"$file\" and .state == \"uploaded\") | .digest")" = "$sum" ]; do
		try=$((try + 1))
		[ "$try" -le 8 ] || { echo "$file does not get through" >&2; exit 1; }
		old=$(gh api "repos/$repo/releases/$id/assets" -q ".[] | select(.name == \"$file\") | .id")
		[ -z "$old" ] || gh api -X DELETE "repos/$repo/releases/assets/$old"
		echo "upload $file, try $try"
		# The token goes in through a pipe, so no other program sees it.
		printf 'header = "Authorization: Bearer %s"\n' "$(gh auth token)" | curl -sS -K - -o /dev/null \
			--speed-limit 2000 --speed-time 25 -H "Content-Type: application/octet-stream" -H "Expect:" \
			-T "dist/$file" -X POST "https://uploads.github.com/repos/$repo/releases/$id/assets?name=$file" || true
	done
done
gh release edit "v$version" --repo "$repo" --draft=false --latest
