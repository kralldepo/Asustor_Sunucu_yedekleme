#!/bin/sh
# Remote Runner - ADM App Central start/stop script (BusyBox sh)

PKG_NAME=remoterunner
PKG_DIR="${APKG_PKG_DIR:-/usr/local/AppCentral/$PKG_NAME}"
BIN="$PKG_DIR/bin/remoterunner"
DATA="$PKG_DIR/var"
PIDFILE="/var/run/$PKG_NAME.pid"
PORT=9480

is_running() {
	[ -f "$PIDFILE" ] || return 1
	pid=$(cat "$PIDFILE" 2>/dev/null)
	[ -n "$pid" ] || return 1
	kill -0 "$pid" 2>/dev/null || return 1
	# Make sure the PID still belongs to this app.
	if [ -r "/proc/$pid/cmdline" ]; then
		tr '\0' ' ' < "/proc/$pid/cmdline" | grep -q "bin/remoterunner" || return 1
	fi
	return 0
}

start() {
	if is_running; then
		echo "$PKG_NAME already running"
		return 0
	fi
	mkdir -p "$DATA" && chmod 700 "$DATA"
	# Keep the panic log small.
	if [ -f "$DATA/stderr.log" ] && [ "$(wc -c < "$DATA/stderr.log")" -gt 1048576 ]; then
		mv -f "$DATA/stderr.log" "$DATA/stderr.log.1"
	fi
	cd "$PKG_DIR" || return 1
	ulimit -n 4096 2>/dev/null
	nohup "$BIN" -data "$DATA" -listen ":$PORT" >> "$DATA/stderr.log" 2>&1 < /dev/null &
	echo $! > "$PIDFILE"
	sleep 1
	if is_running; then
		echo "$PKG_NAME started"
		return 0
	fi
	echo "$PKG_NAME failed to start, see $DATA/stderr.log"
	return 1
}

stop() {
	if ! is_running; then
		rm -f "$PIDFILE"
		echo "$PKG_NAME not running"
		return 0
	fi
	pid=$(cat "$PIDFILE")
	kill -TERM "$pid" 2>/dev/null
	i=0
	while [ $i -lt 30 ] && kill -0 "$pid" 2>/dev/null; do
		sleep 1
		i=$((i + 1))
	done
	if kill -0 "$pid" 2>/dev/null; then
		kill -KILL "$pid" 2>/dev/null
	fi
	rm -f "$PIDFILE"
	echo "$PKG_NAME stopped"
	return 0
}

case "$1" in
	start)
		start
		;;
	stop)
		stop
		;;
	restart|reload)
		stop
		start
		;;
	status)
		if is_running; then
			echo "running"
			exit 0
		fi
		echo "stopped"
		exit 1
		;;
	*)
		echo "Usage: $0 {start|stop|restart|status}"
		exit 1
		;;
esac
exit $?
