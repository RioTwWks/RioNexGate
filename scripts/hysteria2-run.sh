#!/bin/sh
# Run hysteria2 and restart when config.yaml changes (RioNexGate core.Reload()).
# A full restart is used — hysteria2 has no SIGHUP config reload.
set -eu

CONFIG="/config/config.yaml"
BIN="/hysteria"

while [ $# -gt 0 ]; do
	case "$1" in
	server)
		shift
		;;
	-c|--config)
		CONFIG="${2:-$CONFIG}"
		shift 2
		;;
	*)
		shift
		;;
	esac
done

mtime() {
	if stat -c %Y "$CONFIG" >/dev/null 2>&1; then
		stat -c %Y "$CONFIG"
	elif stat -f %m "$CONFIG" >/dev/null 2>&1; then
		stat -f %m "$CONFIG"
	else
		echo 0
	fi
}

echo "hysteria2-run: watching ${CONFIG} (bin=${BIN})"

# Wait until RioNexGate writes the first config.
i=0
while [ ! -f "$CONFIG" ]; do
	i=$((i + 1))
	if [ "$i" -gt 60 ]; then
		echo "hysteria2-run: config not found after wait: ${CONFIG}" >&2
		exit 1
	fi
	echo "hysteria2-run: waiting for ${CONFIG}..."
	sleep 2
done

while true; do
	echo "hysteria2-run: starting hysteria"
	"$BIN" server -c "$CONFIG" &
	pid=$!
	last_mtime=$(mtime)

	while kill -0 "$pid" 2>/dev/null; do
		sleep 2
		current_mtime=$(mtime)
		if [ "$current_mtime" != "$last_mtime" ]; then
			echo "hysteria2-run: config changed, restarting hysteria (pid ${pid})"
			kill "$pid" 2>/dev/null || true
			wait "$pid" 2>/dev/null || true
			break
		fi
	done

	if kill -0 "$pid" 2>/dev/null; then
		continue
	fi

	wait "$pid" 2>/dev/null || true
	echo "hysteria2-run: hysteria exited, restarting in 3s"
	sleep 3
done
