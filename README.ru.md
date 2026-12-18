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
  Всегда доступный binary sensor **Online** показывает, включён ли ПК и отвечает
  ли агент (с задержкой 15 с).
- **Управление** — lock, sleep, выключение дисплея, громкость, mute, выбор
  **аудиовыхода**, кнопка **Wake on LAN** и **media_player** с
  play/pause/stop/next/previous/seek, метаданными трека, пресетами-источниками
  и обложками. Shutdown, restart и logout включаются отдельно.
- **Медиа-пресеты** — сохраняй треки, плейлисты, ссылки или локальные файлы как
  именованные источники в UI агента (Яндекс.Музыка, Spotify, Apple Music, браузер
  или прямая http(s)-ссылка). Home Assistant получает только имя пресета;
  произвольные URI приложений и локальные пути из Home Assistant напрямую не
  принимаются.
- **Wake on LAN** — агент сообщает MAC основного адаптера, broadcast подсети и
  флаг WoL; magic packet отправляет сам хост Home Assistant, поэтому кнопка
  работает, пока ПК выключен.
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
| Переключение аудиовыхода | ✅ | ✅ | — |
| Media player (play/pause/seek) | ✅ | ✅ | — |
| Обложки | ✅ | ⚠️ пока нет | — |
| WoL-информация + кнопка в HA | ✅ | ✅ | — |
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

