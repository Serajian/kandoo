#!/bin/sh
# Builds Kandoo.app for Macs with Apple silicon: a zip for the updater and a dmg
# for people. Another kind of Mac is one more line with pack at the end. Usage: packaging/build.sh 1.2.0
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: packaging/build.sh VERSION}
echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "not a version: $version" >&2; exit 1; }
# The app carries the text about its own version, so it has to be there before the build.
[ "$version" = 0.0.0 ] || [ "$(plutil -extract 0.Version raw app/changes/changes.json)" = "$version" ] || { echo "write what is new in $version at the top of app/changes/changes.json first" >&2; exit 1; }

out=dist
rm -rf "$out"
mkdir "$out"
packaging/speech.sh build/speech

export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="-O2 -mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
flags="-s -w -X github.com/Serajian/kandoo/desktop.Version=$version ${KANDOO_LDFLAGS:-}"

# The licenses of the libraries ask to travel with the program, as does Kandoo's own.
{
	cat LICENSE
	go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/kandoo ./cmd/kandoo-app | sort -u | while IFS='|' read -r name dir; do
		printf '\n===== %s =====\n\n' "$name"
		find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' -o -iname 'PATENTS*' \) -exec cat {} +
	done
	for f in desktop/ui/vendor/*.LICENSE packaging/speech/*.LICENSE; do printf '\n===== %s =====\n\n' "$(basename "$f" .LICENSE)"; cat "$f"; done
	printf '\n===== Go =====\n\n'; cat "$(go env GOROOT)/LICENSE"
} > "$out/licenses.txt"

# The same certificate each time, or macOS takes every version for another program and
# asks anew for the microphone, the camera and the rest. The key visits a keychain of
# this build only.
signing=${KANDOO_SIGNING_KEY:-$HOME/.config/kandoo/signing.key}
if [ -e "$signing" ]; then
	tmp=$(mktemp -d)
	chain=$tmp/build.keychain
	trap 'security delete-keychain "$chain" 2>/dev/null; rm -rf "$tmp"' EXIT
	pass=$(uuidgen)
	/usr/bin/openssl pkcs12 -export -inkey "$signing" -in packaging/signing.pem -out "$tmp/key.p12" -passout "pass:$pass"
	security create-keychain -p "$pass" "$chain"
	security set-keychain-settings "$chain" # else it locks itself after 5 minutes, and signing waits for a password for ever
	security import "$tmp/key.p12" -k "$chain" -P "$pass" -T /usr/bin/codesign >/dev/null
	security set-key-partition-list -S apple-tool:,apple: -s -k "$pass" "$chain" >/dev/null
	# macOS 26, which GitHub has, only finds it in a keychain of the search list.
	[ -z "${CI:-}" ] || security list-keychains -d user -s "$chain" $(security list-keychains -d user | tr -d '"')
	signer="--keychain $chain --sign $(/usr/bin/openssl x509 -in packaging/signing.pem -noout -fingerprint -sha1 | sed 's/.*=//; s/://g')"
else
	echo "no $signing: this build is only for trying out" >&2
	signer="--sign -"
fi

# pack makes the app, the zip and the dmg for one kind of Mac.
pack() { # GOARCH, its name for people
	app=$out/$2/Kandoo.app
	in=$app/Contents/Resources
	mkdir -p "$app/Contents/MacOS" "$in/bin" "$in/fa.lproj" "$in/speech"
	GOARCH=$1 go build -trimpath -tags production -ldflags "$flags" -o "$app/Contents/MacOS/Kandoo" ./cmd/kandoo-app
	GOARCH=$1 go build -trimpath -tags production -ldflags "$flags" -o "$in/bin/kandoo" ./cmd/kandoo
	cp build/speech/tinyasr.wasm "$in/speech/"
	cp desktop/icons/app.icns "$out/licenses.txt" "$in/"
	cp packaging/fa.lproj/InfoPlist.strings "$in/fa.lproj/"
	cp packaging/Info.plist "$app/Contents/"
	plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
	plutil -replace CFBundleVersion -string "$version" "$app/Contents/Info.plist"

	# No Apple Developer account: people allow the app by hand once.
	codesign --force $signer "$in/bin/kandoo"
	codesign --force $signer "$app"
	codesign --verify --deep --strict "$app"

	# The updater unpacks ._ files as real ones, and those break the signature.
	ditto -c -k --keepParent --norsrc --noextattr --noacl "$app" "$out/Kandoo-$2.zip"
	if zipinfo -1 "$out/Kandoo-$2.zip" | grep -q '/\._'; then echo "the zip holds ._ files" >&2; exit 1; fi
	ln -s /Applications "$out/$2/Applications"
	hdiutil create -quiet -volname Kandoo -srcfolder "$out/$2" -format ULMO "$out/Kandoo-$2.dmg"
	rm "$out/$2/Applications"
}
pack arm64 Apple
rm "$out/licenses.txt"
ls -lh "$out"
