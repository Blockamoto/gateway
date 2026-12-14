#!/bin/sh
# Per-user installation for macOS. No elevated privileges or startup items.
set -eu
cd "$(dirname "$0")"
app='Gateway Table Preview.app'
dest="$HOME/Applications"
mkdir -p "$dest"
if [ -e "$dest/$app" ] || [ -L "$dest/$app" ]; then
    echo "An app already exists at $dest/$app. Quit it and move it aside before installing."
    exit 1
fi
stage=$(mktemp -d "$dest/.gateway-install.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
/usr/bin/ditto "$app" "$stage/$app"
/bin/mv -n "$stage/$app" "$dest/"
test ! -e "$stage/$app" || exit 1
echo "Installed $dest/$app. Open it in Finder to start Gateway Table."
/usr/bin/open -R "$dest/$app"
