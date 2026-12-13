/**
 * PC Agent Lovelace card.
 *
 * Ships with the custom integration: the integration serves this file and
 * registers it as an extra frontend module, so the card appears in the card
 * picker without a manual resource entry.
 */

const CARD_TYPE = "pc-agent-card";
const CARD_NAME = "PC Agent";
const DOMAIN = "pc_agent";

const TRANSLATIONS = {
  en: {
    online: "Online",
    offline: "Unavailable",
    cpu: "CPU",
    memory: "Memory",
    disk: "Disk",
    received: "Received",
    sent: "Sent",
    uptime: "Uptime",
    uptime_days: "d",
    uptime_hours: "h",
    uptime_minutes: "m",
    active: "Active window",
    lock: "Lock",
    sleep: "Sleep",
    display_off: "Display off",
    notify: "Notify",
    volume: "Volume",
    mute: "Mute",
    muted: "Muted",
    no_device: "No PC Agent device found. Add the integration first.",
    choose_device: "Choose a PC Agent device in the card editor.",
    test_message: "PC Agent card is connected to Home Assistant.",
    battery: "Battery",
    headphones: "Headphones",
  },
  ru: {
    online: "На связи",
    offline: "Недоступен",
    cpu: "ЦП",
    memory: "Память",
    disk: "Диск",
    received: "Принято",
    sent: "Отправлено",
    uptime: "Аптайм",
    uptime_days: "д",
    uptime_hours: "ч",
    uptime_minutes: "м",
    active: "Активное окно",
    lock: "Блокировка",
    sleep: "Сон",
    display_off: "Экран",
    notify: "Уведомить",
    volume: "Громкость",
    mute: "Без звука",
    muted: "Выключен",
    no_device: "Устройство PC Agent не найдено. Сначала добавь интеграцию.",
    choose_device: "Выбери устройство PC Agent в редакторе карточки.",
    test_message: "Карточка PC Agent подключена к Home Assistant.",
    battery: "Батарея",
    headphones: "Наушники",
  },
};

// Entity keys per domain. The frontend registry exposes the integration name
// but not the unique_id, so names and entity-id suffixes keep the mapping
// stable when users rename entities.
const REGISTRY_KEYS = {
  sensor: {
    "CPU usage": "cpu_percent",
    "Memory usage": "memory_percent",
    Uptime: "uptime_seconds",
    "Disk usage": "disk_used_percent",
    "Network received": "network_rx",
    "Network sent": "network_tx",
    Battery: "battery_percent",
    "Battery state": "battery_state",
    Volume: "volume_level",
    "Microphone level": "microphone_level",
    "Active app": "active_app",
    "Active window title": "active_window_title",
    "Audio output": "audio_output_name",
    "Network type": "network_type",
    "Wi-Fi SSID": "wifi_ssid",
  },
  binary_sensor: {
    Presence: "presence",
    Locked: "locked",
    "Display on": "display_on",
    "Battery charging": "battery_charging",
    Fullscreen: "fullscreen",
    "Microphone in use": "microphone_in_use",
    "Headphones connected": "headphones_connected",
  },
  button: {
    Lock: "lock",
    Sleep: "sleep",
    "Shut down": "shutdown",
    Restart: "restart",
    "Log out": "logout",
    "Turn off display": "monitor_off",
    "Launch RDP": "launch_rdp",
    "Launch Steam game": "launch_steam_game",
  },
  number: { Volume: "volume" },
  switch: { Mute: "mute" },
  notify: { Notification: "notify" },
  select: { "Steam game": "steam_game" },
};

const SUFFIX_KEYS = {
  sensor: {
    _cpu_usage: "cpu_percent",
    _memory_usage: "memory_percent",
    _uptime: "uptime_seconds",
    _disk_usage: "disk_used_percent",
    _network_received: "network_rx",
    _network_sent: "network_tx",
    _battery: "battery_percent",
    _battery_state: "battery_state",
    _volume: "volume_level",
    _microphone_level: "microphone_level",
    _active_app: "active_app",
    _active_window_title: "active_window_title",
    _audio_output: "audio_output_name",
    _network_type: "network_type",
    _wi_fi_ssid: "wifi_ssid",
  },
  binary_sensor: {
    _presence: "presence",
    _locked: "locked",
    _display_on: "display_on",
    _battery_charging: "battery_charging",
    _fullscreen: "fullscreen",
    _microphone_in_use: "microphone_in_use",
    _headphones_connected: "headphones_connected",
  },
  button: {
    _lock: "lock",
    _sleep: "sleep",
    _turn_off_display: "monitor_off",
  },
  number: { _volume: "volume" },
  switch: { _mute: "mute" },
  notify: { _notification: "notify" },
  select: { _steam_game: "steam_game" },
};

