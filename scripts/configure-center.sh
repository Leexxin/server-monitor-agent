#!/bin/sh
# Install a per-device protected sidecar before (or after) installing SMA.
set -eu
[ "$(id -u)" -eq 0 ] || { echo 'Run as root.' >&2; exit 1; }
[ "$#" -eq 1 ] && [ -f "$1" ] || { echo 'Usage: configure-center.sh /protected/path/sma-center.json' >&2; exit 2; }
# Restrict the directory before writing the secret. Never copy it into a public share.
mkdir -p /opt/sma/config
chmod 0750 /opt/sma/config
if id sma >/dev/null 2>&1; then chown root:sma /opt/sma/config; fi
stage=$(mktemp /opt/sma/config/.center.XXXXXX)
trap 'rm -f "$stage"' EXIT HUP INT TERM
cat "$1" > "$stage"
chmod 0600 "$stage"
if id sma >/dev/null 2>&1; then chown sma:sma "$stage"; fi
mv "$stage" /opt/sma/config/center.json
# Running agents reread the sidecar; a service restart is unnecessary.
echo 'Center push configuration installed. No credentials printed.'
