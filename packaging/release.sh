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
gh release create "v$version" --repo "$repo" --title "کندو $version" --notes-file packaging/INSTALL.md \
	dist/Kandoo.dmg dist/Kandoo.zip dist/update.json
