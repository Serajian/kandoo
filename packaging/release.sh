#!/bin/sh
# Signs what build.sh made and publishes it in the Homebrew tap. Only the app
# goes there, never the code.
# Usage: packaging/release.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/release.sh VERSION}
repo=Serajian/homebrew-tap
# The app looks at the latest release of the tap for updates.
# shortcut: Kandoo is the only app with releases in the tap, give the manifest its own address when another one comes.
tag=kandoo-v$version
key=${KANDOO_KEY:-$HOME/.config/kandoo/update.key}

for mac in Apple Intel; do
	built=$(plutil -extract CFBundleShortVersionString raw "dist/$mac/Kandoo.app/Contents/Info.plist")
	[ "$built" = "$version" ] || { echo "dist holds version $built, build $version first" >&2; exit 1; }
done

go run ./cmd/kandoo-release -key "$key" -version "$version" \
	-url "https://github.com/$repo/releases/download/$tag" \
	arm64=dist/Kandoo-Apple.zip amd64=dist/Kandoo-Intel.zip > dist/update.json

# A draft until every file is there, so nobody is offered half a release. Run
# the script again to go on after a bad connection.
gh release view "$tag" --repo "$repo" >/dev/null 2>&1 ||
	gh release create "$tag" --repo "$repo" --draft --title "کندو $version" --notes-file packaging/INSTALL.md
[ "$(gh release view "$tag" --repo "$repo" --json isDraft -q .isDraft)" = true ] || { echo "version $version is out already" >&2; exit 1; }
id= try=0
until [ -n "$id" ]; do # a new draft takes a moment to show up in the list
	try=$((try + 1))
	[ "$try" -le 10 ] || { echo "the draft of $version does not show up" >&2; exit 1; }
	[ "$try" -eq 1 ] || sleep 3
	id=$(gh api "repos/$repo/releases" -q ".[] | select(.tag_name == \"$tag\" and .draft) | .id")
done
for file in Kandoo-Apple.dmg Kandoo-Intel.dmg Kandoo-Apple.zip Kandoo-Intel.zip update.json; do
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
gh release edit "$tag" --repo "$repo" --draft=false --latest

# Homebrew gets the new version last, when the file is there for everybody.
sum() { shasum -a 256 "dist/$1" | cut -d' ' -f1; }
cask=$(sed -e "s/VERSION/$version/" -e "s/SUM_APPLE/$(sum Kandoo-Apple.dmg)/" -e "s/SUM_INTEL/$(sum Kandoo-Intel.dmg)/" packaging/kandoo.rb | base64)
old=$(gh api "repos/$repo/contents/Casks" -q '.[] | select(.name == "kandoo.rb") | .sha')
gh api -X PUT "repos/$repo/contents/Casks/kandoo.rb" -f message="kandoo $version" -f content="$cask" ${old:+-f sha="$old"} -q .commit.html_url
