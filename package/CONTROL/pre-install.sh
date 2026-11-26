#!/bin/sh
# Before install/upgrade: on upgrade move settings, keys and history out of
# the app folder so they survive the replacement of the app files.

PKG_DIR="${APKG_PKG_DIR:-/usr/local/AppCentral/remoterunner}"
BAK="$(dirname "$PKG_DIR")/remoterunner-var-upgrade"
PIDFILE=/var/run/remoterunner.pid

if [ "$APKG_PKG_STATUS" = "upgrade" ] && [ -d "$PKG_DIR/var" ]; then
	if [ -f "$PIDFILE" ]; then
		pid=$(cat "$PIDFILE")
		kill -TERM "$pid" 2>/dev/null
		i=0
		while [ $i -lt 30 ] && kill -0 "$pid" 2>/dev/null; do
			sleep 1
			i=$((i + 1))
		done
		kill -KILL "$pid" 2>/dev/null
		rm -f "$PIDFILE"
	fi
	rm -rf "$BAK"
	mv "$PKG_DIR/var" "$BAK"
fi
exit 0
