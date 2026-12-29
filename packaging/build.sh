#!/bin/sh
# Builds Kandoo.app for both kinds of Mac, a zip for the updater and a dmg for
# people. Usage: packaging/build.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/build.sh VERSION}
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "not a version: $version" >&2; exit 1; }

out=dist
app=$out/Kandoo.app
rm -rf "$out"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources/bin" "$app/Contents/Resources/fa.lproj" "$out/dmg"

export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="-O2 -mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
flags="-s -w -X github.com/Serajian/kandoo/desktop.Version=$version ${KANDOO_LDFLAGS:-}"
for arch in arm64 amd64; do
	GOARCH=$arch go build -trimpath -tags production -ldflags "$flags" -o "$out/$arch/" ./cmd/kandoo ./cmd/kandoo-app
done
lipo -create -output "$app/Contents/MacOS/Kandoo" "$out/arm64/kandoo-app" "$out/amd64/kandoo-app"
lipo -create -output "$app/Contents/Resources/bin/kandoo" "$out/arm64/kandoo" "$out/amd64/kandoo"
rm -r "$out/arm64" "$out/amd64"

packaging/speech.sh build/speech
mkdir "$app/Contents/Resources/speech"
cp build/speech/tinyasr.wasm "$app/Contents/Resources/speech/"
cp desktop/icons/app.icns "$app/Contents/Resources/"
cp packaging/fa.lproj/InfoPlist.strings "$app/Contents/Resources/fa.lproj/"
cp packaging/Info.plist "$app/Contents/"
plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$version" "$app/Contents/Info.plist"

# The licenses of the libraries ask to travel with the program, as does Kandoo's own.
{
	cat LICENSE
	go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/kandoo ./cmd/kandoo-app | sort -u | while IFS='|' read -r name dir; do
		printf '\n===== %s =====\n\n' "$name"
		find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -iname 'PATENTS*' \) -exec cat {} +
	done
	for f in desktop/ui/vendor/*.LICENSE packaging/speech/*.LICENSE; do printf '\n===== %s =====\n\n' "$(basename "$f" .LICENSE)"; cat "$f"; done
	printf '\n===== Go =====\n\n'; cat "$(go env GOROOT)/LICENSE"
} > "$app/Contents/Resources/licenses.txt"

# No Apple Developer account: signed for this build only, so people allow it by hand once.
codesign --force --sign - "$app/Contents/Resources/bin/kandoo"
codesign --force --sign - "$app"
codesign --verify --deep --strict "$app"

# The updater unpacks ._ files as real ones, and those break the signature.
ditto -c -k --keepParent --norsrc --noextattr --noacl "$app" "$out/Kandoo.zip"
if zipinfo -1 "$out/Kandoo.zip" | grep -q '/\._'; then echo "the zip holds ._ files" >&2; exit 1; fi
cp -R "$app" "$out/dmg/"
ln -s /Applications "$out/dmg/Applications"
hdiutil create -quiet -volname Kandoo -srcfolder "$out/dmg" -format ULMO "$out/Kandoo.dmg"
rm -r "$out/dmg"
ls -lh "$out"