function humanBytes(value) {
  const number = Number(value);
  if (!Number.isFinite(number) || number <= 0) return "0 B/s";
  const units = ["B/s", "KB/s", "MB/s", "GB/s"];
  let scaled = number;
  let unit = 0;
  while (scaled >= 1024 && unit < units.length - 1) {
    scaled /= 1024;
    unit += 1;
  }
  const digits = scaled >= 100 ? 0 : scaled >= 10 ? 1 : 2;
  return `${scaled.toFixed(digits)} ${units[unit]}`;
}

function humanUptime(seconds, t) {
  const total = Number(seconds);
  if (!Number.isFinite(total) || total <= 0) return "—";
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  if (days > 0) return `${days}${t.uptime_days} ${hours}${t.uptime_hours}`;
  if (hours > 0) return `${hours}${t.uptime_hours} ${minutes}${t.uptime_minutes}`;
  return `${minutes}${t.uptime_minutes}`;
}

function clampPercent(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return 0;
  return Math.max(0, Math.min(100, number));
}

class PCAgentCard extends HTMLElement {
  static getStubConfig(hass) {
    const device = firstPCAgentDevice(hass);
    return { device_id: device ? device.id : "", show_actions: true, show_window: true };
  }

  static getConfigElement() {
    return document.createElement(`${CARD_TYPE}-editor`);
  }

  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this._config = {};
    this._hass = null;
    this._frame = 0;
    this._dragging = false;
    this._volumeDraft = null;
  }

  setConfig(config) {
    if (!config || typeof config !== "object") {
      throw new Error("Invalid configuration");
    }
    this._config = {
      device_id: config.device_id || "",
      title: config.title || "",
      show_actions: config.show_actions !== false,
      show_window: config.show_window !== false,
      compact: config.compact === true,
    };
    this._render();
  }

  set hass(hass) {
    this._hass = hass;
    if (this._dragging || this._frame) return;
    this._frame = requestAnimationFrame(() => {
      this._frame = 0;
      this._render();
    });
  }

  get hass() {
    return this._hass;
  }

  getCardSize() {
    return this._config.compact ? 3 : 6;
  }

  _t(key) {
    const language = (this._hass && this._hass.language) || "en";
    const table = TRANSLATIONS[language] || TRANSLATIONS.en;
    return table[key] || TRANSLATIONS.en[key] || key;
  }

  _device() {
    const hass = this._hass;
    if (!hass || !hass.devices) return null;
    if (this._config.device_id) {
      return hass.devices[this._config.device_id] || null;
    }
    return firstPCAgentDevice(hass);
  }

  _entities(device) {
    const hass = this._hass;
    const result = {};

    if (hass && hass.entities && device) {
      for (const entry of Object.values(hass.entities)) {
        if (entry.device_id !== device.id || !entry.entity_id) continue;
        const domain = entry.entity_id.split(".", 1)[0];
        const byName = (REGISTRY_KEYS[domain] || {})[entry.name || ""];
        if (byName) {
          result[byName] = entry.entity_id;
          continue;
        }
        const suffixes = SUFFIX_KEYS[domain] || {};
        for (const [suffix, key] of Object.entries(suffixes)) {
          if (entry.entity_id.endsWith(suffix)) {
            result[key] = entry.entity_id;
            break;
          }
        }
      }
      return result;
    }

    // Fallback for older registries: match the friendly-name suffix.
    for (const [entityId, state] of Object.entries((hass && hass.states) || {})) {
      const name = (state.attributes && state.attributes.friendly_name) || "";
      if (!name.toLowerCase().includes(((device && device.name) || "").toLowerCase())) {
        continue;
      }
      result[entityId.split(".").pop()] = entityId;
    }
    return result;
  }

  _state(entityId) {
    if (!entityId || !this._hass) return undefined;
    return this._hass.states[entityId];
  }

  _value(entityId, fallback = "—") {
    const state = this._state(entityId);
    if (!state || state.state === "unavailable" || state.state === "unknown") {
      return fallback;
    }
    return state.state;
  }

  _call(domain, service, data) {
    if (!this._hass) return;
    this._hass.callService(domain, service, data);
  }

  _press(entityId) {
    if (entityId) this._call("button", "press", { entity_id: entityId });
  }

  _toggleMute(entityId) {
    if (entityId) this._call("switch", "toggle", { entity_id: entityId });
  }

  _setVolume(entityId, value) {
    if (entityId) this._call("number", "set_value", { entity_id: entityId, value });
  }

  _notify(entityId) {
    if (!entityId) return;
    this._call("notify", "send_message", {
      entity_id: entityId,
      title: "PC Agent",
      message: this._t("test_message"),
    });
  }

  _render() {
    const hass = this._hass;
    const root = this.shadowRoot;
    const device = this._device();

    if (!root) return;
    if (!hass) {
      root.innerHTML = `<ha-card><div class="empty">…</div></ha-card>`;
      return;
    }
    if (!device) {
      root.innerHTML = `<style>${this._styles()}</style><ha-card><div class="empty">${this._t("no_device")}</div></ha-card>`;
      return;
    }

    const entities = this._entities(device);
    const t = (key) => this._t(key);
    const prefix = this._config.title || device.name_by_user || device.name || "PC";
    const online = this._online(entities);
    const cpu = clampPercent(this._value(entities.cpu_percent, 0));
    const memory = clampPercent(this._value(entities.memory_percent, 0));
    const disk = clampPercent(this._value(entities.disk_used_percent, 0));
    const volumeEntity = entities.volume || entities.volume_level;
    const volume = this._volumeDraft ?? Number(this._value(volumeEntity, 0));
    const muted = this._value(entities.mute, "off") === "on";
    const networkType = this._value(entities.network_type, "");
    const ssid = this._value(entities.wifi_ssid, "");
    const subtitle = [device.model, networkType, ssid].filter(Boolean).join(" · ");
    const windowTitle = this._value(entities.active_window_title, "");
    const activeApp = this._value(entities.active_app, "");
    const battery = this._value(entities.battery_percent, "");
    const headphones = this._value(entities.headphones_connected, "off") === "on";

    const actions = this._config.show_actions
      ? `<div class="actions">
          ${this._button(entities.lock, "lock", "🔒")}
          ${this._button(entities.sleep, "sleep", "🌙")}
          ${this._button(entities.monitor_off, "display_off", "🖥")}
          <button class="action" data-notify="${entities.notify || ""}" ${entities.notify ? "" : "disabled"}>🔔 <span>${t("notify")}</span></button>
        </div>`
      : "";

    const windowBlock =
      this._config.show_window && (activeApp || windowTitle)
        ? `<div class="window">
            <div class="window-app">${escapeHTML(activeApp || "—")}${headphones ? " 🎧" : ""}</div>
            <div class="window-title" title="${escapeHTML(windowTitle)}">${escapeHTML(windowTitle || "")}</div>
          </div>`
        : "";

    const metrics = this._config.compact
      ? ""
      : `<div class="metrics">
          <div class="metric"><span class="metric-label">${t("received")}</span><span class="metric-value">${humanBytes(this._value(entities.network_rx, 0))}</span></div>
          <div class="metric"><span class="metric-label">${t("sent")}</span><span class="metric-value">${humanBytes(this._value(entities.network_tx, 0))}</span></div>
          <div class="metric"><span class="metric-label">${t("uptime")}</span><span class="metric-value">${humanUptime(this._value(entities.uptime_seconds, 0), TRANSLATIONS[(hass.language || "en")] || TRANSLATIONS.en)}</span></div>
          ${battery ? `<div class="metric"><span class="metric-label">${t("battery")}</span><span class="metric-value">${escapeHTML(String(Math.round(Number(battery))))}%</span></div>` : ""}
        </div>`;

    const volumeBlock = this._config.compact
      ? ""
      : `<div class="volume-row">
          <span class="volume-icon">${muted ? "🔇" : "🔊"}</span>
          <input class="volume" type="range" min="0" max="100" step="1" value="${Number.isFinite(volume) ? volume : 0}" data-volume="${volumeEntity || ""}" ${volumeEntity ? "" : "disabled"} />
          <span class="volume-value">${muted ? t("muted") : `${Math.round(Number(volume) || 0)}%`}</span>
          <button class="mute ${muted ? "on" : ""}" data-mute="${entities.mute || ""}" ${entities.mute ? "" : "disabled"}>${t("mute")}</button>
        </div>`;

    root.innerHTML = `
      <style>${this._styles()}</style>
      <ha-card>
        <div class="header">
          <div class="identity">
            <div class="name">${escapeHTML(prefix)}</div>
            <div class="subtitle">${escapeHTML(subtitle)}</div>
          </div>
          <div class="status ${online ? "is-online" : "is-offline"}">
            <span class="dot"></span><span>${online ? t("online") : t("offline")}</span>
          </div>
        </div>
        <div class="gauges">
          ${this._gauge("cpu", t("cpu"), cpu, "var(--primary-color)")}
          ${this._gauge("memory", t("memory"), memory, "var(--accent-color, #6f9bff)")}
          ${this._gauge("disk", t("disk"), disk, "var(--info-color, #4fb0c6)")}
        </div>
        ${metrics}
        ${windowBlock}
        ${actions}
        ${volumeBlock}
      </ha-card>`;

    this._bind(entities);
  }

  _online(entities) {
    const samples = [
      entities.cpu_percent,
      entities.memory_percent,
      entities.uptime_seconds,
      entities.network_rx,
    ];
    for (const entityId of samples) {
      const state = this._state(entityId);
      if (state && state.state !== "unavailable" && state.state !== "unknown") {
        return true;
      }
    }
    return false;
  }

  _gauge(kind, label, value, color) {
    const circumference = 2 * Math.PI * 34;
    const offset = circumference * (1 - value / 100);
    return `<div class="gauge ${kind}">
      <svg viewBox="0 0 80 80" role="img" aria-label="${escapeHTML(label)} ${value}%">
        <circle class="track" cx="40" cy="40" r="34"></circle>
        <circle class="value" cx="40" cy="40" r="34"
          stroke="${color}"
          stroke-dasharray="${circumference.toFixed(1)}"
          stroke-dashoffset="${offset.toFixed(1)}"></circle>
      </svg>
      <div class="gauge-center"><span class="gauge-number">${Math.round(value)}</span><span class="gauge-unit">%</span></div>
      <div class="gauge-label">${escapeHTML(label)}</div>
    </div>`;
  }

  _button(entityId, key, icon) {
    return `<button class="action" data-press="${entityId || ""}" ${entityId ? "" : "disabled"}>${icon} <span>${this._t(key)}</span></button>`;
  }

  _bind(entities) {
    const root = this.shadowRoot;
    if (!root) return;

    for (const button of root.querySelectorAll("button[data-press]")) {
      button.addEventListener("click", () => this._press(button.dataset.press));
    }
    for (const button of root.querySelectorAll("button[data-notify]")) {
      button.addEventListener("click", () => this._notify(button.dataset.notify));
    }
    const mute = root.querySelector("button[data-mute]");
    if (mute) mute.addEventListener("click", () => this._toggleMute(mute.dataset.mute));

    const volume = root.querySelector("input[data-volume]");
    if (volume) {
      volume.addEventListener("input", () => {
        this._dragging = true;
        this._volumeDraft = Number(volume.value);
        const label = root.querySelector(".volume-value");
        if (label) label.textContent = `${Math.round(Number(volume.value))}%`;
      });
      volume.addEventListener("change", () => {
        const value = Number(volume.value);
        this._dragging = false;
        this._volumeDraft = null;
        this._setVolume(volume.dataset.volume, value);
        requestAnimationFrame(() => this._render());
      });
    }
  }

  _styles() {
    return `
      :host { display: block; }
      ha-card {
        padding: 16px 18px 18px;
        border-radius: var(--ha-card-border-radius, 16px);
        background: var(--ha-card-background, var(--card-background-color));
        color: var(--primary-text-color);
        font-family: var(--paper-font-body1_-_font-family, inherit);
      }
      .header { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
      .name { font-size: 1.2rem; font-weight: 600; letter-spacing: -0.01em; }
      .subtitle { margin-top: 2px; font-size: 0.8rem; color: var(--secondary-text-color); }
      .status { display: inline-flex; align-items: center; gap: 6px; font-size: 0.78rem; color: var(--secondary-text-color); white-space: nowrap; }
      .status .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--disabled-text-color, #9aa0a6); }
      .status.is-online .dot { background: var(--success-color, #43a047); box-shadow: 0 0 0 4px color-mix(in srgb, var(--success-color, #43a047) 18%, transparent); }
      .status.is-offline .dot { background: var(--error-color, #e53935); }
      .gauges { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin-top: 16px; }
      .gauge { position: relative; display: flex; flex-direction: column; align-items: center; }
      .gauge svg { width: 100%; max-width: 96px; height: auto; transform: rotate(-90deg); }
      .gauge circle { fill: none; stroke-width: 7; stroke-linecap: round; }
      .gauge .track { stroke: var(--divider-color, rgba(127,127,127,.18)); }
      .gauge .value { transition: stroke-dashoffset .45s ease; }
      .gauge-center { position: absolute; top: 0; left: 0; right: 0; max-width: 96px; margin: 0 auto; aspect-ratio: 1; display: flex; align-items: center; justify-content: center; gap: 1px; }
      .gauge-number { font-size: 1.35rem; font-weight: 600; }
      .gauge-unit { font-size: .7rem; color: var(--secondary-text-color); align-self: flex-end; margin-bottom: 30%; }
      .gauge-label { margin-top: 2px; font-size: .76rem; color: var(--secondary-text-color); text-align: center; }
      .metrics { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; margin-top: 16px; padding: 12px 0; border-top: 1px solid var(--divider-color, rgba(127,127,127,.18)); border-bottom: 1px solid var(--divider-color, rgba(127,127,127,.18)); }
      .metric { display: flex; flex-direction: column; gap: 2px; }
      .metric-label { font-size: .72rem; color: var(--secondary-text-color); text-transform: uppercase; letter-spacing: .04em; }
      .metric-value { font-size: .95rem; font-weight: 500; }
      .window { margin-top: 14px; }
      .window-app { font-size: .92rem; font-weight: 600; }
      .window-title { margin-top: 2px; font-size: .8rem; color: var(--secondary-text-color); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 16px; }
      .action, .mute { appearance: none; border: 1px solid var(--divider-color, rgba(127,127,127,.25)); background: var(--secondary-background-color, rgba(127,127,127,.08)); color: var(--primary-text-color); border-radius: 999px; padding: 8px 12px; font-size: .8rem; cursor: pointer; display: inline-flex; align-items: center; gap: 6px; }
      .action:hover:not(:disabled), .mute:hover:not(:disabled) { background: var(--primary-color); color: var(--text-primary-color, #fff); border-color: var(--primary-color); }
      .action:disabled, .mute:disabled { opacity: .45; cursor: default; }
      .volume-row { display: flex; align-items: center; gap: 10px; margin-top: 14px; }
      .volume-icon { font-size: 1rem; }
      input.volume { flex: 1; accent-color: var(--primary-color); }
      .volume-value { min-width: 52px; text-align: right; font-size: .8rem; color: var(--secondary-text-color); }
      .mute.on { background: var(--primary-color); color: var(--text-primary-color, #fff); border-color: var(--primary-color); }
      .empty { padding: 24px; color: var(--secondary-text-color); font-size: .9rem; }
      @media (max-width: 360px) {
        .gauges { gap: 2px; }
        .gauge-number { font-size: 1.1rem; }
      }`;
  }
}

