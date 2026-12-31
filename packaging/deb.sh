#!/usr/bin/env bash
# deb.sh <version> <linux amd64 program> <output.deb>   Makes the package for Ubuntu and Debian.
set -euo pipefail
version=${1#v} program=$2 out=$3 here=$(cd "$(dirname "$0")" && pwd)
root=$(mktemp -d); trap 'rm -rf "$root"' EXIT; chmod 755 "$root"
install -Dm755 "$program" "$root/usr/lib/chatconnector/ChatConnector"
install -Dm755 "$here/chatconnector.sh" "$root/usr/bin/chatconnector"
install -Dm644 "$here/chatconnector.desktop" "$root/usr/share/applications/chatconnector.desktop"
install -Dm644 "$here/icon.png" "$root/usr/share/pixmaps/chatconnector.png"
install -Dm644 "$here/../LICENSE" "$root/usr/share/doc/chatconnector/copyright"
mkdir "$root/DEBIAN"
cat >"$root/DEBIAN/control" <<END
Package: chatconnector
Version: $version
Architecture: amd64
Maintainer: ChatConnector <https://github.com/Julien-Mutton/chatconnector/issues>
Depends: xdg-utils
Section: net
Priority: optional
Homepage: https://julien-mutton.github.io/chatconnector/
Description: Use your own WhatsApp from Claude, ChatGPT and other AI apps
 A WhatsApp MCP server with a window for its setup. By default nothing is
 sent until you approve it.
END
dpkg-deb --root-owner-group --build "$root" "$out"
