#!/bin/sh
# After install/upgrade: restore preserved data and fix permissions.

PKG_DIR="${APKG_PKG_DIR:-/usr/local/AppCentral/remoterunner}"
BAK="$(dirname "$PKG_DIR")/remoterunner-var-upgrade"

if [ -d "$BAK" ]; then
	rm -rf "$PKG_DIR/var"
	mv "$BAK" "$PKG_DIR/var"
fi
mkdir -p "$PKG_DIR/var"
chown -R 0:0 "$PKG_DIR/var" 2>/dev/null
chmod 700 "$PKG_DIR/var"
chmod 755 "$PKG_DIR/bin/remoterunner"
exit 0
