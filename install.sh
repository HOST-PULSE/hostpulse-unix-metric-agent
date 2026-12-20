#!/bin/sh
set -eu

RELEASE_BASE_URL="${HOSTPULSE_METRICS_RELEASE_BASE:-https://github.com/HOST-PULSE/hostpulse-unix-metric-agent/releases/latest/download}"
BINARY_NAME="unix-metric-agent"
AGENT_BIN="/usr/local/bin/${BINARY_NAME}"
CONFIG_FILE="/etc/hostpulse/metric.env"
LOG_DIR="/var/log/hostpulse"
SERVICE_ASSET=""
SERVICE_DESTINATION=""
SERVICE_MODE=""
STATE_DIR=""
READY_FILE=""

usage() {
	cat <<'EOF'
Usage: install.sh [--url URL] [--token TOKEN]

Install or update the HostPulse Unix Metric Agent on Linux or FreeBSD.

The historical environment style is supported:
  HOSTPULSE_METRICS_URL  HostPulse base URL or complete metrics endpoint
  HOSTPULSE_TOKEN        Server token from the HostPulse bot
  HOSTPULSE_SECRET       Optional server secret
  HOSTPULSE_LOGS_ENABLE  "false" for journal/syslog only; default preserves old "true"

Re-running without an URL or token keeps them from /etc/hostpulse/metric.env.
EOF
}

fail() {
	printf 'hostpulse-install: %s\n' "$*" >&2
	exit 1
}

download() {
	url=$1
	destination=$2
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 --connect-timeout 15 -o "$destination" "$url"
	elif command -v fetch >/dev/null 2>&1; then
		fetch -q -o "$destination" "$url"
	else
		fail "curl or fetch is required"
	fi
}

sha256_of() {
	file=$1
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$file" | awk '{print $1}'
	elif command -v sha256 >/dev/null 2>&1; then
		sha256 -q "$file"
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$file" | awk '{print $1}'
	else
		fail "sha256sum, sha256 or shasum is required"
	fi
}

verify_checksum() {
	file=$1
	checksums=$2
	name=${file##*/}
	expected=$(awk -v name="$name" '{field=$2; sub(/^\*/, "", field); if (field == name) {print $1; exit}}' "$checksums")
	[ -n "$expected" ] || fail "checksum for $name is missing"
	actual=$(sha256_of "$file")
	[ "$actual" = "$expected" ] || fail "checksum mismatch for $name"
}

unquote_env_value() {
	value=$1
	case "$value" in
	\"*\")
		value=${value#\"}
		value=${value%\"}
		;;
	\'*\')
		value=${value#\'}
		value=${value%\'}
		;;
	esac
	printf '%s' "$value"
}

wait_for_ready() {
	attempt=0
	while [ "$attempt" -lt 30 ]; do
		if [ -f "$READY_FILE" ]; then
			return 0
		fi
		sleep 1
		attempt=$((attempt + 1))
	done
	return 1
}

stop_existing_service() {
	if [ "$OS" = "linux" ]; then
		systemctl stop hostpulse-metric.service >/dev/null 2>&1 || true
		if systemctl is-active --quiet hostpulse-metric.service; then
			fail "could not stop existing hostpulse-metric.service"
		fi
	else
		# Call the old rc script before replacing it: its pidfile points to
		# the child agent, while the new script supervises via daemon -P.
		service hostpulse_metric onestop >/dev/null 2>&1 || true
		attempt=0
		while [ -e /var/run/hostpulse_metric.pid ] && [ "$attempt" -lt 15 ]; do
			sleep 1
			attempt=$((attempt + 1))
		done
		if service hostpulse_metric status >/dev/null 2>&1; then
			fail "could not stop existing hostpulse_metric service"
		fi
		rm -f /var/run/hostpulse_metric.pid
	fi
}

ENV_URL=${HOSTPULSE_METRICS_URL:-}
ENV_TOKEN=${HOSTPULSE_TOKEN:-}
ENV_SECRET=${HOSTPULSE_SECRET:-}
ENV_LOGS=${HOSTPULSE_LOGS_ENABLE:-}
CLI_URL=""
CLI_TOKEN=""

while [ $# -gt 0 ]; do
	case "$1" in
	--url)
		[ $# -ge 2 ] || fail "--url requires a value"
		CLI_URL=$2
		shift 2
		;;
	--token)
		[ $# -ge 2 ] || fail "--token requires a value"
		CLI_TOKEN=$2
		shift 2
		;;
	--help|-h)
		usage
		exit 0
		;;
	*)
		printf 'hostpulse-install: unknown argument: %s\n' "$1" >&2
		usage >&2
		exit 2
		;;
	esac
done

OS_NAME=$(uname -s)
case "$OS_NAME" in
Linux)
	OS=linux
	CONFIG_FILE=/etc/hostpulse/metric.env
	SERVICE_ASSET=hostpulse-metric.service
	SERVICE_DESTINATION=/etc/systemd/system/hostpulse-metric.service
	SERVICE_MODE=0644
	STATE_DIR=/var/lib/hostpulse-metric
	READY_FILE="$STATE_DIR/ready"
	;;
FreeBSD)
	OS=freebsd
	CONFIG_FILE=/etc/hostpulse/metric.env
	SERVICE_ASSET=hostpulse_metric
	SERVICE_DESTINATION=/usr/local/etc/rc.d/hostpulse_metric
	SERVICE_MODE=0555
	STATE_DIR=/var/db/hostpulse-metric
	READY_FILE="$STATE_DIR/ready"
	;;
*)
	fail "unsupported operating system: $OS_NAME"
	;;
esac

ARCH_NAME=$(uname -m)
case "$ARCH_NAME" in
x86_64|amd64)
	ARCH=amd64
	;;
