#!/bin/bash

# Настройка прерывания скрипта при любой критической ошибке
set -e

# Проверка прав суперпользователя (root)
if [ "$EUID" -ne 0 ] && [ "$(uname)" != "FreeBSD" ]; then
  echo " [❌ ERROR] Пожалуйста, запустите скрипт от имени root (через sudo)."
  exit 1
fi

if [ "$(uname)" = "FreeBSD" ] && [ "$(id -u)" -ne 0 ]; then
  echo " [❌ ERROR] Во FreeBSD скрипт должен быть запущен пользователем root."
  exit 1
fi

echo "======================================================="
echo "=== Инсталлятор системной службы HostPulse Metrics   ==="
echo "======================================================="

OS_TYPE="$(uname)"
BINARY_NAME="unix-metric-agent"
INSTALL_DIR="/usr/local/bin"
# Укажите актуальное имя репозитория на GitHub, откуда будут качаться релизы:
GITHUB_REPO="HOST-PULSE/hostpulse-unix-metric-agent"

# ----------------------------------------------------
# ШАГ 1: Проверка базовых утилит (curl)
# ----------------------------------------------------
echo " [🔄 STEP 1] Проверка системных утилит..."

if [ "$OS_TYPE" = "FreeBSD" ]; then
    echo " -> Операционная система: FreeBSD"
    if ! type curl >/dev/null 2>&1; then
        export ASSUME_ALWAYS_YES=yes
        pkg update && pkg install -y curl
    fi
elif [ "$OS_TYPE" = "Linux" ]; then
    echo " -> Операционная система: Linux"
    if ! type curl >/dev/null 2>&1; then
        if [ -f /etc/debian_version ]; then
            apt-get update -y && apt-get install -y curl
        elif [ -f /etc/redhat-release ] || [ -f /etc/rocky-release ] || [ -f /etc/almalinux-release ]; then
            yum install -y curl
        fi
    fi
fi

# ----------------------------------------------------
# ДОПОЛНЕНИЕ: Остановка существующей службы перед обновлением
# ----------------------------------------------------
if [ "$OS_TYPE" = "Linux" ]; then
    if systemctl is-active --quiet hostpulse-metric.service; then
        echo " [🔄 UPDATE] Найдена запущенная служба Linux. Остановка перед обновлением бинарника..."
        systemctl stop hostpulse-metric.service || true
    fi
elif [ "$OS_TYPE" = "FreeBSD" ]; then
    if service hostpulse_metric status >/dev/null 2>&1; then
        echo " [🔄 UPDATE] Найдена запущенная служба FreeBSD. Остановка перед обновлением бинарника..."
        service hostpulse_metric stop || true
    fi
fi

# ----------------------------------------------------
# ШАГ 2: Скачивание нужной архитектуры бинарника из GitHub Releases
# ----------------------------------------------------
echo " [📦 STEP 2] Загрузка скомпилированного Go-бинарника агента..."

ARCH="$(uname -m)"
if [ "$ARCH" = "x86_64" ] || [ "$ARCH" = "amd64" ]; then
    ARCH_SUFFIX="amd64"
elif [ "$ARCH" = "aarch64" ] || [ "$ARCH" = "arm64" ]; then
    ARCH_SUFFIX="arm64"
else
    echo " [❌ ERROR] Неподдерживаемая архитектура процессора: $ARCH"
    exit 1
fi

OS_LOWER=$(echo "$OS_TYPE" | tr '[:upper:]' '[:lower:]')
RELEASE_BINARY_NAME="${BINARY_NAME}-${OS_LOWER}-${ARCH_SUFFIX}"
DOWNLOAD_URL="https://github.com/${GITHUB_REPO}/releases/latest/download/${RELEASE_BINARY_NAME}"

echo " -> Ссылка для скачивания: $DOWNLOAD_URL"

if curl -fSL -o "$INSTALL_DIR/$BINARY_NAME" "$DOWNLOAD_URL"; then
    chmod 0755 "$INSTALL_DIR/$BINARY_NAME"
    echo " -> Агент успешно скачан и развёрнут в $INSTALL_DIR/$BINARY_NAME"