function firstPCAgentDevice(hass) {
  if (!hass || !hass.devices) return null;
  for (const device of Object.values(hass.devices)) {
    if (deviceIdentifier(device)) return device;
  }
  return null;
}

function deviceIdentifier(device) {
  for (const pair of device.identifiers || []) {
    if (Array.isArray(pair) && pair[0] === DOMAIN) return pair[1];
  }
  return null;
}

function escapeHTML(value) {
  return String(value == null ? "" : value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

class PCAgentCardEditor extends HTMLElement {
  constructor() {
    super();
    this.attachShadow({ mode: "open" });
    this._config = {};
    this._hass = null;
  }

  setConfig(config) {
    this._config = { ...config };
    this._render();
  }

  set hass(hass) {
    this._hass = hass;
    this._render();
  }

  _devices() {
    if (!this._hass || !this._hass.devices) return [];
    return Object.values(this._hass.devices)
      .filter((device) => deviceIdentifier(device))
      .sort((a, b) => (a.name || "").localeCompare(b.name || ""));
  }

  _render() {
    if (!this._hass || !this.shadowRoot) return;
    const devices = this._devices();
    const selected = this._config.device_id || (devices[0] && devices[0].id) || "";
    this.shadowRoot.innerHTML = `
      <style>
        .editor { display: flex; flex-direction: column; gap: 12px; }
        label { display: flex; flex-direction: column; gap: 4px; font-size: .86rem; color: var(--primary-text-color); }
        .row { display: flex; align-items: center; gap: 8px; }
        select, input[type="text"] { padding: 8px 10px; border-radius: 8px; border: 1px solid var(--divider-color, #ccc); background: var(--card-background-color, #fff); color: var(--primary-text-color); font-size: .9rem; }
        input[type="checkbox"] { accent-color: var(--primary-color); }
        .hint { font-size: .78rem; color: var(--secondary-text-color); }
      </style>
      <div class="editor">
        <label>Device
          <select id="device">
            ${devices
              .map(
                (device) =>
                  `<option value="${escapeHTML(device.id)}" ${device.id === selected ? "selected" : ""}>${escapeHTML(device.name || device.id)}</option>`
              )
              .join("")}
          </select>
        </label>
        ${devices.length ? "" : `<div class="hint">Add the PC Agent integration first.</div>`}
        <label>Title
          <input id="title" type="text" value="${escapeHTML(this._config.title || "")}" placeholder="Defaults to the device name" />
        </label>
        <div class="row"><input id="actions" type="checkbox" ${this._config.show_actions !== false ? "checked" : ""}/><label for="actions">Show quick actions</label></div>
        <div class="row"><input id="window" type="checkbox" ${this._config.show_window !== false ? "checked" : ""}/><label for="window">Show active window</label></div>
        <div class="row"><input id="compact" type="checkbox" ${this._config.compact ? "checked" : ""}/><label for="compact">Compact layout</label></div>
      </div>`;

    const update = () => {
      this._config = {
        ...this._config,
        device_id: this.shadowRoot.getElementById("device").value,
        title: this.shadowRoot.getElementById("title").value.trim(),
        show_actions: this.shadowRoot.getElementById("actions").checked,
        show_window: this.shadowRoot.getElementById("window").checked,
        compact: this.shadowRoot.getElementById("compact").checked,
      };
      this.dispatchEvent(
        new CustomEvent("config-changed", {
          detail: { config: this._config },
          bubbles: true,
          composed: true,
        })
      );
    };

    for (const element of this.shadowRoot.querySelectorAll("select, input")) {
      element.addEventListener("change", update);
    }
  }
}

if (!customElements.get(CARD_TYPE)) {
  customElements.define(CARD_TYPE, PCAgentCard);
}
if (!customElements.get(`${CARD_TYPE}-editor`)) {
  customElements.define(`${CARD_TYPE}-editor`, PCAgentCardEditor);
}

window.customCards = window.customCards || [];
if (!window.customCards.some((card) => card.type === CARD_TYPE)) {
  window.customCards.push({
    type: CARD_TYPE,
    name: CARD_NAME,
    description: "Live status and quick actions for a PC running PC Agent.",
    preview: true,
    documentationURL: "https://github.com/gravity-ds/hass-pc-service",
  });
}

// The visual editor is exposed through PCAgentCard.getConfigElement().
