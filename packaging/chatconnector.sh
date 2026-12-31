#!/bin/sh
# Runs a copy in the user's own folder, because the app replaces its program file when it updates.
set -e
packaged=/usr/lib/chatconnector/ChatConnector
own=${XDG_DATA_HOME:-$HOME/.local/share}/ChatConnector/ChatConnector
if [ ! -e "$own" ] || [ "$packaged" -nt "$own" ]; then
  mkdir -p "${own%/*}"
  cp "$packaged" "$own.$$"
  mv "$own.$$" "$own"
fi
exec "$own" "$@"
