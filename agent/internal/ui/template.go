package ui

import "html/template"

var pageTemplate = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark">
<meta name="theme-color" content="#0d0f14">
<link rel="icon" type="image/png" sizes="180x180" href="/favicon.png">
<link rel="apple-touch-icon" href="/favicon.png">
<title>{{.T.settings}} · PC Agent</title>
<style>
  :root {
    color-scheme: dark;
    --bg: #0d0f14;
    --sidebar: #12151b;
    --panel: #171a21;
    --panel-2: #1b1f27;
    --border: #272c36;
    --border-soft: #20252e;
    --text: #f2f4f7;
    --muted: #8c93a0;
    --muted-2: #6f7683;
    --accent: #5b73ff;
    --accent-soft: rgba(91, 115, 255, 0.14);
    --accent-line: #6b80ff;
    --danger: #ff6b72;
    --danger-soft: rgba(255, 107, 114, 0.1);
    --success: #3ddc97;
    --radius: 14px;
    --control-height: 44px;
    --font: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, Helvetica, Arial, sans-serif;
  }
  * { box-sizing: border-box; }
  html, body { margin: 0; min-height: 100%; background: var(--bg); color: var(--text); font-family: var(--font); }
  html { font-size: 16px; }
  body { min-height: 100dvh; font-size: 1rem; line-height: 1.5; -webkit-font-smoothing: antialiased; text-rendering: optimizeLegibility; }
  a { color: inherit; text-decoration: none; }
  button, input, textarea { font: inherit; }
  button { cursor: pointer; }
  .app { display: flex; min-height: 100dvh; width: 100%; }
  .sidebar {
    width: 300px; flex: 0 0 300px; height: 100dvh; position: sticky; top: 0;
    background: var(--sidebar); border-right: 1px solid var(--border-soft);
    display: flex; flex-direction: column; padding: 24px 20px 18px;
  }
  .brand { display: flex; align-items: center; gap: 14px; padding: 0 4px 20px; }
  .brand-icon {
    width: 46px; height: 46px; border-radius: 13px; display: grid; place-items: center;
    border: 1px solid var(--border); background: #191c24; color: var(--text); flex: none;
  }
  .brand h1 { font-size: 26px; line-height: 1.1; margin: 0; letter-spacing: -0.02em; }
  .brand p { margin: 5px 0 0; color: var(--muted); font-size: 13px; }
  .search { position: relative; margin: 0 2px 22px; }
  .search svg { position: absolute; left: 14px; top: 14px; color: var(--muted-2); pointer-events: none; }
  .search input {
    width: 100%; height: var(--control-height); border-radius: 10px; border: 1px solid var(--border);
    background: #0f1218; color: var(--text); padding: 0 14px 0 40px; outline: none; font-size: 15px;
  }
  .search input:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
  .search input[type=search] { height: var(--control-height); padding: 10px 14px 10px 40px; line-height: 22px; }
  .nav { overflow-y: auto; flex: 1; padding: 0 2px 8px; }
  .nav-group { margin-bottom: 22px; }
  .nav-label {
    font-size: 11px; letter-spacing: 0.12em; text-transform: uppercase;
    color: var(--muted-2); font-weight: 650; padding: 0 12px; margin-bottom: 8px;
  }
  .nav-item {
    display: flex; align-items: center; gap: 13px; min-height: 44px; padding: 0 12px;
    border-radius: 9px; color: #b7bdc8; font-size: 15px; font-weight: 500;
    margin: 2px 0; transition: background 120ms ease, color 120ms ease;
  }
  .nav-item svg { width: 20px; height: 20px; color: var(--muted); flex: none; }
  .nav-item:hover { background: #1a1e26; color: var(--text); }
  .nav-item.active { background: var(--accent-soft); color: #a9b7ff; }
  .nav-item.active svg { color: #93a5ff; }
  .nav-empty { display: none; color: var(--muted); padding: 8px 12px; font-size: 13px; }
  .mobile-sections { display: none; width: 100%; height: var(--control-height); border: 1px solid var(--border); background: #0f1218; color: var(--text); border-radius: 10px; padding: 0 12px; margin-bottom: 12px; font-size: 15px; }
  .sidebar-footer { border-top: 1px solid var(--border-soft); padding: 16px 10px 2px; color: var(--muted-2); font-size: 12px; display: flex; justify-content: space-between; align-items: center; gap: 8px; }
  .main { flex: 1; min-width: 0; height: 100dvh; overflow-y: auto; }
  .content { width: 100%; margin: 0 auto; padding: 42px clamp(28px, 3.5vw, 64px) 80px; }
  .section[hidden] { display: none; }
  .section-head { margin-bottom: 26px; }
  .section-head h2 { margin: 0; font-size: 28px; letter-spacing: -0.02em; font-weight: 680; }
  .section-head p { margin: 8px 0 0; color: var(--muted); font-size: 15px; }
  .panel {
    background: var(--panel); border: 1px solid var(--border); border-radius: var(--radius);
    padding: 24px; margin-bottom: 18px;
  }
  .panel h3 { margin: 0; font-size: 18px; font-weight: 650; letter-spacing: -0.01em; }
  .panel .panel-desc { color: var(--muted); font-size: 15px; margin: 8px 0 20px; max-width: 760px; }
  .panel > form { max-width: 760px; }
  .stat-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 12px; margin-bottom: 18px; }
  .stat { background: var(--panel); border: 1px solid var(--border); border-radius: 12px; padding: 16px 18px; min-width: 0; }
  .stat-label { color: var(--muted); font-size: 13px; font-weight: 550; }
  .stat-value { font-size: 24px; font-weight: 650; margin-top: 6px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .stat-value.small { font-size: 16px; }
  .theme-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; max-width: 900px; }
  .theme-form { margin: 0; }
  .theme-card {
    width: 100%; border: 1px solid var(--border); background: var(--panel-2); border-radius: 12px;
    padding: 0; overflow: hidden; text-align: left; color: var(--text); display: block;
  }
  .theme-card:hover { border-color: #3a4050; }
  .theme-card.selected { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .preview {
    height: 124px; background: #20242d; display: flex; align-items: center; justify-content: center;
    border-bottom: 1px solid var(--border-soft);
  }
  .preview-window { width: 148px; height: 90px; border-radius: 7px; background: #f4f5f8; box-shadow: 0 10px 24px rgba(0,0,0,.22); overflow: hidden; }
  .preview-top { height: 17px; background: #e5e8ef; display: flex; align-items: center; gap: 4px; padding: 0 7px; }
  .preview-dot { width: 4px; height: 4px; border-radius: 50%; background: #b8bfcd; }
  .preview-dot.blue { background: #5b73ff; margin-left: auto; }
  .preview-body { display: flex; gap: 6px; padding: 8px; }
  .preview-side { width: 28px; display: grid; gap: 4px; align-content: start; }
  .preview-line { height: 5px; border-radius: 2px; background: #d5d9e3; }
  .preview-main { flex: 1; height: 43px; border-radius: 4px; border: 1px solid #dce0e8; background: #fff; }
  .theme-caption { display: flex; align-items: center; gap: 11px; padding: 16px 18px; font-size: 15px; font-weight: 550; }
  .radio { width: 17px; height: 17px; border-radius: 50%; border: 1.5px solid #596170; display: grid; place-items: center; flex: none; }
  .theme-card.selected .radio { border-color: var(--accent); }
  .theme-card.selected .radio::after { content: ""; width: 9px; height: 9px; border-radius: 50%; background: var(--accent); }
  .kv { display: grid; grid-template-columns: 180px minmax(0, 1fr); gap: 0; border-top: 1px solid var(--border-soft); }
  .kv > div { padding: 13px 0; border-bottom: 1px solid var(--border-soft); min-width: 0; }
  .kv .k { color: var(--muted); font-size: 14px; }
  .kv .v { color: var(--text); font-size: 14px; overflow-wrap: anywhere; }
  code { font-family: "SFMono-Regular", ui-monospace, monospace; font-size: 13px; background: #0f1218; border: 1px solid var(--border-soft); border-radius: 6px; padding: 3px 7px; }
  .row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
  .muted { color: var(--muted); }
  .small { font-size: 13px; }
  .form-row { display: grid; gap: 14px; }
  .form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; }
  label.field { display: grid; gap: 8px; color: #c7ccd5; font-size: 14px; font-weight: 520; }
  input[type=text], input[type=search], textarea {
    width: 100%; min-height: var(--control-height); border: 1px solid var(--border); background: #0f1218; color: var(--text);
    border-radius: 9px; padding: 11px 14px; outline: none; font-size: 15px;
  }
  input[type=text]:focus, textarea:focus { border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
  textarea { min-height: 120px; resize: vertical; }
  .checks { display: grid; gap: 12px; max-width: 760px; }
  .check { display: flex; align-items: center; gap: 11px; color: #c7ccd5; font-size: 14px; }
  .check input { width: 17px; height: 17px; accent-color: var(--accent); }
  .btn {
    display: inline-flex; align-items: center; justify-content: center; gap: 7px;
    height: var(--control-height); border: 1px solid transparent; border-radius: 9px; padding: 0 18px;
    font-size: 14px; font-weight: 600; white-space: nowrap;
  }
  .btn.primary { background: var(--accent); color: #fff; }
  .btn.primary:hover { background: #6a80ff; }
  .btn.secondary { background: #1a1e26; border-color: var(--border); color: var(--text); }
  .btn.secondary:hover { border-color: #3a4050; }
  .btn.danger { background: transparent; border-color: rgba(255,107,114,.4); color: var(--danger); }
  .btn.danger:hover { background: var(--danger-soft); }
  .btn.small { height: 34px; padding: 0 12px; font-size: 13px; }
  .actions-bar { display: flex; justify-content: flex-end; gap: 10px; margin-top: 18px; }
  .table { width: 100%; border-collapse: collapse; }
  .table th { text-align: left; color: var(--muted); font-size: 12px; font-weight: 550; padding: 0 0 10px; }
  .table td { padding: 13px 0; border-top: 1px solid var(--border-soft); vertical-align: middle; font-size: 14px; }
  .table td.actions { text-align: right; }
  .app-name { display: block; font-weight: 560; color: var(--text); font-size: 14px; }
  .app-id { display: block; color: var(--muted); font-size: 12px; margin-top: 3px; }
  .app-command { margin: 0; color: #b8c0cc; font-family: "SFMono-Regular", ui-monospace, monospace; font-size: 12px; line-height: 1.55; white-space: pre-wrap; overflow-wrap: anywhere; }
  .app-row { display: flex; align-items: center; gap: 12px; min-width: 0; }
  .app-icon { width: 34px; height: 34px; border-radius: 9px; border: 1px solid var(--border); background: #20242d; display: grid; place-items: center; color: #aeb6c4; flex: none; }
  .code-box { display: flex; align-items: center; gap: 14px; margin: 16px 0 6px; }
  .big-code { font-size: 36px; letter-spacing: 0.18em; font-weight: 700; color: #dfe5ff; font-family: "SFMono-Regular", ui-monospace, monospace; }
  .empty { color: var(--muted); font-size: 14px; }
  .notice { border: 1px solid rgba(255,107,114,.35); background: var(--danger-soft); color: #ffb7bb; border-radius: 9px; padding: 12px 14px; font-size: 13px; }
  .security-list { display: grid; gap: 14px; margin-top: 4px; }
  .security-item { display: flex; gap: 12px; color: #b7bdc8; font-size: 14px; line-height: 1.5; }
  .security-item svg { color: var(--muted); flex: none; margin-top: 1px; }
  .search-empty { display: none; }
  @media (max-width: 1200px) {
    .stat-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .content { padding: 36px 32px 64px; }
  }
  @media (max-width: 820px) {
    .app { display: block; }
    .sidebar { width: 100%; height: auto; position: relative; padding: 16px 16px 12px; border-right: 0; border-bottom: 1px solid var(--border-soft); }
    .brand { padding-bottom: 14px; }
    .search { display: none; }
    .nav { display: none; }
    .mobile-sections { display: block; }
    .sidebar-footer { display: none; }
    .main { height: auto; overflow: visible; }
    .content { padding: 28px 18px 52px; }
    .form-grid, .theme-grid { grid-template-columns: 1fr; }
    .stat-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .kv { grid-template-columns: 130px minmax(0, 1fr); }
    .panel { padding: 20px; }
  }
</style>
</head>
<body>
<div class="app">
  <aside class="sidebar">
    <div class="brand">
      <span class="brand-icon">
        <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06A1.7 1.7 0 0 0 15 19.4a1.7 1.7 0 0 0-1 .6 1.7 1.7 0 0 0-.4 1.1V21a2 2 0 1 1-4 0v-.09A1.7 1.7 0 0 0 8.6 19.4a1.7 1.7 0 0 0-1.88.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-.6-1 1.7 1.7 0 0 0-1.1-.4H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.6 8.6a1.7 1.7 0 0 0-.34-1.88l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.7 1.7 0 0 0 9 4.6a1.7 1.7 0 0 0 1-.6 1.7 1.7 0 0 0 .4-1.1V3a2 2 0 1 1 4 0v.09A1.7 1.7 0 0 0 15.4 4.6a1.7 1.7 0 0 0 1.88-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.7 1.7 0 0 0 19.4 9c.1.4.3.7.6 1 .3.25.7.4 1.1.4H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51.6z"></path></svg>
      </span>
      <div><h1>{{.T.settings}}</h1><p>{{.T.subtitle}}</p></div>
    </div>
    <div class="search">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="11" cy="11" r="7"></circle><path d="m20 20-3.5-3.5"></path></svg>
      <input id="settings-search" type="search" autocomplete="off" placeholder="{{.T.search_settings}}">
    </div>
    <select id="mobile-sections" class="mobile-sections" aria-label="{{.T.settings}}">
      <option value="general">{{.T.nav_general}}</option>
      <option value="sensors">{{.T.nav_sensors}}</option>
      <option value="applications">{{.T.nav_applications}}</option>
      <option value="remote">{{.T.nav_remote}}</option>
      <option value="actions">{{.T.nav_actions}}</option>
      <option value="connection">{{.T.nav_connection}}</option>
      <option value="security">{{.T.nav_security}}</option>
    </select>
    <nav class="nav" id="settings-nav">
      <div class="nav-group" data-group="profile">
        <div class="nav-label">{{.T.group_profile}}</div>
        <a class="nav-item active" href="#general" data-nav="general">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"></circle><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06A1.7 1.7 0 0 0 15 19.4a1.7 1.7 0 0 0-1 .6 1.7 1.7 0 0 0-.4 1.1V21a2 2 0 1 1-4 0v-.09A1.7 1.7 0 0 0 8.6 19.4a1.7 1.7 0 0 0-1.88.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-.6-1 1.7 1.7 0 0 0-1.1-.4H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.6 8.6a1.7 1.7 0 0 0-.34-1.88l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.7 1.7 0 0 0 9 4.6a1.7 1.7 0 0 0 1-.6 1.7 1.7 0 0 0 .4-1.1V3a2 2 0 1 1 4 0v.09A1.7 1.7 0 0 0 15.4 4.6a1.7 1.7 0 0 0 1.88-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.7 1.7 0 0 0 19.4 9c.1.4.3.7.6 1 .3.25.7.4 1.1.4H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51.6z"></path></svg>
          {{.T.nav_general}}
        </a>
      </div>
      <div class="nav-group" data-group="preferences">
        <div class="nav-label">{{.T.group_preferences}}</div>
        <a class="nav-item" href="#sensors" data-nav="sensors">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 14a8 8 0 0 1 16 0"></path><path d="M12 14v6"></path><path d="M8 18h8"></path><path d="M12 4v3"></path><path d="M5.6 7.6 7.5 9.5"></path><path d="M18.4 7.6 16.5 9.5"></path></svg>
          {{.T.nav_sensors}}
        </a>
        <a class="nav-item" href="#applications" data-nav="applications">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1.5"></rect><rect x="14" y="3" width="7" height="7" rx="1.5"></rect><rect x="3" y="14" width="7" height="7" rx="1.5"></rect><rect x="14" y="14" width="7" height="7" rx="1.5"></rect></svg>
          {{.T.nav_applications}}
        </a>
        <a class="nav-item" href="#media" data-nav="media">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle></svg>
          {{.T.nav_media}}
        </a>
        <a class="nav-item" href="#remote" data-nav="remote">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="13" rx="2"></rect><path d="M8 21h8"></path><path d="M12 17v4"></path></svg>
          {{.T.nav_remote}}
        </a>
        <a class="nav-item" href="#actions" data-nav="actions">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path><path d="m9 12 2 2 4-4"></path></svg>
          {{.T.nav_actions}}
        </a>
      </div>
      <div class="nav-group" data-group="ha">
        <div class="nav-label">{{.T.group_home_assistant}}</div>
        <a class="nav-item" href="#connection" data-nav="connection">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l1.92-1.92a5 5 0 0 0-7.07-7.07L11 6"></path><path d="M14 11a5 5 0 0 0-7.54-.54l-1.92 1.92a5 5 0 0 0 7.07 7.07L13 18"></path></svg>
          {{.T.nav_connection}}
        </a>
      </div>
      <div class="nav-group" data-group="security">
        <div class="nav-label">{{.T.group_security}}</div>
        <a class="nav-item" href="#security" data-nav="security">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="10" width="16" height="11" rx="2"></rect><path d="M8 10V7a4 4 0 0 1 8 0v3"></path><path d="M12 14v3"></path></svg>
          {{.T.nav_security}}
        </a>
      </div>
      <div class="nav-empty" id="nav-empty">{{.T.no_results}}</div>
    </nav>
    <div class="sidebar-footer"><span>v{{.Version}}</span><span>{{if eq .Lang "ru"}}Русский{{else}}English{{end}}</span></div>
  </aside>

  <main class="main">
    <div class="content">
      <section class="section" id="general">
        <div class="section-head"><h2>{{.T.general_title}}</h2><p>{{.T.general_desc}}</p></div>
        <div class="stat-grid">
          <div class="stat"><div class="stat-label">{{.T.cpu}}</div><div class="stat-value">{{printf "%.1f" .State.CPUPercent}}%</div></div>
          <div class="stat"><div class="stat-label">{{.T.memory}}</div><div class="stat-value">{{printf "%.1f" .State.MemoryPercent}}%</div></div>
          <div class="stat"><div class="stat-label">{{.T.uptime}}</div><div class="stat-value small">{{.Uptime}}</div></div>
          <div class="stat"><div class="stat-label">{{.T.battery}}</div><div class="stat-value small">{{.Battery}}</div></div>
          <div class="stat"><div class="stat-label">{{.T.network}}</div><div class="stat-value small">{{.Network}}</div></div>
        </div>
        <div class="panel">
          <h3>{{.T.language_title}}</h3>
          <p class="panel-desc">{{.T.language_desc}}</p>
          <div class="theme-grid">
            <form class="theme-form" method="post" action="/language">
              <input type="hidden" name="lang" value="en">
              <button class="theme-card {{if eq .Lang "en"}}selected{{end}}" type="submit">
                <span class="preview"><span class="preview-window"><span class="preview-top"><span class="preview-dot"></span><span class="preview-dot"></span><span class="preview-dot blue"></span></span><span class="preview-body"><span class="preview-side"><span class="preview-line"></span><span class="preview-line"></span><span class="preview-line"></span></span><span class="preview-main"></span></span></span></span>
                <span class="theme-caption"><span class="radio"></span>{{.T.english}}</span>
              </button>
            </form>
            <form class="theme-form" method="post" action="/language">
              <input type="hidden" name="lang" value="ru">
              <button class="theme-card {{if eq .Lang "ru"}}selected{{end}}" type="submit">
                <span class="preview"><span class="preview-window"><span class="preview-top"><span class="preview-dot"></span><span class="preview-dot"></span><span class="preview-dot blue"></span></span><span class="preview-body"><span class="preview-side"><span class="preview-line"></span><span class="preview-line"></span><span class="preview-line"></span></span><span class="preview-main"></span></span></span></span>
                <span class="theme-caption"><span class="radio"></span>{{.T.russian}}</span>
              </button>
            </form>
          </div>
        </div>
        <div class="panel">
          <h3>{{.T.device_title}}</h3>
          <div class="kv" style="margin-top:14px">
            <div class="k">{{.T.device_name}}</div><div class="v">{{.DeviceName}}</div>
            <div class="k">{{.T.device_id}}</div><div class="v row"><code id="device-id">{{.DeviceID}}</code><button class="btn secondary small" type="button" data-copy-target="device-id" data-copied="{{.T.copied}}">{{.T.copy}}</button></div>
            <div class="k">{{.T.api_port}}</div><div class="v"><code>{{.APIPort}}</code></div>
            <div class="k">{{.T.ui_port}}</div><div class="v"><code>127.0.0.1:{{.UIPort}}</code></div>
            <div class="k">{{.T.version}}</div><div class="v">{{.Version}}</div>
          </div>
        </div>
      </section>

      <section class="section" id="sensors" hidden>
        <div class="section-head"><h2>{{.T.sensors_title}}</h2><p>{{.T.sensors_desc}}</p></div>
        <div class="panel">
          <h3>{{.T.microphone_title}}</h3>
          <p class="panel-desc">{{.T.microphone_desc}}</p>
          {{if .MicrophoneSupported}}
            <form method="post" action="/microphone">
              <div class="checks">
                <label class="check"><input type="checkbox" name="enabled" {{if .MicrophoneEnabled}}checked{{end}}> {{.T.capture_microphone}}</label>
              </div>
              {{with .State.Microphone}}<div class="muted small" style="margin-top:12px">{{$.T.current_level}}: {{printf "%.0f" .LevelPercent}}% ({{printf "%.1f" .DBFS}} dBFS)</div>{{end}}
              {{if not .MicrophoneRunning}}<div class="muted small" style="margin-top:12px">{{.T.microphone_off}}</div>{{end}}
              {{if .MicrophoneError}}<div class="notice" style="margin-top:12px">{{.T.microphone_error}}: {{.MicrophoneError}}</div>{{end}}
              <div class="actions-bar"><button class="btn primary" type="submit">{{.T.save_microphone}}</button></div>
            </form>
          {{else}}
            <div class="empty">{{.T.microphone_unsupported}}</div>
          {{end}}
        </div>
        <div class="panel">
          <h3>{{.T.window_title}}</h3>
          <p class="panel-desc">{{.T.window_desc}}</p>
          <form method="post" action="/window">
            <div class="checks">
              <label class="check"><input type="checkbox" name="app" {{if .WindowAppEnabled}}checked{{end}}> {{.T.show_app}}</label>
              <label class="check"><input type="checkbox" name="title" {{if .WindowTitleEnabled}}checked{{end}}> {{.T.show_title}}</label>
            </div>
            <div class="muted small" style="margin-top:12px">{{.T.accessibility}}: {{if .AccessibilityGranted}}{{.T.accessibility_granted}}{{else}}{{.T.accessibility_not_granted}}{{end}} · {{.T.window_privacy}}</div>
            <div class="actions-bar"><button class="btn primary" type="submit">{{.T.save_window}}</button></div>
          </form>
          {{if and .WindowTitleEnabled (not .AccessibilityGranted)}}
            <form method="post" action="/window/accessibility" style="margin-top:10px">
              <button class="btn secondary" type="submit">{{.T.request_accessibility}}</button>
            </form>
          {{end}}
        </div>
      </section>

      <section class="section" id="applications" hidden>
        <div class="section-head"><h2>{{.T.applications_title}}</h2><p>{{.T.applications_desc}}</p></div>
        <div class="panel">
          <h3>{{.T.allowed_apps}}</h3>
          {{if .Applications}}
            <table class="table" style="margin-top:14px">
              <thead><tr><th>{{.T.app_name}}</th><th>{{.T.app_command}}</th><th></th></tr></thead>
              <tbody>
                {{range .Applications}}
                <tr>
                  <td><div class="app-row"><span class="app-icon"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="4" y="4" width="16" height="16" rx="3"></rect><path d="M8 9h8M8 13h5"></path></svg></span><span><span class="app-name">{{.Name}}</span><span class="app-id">{{.ID}}</span></span></div></td>
                  <td><pre class="app-command">{{.Command}}
{{.Args}}</pre></td>
                  <td class="actions"><div style="display:flex;justify-content:flex-end;gap:8px;align-items:center"><a class="btn secondary small" href="/?edit_app={{.ID}}#applications">{{$.T.edit}}</a><form method="post" action="/apps/remove" onsubmit="return confirm('{{$.T.confirm_remove}}')"><input type="hidden" name="id" value="{{.ID}}"><button class="btn danger small" type="submit">{{$.T.remove}}</button></form></div></td>
                </tr>
                {{end}}
              </tbody>
            </table>
          {{else}}
            <div class="empty" style="margin-top:12px">{{.T.no_applications}}</div>
          {{end}}
        </div>
        <div class="panel">
          {{if .EditApplication}}
          <h3>{{.T.edit_application}}</h3>
          <p class="panel-desc">{{.T.app_help_edit}}</p>
          <form method="post" action="/apps/update">
            <input type="hidden" name="id" value="{{.EditApplication.ID}}">
            <div class="form-grid">
              <label class="field">{{.T.app_name}}<input type="text" name="name" value="{{.EditApplication.Name}}" required></label>
              <label class="field">{{.T.app_command}}<input type="text" name="command" value="{{.EditApplication.Command}}" required></label>
            </div>
            <div class="form-grid" style="margin-top:12px">
              <label class="field">{{.T.app_args}}<textarea name="args">{{.EditApplication.Args}}</textarea></label>
              <label class="field">{{.T.app_icon}}<input type="text" name="icon" value="{{.EditApplication.Icon}}"></label>
            </div>
            <div class="actions-bar"><a class="btn secondary" href="/#applications">{{.T.cancel}}</a><button class="btn primary" type="submit">{{.T.save_changes}}</button></div>
          </form>
          {{else}}
          <h3>{{.T.add_application}}</h3>
          <p class="panel-desc">{{.T.app_help}}</p>
          <form method="post" action="/apps/add">
            <div class="form-grid">
              <label class="field">{{.T.app_name}}<input type="text" name="name" required></label>
              <label class="field">{{.T.app_command}}<input type="text" name="command" required></label>
            </div>
            <div class="form-grid" style="margin-top:12px">
              <label class="field">{{.T.app_args}}<textarea name="args"></textarea></label>
              <label class="field">{{.T.app_icon}}<input type="text" name="icon"></label>
            </div>
            <div class="actions-bar"><button class="btn primary" type="submit">{{.T.add_application}}</button></div>
          </form>
          {{end}}
          <div class="muted small" style="margin-top:10px">{{.T.app_reload_note}}</div>
        </div>
      </section>

      <section class="section" id="media" hidden>
        <div class="section-head"><h2>{{.T.media_title}}</h2><p>{{.T.media_desc}}</p></div>
        <div class="panel">
          <h3>{{.T.media_presets}}</h3>
          {{if .MediaPresets}}
            <table class="table" style="margin-top:14px">
              <thead><tr><th>{{.T.media_preset_name}}</th><th>{{.T.media_preset_app}}</th><th>{{.T.media_preset_content}}</th><th></th></tr></thead>
              <tbody>
                {{range .MediaPresets}}
                <tr>
                  <td><div class="app-row"><span><span class="app-name">{{.Name}}</span><span class="app-id">{{.ID}}</span></span></div></td>
                  <td>{{.App}}</td>
                  <td><pre class="app-command">{{.Content}}</pre></td>
                  <td class="actions"><form method="post" action="/media/remove" onsubmit="return confirm('{{$.T.confirm_remove}}')"><input type="hidden" name="id" value="{{.ID}}"><button class="btn danger small" type="submit">{{$.T.remove}}</button></form></td>
                </tr>
                {{end}}
              </tbody>
            </table>
          {{else}}
            <div class="empty" style="margin-top:12px">{{.T.no_media_presets}}</div>
          {{end}}
        </div>
        <div class="panel">
          <h3>{{.T.add_media_preset}}</h3>
          <p class="panel-desc">{{.T.media_help}}</p>
          <form method="post" action="/media/add">
            <div class="form-grid">
              <label class="field">{{.T.media_preset_name}}<input type="text" name="name" required></label>
              <label class="field">{{.T.media_preset_app}}<select name="app"><option value="auto">auto</option><option value="url">url</option><option value="spotify">spotify</option><option value="music">music</option><option value="yandex">yandex</option></select></label>
            </div>
            <div class="form-grid" style="margin-top:12px">
              <label class="field">{{.T.media_preset_content}}<input type="text" name="content" required></label>
            </div>
            <div class="actions-bar"><button class="btn primary" type="submit">{{.T.add_media_preset}}</button></div>
          </form>
          <div class="muted small" style="margin-top:10px">{{.T.media_reload_note}}</div>
        </div>
      </section>

      <section class="section" id="remote" hidden>
        <div class="section-head"><h2>{{.T.remote_title}}</h2><p>{{.T.remote_desc}}</p></div>
        <div class="panel">
          <h3>{{.T.rdp_profiles}}</h3>
          {{if .RDPProfiles}}
            <table class="table" style="margin-top:14px">
              <thead><tr><th>{{.T.rdp_profile_name}}</th><th>{{.T.rdp_profile_host}}</th><th></th></tr></thead>
              <tbody>
                {{range .RDPProfiles}}
                <tr>
                  <td><div class="app-row"><span class="app-icon"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="3" y="4" width="18" height="12" rx="2"></rect><path d="M8 20h8M12 16v4"></path></svg></span><span><span class="app-name">{{.Name}}</span><span class="app-id">{{.ID}}</span></span></div></td>
                  <td><pre class="app-command">{{.Host}}</pre></td>
                  <td class="actions"><div style="display:flex;justify-content:flex-end;gap:8px;align-items:center"><a class="btn secondary small" href="/?edit_rdp={{.ID}}#remote">{{$.T.edit}}</a><form method="post" action="/rdp/remove" onsubmit="return confirm('{{$.T.confirm_remove}}')"><input type="hidden" name="id" value="{{.ID}}"><button class="btn danger small" type="submit">{{$.T.remove}}</button></form></div></td>
                </tr>
                {{end}}
              </tbody>
            </table>
          {{else}}
            <div class="empty" style="margin-top:12px">{{.T.no_rdp_profiles}}</div>
          {{end}}
        </div>
        <div class="panel">
          {{if .EditRDP}}
          <h3>{{.T.edit_rdp_profile}}</h3>
          <p class="panel-desc">{{.T.rdp_help}}</p>
          <form method="post" action="/rdp/update">
            <input type="hidden" name="id" value="{{.EditRDP.ID}}">
            <div class="form-grid">
              <label class="field">{{.T.rdp_profile_name}}<input type="text" name="name" value="{{.EditRDP.Name}}" required></label>
              <label class="field">{{.T.rdp_profile_host}}<input type="text" name="host" value="{{.EditRDP.Host}}" required></label>
            </div>
            <div class="actions-bar"><a class="btn secondary" href="/#remote">{{.T.cancel}}</a><button class="btn primary" type="submit">{{.T.save_changes}}</button></div>
          </form>
          {{else}}
          <h3>{{.T.add_rdp_profile}}</h3>
          <p class="panel-desc">{{.T.rdp_help}}</p>
          <form method="post" action="/rdp/add">
            <div class="form-grid">
              <label class="field">{{.T.rdp_profile_name}}<input type="text" name="name" required></label>
              <label class="field">{{.T.rdp_profile_host}}<input type="text" name="host" required></label>
            </div>
            <div class="actions-bar"><button class="btn primary" type="submit">{{.T.add_rdp_profile}}</button></div>
          </form>
          {{end}}
          <div class="muted small" style="margin-top:10px">{{.T.rdp_reload_note}}</div>
        </div>
      </section>

      <section class="section" id="actions" hidden>
        <div class="section-head"><h2>{{.T.actions_title}}</h2><p>{{.T.actions_desc}}</p></div>
        <div class="panel">
          <p class="panel-desc" style="margin-top:0">{{.T.actions_warning}}</p>
          <form method="post" action="/actions">
            <div class="checks">
              {{range .Actions}}
              <label class="check"><input type="checkbox" name="action" value="{{.Key}}" {{if .Enabled}}checked{{end}}> {{.Label}}</label>
              {{end}}
            </div>
            <div class="actions-bar"><button class="btn primary" type="submit">{{.T.save_actions}}</button></div>
          </form>
        </div>
      </section>

      <section class="section" id="connection" hidden>
        <div class="section-head"><h2>{{.T.connection_title}}</h2><p>{{.T.connection_desc}}</p></div>
        <div class="panel">
          <h3>{{.T.pairing_title}}</h3>
          <p class="panel-desc">{{.T.pairing_desc}}</p>
          {{if .PairingActive}}
            <div class="muted small">{{.T.pairing_code}} · {{.T.pairing_expires}} {{.PairingExpires}}</div>
            <div class="code-box"><span class="big-code" id="pairing-code">{{.PairingCode}}</span><button class="btn secondary small" type="button" data-copy-target="pairing-code" data-copied="{{.T.copied}}">{{.T.copy}}</button></div>
            <form method="post" action="/pair/start"><button class="btn secondary" type="submit">{{.T.new_code}}</button></form>
          {{else}}
            <form method="post" action="/pair/start"><button class="btn primary" type="submit">{{.T.generate_code}}</button></form>
          {{end}}
        </div>
        <div class="panel">
          <h3>{{.T.paired_clients}}</h3>
          {{if .Clients}}
            <table class="table" style="margin-top:14px">
              <thead><tr><th>{{.T.client_name}}</th><th>{{.T.paired_at}}</th><th></th></tr></thead>
              <tbody>
                {{range .Clients}}
                <tr><td>{{.Name}}</td><td class="muted">{{.Created}}</td><td class="actions"><form method="post" action="/tokens/revoke" onsubmit="return confirm('{{$.T.confirm_revoke}}')"><input type="hidden" name="id" value="{{.ID}}"><button class="btn danger small" type="submit">{{$.T.revoke}}</button></form></td></tr>
                {{end}}
              </tbody>
            </table>
          {{else}}
            <div class="empty" style="margin-top:12px">{{.T.no_clients}}</div>
          {{end}}
        </div>
      </section>

      <section class="section" id="security" hidden>
        <div class="section-head"><h2>{{.T.security_title}}</h2><p>{{.T.security_desc}}</p></div>
        <div class="panel">
          <div class="security-list">
            <div class="security-item"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="4" y="10" width="16" height="11" rx="2"></rect><path d="M8 10V7a4 4 0 0 1 8 0v3"></path></svg><span>{{.T.security_local}}</span></div>
            <div class="security-item"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M12 3 4 6v6c0 5 8 9 8 9s8-4 8-9V6l-8-3z"></path></svg><span>{{.T.security_token}}</span></div>
            <div class="security-item"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg><span>{{.T.security_no_internet}}</span></div>
            <div class="security-item"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M10.3 3.7 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0z"></path><path d="M12 9v4"></path><circle cx="12" cy="17" r=".6"></circle></svg><span>{{.T.security_dangerous}}</span></div>
          </div>
        </div>
      </section>
    </div>
  </main>
</div>
<script>
(function () {
  var sections = Array.prototype.slice.call(document.querySelectorAll('.section'));
  var links = Array.prototype.slice.call(document.querySelectorAll('.nav-item'));
  var nav = document.getElementById('settings-nav');
  var empty = document.getElementById('nav-empty');
  function show(id) {
    var found = false;
    sections.forEach(function (section) {
      var active = section.id === id;
      section.hidden = !active;
      if (active) found = true;
    });
    if (!found) { id = 'general'; sections[0].hidden = false; }
    links.forEach(function (link) {
      link.classList.toggle('active', link.getAttribute('data-nav') === id);
    });
    var mobileSections = document.getElementById('mobile-sections');
    if (mobileSections) mobileSections.value = id;
    if (window.innerWidth <= 820) {
      window.requestAnimationFrame(function () {
        window.scrollTo(0, 0);
      });
    } else {
      document.querySelector('.main').scrollTop = 0;
    }
  }
  links.forEach(function (link) {
    link.addEventListener('click', function (event) {
      event.preventDefault();
      var id = link.getAttribute('data-nav');
      history.replaceState(null, '', '#' + id);
      show(id);
    });
  });
  var initial = (location.hash || '#general').slice(1);
  show(initial);
  var mobileSections = document.getElementById('mobile-sections');
  if (mobileSections) {
    mobileSections.addEventListener('change', function () {
      var id = mobileSections.value;
      history.replaceState(null, '', '#' + id);
      show(id);
    });
  }
  var search = document.getElementById('settings-search');
  if (search) {
    search.addEventListener('input', function () {
      var query = search.value.trim().toLowerCase();
      var visible = 0;
      links.forEach(function (link) {
        var match = link.textContent.trim().toLowerCase().indexOf(query) !== -1;
        link.style.display = match ? '' : 'none';
        if (match) visible++;
      });
      Array.prototype.slice.call(document.querySelectorAll('.nav-group')).forEach(function (group) {
        var hasVisible = Array.prototype.slice.call(group.querySelectorAll('.nav-item')).some(function (link) {
          return link.style.display !== 'none';
        });
        group.style.display = hasVisible ? '' : 'none';
      });
      empty.style.display = visible ? 'none' : 'block';
    });
  }
  Array.prototype.slice.call(document.querySelectorAll('[data-copy-target]')).forEach(function (button) {
    button.addEventListener('click', function () {
      var target = document.getElementById(button.getAttribute('data-copy-target'));
      if (!target) return;
      var text = target.textContent.trim();
      var done = function () {
        var old = button.textContent;
        button.textContent = button.getAttribute('data-copied') || old;
        window.setTimeout(function () { button.textContent = old; }, 1400);
      };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(done).catch(function () {});
      }
    });
  });
})();
</script>
</body>
</html>`))