aarch64|arm64)
	ARCH=arm64
	;;
*)
	fail "unsupported architecture: $ARCH_NAME"
	;;
esac

[ "$(id -u)" -eq 0 ] || fail "run this installer as root (for example through sudo)"

CFG_URL=""
CFG_TOKEN=""
CFG_SECRET=""
CFG_LOGS=""
if [ -f "$CONFIG_FILE" ]; then
	# Parse literal KEY=VALUE lines. Never source a file that may have been
	# writable by the old root-running installation.
	while IFS= read -r config_line || [ -n "$config_line" ]; do
		case "$config_line" in
		'export '*) config_line=${config_line#export } ;;
		esac
		case "$config_line" in
		HOSTPULSE_METRICS_URL=*) CFG_URL=$(unquote_env_value "${config_line#*=}") ;;
		HOSTPULSE_TOKEN=*) CFG_TOKEN=$(unquote_env_value "${config_line#*=}") ;;
		HOSTPULSE_SECRET=*) CFG_SECRET=$(unquote_env_value "${config_line#*=}") ;;
		HOSTPULSE_LOGS_ENABLE=*) CFG_LOGS=$(unquote_env_value "${config_line#*=}") ;;
		esac
	done < "$CONFIG_FILE"
fi

HOSTPULSE_METRICS_URL=${CLI_URL:-${ENV_URL:-$CFG_URL}}
HOSTPULSE_TOKEN=${CLI_TOKEN:-${ENV_TOKEN:-$CFG_TOKEN}}
HOSTPULSE_SECRET=${ENV_SECRET:-$CFG_SECRET}
HOSTPULSE_LOGS_ENABLE=${ENV_LOGS:-$CFG_LOGS}
if [ -z "$HOSTPULSE_LOGS_ENABLE" ]; then
	HOSTPULSE_LOGS_ENABLE=true
fi

[ -n "${HOSTPULSE_METRICS_URL:-}" ] || fail "HOSTPULSE_METRICS_URL (or --url) is required"
[ -n "${HOSTPULSE_TOKEN:-}" ] || fail "HOSTPULSE_TOKEN (or --token) is required"

