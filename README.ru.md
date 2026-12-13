<img src="docs/images/icon.png" width="96" align="right" alt="PC Agent icon">

# HASS PC Service

**Превращает компьютер на macOS, Windows или Linux в полноценное устройство Home Assistant.**

[English](README.md) · [Русский](README.ru.md)

[![CI](https://github.com/gravity-ds/hass-pc-service/actions/workflows/ci.yml/badge.svg)](https://github.com/gravity-ds/hass-pc-service/actions/workflows/ci.yml)
[![Release](https://github.com/gravity-ds/hass-pc-service/actions/workflows/release.yml/badge.svg)](https://github.com/gravity-ds/hass-pc-service/actions/workflows/release.yml)
[![License](https://img.shields.io/github/license/gravity-ds/hass-pc-service)](LICENSE)
[![HACS Custom](https://img.shields.io/badge/HACS-Custom-41BDF5.svg)](https://hacs.xyz)

> **Статус: alpha.** macOS и Windows уже отдают полный набор датчиков, команд и
> событий. На Linux работают запуск приложений, Steam-игр и RDP-клиента, а
> системные адаптеры ещё дописываются. До 1.0 API и entity ID могут меняться.

![Настройки PC Agent на телефоне](docs/images/ui-mobile.jpg)

HASS PC Service — это компактный агент на Go и нативная интеграция Home
Assistant. Home Assistant опрашивает агент по локальной сети; агенту не нужны
учётные данные Home Assistant. Сопряжение выполняется коротким кодом из
локального UI. MQTT и облако не нужны.

## Возможности

- **Датчики** — CPU, память, uptime, диски, сеть, батарея, presence/idle,
  громкость, уровень микрофона, активное приложение, заголовок окна, fullscreen,
  microphone-in-use, аудиовыход, наушники, тип сети (Wi-Fi/Ethernet) и SSID.
- **Управление** — lock, sleep, выключение дисплея, громкость, mute. Shutdown,
  restart и logout включаются отдельно.
- **События** — lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.
- **Нативные device triggers** — «Экран заблокирован», «Приложение запущено»,
  «Наушники подключены» прямо в автоматизациях.
- **Запуск** — allowlist приложений, установленные Steam-игры и RDP-клиент.
  Home Assistant передаёт только ID; произвольные команды недоступны.
- **Два языка** — английский и русский с сохранением выбора.
- **Discovery и карточка** — агент анонсируется по mDNS, HA предлагает его в
  найденных устройствах, а интеграция приносит карточку `custom:pc-agent-card`
  с живыми индикаторами и быстрыми действиями.
- **Работает всегда (Windows)** — агент живёт службой с загрузки, а helper в
  сессии пользователя добавляет окно, звук, микрофон и уведомления после
  входа. См. [docs/SERVICE.md](docs/SERVICE.md).

## Поддержка платформ

| Возможность | macOS | Windows | Linux |
| --- | :---: | :---: | :---: |
| CPU, память, диски, сеть, батарея | ✅ | ✅ | ✅ |
| Lock / sleep / дисплей / громкость | ✅ | ✅ | ⚠️ частично |
| Активное приложение, заголовок, fullscreen | ✅ | ✅ | — |
| Уровень / занятость микрофона | ✅ | ✅ | — |
| Аудиовыход / наушники / события | ✅ | ✅ | — |
| Allowlist приложений, Steam, RDP | ✅ | ✅ | ✅ |
| Wi-Fi / Ethernet + SSID | ✅ | ✅ | — |
| Уведомления | ✅ | ✅ | ⚠️ `notify-send` |

«—» означает, что адаптер платформы ещё не реализован, а не то, что ОС этого
не умеет. Pull request'ы приветствуются.

## Как это работает

```text
┌──────────────────────────────┐        HTTP (LAN)        ┌────────────────────────────┐
│ PC Agent (Go)                │ ◀──── poll / commands ── │ Home Assistant             │
│  API 0.0.0.0:8765            │                          │ custom_components/pc_agent │
│  UI  127.0.0.1:8766          │ ───── state / events ──▶ │ HACS integration           │
└──────────────────────────────┘                          └────────────────────────────┘
             │
             ├─ датчики / управление / события ОС
             ├─ запуск allowlist-приложений
             ├─ локальная Steam-библиотека → steam://rungameid/<id>
             └─ RDP-клиент (Windows App, mstsc, xfreerdp)
```

- Home Assistant опрашивает `/api/v1/state`; микрофон и активность окна идут
  через отдельные быстрые endpoints.
- События доставляются long-poll'ом с курсором, поэтому device triggers
  срабатывают без ожидания общего интервала датчиков.
- Одна config entry создаёт одно устройство и все сущности.
- API слушает IPv4, чтобы работать и из Home Assistant в Docker.

## Установка

### 1. Установить агент

Скачай архив для своей ОС и архитектуры в
[Releases](https://github.com/gravity-ds/hass-pc-service/releases).

**macOS**

```bash
tar -xzf pc-agent-macos-arm64.tar.gz
./pc-agent
```

На Intel Mac используй `pc-agent-macos-amd64.tar.gz`. Для SSID и деталей
батареи запусти `SSIDHelper.app` и разреши **Location Services** для
**PC Agent SSID**. Helper работает локально и пишет только имя текущей сети в
каталог конфигурации агента.

Релиз пока не нотаризован. Если macOS блокирует первый запуск, разреши
`pc-agent` в **System Settings → Privacy & Security** или сними quarantine:

```bash
xattr -d com.apple.quarantine ./pc-agent
```

**Windows**

Скачай `pc-agent-setup-<версия>.exe` из
[Releases](https://github.com/gravity-ds/hass-pc-service/releases) и запусти.
Подтверди UAC: установщик скопирует агент в `C:\Program Files\PC Agent`,
зарегистрирует службу **PC Agent**, откроет TCP 8765 в firewall, включит helper
для всех пользователей и запустит его сразу. Страница настроек откроется для
пейринга; код также печатается при запуске `-install` из elevated-консоли.

```powershell
# тихая установка для образов и скриптов
.\pc-agent-setup-<version>.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART
```

Служба отвечает Home Assistant ещё до входа в систему; helper добавляет окно,
громкость, аудиовыход, микрофон, дисплей и уведомления после входа. SmartScreen
может предупредить о неподписанном установщике — выбери **More info → Run
anyway**. Ручная установка, firewall и обновление описаны в
[docs/SERVICE.md](docs/SERVICE.md).

**Linux**

```bash
tar -xzf pc-agent-linux-amd64.tar.gz
./pc-agent
```

Открой <http://127.0.0.1:8766> и оставь агент запущенным. Конфиг по умолчанию:

- macOS: `~/Library/Application Support/pc-agent/config.json`
- Linux: `~/.config/pc-agent/config.json`
- Windows: `%AppData%\pc-agent\config.json`

### 2. Установить интеграцию Home Assistant

**HACS (рекомендуется)**

1. Открой **HACS → Integrations → ⋮ → Custom repositories**.
2. Добавь `https://github.com/gravity-ds/hass-pc-service` с категорией
   **Integration**.
3. Установи **HASS PC Service** и перезапусти Home Assistant.
4. **Settings → Devices & services → Add integration → PC Agent**.
5. Укажи LAN-адрес ПК, порт `8765` и код сопряжения из локального UI агента.

Если Home Assistant работает в Docker Desktop на том же Mac, используй
`host.docker.internal`. Если на другой машине — LAN-IP ПК и разреши TCP
`8765` в firewall.

**Ручная установка**

Скопируй `custom_components/pc_agent` в `config/custom_components/`, перезапусти
Home Assistant и добавь интеграцию.

## Сопряжение

1. Открой <http://127.0.0.1:8766>.
2. **Подключение** → **Сгенерировать код**.
3. Введи код в Home Assistant. Код живёт 30 минут, число попыток ограничено.
4. Подключённые экземпляры можно отозвать на той же странице.

## Настройка

Разделы локального UI:

- **Общие** — язык, информация об устройстве и статус.
- **Датчики** — микрофон, отслеживание окон, приватность.
- **Приложения** — allowlist программ. Укажи имя, команду и аргументы по
  одному в строке. После изменения перезагрузи интеграцию PC Agent в Home
  Assistant, чтобы появились/исчезли кнопки.
- **Удалённый стол** — необязательный RDP-хост. На macOS откроется Windows App,
  на Windows — `mstsc`, на Linux — `xfreerdp`. RDP-*сервер* агент не включает.
- **Действия** — опасные действия, выключенные по умолчанию.
- **Подключение** — pairing и подключённые экземпляры.
- **Безопасность** — локальный UI, хранение токенов, сеть.

Steam-игры находятся в локальной библиотеке автоматически. Агент создаёт select
и кнопку запуска; используется `steam://rungameid/<appid>`, поэтому Steam должен
быть установлен и выполнен вход.

## Сущности и триггеры Home Assistant

Интеграция создаёт одно устройство с:

- датчиками: CPU, память, uptime, диск, сеть, батарея, состояние батареи,
  presence, громкость, уровень микрофона, активное приложение/заголовок,
  аудиовыход, тип сети, Wi-Fi SSID;
- binary sensors: locked, display on, charging, fullscreen, microphone in use,
  headphones connected;
- кнопками: lock, sleep, display off, allowlist-приложения, RDP, Steam;
- number/switch: громкость, mute;
- select: Steam-игра;
- event: session, app, audio, power;
- notify: уведомление на ПК (macOS, Windows);
- device triggers: lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.

### Discovery и карточка

Агент анонсируется по mDNS как `_pcagent._tcp`, поэтому Home Assistant
предлагает его в списке найденных устройств (код пейринга всё равно нужен).
Интеграция сама отдаёт карточку `custom:pc-agent-card`: она появляется в
выборе карточек без ручного добавления ресурса — живые шкалы CPU/памяти/диска,
сеть, uptime, активное окно, кнопки lock/sleep/display, громкость и mute. Если
Home Assistant в Docker без host network, Docker не пропускает mDNS — добавь
интеграцию вручную через `host.docker.internal`.

Пример автоматизации:

```yaml
triggers:
  - trigger: device
    domain: pc_agent
    device_id: <your-device-id>
    type: app_started

conditions:
  - condition: template
    value_template: "{{ trigger.app_id == 'us.zoom.xos' }}"

actions:
  - action: light.turn_on
    target:
      entity_id: light.desk
```

Готовые шаблоны «On Air», «Meeting», «Gaming», «Rendering» лежат в
[`docs/templates/pc_activity.yaml`](docs/templates/pc_activity.yaml).

## API агента

Все state/action endpoints требуют `Authorization: Bearer <token>`.

| Метод | Путь | Назначение |
| --- | --- | --- |
| `GET` | `/api/v1/health` | Liveness |
| `GET` | `/api/v1/info` | Информация и capabilities |
| `POST` | `/api/v1/pair` | Обмен кода на токен |
| `GET` | `/api/v1/state` | Полный snapshot |
| `GET` | `/api/v1/activity` | Окно, аудио, микрофон |
| `GET` | `/api/v1/microphone` | Уровень микрофона |
| `GET` | `/api/v1/apps` | Allowlist и RDP |
| `GET` | `/api/v1/steam/games` | Установленные Steam-игры |
| `GET` | `/api/v1/events?since=&wait=` | Long-poll событий |
| `POST` | `/api/v1/actions/{action}` | Выполнить действие |
| `POST` | `/api/v1/notify` | Показать уведомление |

Пример:

```bash
curl -s http://192.168.1.50:8765/api/v1/info
curl -s -X POST http://192.168.1.50:8765/api/v1/pair \
  -H 'Content-Type: application/json' \
  -d '{"code":"123456","client_name":"Home Assistant"}'
curl -s http://192.168.1.50:8765/api/v1/state \
  -H "Authorization: Bearer $TOKEN"
```

## Безопасность

- LAN API: bearer-токен, SHA-256 at rest, constant-time сравнение.
- UI настроек слушает только `127.0.0.1`, POST защищён от cross-site запросов.
- Pairing: истекающие коды, лимит попыток, отзыв токенов.
- Никакого произвольного shell из Home Assistant: только именованные ID из
  allowlist агента.
- Опасные действия по умолчанию выключены.
- Микрофон — opt-in; `microphone_in_use` сам микрофон не открывает.
- Заголовки окон приватны и включаются отдельно.
- Не выставляй API в интернет; используй доверенную LAN или VPN.
- TLS с pinning запланирован. До этого API работает по HTTP в локальной сети.

## Разработка

Нужны Go 1.26+ и Python 3.13 для тестов интеграции.

```bash
cd agent
go test ./...
go vet ./...
```

Или из корня репозитория:

```bash
make test
make lint
make build
```

Тесты интеграции:

```bash
cd ..
uv venv --python 3.13 .venv
uv pip install --python .venv/bin/python pytest-homeassistant-custom-component ruff
.venv/bin/ruff check custom_components tests
.venv/bin/pytest -q
```

Сборка helper'а SSID для macOS:

```bash
./scripts/build-ssid-helper.sh --run
```

## Структура репозитория

```text
agent/                       Go-агент
custom_components/pc_agent/  Интеграция Home Assistant (HACS)
docs/                        Архитектура, шаблоны, скриншоты
scripts/                     Локальная установка и helper SSID
.github/workflows/           CI и релизы
```

## Roadmap

- [x] macOS: датчики, управление, события, device triggers
- [x] Windows: датчики, управление, события, device triggers
- [x] Служба Windows + helper в сессии пользователя
- [x] mDNS discovery и готовая карточка PC Agent
- [x] Allowlist приложений, Steam, RDP-клиент
- [x] Wi-Fi/Ethernet + helper SSID
- [x] Двуязычный UI
- [ ] Tray и автозапуск на всех платформах
- [ ] Аналоги службы для macOS/Linux (LaunchAgent/systemd user unit)
- [ ] Пейринг в один клик без ввода кода
- [ ] `media_player`, TTS, обложки
- [ ] Полные адаптеры Linux
- [ ] TLS и подписанные установщики

## Участие

Bug report'ы, идеи и pull request'ы приветствуются. См.
[CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) и
[SECURITY.md](SECURITY.md).

## Лицензия

MIT — см. [LICENSE](LICENSE).
