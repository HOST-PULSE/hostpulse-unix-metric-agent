#!/bin/sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
RC=$ROOT/packaging/freebsd/rc.d/hostpulse_metric
INSTALL=$ROOT/install.sh
SERVICE=$ROOT/packaging/linux/hostpulse-metric.service
BUILD=$ROOT/.github/workflows/build.yml

fail() {
	printf 'shell-check failed: %s\n' "$*" >&2
	exit 1
}

grep -q 'hostpulse_metric_user' "$RC" && fail "rc script must not use the reserved *_user rc.subr variable"
grep -Fq -- 'command_args="-r -P ${pidfile} -s info -T hostpulse_metric -u hostpulse /usr/local/bin/unix-metric-agent"' "$RC" ||
	fail "rc script must supervise with a supervisor pidfile and syslog"
grep -Fq 'HOSTPULSE_METRICS_URL' "$RC" || fail "rc script must export HOSTPULSE_METRICS_URL"
grep -Fq 'HOSTPULSE_READY_FILE' "$RC" || fail "rc script must export the ready marker path"
grep -Fq 'HOSTPULSE_METRICS_URL' "$INSTALL" || fail "installer must keep the historical env contract"
grep -Fq 'HOSTPULSE_LOGS_ENABLE' "$INSTALL" || fail "installer must keep HOSTPULSE_LOGS_ENABLE"
grep -Fq 'HOSTPULSE_READY_FILE' "$INSTALL" || fail "installer must set the ready marker path"
grep -Fq 'chown 0:0 "$TMP_CONFIG"' "$INSTALL" || fail "agent config must be root-owned"
grep -Fq 'wait_for_ready' "$INSTALL" || fail "installer must verify the first accepted metrics"
grep -Fq 'unquote_env_value' "$INSTALL" || fail "installer must accept quoted historical env values"
grep -Fq 'stop_existing_service' "$INSTALL" || fail "installer must stop the old service before replacing files"
grep -Fq 'chown hostpulse "$LOG_DIR/agent_metric.log"' "$INSTALL" && fail "installer must not chown a symlinkable file in a service-writable log dir"
grep -Fq '. "$CONFIG_FILE"' "$INSTALL" && fail "installer must not source the agent config"
grep -Fq '. /etc/hostpulse/metric.env' "$RC" && fail "rc script must not source the agent config"

stop_line=$(grep -n '^stop_existing_service$' "$INSTALL" | head -1 | cut -d: -f1)
install_line=$(grep -n '^install -m "$SERVICE_MODE"' "$INSTALL" | head -1 | cut -d: -f1)
[ -n "$stop_line" ] && [ -n "$install_line" ] && [ "$stop_line" -lt "$install_line" ] ||
	fail "old service must be stopped before the new service file is installed"

grep -q 'User=hostpulse' "$SERVICE" || fail "systemd service must use the distinct user"
grep -q 'StateDirectory=hostpulse-metric' "$SERVICE" || fail "systemd service must own its state directory"
grep -q 'unix-metric-agent-freebsd-arm64' "$BUILD" || fail "release workflow must build FreeBSD arm64"
grep -q 'install.sh' "$BUILD" || fail "release workflow must publish the installer"

printf 'shell-checks: ok\n'