TMP_DIR=$(mktemp -d 2>/dev/null || mktemp -d -t hostpulse)
trap 'rm -rf "$TMP_DIR"' 0 1 2 3 15

CHECKSUMS="$TMP_DIR/checksums.txt"
ASSET="${BINARY_NAME}-${OS}-${ARCH}"
download "$RELEASE_BASE_URL/checksums.txt" "$CHECKSUMS"
download "$RELEASE_BASE_URL/$ASSET" "$TMP_DIR/$ASSET"
download "$RELEASE_BASE_URL/$SERVICE_ASSET" "$TMP_DIR/$SERVICE_ASSET"
verify_checksum "$TMP_DIR/$ASSET" "$CHECKSUMS"
verify_checksum "$TMP_DIR/$SERVICE_ASSET" "$CHECKSUMS"

if [ "$OS" = "linux" ]; then
	if ! id hostpulse >/dev/null 2>&1; then
		useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin hostpulse
	fi
else
	if ! pw usershow hostpulse >/dev/null 2>&1; then
		pw useradd hostpulse -d /nonexistent -s /usr/sbin/nologin -c "HostPulse Agent"
	fi
fi

mkdir -p "$(dirname "$CONFIG_FILE")" "$LOG_DIR" "$STATE_DIR"
chown hostpulse "$LOG_DIR" "$STATE_DIR"
chmod 750 "$LOG_DIR" "$STATE_DIR"

stop_existing_service
# The old process must be gone before these removals. Otherwise it can
# recreate the readiness marker and make the installer report a false success.
rm -f "$READY_FILE" "$LOG_DIR/agent_metric.log"

umask 077
TMP_CONFIG="$CONFIG_FILE.tmp.$$"
{
	printf 'HOSTPULSE_METRICS_URL=%s\n' "$HOSTPULSE_METRICS_URL"
	printf 'HOSTPULSE_TOKEN=%s\n' "$HOSTPULSE_TOKEN"
	printf 'HOSTPULSE_SECRET=%s\n' "$HOSTPULSE_SECRET"
	printf 'HOSTPULSE_LOGS_ENABLE=%s\n' "$HOSTPULSE_LOGS_ENABLE"
	printf 'HOSTPULSE_READY_FILE=%s\n' "$READY_FILE"
} > "$TMP_CONFIG"
chown 0:0 "$TMP_CONFIG"
chmod 600 "$TMP_CONFIG"
mv "$TMP_CONFIG" "$CONFIG_FILE"

install -m 0755 "$TMP_DIR/$ASSET" "$AGENT_BIN"
install -m "$SERVICE_MODE" "$TMP_DIR/$SERVICE_ASSET" "$SERVICE_DESTINATION"

if [ "$OS" = "linux" ]; then
	systemctl daemon-reload
	systemctl enable hostpulse-metric.service >/dev/null
	systemctl start hostpulse-metric.service
	sleep 1
	if ! systemctl is-active --quiet hostpulse-metric.service; then
		systemctl status --no-pager hostpulse-metric.service || true
		fail "hostpulse-metric.service did not start"
	fi
	if ! wait_for_ready; then
		systemctl status --no-pager hostpulse-metric.service || true
		fail "the service is active but no metrics were accepted within 30 seconds; check the URL and token"
	fi
else
	sysrc hostpulse_metric_enable=YES >/dev/null
	service hostpulse_metric start
	sleep 1
	if ! service hostpulse_metric status >/dev/null 2>&1; then
		fail "hostpulse_metric did not start"
	fi
	if ! wait_for_ready; then
		service hostpulse_metric status || true
		fail "the service is active but no metrics were accepted within 30 seconds; check the URL and token"
	fi
fi

printf 'HostPulse Unix Metric Agent installed and its first metrics were accepted.\n'
