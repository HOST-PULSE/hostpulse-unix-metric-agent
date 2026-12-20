### HostPulse Unix System Metrics Agent 📊

### Choose language / Выберите язык / Тілді таңдаңыз

* 🇷🇺 [Русский](#-русский)
* 🇬🇧 [English](#-english)
* 🇰🇿 [Қазақша](#-қазақша)

---

### 🇷🇺 Русский

Легковесный нативный системный агент для мониторинга базовых ресурсов серверов и VPS на базе Linux (Ubuntu, Debian, CentOS, Rocky, Astra Linux, РЕД ОС и др. на архитектурах x86_64 / ARM64) и FreeBSD. Разработан на чистом Go без внешних runtime-зависимостей и CGo, работает напрямую через интерфейсы ядра (`/proc`, `sysctl`, `statfs`) без необходимости развертывания Docker-контейнеров. Устанавливается в систему как фоновый системный демон (служба Systemd / rc.d).

### ✨ Особенности

* ⚡ **Нативность и нулевой оверхед**: скомпилирован со статической линковкой (`CGO_ENABLED=0`), не требует Python, Docker или сторонних библиотек — работает сразу из коробки.
* 🌐 **Умная маршрутизация (EdgeRouter)**: встроенный балансировщик автоматически замеряет пинг до геораспределенных шлюзов (`api1..api6`), выбирает ближайший узел и обеспечивает мгновенный failover при сетевых сбоях.
* 🖥 **Кроссплатформенность (Linux, ARM, FreeBSD)**: использует раздельные системные вызовы под каждую ОС — чтение виртуальной файловой системы `/proc` в Linux и нативные вызовы `sysctl` во FreeBSD.
* 🔒 **Автономная фоновая работа**: разворачивается в качестве системной службы с автоматическим перезапуском при сбоях и ротируемым логированием в `/var/log/hostpulse/agent_metric.log`.

### 📊 Собираемые метрики (каждые 10 секунд)

1. **Загрузка процессора (`cpu_usage`)**:
    * Точный расчет утилизации процессорного времени в процентах по дельте тиков ядра (`user`, `nice`, `system`, `irq`, `idle`).
2. **Оперативная память (`ram_usage`)**:
    * Реальный процент занятой памяти с корректным учетом кэша и буферов (`MemAvailable` в Linux и сумма `Free + Inactive + Laundry` во FreeBSD; на старых версиях — `v_cache_count`).
3. **Дисковое пространство (`disk_usage`)**:
    * Процент заполнения корневого раздела (`/`) через системный вызов `statfs` с учетом зарезервированных системных блоков (`Bavail`).

### 🛠 Быстрый запуск

Агент устанавливается в систему одной командой. Скрипт инсталляции сам определит ОС и архитектуру процессора (amd64/arm64), скачает нужный бинарник, создаст конфигурацию в `/etc/hostpulse/metric.env` и запустит службу в автозагрузке.

```bash
curl -fsSL https://github.com/HOST-PULSE/hostpulse-unix-metric-agent/releases/latest/download/install.sh | sudo HOSTPULSE_METRICS_URL="{url}" HOSTPULSE_TOKEN="{token}" HOSTPULSE_LOGS_ENABLE="false" sh
```

**Требования к запуску**: права **root** (необходимы для регистрации системного демона в `systemd` или `rc.d` и записи конфигурации в `/etc/hostpulse/`).

### ⚙️ Переменные окружения

* `HOSTPULSE_METRICS_URL` — Целевой API-эндпоинт для приема JSON-телеметрии (например, `https://your-domain.com`).
* `HOSTPULSE_TOKEN` — Уникальный токен авторизации хоста, сгенерированный в панели управления HostPulse.
* `HOSTPULSE_SECRET` — *(Опционально)* Секретный ключ авторизации для будущих удаленных команд.
* `HOSTPULSE_LOGS_ENABLE` — Включение записи логов в `/var/log/hostpulse/agent_metric.log` (`"true"` по умолчанию или `"false"` для вывода только в системный журнал).
* `HOSTPULSE_READY_FILE` — Необязательный путь маркера первого успешного POST; установщик задаёт его сам.

---

### 🇬🇧 English

A lightweight, native system telemetry agent designed for monitoring core server and VPS resources on Linux (Ubuntu, Debian, CentOS, Rocky, etc., on x86_64 / ARM64) and FreeBSD. Written in pure Go with zero external runtime dependencies (`CGO_ENABLED=0`), it queries kernel interfaces directly (`/proc`, `sysctl`, `statfs`) without requiring Docker containers or host volume mounts. Runs silently as a native background daemon (Systemd service or rc.d script).

### ✨ Features

* ⚡ **Native & Zero Overhead**: Statically compiled binary with zero external dependencies — no Python, Docker, or runtime libraries required.
* 🌐 **Smart Edge Routing (EdgeRouter)**: Built-in latency-based router probes geographically distributed gateways (`api1..api6`), selects the lowest-RTT node, and provides instant failover.
* 🖥 **Cross-Platform (Linux, ARM, FreeBSD)**: Uses OS-specific kernel interfaces — `/proc` parsing on Linux and native `sysctl` calls on FreeBSD.
* 🔒 **Autonomous Daemon Execution**: Integrates cleanly into system service managers with automatic restart policies and optional logging to `/var/log/hostpulse/agent_metric.log`.

### 📊 Collected Metrics (Every 10 seconds)

1. **CPU Utilization (`cpu_usage`)**:
    * Accurate CPU load percentage calculated over kernel tick deltas (`user`, `nice`, `system`, `irq`, `idle`).
2. **Memory Usage (`ram_usage`)**:
    * Real memory utilization percentage properly accounting for reclaimable cache and buffers (`MemAvailable` on Linux and `Free + Inactive + Laundry` on FreeBSD; older versions use `v_cache_count`).
3. **Disk Space (`disk_usage`)**:
    * Root filesystem (`/`) usage percentage via `statfs` accounting for reserved root blocks (`Bavail`).

### 🛠 Quick Start

Deploy the agent with a single terminal command. The installer automatically detects the OS and CPU architecture (amd64/arm64), downloads the matching binary, configures `/etc/hostpulse/metric.env`, and enables the background service.

```bash
curl -fsSL https://github.com/HOST-PULSE/hostpulse-unix-metric-agent/releases/latest/download/install.sh | sudo HOSTPULSE_METRICS_URL="{url}" HOSTPULSE_TOKEN="{token}" HOSTPULSE_LOGS_ENABLE="false" sh
```

**Execution requirement**: **root** privileges (required to register the daemon in `systemd` or `rc.d` and write configuration files under `/etc/hostpulse/`).

### ⚙️ Environment Variables

* `HOSTPULSE_METRICS_URL` — Target API endpoint for receiving JSON telemetry packets (e.g., `https://your-domain.com`).
* `HOSTPULSE_TOKEN` — Unique host authentication token generated in the HostPulse control panel.
* `HOSTPULSE_SECRET` — *(Optional)* Secret key for future remote command authentication.
* `HOSTPULSE_LOGS_ENABLE` — Enables file logging to `/var/log/hostpulse/agent_metric.log` (`"true"` by default, or `"false"` for stdout/journald only).
* `HOSTPULSE_READY_FILE` — Optional first-successful-POST marker path; the installer sets it automatically.

---

### 🇰🇿 Қазақша

Linux (Ubuntu, Debian, CentOS, Rocky және т.б. x86_64 / ARM64 архитектураларында) және FreeBSD негізіндегі серверлер мен VPS ресурстарын бақылауға арналған жеңіл әрі жылдам жүйелік агент. Сыртқы тәуелділіктерсіз таза Go тілінде жазылған (`CGO_ENABLED=0`), Docker контейнерлерінсіз ядро интерфейстерімен (`/proc`, `sysctl`, `statfs`) тікелей жұмыс істейді. Жүйеде фондық қызмет (Systemd / rc.d демоны) ретінде іске қосылады.

### ✨ Ерекшеліктері

* ⚡ **Жоғары өнімділік**: статикалық түрде құрастырылған бинарлы файл — Python, Docker немесе қосымша кітапханаларды қажет етпейді.
* 🌐 **Ақылды маршруттау (EdgeRouter)**: кіріктірілген роутер ең жақын шлюзді (`api1..api6`) пинг бойынша автоматты түрде таңдайды және ақау болған жағдайда лезде резервтік торапқа ауысады.
* 🖥 **Кроссплатформалық (Linux, ARM, FreeBSD)**: әр операциялық жүйеге арналған төл ядролық шақыруларды пайдаланады.
* 🔒 **Автономды фондық жұмыс**: жүйелік автожүктеуге тіркеледі және ақау кезінде автоматты түрде қайта іске қосылады.

### 📊 Жиналатын метрикалар (әр 10 секунд сайын)

1. **Процессор жүктемесі (`cpu_usage`)**: ядро тиктерінің айырмасы бойынша есептелетін нақты CPU жүктемесі (%).
2. **Жедел жады (`ram_usage`)**: кэш пен буферлерді ескере отырып есептелетін нақты бос емес жады көлемі (%).
3. **Диск кеңістігі (`disk_usage`)**: `statfs` жүйелік шақыруы арқылы түбірлік бөлімнің (`/`) толу деңгейі (%).

### 🛠 Жылдам іске қосу

```bash
curl -fsSL https://github.com/HOST-PULSE/hostpulse-unix-metric-agent/releases/latest/download/install.sh | sudo HOSTPULSE_METRICS_URL="{url}" HOSTPULSE_TOKEN="{token}" HOSTPULSE_LOGS_ENABLE="false" sh
```

**Іске қосу талабы**: жүйелік қызметті тіркеу үшін **root** құқықтары қажет.

### ⚙️ Орта айнымалылары (Environment Variables)

* `HOSTPULSE_METRICS_URL` — JSON телеметриясын қабылдайтын API эндпоинті (мысалы, `https://your-domain.com`).
* `HOSTPULSE_TOKEN` — HostPulse басқару панелінде жасалған сервердің бірегей авторизация токені.
* `HOSTPULSE_SECRET` — *(Қосымша)* Болашақ қашықтан басқару командаларына арналған құпия кілт.
* `HOSTPULSE_LOGS_ENABLE` — Логтарды `/var/log/hostpulse/agent_metric.log` файлына жазуды қосу (әдепкі бойынша `"true"`).
* `HOSTPULSE_READY_FILE` — Бірінші сәтті POST үшін қосымша маркер жолы; орнатушы оны өзі орнатады.