else
    echo " [❌ ERROR] Не удалось скачать скомпилированный Go-бинарник ($DOWNLOAD_URL)."
    exit 1
fi

# ----------------------------------------------------
# ШАГ 3: Конфигурация переменных окружения (отдельный metric.env)
# ----------------------------------------------------
echo " [⚙️ STEP 3] Настройка переменных окружения службы..."
ENV_DIR="/etc/hostpulse"
ENV_FILE="$ENV_DIR/metric.env"

mkdir -p "$ENV_DIR"

if [ -z "$HOSTPULSE_METRICS_URL" ]; then
    HOSTPULSE_METRICS_URL="https://zedform.kz"
fi

if [ -z "$HOSTPULSE_TOKEN" ]; then
    echo " [⚠️ WARNING] HOSTPULSE_TOKEN не передан. Используется дефолтный токен."
    HOSTPULSE_TOKEN="default_token_123"
fi

if [ -z "$HOSTPULSE_LOGS_ENABLE" ]; then
    HOSTPULSE_LOGS_ENABLE="true"
fi

cat <<EOT > "$ENV_FILE"
HOSTPULSE_METRICS_URL=${HOSTPULSE_METRICS_URL}
HOSTPULSE_TOKEN=${HOSTPULSE_TOKEN}
HOSTPULSE_SECRET=${HOSTPULSE_SECRET}
HOSTPULSE_LOGS_ENABLE=${HOSTPULSE_LOGS_ENABLE}
EOT
chmod 0600 "$ENV_FILE"
echo " -> Конфигурация успешно сохранена в $ENV_FILE"

# ----------------------------------------------------
# ШАГ 4: Регистрация в диспетчере служб (Автозагрузка)
# ----------------------------------------------------
echo " [🛡️ STEP 4] Интеграция службы в автозагрузку системы..."

if [ "$OS_TYPE" = "Linux" ]; then
    SYSTEMD_FILE="/etc/systemd/system/hostpulse-metric.service"

    cat <<EOT > "$SYSTEMD_FILE"
[Unit]
Description=HostPulse System Metrics Monitoring Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=$ENV_FILE
ExecStart=$INSTALL_DIR/$BINARY_NAME
Restart=always
RestartSec=10
WorkingDirectory=/tmp

[Install]
WantedBy=multi-user.target
EOT

    systemctl daemon-reload
    systemctl enable hostpulse-metric.service
    systemctl start hostpulse-metric.service
    echo " -> Служба Systemd (hostpulse-metric.service) успешно создана и запущена!"

elif [ "$OS_TYPE" = "FreeBSD" ]; then
    RC_FILE="/usr/local/etc/rc.d/hostpulse_metric"

    cat <<'EOT' > "$RC_FILE"
#!/bin/sh
#
# PROVIDE: hostpulse_metric
# REQUIRE: DAEMON NETWORKING
# KEYWORD: shutdown

. /etc/rc.subr

name="hostpulse_metric"
rcvar="hostpulse_metric_enable"

load_rc_config $name

: ${hostpulse_metric_enable:="NO"}

command="/usr/local/bin/unix-metric-agent"
pidfile="/var/run/${name}.pid"

start_cmd="hostpulse_metric_start"

hostpulse_metric_start() {
    if [ -f "/etc/hostpulse/metric.env" ]; then
        set -a
        . /etc/hostpulse/metric.env
        set +a
    fi
    echo "Запуск фонового процесса агента метрик HostPulse..."
    /usr/sbin/daemon -f -p ${pidfile} -t "HostPulse Metric Agent" ${command}
}

run_rc_command "$1"
EOT

    chmod 0555 "$RC_FILE"

    if ! grep -q "hostpulse_metric_enable" /etc/rc.conf; then
        echo 'hostpulse_metric_enable="YES"' >> /etc/rc.conf
    fi

    service hostpulse_metric start
    echo " -> Служба rc.d (hostpulse_metric) успешно создана, добавлена в автозагрузку и запущена!"
fi

echo "======================================================="
echo "=== Установка HostPulse Metric Agent завершена!      ==="
echo "======================================================="
