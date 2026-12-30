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

if [ -e dist/github ]; then # build-github.sh was here: GitHub has the files, and checked them
	[ "$(sed -n 's/^version //p' dist/github)" = "$version" ] || { echo "dist speaks of another version, build $version first" >&2; exit 1; }
	about() { sed -n "s/^$1 //p" dist/github; } # its size and its sha256
	zip=Kandoo-Apple.zip,$(about Kandoo-Apple.zip | tr ' ' ,)
	dmg=$(about Kandoo-Apple.dmg | cut -d' ' -f2)
else
	built=$(plutil -extract CFBundleShortVersionString raw dist/Apple/Kandoo.app/Contents/Info.plist)
	[ "$built" = "$version" ] || { echo "dist holds version $built, build $version first" >&2; exit 1; }

	# Any other signature makes macOS ask everybody again for what they allowed already.
	leaf=$(/usr/bin/openssl x509 -in packaging/signing.pem -noout -fingerprint -sha1 | sed 's/.*=//; s/://g')
	codesign --verify --strict -R="identifier \"com.serajian.kandoo\" and certificate leaf = H\"$leaf\"" dist/Apple/Kandoo.app || { echo "dist is not signed with the certificate of Kandoo" >&2; exit 1; }
	zip=dist/Kandoo-Apple.zip
	dmg=$(shasum -a 256 dist/Kandoo-Apple.dmg | cut -d' ' -f1)
fi

go run ./cmd/kandoo-release -key "$key" -version "$version" \
	-url "https://github.com/$repo/releases/download/$tag" \
	arm64="$zip" > dist/update.json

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
for file in Kandoo-Apple.dmg Kandoo-Apple.zip update.json; do
	if [ -e dist/github ] && [ "$file" != update.json ]; then
		sum=sha256:$(about "$file" | cut -d' ' -f2)
	else
		sum=sha256:$(shasum -a 256 "dist/$file" | cut -d' ' -f1)
	fi
	try=0
	until [ "$(gh api "repos/$repo/releases/$id/assets" -q ".[] | select(.name == \"$file\" and .state == \"uploaded\") | .digest")" = "$sum" ]; do
		[ -e "dist/$file" ] || { echo "$file in the draft is not the one GitHub built" >&2; exit 1; }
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
cask=$(sed -e "s/VERSION/$version/" -e "s/SUM/$dmg/" packaging/kandoo.rb | base64)
old=$(gh api "repos/$repo/contents/Casks" -q '.[] | select(.name == "kandoo.rb") | .sha')
gh api -X PUT "repos/$repo/contents/Casks/kandoo.rb" -f message="kandoo $version" -f content="$cask" ${old:+-f sha="$old"} -q .commit.html_url
