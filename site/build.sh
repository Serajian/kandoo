#!/bin/sh
# Puts the site together: site/build.sh FOLDER. Fonts and pictures the repo already has are taken from there.
set -eu
cd "$(dirname "$0")/.."
out=${1:?where to?}
mkdir -p "$out/font" "$out/img" "$out/fa" "$out/film"
cp site/index.html site/style.css site/page.js "$out/"
cp site/fa/index.html "$out/fa/"
cp site/film/* "$out/film/"
cp site/img/* docs/readme/*.webp desktop/ui/phone/icon-192.png "$out/img/"
cp desktop/ui/vendor/*.woff2 desktop/ui/vendor/outfit.LICENSE desktop/ui/vendor/vazirmatn.LICENSE "$out/font/"

# every local file a page or the stylesheet names is there, and both languages have the same parts
for page in index.html fa/index.html style.css; do
  sed 's#https://serajian.github.io/kandoo/#@#' "$out/$page" | grep -oE '(src|srcset|href|poster)="[^"#:]+"|content="@[^"]*"|url\([^)]+\)' |
    sed -E 's/^[a-z]+="//; s/^url\(//; s/[")]$//' | sort -u | while read -r f; do
      case $f in @*) p=$out/${f#@} ;; *) p=$(dirname "$out/$page")/$f ;; esac
      [ -e "$p" ] || { echo "$page names $f, which is not there" >&2; exit 1; }
    done
done
parts() { grep -oE ' id="[^"]+"|<(section|li|dt|h[123]|button|img|video)|https://[^"]+' "$1" | grep -v 'serajian.github.io'; }
[ "$(parts site/index.html)" = "$(parts site/fa/index.html)" ] || { echo "the two languages differ in their parts" >&2; exit 1; }