Скачай установщик для своей ОС и архитектуры в
[Releases](https://github.com/gravity-ds/hass-pc-service/releases).

**macOS**

Скачай `pc-agent-setup-<версия>-arm64.pkg` (Apple Silicon) или
`pc-agent-setup-<версия>-amd64.pkg` (Intel) из
[Releases](https://github.com/gravity-ds/hass-pc-service/releases) и открой
установщик. Он копирует агент в `/usr/local/bin/pc-agent`, регистрирует фоновый
LaunchAgent `org.pcagent.agent` в `/Library/LaunchAgents` (запускается сразу и
автоматически при каждом входе в систему, без окна терминала) и кладёт
`PC Agent SSID.app` в Applications. Открой <http://127.0.0.1:8766> для
сопряжения; лог лежит в `~/Library/Application Support/pc-agent/agent.log`.

```bash
# тихая установка из терминала
sudo installer -pkg pc-agent-setup-<версия>-arm64.pkg -target /
```

Для Wi-Fi SSID и деталей батареи один раз запусти **PC Agent SSID** и разреши
доступ к геолокации. Обновление сохраняет конфиг и пару — просто установи новый
пакет поверх старого. Удаление:

```bash
launchctl bootout gui/$(id -u)/org.pcagent.agent 2>/dev/null || true
sudo rm -rf /Library/LaunchAgents/org.pcagent.agent.plist /usr/local/bin/pc-agent \
  /usr/local/lib/pc-agent "/Applications/PC Agent SSID.app"
```

**Предупреждение Gatekeeper (пакет не подписан).** Пакет не подписан Apple
Developer ID и не нотаризован, поэтому macOS может написать, что не удалось
подтвердить файл. Это ожидаемо; установить его бесплатно можно так:

```bash
# Терминал (рекомендуется): снять quarantine и запустить установщик
xattr -d com.apple.quarantine ~/Downloads/pc-agent-setup-<версия>-arm64.pkg 2>/dev/null || true
sudo installer -pkg ~/Downloads/pc-agent-setup-<версия>-arm64.pkg -target /
```

- **GUI (macOS 15+):** нажми **Готово** в предупреждении, открой
  **Системные настройки → Конфиденциальность и безопасность**, прокрути до
  раздела **Безопасность**, нажми **Всё равно открыть** рядом с пакетом и
  подтверди пароль.
- **Старые macOS:** правый клик по пакету в Finder → **Открыть** → ещё раз
  **Открыть** в диалоге.
- Если скачать файл через `curl` (а не через браузер), quarantine-атрибут не
  появится, и `sudo installer -pkg ... -target /` сработает сразу.

Чтобы запустить агент без установки, собери его из исходников (см. Linux ниже).
Полностью убрать предупреждение можно только платной подписью Apple Developer
ID и нотаризацией.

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

Сборка из исходников (Go 1.26+):

```bash
git clone https://github.com/gravity-ds/hass-pc-service.git
cd hass-pc-service/agent
CGO_ENABLED=0 go build -trimpath -o pc-agent ./cmd/pc-agent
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
- **Приложения** — allowlist программ. Можно добавлять и редактировать имя,
  команду, аргументы и иконку. После изменения перезагрузи интеграцию PC Agent в
  Home Assistant, чтобы появились/исчезли кнопки или обновились названия.
- **Медиа** — именованные медиа-пресеты, которые появляются как источники в
  media_player Home Assistant. Для каждого пресета также создаётся кнопка
  **Play &lt;имя&gt;** на странице устройства. Содержимое может быть обычной
  `http(s)`-ссылкой, URI приложения, которое умеет открывать ОС (например
  `spotify:playlist:...`), или `playlist:Имя` / `track:Имя` для адаптеров
  Music/Spotify на macOS. После добавления пресетов перезагрузи интеграцию,
  чтобы обновились список источников и кнопки.
- **Настройки Wake-on-LAN** — в опциях интеграции задаются broadcast-адрес
  (необязательно, по умолчанию берётся адрес от агента) и UDP-порт (по умолчанию
  9).
- **Удалённый стол** — список именованных RDP-подключений с хостом; их можно
  добавлять, редактировать и удалять. Для каждого подключения в Home Assistant
  появляется отдельная кнопка **Launch &lt;имя&gt;**. RDP-*сервер* агент не
  включает.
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
- binary sensors: online (ПК включён/выключен, задержка 15 с), locked,
  display on, charging, fullscreen, microphone in use, headphones connected;
- кнопками: lock, sleep, display off, Wake on LAN, allowlist-приложения, по
  кнопке на каждое RDP-подключение, Steam и по кнопке **Play &lt;пресет&gt;** для
  каждого медиа-пресета;
- number/switch: громкость, mute;
- select: Steam-игра, аудиовыход по умолчанию;
- media_player: состояние, title/artist/album/app, позиция/длительность, обложка
  (macOS), play/pause/stop/next/previous/seek, список источников из пресетов,
  `play_media` по имени пресета или http(s)-ссылке;
- event: session, app, audio, power;
- notify: уведомление на ПК (macOS, Windows);
- device triggers: lock/unlock, login/logout, app started/activated/closed,
  headphones connected/disconnected, audio output changed, display on/off.

### Wake on LAN и сущности при выключенном ПК

Capabilities, MAC/broadcast адаптера и токен прокси обложек сохраняются в
config entry при сопряжении. Если Home Assistant стартует, пока ПК выключен,
интеграция всё равно создаёт те же сущности из кэша: обычные сущности становятся
`unavailable`, датчик **Online** показывает `off`, а кнопка **Wake on LAN**
остаётся доступной. Magic packet отправляет сам хост Home Assistant (если
broadcast по умолчанию не доходит, задай направленный broadcast в опциях
интеграции). Home Assistant в Docker на том же ПК не сможет разбудить этот ПК
после выключения — для Wake on LAN нужен отдельный всегда включённый хост.

Включи «Wake on Magic Packet» (и обычно «Wake on LAN» / PME) в настройках
адаптера и BIOS/UEFI. Агент сообщает MAC, broadcast и флаг WoL в `/state`, но
настройки адаптера не меняет.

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
| `GET` | `/api/v1/state` | Полный snapshot (WoL, медиа, аудиовыходы) |
| `GET` | `/api/v1/activity` | Окно, аудиовыходы, медиа, микрофон |
| `GET` | `/api/v1/microphone` | Уровень микрофона |
| `GET` | `/api/v1/apps` | Allowlist и RDP |
| `GET` | `/api/v1/steam/games` | Установленные Steam-игры |
| `GET` | `/api/v1/media/presets` | Медиа-пресеты (id, name, app) |
| `GET` | `/api/v1/media/artwork?hash=` | Обложка из кэша (пока macOS) |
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
scripts/                     Локальная установка, helper SSID и сборка macOS pkg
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
- [x] Фоновый LaunchAgent и `.pkg`-установщик для macOS
- [ ] Аналог службы для Linux (systemd user unit)
- [ ] Пейринг в один клик без ввода кода
- [x] `media_player`, медиа-пресеты, переключение аудиовыхода, Wake on LAN
- [ ] Обложки на Windows, TTS
- [ ] Полные адаптеры Linux
- [ ] TLS и подписанные установщики

## Участие

Bug report'ы, идеи и pull request'ы приветствуются. См.
[CONTRIBUTING.md](CONTRIBUTING.md), [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) и
[SECURITY.md](SECURITY.md).

## Лицензия

MIT — см. [LICENSE](LICENSE).
