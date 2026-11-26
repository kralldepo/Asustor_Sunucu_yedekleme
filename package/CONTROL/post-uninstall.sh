#!/bin/sh
# After uninstall: remove leftovers. Downloaded files in the RemoteRunner
# shared folder are NOT touched.

PKG_DIR="${APKG_PKG_DIR:-/usr/local/AppCentral/remoterunner}"
BAK="$(dirname "$PKG_DIR")/remoterunner-var-upgrade"

rm -f /var/run/remoterunner.pid
if [ "$APKG_PKG_STATUS" = "uninstall" ]; then
	rm -rf "$BAK"
fi
exit 0
