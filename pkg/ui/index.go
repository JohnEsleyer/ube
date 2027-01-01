package ui

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>Ube Lens — 0.0.1-alpha</title>
<style>
  :root {
    --bg: #0b0c12;
    --bg-elev: #11131c;
    --panel: #151824;
    --panel-hover: #1b1f2e;
    --border: #262a3d;
    --border-strong: #393f5a;
    --fg: #edf0f7;
    --muted: #8b93ad;
    --subtle: #646c87;
    --accent: #8b5cf6;
    --accent-hi: #a78bfa;
    --accent-dim: rgba(139, 92, 246, 0.14);
    --ok: #34d399;
    --ok-dim: rgba(52, 211, 153, 0.12);
    --warn: #fbbf24;
    --warn-dim: rgba(251, 191, 36, 0.12);
    --err: #fb7185;
    --err-dim: rgba(251, 113, 133, 0.12);
    --info: #38bdf8;
    --info-dim: rgba(56, 189, 248, 0.12);
    --code-bg: #090a10;
    --mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace;
    --sans: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    --radius: 10px;
  }

  * { box-sizing: border-box; }
  html, body { height: 100%; }
  body {
    margin: 0;
    font-family: var(--sans);
    background: var(--bg);
    color: var(--fg);
    display: flex;
    flex-direction: column;
    overflow: hidden;
    -webkit-font-smoothing: antialiased;
  }

  ::-webkit-scrollbar { width: 8px; height: 8px; }
  ::-webkit-scrollbar-track { background: transparent; }
  ::-webkit-scrollbar-thumb { background: #262a3d; border-radius: 4px; }
  ::-webkit-scrollbar-thumb:hover { background: #393f5a; }

  header {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--bg-elev);
    flex-shrink: 0;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
    flex-shrink: 0;
  }
  .brand svg { width: 24px; height: 28px; display: block; }
  .brand-title { font-size: 15px; font-weight: 700; letter-spacing: -0.01em; color: var(--fg); }
  .pill {
    font-family: var(--mono);
    font-size: 10.5px;
    padding: 2px 7px;
    border-radius: 999px;
    background: var(--accent-dim);
    color: var(--accent-hi);
    border: 1px solid rgba(139, 92, 246, 0.3);
  }
  .world-pill {
    font-size: 12px;
    color: var(--muted);
    display: flex;
    align-items: center;
    gap: 6px;
    padding-left: 8px;
    border-left: 1px solid var(--border);
    white-space: nowrap;
  }
  .world-pill strong { color: var(--fg); font-weight: 600; }

  .search-wrap {
    position: relative;
    flex: 1;
    max-width: 440px;
    margin-left: auto;
  }
  .search-wrap input {
    width: 100%;
    background: var(--bg);
    color: var(--fg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 7px 62px 7px 12px;
    font-size: 13px;
    outline: none;
    transition: border-color 0.15s, box-shadow 0.15s;
  }
  .search-wrap input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-dim);
  }
  .search-kbd {
    position: absolute;
    right: 8px;
    top: 50%;
    transform: translateY(-50%);
    font-family: var(--mono);
    font-size: 10px;
    color: var(--subtle);
    border: 1px solid var(--border);
    background: var(--panel);
    padding: 1px 5px;
    border-radius: 4px;
    pointer-events: none;
  }
  .search-clear {
    position: absolute;
    right: 8px;
    top: 50%;
    transform: translateY(-50%);
    background: transparent;
    border: none;
    color: var(--muted);
    font-size: 14px;
    cursor: pointer;
    display: none;
    padding: 2px 5px;
    border-radius: 4px;
  }
  .search-clear:hover { color: var(--fg); background: var(--panel-hover); }

  .header-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }

  .btn {
    background: var(--panel);
    color: var(--fg);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 6px 11px;
    font-size: 12px;
    font-weight: 500;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    transition: border-color 0.15s, background 0.15s, color 0.15s;
    white-space: nowrap;
  }
  .btn:hover:not(:disabled) { border-color: var(--accent-hi); background: var(--panel-hover); }
  .btn:disabled { opacity: 0.45; cursor: not-allowed; }
  .btn-primary {
    background: var(--accent);
    border-color: var(--accent);
    color: #fff;
  }
  .btn-primary:hover:not(:disabled) { background: #7c3aed; border-color: #7c3aed; }
  .btn-sm { padding: 3px 8px; font-size: 11.5px; border-radius: 6px; }
  .btn-ghost { background: transparent; border-color: transparent; color: var(--muted); }
  .btn-ghost:hover:not(:disabled) { background: var(--panel-hover); color: var(--fg); border-color: var(--border); }

  .layout {
    display: grid;
    grid-template-columns: 270px minmax(0, 1fr) 340px;
    flex: 1;
    min-height: 0;
  }
  .col {
    overflow-y: auto;
    overflow-x: hidden;
    padding: 16px;
    border-right: 1px solid var(--border);
    min-height: 0;
  }
  .col:last-child { border-right: none; }
  .col-center { background: var(--bg); }
  .col-side { background: var(--bg-elev); }

  .sec-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin: 0 0 10px;
  }
  .sec-title {
    font-size: 11px;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--subtle);
    margin: 0;
  }
  .sec-count {
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--muted);
    background: var(--panel);
    padding: 1px 6px;
    border-radius: 999px;
    border: 1px solid var(--border);
  }

  .card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 11px 12px;
    margin-bottom: 8px;
    transition: border-color 0.15s, background 0.15s;
  }
  .card-click { cursor: pointer; }
  .card-click:hover { border-color: var(--border-strong); background: var(--panel-hover); }
  .card.active {
    border-color: var(--accent);
    background: rgba(139, 92, 246, 0.08);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .card-title-row { display: flex; align-items: center; justify-content: space-between; gap: 6px; }
  .card-title { font-size: 13px; font-weight: 600; color: var(--fg); word-break: break-word; }
  .pkg-prefix { color: var(--subtle); font-weight: 500; }
  .muted { color: var(--muted); font-size: 12px; line-height: 1.45; }
  .mono { font-family: var(--mono); }

  .badges { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 7px; }
  .tag {
    display: inline-flex;
    align-items: center;
    font-size: 11px;
    padding: 1.5px 6.5px;
    border-radius: 6px;
    background: var(--accent-dim);
    color: var(--accent-hi);
    font-family: var(--mono);
  }
  .tag-hash {
    background: rgba(139, 92, 246, 0.08);
    color: #c4b5fd;
    border: 1px solid rgba(139, 92, 246, 0.18);
    cursor: pointer;
  }
  .tag-hash:hover, .tag-hash.active {
    background: var(--accent);
    color: #fff;
    border-color: var(--accent);
  }
  .tag-pure { background: var(--ok-dim); color: var(--ok); }
  .tag-eff { background: var(--warn-dim); color: var(--warn); }
  .tag-foreign { background: var(--warn-dim); color: var(--warn); border: 1px solid rgba(251, 191, 36, 0.3); }
  .tag-fail { background: var(--err-dim); color: var(--err); }
  .tag-info { background: var(--info-dim); color: var(--info); }
  .tag-neutral { background: rgba(255, 255, 255, 0.05); color: var(--muted); border: 1px solid var(--border); }
  .tag-link { cursor: pointer; }
  .tag-link:hover { filter: brightness(1.18); }

  .world-card {
    background: linear-gradient(145deg, rgba(139, 92, 246, 0.12), rgba(21, 24, 36, 0.9));
    border: 1px solid rgba(139, 92, 246, 0.28);
    border-radius: var(--radius);
    padding: 12px;
    margin-bottom: 16px;
  }
  .world-meta { margin-top: 8px; font-family: var(--mono); font-size: 11px; color: var(--muted); line-height: 1.6; }

  .center-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 14px;
    margin-bottom: 16px;
    border-bottom: 1px solid var(--border);
  }
  .center-header h2 {
    margin: 0;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: -0.02em;
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  .center-sub { color: var(--muted); font-size: 13px; margin: 5px 0 0; line-height: 1.45; }
  .center-meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 9px; }
  .center-tools { display: flex; flex-wrap: wrap; gap: 6px; flex-shrink: 0; }
  .file-path {
    font-family: var(--mono);
    font-size: 11px;
    color: var(--subtle);
    word-break: break-all;
  }

  .fn-block {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 14px;
    margin-bottom: 16px;
  }
  .fn-sig {
    font-family: var(--mono);
    font-size: 13px;
    line-height: 1.5;
    margin: 0;
    word-break: break-word;
  }
  .fn-intent { color: var(--muted); font-size: 12.5px; margin: 6px 0 12px; }

  .flow-bar {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    padding: 9px 10px;
    background: var(--code-bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    margin-bottom: 12px;
  }
  .flow-node {
    font-family: var(--mono);
    font-size: 11.5px;
    padding: 3px 8px;
    border-radius: 6px;
    background: var(--panel);
    border: 1px solid var(--border);
    color: var(--fg);
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    transition: border-color 0.15s, background 0.15s;
  }
  .flow-node:hover { border-color: var(--accent-hi); background: var(--panel-hover); }
  .flow-node.entry { border-color: rgba(139, 92, 246, 0.6); background: var(--accent-dim); color: var(--accent-hi); }
  .flow-node.has-fail { border-bottom: 2px solid var(--err); }
  .flow-node.has-done { border-bottom: 2px solid var(--ok); }
  .flow-arrow { color: var(--subtle); font-size: 11px; user-select: none; }

  .step-card {
    background: var(--panel);
    border: 1px solid var(--border);
    border-left: 3px solid var(--accent);
    border-radius: 8px;
    padding: 11px 12px;
    margin-bottom: 8px;
    transition: border-color 0.2s, box-shadow 0.2s;
  }
  .step-card.highlight {
    border-color: var(--accent-hi);
    box-shadow: 0 0 0 2px var(--accent-dim);
  }
  .step-card:last-child { margin-bottom: 0; }
  .step-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 8px; }
  .step-id { font-family: var(--mono); font-size: 12.5px; font-weight: 700; color: var(--accent-hi); }
  .step-summary { font-size: 13px; color: var(--fg); margin-left: 6px; }
  .step-actions { display: flex; align-items: center; gap: 5px; flex-shrink: 0; }
  .step-line { font-family: var(--mono); font-size: 10.5px; color: var(--subtle); }
  .step-ports {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    margin-top: 7px;
    font-family: var(--mono);
    font-size: 11px;
    color: var(--muted);
  }
  .port-chip {
    background: var(--code-bg);
    border: 1px solid var(--border);
    border-radius: 5px;
    padding: 1.5px 6px;
  }
  .step-detail {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 7px;
    font-size: 11.5px;
    color: var(--muted);
  }
  .edge-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-family: var(--mono);
    font-size: 11px;
    padding: 2px 7px;
    border-radius: 5px;
    background: rgba(255, 255, 255, 0.04);
    border: 1px solid var(--border);
    color: var(--fg);
  }
  .edge-chip.jump { cursor: pointer; }
  .edge-chip.jump:hover { border-color: var(--accent-hi); color: var(--accent-hi); }
  .edge-chip.done { background: var(--ok-dim); border-color: rgba(52, 211, 153, 0.28); color: var(--ok); }
  .edge-chip.fail { background: var(--err-dim); border-color: rgba(251, 113, 133, 0.28); color: var(--err); }
  .edge-chip.branch-true { border-color: rgba(52, 211, 153, 0.35); color: #86efac; }
  .edge-chip.branch-false { border-color: rgba(251, 191, 36, 0.35); color: #fcd34d; }
  .edge-chip.route { border-color: rgba(56, 189, 248, 0.35); color: #7dd3fc; }
  .repeat-line {
    font-family: var(--mono);
    font-size: 11px;
    color: #c4b5fd;
    margin-top: 6px;
    padding: 4px 8px;
    background: rgba(139, 92, 246, 0.08);
    border-radius: 5px;
  }

  .code-wrap {
    margin-top: 9px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--code-bg);
    overflow: hidden;
  }
  .code-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 5px 10px;
    border-bottom: 1px solid var(--border);
    background: rgba(255, 255, 255, 0.02);
    font-family: var(--mono);
    font-size: 10.5px;
    color: var(--subtle);
  }
  .code-scroll { overflow-x: auto; padding: 8px 0; }
  .code-line {
    display: flex;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.55;
    padding: 0 12px 0 0;
    min-width: max-content;
  }
  .code-line:hover { background: rgba(139, 92, 246, 0.06); }
  .ln {
    width: 44px;
    flex-shrink: 0;
    text-align: right;
    padding-right: 12px;
    color: #49506b;
    user-select: none;
  }
  .lc { white-space: pre; flex: 1; }

  /* Ube Syntax Highlighting Palette */
  .tok-comment { color: #636b88; font-style: italic; }
  .tok-string  { color: #86efac; }
  .tok-esc     { color: #38bdf8; }
  .tok-tag     { color: #c084fc; }
  .tok-decl    { color: #c4b5fd; font-weight: 600; }
  .tok-flow    { color: #f472b6; font-weight: 600; }
  .tok-narrative { color: #a78bfa; }
  .tok-mod     { color: #fb923c; }
  .tok-bool    { color: #fbbf24; }
  .tok-prim    { color: #38bdf8; }
  .tok-type    { color: #67e8f9; }
  .tok-fn      { color: #fde68a; }
  .tok-step    { color: #a78bfa; font-weight: 700; }
  .tok-num     { color: #fdba74; }
  .tok-op      { color: #94a3b8; }
  .tok-punct   { color: #6b7280; }

  .clause {
    font-family: var(--mono);
    font-size: 11.5px;
    padding: 5px 8px;
    border-radius: 6px;
    margin-top: 6px;
    line-height: 1.4;
    border-left: 2px solid var(--border);
    background: var(--code-bg);
  }
  .clause.req { border-left-color: var(--err); color: #fecdd3; }
  .clause.ens { border-left-color: var(--ok); color: #a7f3d0; }
  .clause-lbl { font-weight: 700; margin-right: 4px; opacity: 0.9; }

  .filter-bar { display: flex; flex-wrap: wrap; gap: 5px; margin-bottom: 12px; }
  .chip-btn {
    font-family: var(--mono);
    font-size: 11px;
    padding: 3px 9px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--panel);
    color: var(--muted);
    cursor: pointer;
  }
  .chip-btn:hover { color: var(--fg); border-color: var(--border-strong); }
  .chip-btn.active { background: var(--accent-dim); color: var(--accent-hi); border-color: rgba(139, 92, 246, 0.5); }

  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(5, 6, 10, 0.72);
    backdrop-filter: blur(3px);
    display: none;
    align-items: center;
    justify-content: center;
    padding: 20px;
    z-index: 50;
  }
  .modal-backdrop.open { display: flex; }
  .modal {
    background: var(--bg-elev);
    border: 1px solid var(--border-strong);
    border-radius: 12px;
    width: min(860px, 100%);
    max-height: 86vh;
    display: flex;
    flex-direction: column;
    box-shadow: 0 24px 60px rgba(0, 0, 0, 0.55);
  }
  .modal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 13px 16px;
    border-bottom: 1px solid var(--border);
  }
  .modal-head h3 { margin: 0; font-size: 14px; font-weight: 700; }
  .modal-body { padding: 14px 16px; overflow: auto; flex: 1; }
  .md-h { color: var(--accent-hi); font-family: var(--mono); font-size: 12.5px; font-weight: 700; margin: 12px 0 6px; }
  .md-p { color: var(--muted); font-family: var(--mono); font-size: 12px; margin: 2px 0; white-space: pre-wrap; }
  .api-row {
    display: grid;
    grid-template-columns: 54px 190px 1fr;
    gap: 10px;
    padding: 7px 10px;
    border-bottom: 1px solid var(--border);
    align-items: baseline;
    font-size: 12px;
  }
  .api-row:last-child { border-bottom: none; }
  .api-method { font-family: var(--mono); font-size: 10.5px; color: var(--ok); font-weight: 700; }
  .api-path { font-family: var(--mono); font-size: 12px; color: var(--accent-hi); text-decoration: none; }
  .api-path:hover { text-decoration: underline; }

  .toast {
    position: fixed;
    bottom: 18px;
    right: 18px;
    background: var(--panel);
    color: var(--fg);
    border: 1px solid var(--accent);
    border-radius: 8px;
    padding: 9px 14px;
    font-size: 12.5px;
    box-shadow: 0 12px 30px rgba(0, 0, 0, 0.45);
    opacity: 0;
    transform: translateY(10px);
    pointer-events: none;
    transition: opacity 0.2s, transform 0.2s;
    z-index: 80;
  }
  .toast.show { opacity: 1; transform: translateY(0); }

  .empty { padding: 28px 16px; text-align: center; color: var(--subtle); font-size: 13px; }
  .xref-box { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--border); }

  @media (max-width: 1080px) {
    .layout { grid-template-columns: 230px minmax(0, 1fr) 280px; }
  }
  @media (max-width: 820px) {
    body { overflow: auto; }
    .layout { grid-template-columns: 1fr; overflow: visible; }
    .col { border-right: none; border-bottom: 1px solid var(--border); max-height: none; }
    .world-pill { display: none; }
  }
</style>
</head>
<body>
<header>
  <div class="brand">
    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 120" fill="none" aria-hidden="true">
      <rect x="22" y="32" width="60" height="78" rx="14" fill="#7c3aed"/>
      <rect x="18" y="28" width="60" height="78" rx="14" fill="#ffffff" stroke="#18181b" stroke-width="7" stroke-linejoin="round"/>
      <rect x="24" y="44" width="48" height="54" rx="8" fill="#25064c"/>
      <rect x="24" y="12" width="48" height="16" rx="4" fill="#ffffff" stroke="#18181b" stroke-width="7"/>
      <line x1="38" y1="13" x2="38" y2="27" stroke="#18181b" stroke-width="5"/>
      <line x1="58" y1="13" x2="58" y2="27" stroke="#18181b" stroke-width="5"/>
      <rect x="28" y="24" width="40" height="6" fill="#18181b"/>
    </svg>
    <span class="brand-title">Ube Lens</span>
    <span class="pill" id="versionPill">0.0.1-alpha</span>
  </div>
  <div class="world-pill" id="worldPill" style="display:none"></div>
  <div class="search-wrap">
    <input id="search" placeholder="Search narratives, #tags, steps, units, contracts..." autocomplete="off" />
    <span class="search-kbd" id="searchKbd">/</span>
    <button class="search-clear" id="searchClear" title="Clear search (Esc)">&times;</button>
  </div>
  <div class="header-actions">
    <button class="btn" id="openApi" title="Inspect headless API endpoints">API</button>
    <button class="btn btn-primary" id="openSlice" title="Preview and copy contract-bounded AI slice">Slice for AI</button>
  </div>
</header>

<div class="layout">
  <aside class="col col-side">
    <div id="worldBox"></div>
    <div class="sec-head">
      <h2 class="sec-title">Units</h2>
      <span class="sec-count" id="unitCount">0</span>
    </div>
    <div id="unitList"></div>

    <div class="sec-head" style="margin-top:18px">
      <h2 class="sec-title">Contracts</h2>
      <span class="sec-count" id="contractCount">0</span>
    </div>
    <div id="contractList"></div>

    <div id="tagSection" style="display:none;margin-top:18px">
      <div class="sec-head">
        <h2 class="sec-title">Tags</h2>
      </div>
      <div class="badges" id="tagCloud"></div>
    </div>
  </aside>

  <main class="col col-center" id="centerPane">
    <div id="storyboard"><div class="empty">Loading project map...</div></div>
  </main>

  <aside class="col col-side">
    <div class="sec-head">
      <h2 class="sec-title">Contract Wall</h2>
    </div>
    <div id="inspector"><p class="muted">Select a unit or contract to inspect its preconditions, postconditions, capabilities, and wiring.</p></div>
  </aside>
</div>

<div class="modal-backdrop" id="sliceModal">
  <div class="modal">
    <div class="modal-head">
      <h3 id="sliceModalTitle">AI Slice</h3>
      <div style="display:flex;align-items:center;gap:8px">
        <span class="muted mono" id="sliceStats"></span>
        <button class="btn btn-primary btn-sm" id="copySliceBtn">Copy</button>
        <button class="btn btn-sm" id="closeSliceModal">Close</button>
      </div>
    </div>
    <div class="modal-body" id="sliceModalBody"></div>
  </div>
</div>

<div class="modal-backdrop" id="apiModal">
  <div class="modal">
    <div class="modal-head">
      <h3>Headless Ube Lens API</h3>
      <button class="btn btn-sm" id="closeApiModal">Close</button>
    </div>
    <div class="modal-body" id="apiModalBody"></div>
  </div>
</div>

<div class="toast" id="toast"></div>

<script>
let MAP = null;
let ACTIVE_UNIT_KEY = null;
let ACTIVE_CONTRACT_KEY = null;
let SEARCH_KIND = '';
let SEARCH_TIMER = null;
let LAST_SLICE_TEXT = '';
let ALL_TAGS = [];
let TOAST_TIMER = null;

const DECL_KW = new Set(['world','contract','unit','implements','requires','needs','use','export','struct','enum','fn','let','verify']);
const FLOW_KW = new Set(['entry','step','next','branch','route','repeat','again','finish','call','done','fail','if','else','or_else','assert']);
const NARR_KW = new Set(['summary','intent','tags','uses','pure','require','ensure']);
const MOD_KW = new Set(['mut','view','move','as']);
const BOOL_KW = new Set(['true','false','none']);
const PRIM_KW = new Set(['i8','i16','i32','i64','u8','u16','u32','u64','usize','isize','f32','f64','bool','string']);
const TWO_CHAR_OPS = new Set(['->','=>','::','==','!=','<=','>=','&&','||','+=','-=','*=','/=']);
const ONE_CHAR_OPS = new Set(['+','-','*','/','%','=','<','>','!','?']);
const PUNCT = new Set(['{','}','(',')','[',']',',','.',':',';']);

function esc(s) {
  return String(s == null ? '' : s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function unitKey(u) {
  return u.package ? u.package + '::' + u.name : u.name;
}

function contractKey(c) {
  return c.package ? c.package + '::' + c.name : c.name;
}

function findUnitByKey(key) {
  return (MAP.units || []).find(u => unitKey(u) === key) || null;
}

function findContractByKey(key) {
  return (MAP.contracts || []).find(c => contractKey(c) === key) || null;
}

function findContractByName(name) {
  const exact = (MAP.contracts || []).find(c => contractKey(c) === name);
  if (exact) return exact;
  const root = (MAP.contracts || []).find(c => !c.package && c.name === name);
  if (root) return root;
  return (MAP.contracts || []).find(c => c.name === name) || null;
}

function showToast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.classList.add('show');
  clearTimeout(TOAST_TIMER);
  TOAST_TIMER = setTimeout(() => el.classList.remove('show'), 2200);
}

async function copyText(text, label) {
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
    } else {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      document.body.removeChild(ta);
    }
    showToast(label || 'Copied to clipboard');
  } catch (err) {
    showToast('Copy failed');
  }
}

function isIdentStart(c) {
  return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c === '_';
}
function isIdentPart(c) {
  return isIdentStart(c) || (c >= '0' && c <= '9');
}
function isDigit(c) {
  return c >= '0' && c <= '9';
}

// Single-pass XSS-safe Ube syntax highlighter.
// Closes and reopens spans at newlines so split('\n') stays balanced.
function highlightUbe(src) {
  const s = String(src == null ? '' : src);
  const n = s.length;
  let i = 0;
  let out = '';
  let prevWord = '';
  let prevPunct = '';

  function emitMultiline(text, cls) {
    const parts = text.split('\n');
    for (let k = 0; k < parts.length; k++) {
      if (k > 0) out += '\n';
      if (parts[k].length > 0) out += '<span class="' + cls + '">' + esc(parts[k]) + '</span>';
    }
  }

  while (i < n) {
    const c = s[i];
    const next = i + 1 < n ? s[i + 1] : '';

    // Whitespace
    if (c === ' ' || c === '\t' || c === '\r' || c === '\n') {
      out += c;
      i++;
      continue;
    }

    // Line comment
    if (c === '/' && next === '/') {
      let j = i + 2;
      while (j < n && s[j] !== '\n') j++;
      out += '<span class="tok-comment">' + esc(s.slice(i, j)) + '</span>';
      i = j;
      continue;
    }

    // Block comment
    if (c === '/' && next === '*') {
      let j = i + 2;
      while (j + 1 < n && !(s[j] === '*' && s[j + 1] === '/')) j++;
      j = j + 1 < n ? j + 2 : n;
      emitMultiline(s.slice(i, j), 'tok-comment');
      i = j;
      continue;
    }

    // String literal
    if (c === '"') {
      out += '<span class="tok-string">&quot;</span>';
      i++;
      let buf = '';
      while (i < n && s[i] !== '"') {
        if (s[i] === '\\' && i + 1 < n) {
          if (buf) { emitMultiline(buf, 'tok-string'); buf = ''; }
          out += '<span class="tok-esc">' + esc(s[i] + s[i + 1]) + '</span>';
          i += 2;
          continue;
        }
        buf += s[i];
        i++;
      }
      if (buf) emitMultiline(buf, 'tok-string');
      if (i < n && s[i] === '"') {
        out += '<span class="tok-string">&quot;</span>';
        i++;
      }
      prevWord = '';
      prevPunct = '';
      continue;
    }

    // Narrative #tag
    if (c === '#' && isIdentStart(next)) {
      let j = i + 1;
      while (j < n && (isIdentPart(s[j]) || s[j] === '-')) j++;
      out += '<span class="tok-tag">' + esc(s.slice(i, j)) + '</span>';
      i = j;
      prevWord = '';
      prevPunct = '';
      continue;
    }

    // Numbers
    if (isDigit(c)) {
      let j = i;
      while (j < n && (isDigit(s[j]) || s[j] === '_')) j++;
      if (j + 1 < n && s[j] === '.' && isDigit(s[j + 1])) {
        j++;
        while (j < n && (isDigit(s[j]) || s[j] === '_')) j++;
      }
      out += '<span class="tok-num">' + esc(s.slice(i, j)) + '</span>';
      i = j;
      prevWord = '';
      prevPunct = '';
      continue;
    }

    // Identifiers and keywords
    if (isIdentStart(c)) {
      let j = i;
      while (j < n && isIdentPart(s[j])) j++;
      const word = s.slice(i, j);
      let k = j;
      while (k < n && (s[k] === ' ' || s[k] === '\t')) k++;
      const nextIsParen = k < n && s[k] === '(';

      let cls = '';
      if (prevWord === 'fn') {
        cls = 'tok-fn';
      } else if (prevWord === 'step' || prevWord === 'repeat') {
        cls = 'tok-step';
      } else if (prevWord === 'world' || prevWord === 'contract' || prevWord === 'unit' || prevWord === 'struct' || prevWord === 'enum') {
        cls = 'tok-type';
      } else if (DECL_KW.has(word)) {
        cls = 'tok-decl';
      } else if (FLOW_KW.has(word)) {
        cls = 'tok-flow';
      } else if (NARR_KW.has(word)) {
        cls = 'tok-narrative';
      } else if (MOD_KW.has(word)) {
        cls = 'tok-mod';
      } else if (BOOL_KW.has(word)) {
        cls = 'tok-bool';
      } else if (PRIM_KW.has(word)) {
        cls = 'tok-prim';
      } else if (word[0] >= 'A' && word[0] <= 'Z') {
        cls = 'tok-type';
      } else if (nextIsParen || prevPunct === '::') {
        cls = 'tok-fn';
      }

      if (cls) {
        out += '<span class="' + cls + '">' + esc(word) + '</span>';
      } else {
        out += esc(word);
      }
      prevWord = word;
      prevPunct = '';
      i = j;
      continue;
    }

    // Two-character operators
    const two = c + next;
    if (TWO_CHAR_OPS.has(two)) {
      out += '<span class="tok-op">' + esc(two) + '</span>';
      prevWord = '';
      prevPunct = two;
      i += 2;
      continue;
    }

    // One-character operators
    if (ONE_CHAR_OPS.has(c)) {
      out += '<span class="tok-op">' + esc(c) + '</span>';
      prevWord = '';
      prevPunct = c;
      i++;
      continue;
    }

    // Punctuation
    if (PUNCT.has(c)) {
      out += '<span class="tok-punct">' + esc(c) + '</span>';
      prevWord = '';
      prevPunct = c;
      i++;
      continue;
    }

    out += esc(c);
    i++;
  }

  return out;
}

function buildCodeBlock(code, startLine, label) {
  const wrap = document.createElement('div');
  wrap.className = 'code-wrap';

  const bar = document.createElement('div');
  bar.className = 'code-bar';
  const left = document.createElement('span');
  left.textContent = label || 'ube';
  const copyBtn = document.createElement('button');
  copyBtn.className = 'btn btn-sm btn-ghost';
  copyBtn.textContent = 'Copy';
  copyBtn.onclick = (e) => { e.stopPropagation(); copyText(code, 'Snippet copied'); };
  bar.appendChild(left);
  bar.appendChild(copyBtn);

  const scroll = document.createElement('div');
  scroll.className = 'code-scroll';
  const lines = highlightUbe(code).split('\n');
  const base = startLine && startLine > 0 ? startLine : 1;
  let html = '';
  for (let i = 0; i < lines.length; i++) {
    html += '<div class="code-line"><span class="ln">' + (base + i) + '</span><span class="lc">' + (lines[i] || ' ') + '</span></div>';
  }
  scroll.innerHTML = html;

  wrap.appendChild(bar);
  wrap.appendChild(scroll);
  return wrap;
}

function formatParams(params) {
  if (!params || !params.length) return '';
  return params.map(p => (p.loan ? p.loan + ' ' : '') + p.name + ': ' + p.type).join(', ');
}

function renderFnSignatureHTML(fn) {
  const sig = 'fn ' + fn.name + '(' + formatParams(fn.params) + ')' + (fn.return_type && fn.return_type !== 'void' ? ' -> ' + fn.return_type : '');
  return highlightUbe(sig);
}

function renderUsesBadge(uses) {
  const list = uses && uses.length ? uses : ['pure'];
  const isPure = list.every(u => u === 'pure');
  return '<span class="tag ' + (isPure ? 'tag-pure' : 'tag-eff') + '">uses ' + esc(list.join(', ')) + '</span>';
}

function buildSourceURL(params) {
  const sp = new URLSearchParams();
  Object.keys(params).forEach(k => {
    if (params[k] !== undefined && params[k] !== null && params[k] !== '') {
      sp.set(k, String(params[k]));
    }
  });
  sp.set('format', 'json');
  return '/api/source?' + sp.toString();
}

async function fetchSource(params) {
  const r = await fetch(buildSourceURL(params));
  if (!r.ok) {
    let msg = 'Failed to load source';
    try { const j = await r.json(); if (j.error) msg = j.error; } catch (_) {}
    throw new Error(msg);
  }
  return await r.json();
}

async function init() {
  const res = await fetch('/api/map');
  MAP = await res.json();
  document.getElementById('versionPill').textContent = MAP.version || '0.0.1-alpha';
  collectAllTags();
  renderWorld();
  renderSidebar();
  if (MAP.units && MAP.units.length) {
    selectUnit(unitKey(MAP.units[0]));
  } else if (MAP.contracts && MAP.contracts.length) {
    selectContract(contractKey(MAP.contracts[0]), true);
  } else {
    document.getElementById('storyboard').innerHTML = '<div class="empty">No units or contracts found.</div>';
  }
}

function collectAllTags() {
  const set = new Set();
  const add = list => (list || []).forEach(t => set.add(t));
  if (MAP.world) add(MAP.world.tags);
  (MAP.units || []).forEach(u => {
    add(u.tags);
    (u.fns || []).forEach(fn => {
      add(fn.tags);
      (fn.steps || []).forEach(st => add(st.tags));
    });
  });
  (MAP.contracts || []).forEach(c => {
    add(c.tags);
    (c.fns || []).forEach(fn => add(fn.tags));
  });
  ALL_TAGS = Array.from(set).sort();
}

function renderWorld() {
  const box = document.getElementById('worldBox');
  const wp = document.getElementById('worldPill');
  if (!MAP.world) {
    box.innerHTML = '';
    wp.style.display = 'none';
    return;
  }
  const w = MAP.world;
  wp.style.display = 'flex';
  wp.innerHTML = 'world <strong>' + esc(w.name) + '</strong>' +
    (w.entry_contract ? ' <span class="mono" style="color:var(--accent-hi)">' + esc(w.entry_contract + '::' + w.entry_fn) + '</span>' : '');

  let meta = '';
  if (w.entry_contract) {
    meta += '<div>entry: <span style="color:var(--accent-hi)">' + esc(w.entry_contract + '::' + w.entry_fn) + '</span></div>';
  }
  if (w.uses && w.uses.length) {
    meta += '<div>uses: ' + w.uses.map(u => esc(u.alias ? u.package + ' as ' + u.alias : u.package)).join(', ') + '</div>';
  }
  if (w.exports && w.exports.length) {
    meta += '<div>exports: ' + w.exports.map(e => esc(e.name)).join(', ') + '</div>';
  }
  box.innerHTML = '<div class="world-card">' +
    '<div class="card-title-row"><span class="card-title">' + esc(w.name) + '</span><span class="tag">world</span></div>' +
    '<div class="muted" style="margin-top:4px">' + esc(w.summary || '') + '</div>' +
    (meta ? '<div class="world-meta">' + meta + '</div>' : '') +
    '</div>';
}

function renderSidebar() {
  const units = MAP.units || [];
  const contracts = MAP.contracts || [];
  document.getElementById('unitCount').textContent = units.length;
  document.getElementById('contractCount').textContent = contracts.length;

  const ul = document.getElementById('unitList');
  ul.innerHTML = '';
  if (!units.length) {
    ul.innerHTML = '<p class="muted" style="margin:0">No units in this project.</p>';
  }
  units.forEach(u => {
    const key = unitKey(u);
    const d = document.createElement('div');
    d.className = 'card card-click' + (ACTIVE_UNIT_KEY === key ? ' active' : '');
    const titleHTML = u.package
      ? '<span class="pkg-prefix">' + esc(u.package) + '::</span>' + esc(u.name)
      : esc(u.name);
    d.innerHTML = '<div class="card-title-row"><span class="card-title">' + titleHTML + '</span>' +
      (u.package ? '<span class="tag tag-neutral">lib</span>' : '') + '</div>' +
      '<div class="muted" style="margin-top:3px">' + esc(u.summary) + '</div>' +
      '<div class="badges">' +
      (u.implements ? '<span class="tag">' + esc(u.implements) + '</span>' : '') +
      (u.tags || []).slice(0, 3).map(t => '<span class="tag tag-hash" data-tag="' + esc(t) + '">' + esc(t) + '</span>').join('') +
      '</div>';
    d.onclick = (e) => {
      if (e.target && e.target.dataset && e.target.dataset.tag) {
        triggerTagSearch(e.target.dataset.tag);
        return;
      }
      selectUnit(key);
    };
    ul.appendChild(d);
  });

  const cl = document.getElementById('contractList');
  cl.innerHTML = '';
  contracts.forEach(c => {
    const key = contractKey(c);
    const d = document.createElement('div');
    d.className = 'card card-click' + (ACTIVE_CONTRACT_KEY === key ? ' active' : '');
    const titleHTML = c.package
      ? '<span class="pkg-prefix">' + esc(c.package) + '::</span>' + esc(c.name)
      : esc(c.name);
    d.innerHTML = '<div class="card-title-row"><span class="card-title">' + titleHTML + '</span>' +
      (c.is_foreign ? '<span class="tag tag-foreign">foreign</span>' : '') + '</div>' +
      '<div class="muted" style="margin-top:3px">' + esc(c.summary) + '</div>' +
      '<div class="badges"><span class="tag tag-neutral">' + ((c.fns || []).length) + ' fn</span>' +
      (c.package ? '<span class="tag tag-neutral">' + esc(c.package) + '</span>' : '') +
      '</div>';
    d.onclick = () => selectContract(key, !ACTIVE_UNIT_KEY);
    cl.appendChild(d);
  });

  const tagSection = document.getElementById('tagSection');
  const tagCloud = document.getElementById('tagCloud');
  if (ALL_TAGS.length) {
    tagSection.style.display = 'block';
    const curQ = document.getElementById('search').value.trim().toLowerCase();
    tagCloud.innerHTML = ALL_TAGS.map(t =>
      '<span class="tag tag-hash' + (curQ === t.toLowerCase() ? ' active' : '') + '" data-tag="' + esc(t) + '">' + esc(t) + '</span>'
    ).join('');
    tagCloud.querySelectorAll('[data-tag]').forEach(el => {
      el.onclick = () => triggerTagSearch(el.dataset.tag);
    });
  } else {
    tagSection.style.display = 'none';
  }
}

function triggerTagSearch(tag) {
  const input = document.getElementById('search');
  if (input.value.trim().toLowerCase() === tag.toLowerCase()) {
    clearSearch();
    return;
  }
  input.value = tag;
  updateSearchControls();
  runSearch(tag);
  renderSidebar();
}

function selectUnit(key, opts) {
  const u = findUnitByKey(key);
  if (!u) return;
  ACTIVE_UNIT_KEY = key;
  const impl = u.implements ? findContractByName(u.implements) : null;
  ACTIVE_CONTRACT_KEY = impl ? contractKey(impl) : null;
  renderSidebar();
  updateSliceButtonState();

  const sb = document.getElementById('storyboard');
  sb.innerHTML = '';

  const head = document.createElement('div');
  head.className = 'center-header';
  const left = document.createElement('div');
  const titleHTML = u.package
    ? '<span class="pkg-prefix">' + esc(u.package) + '::</span>' + esc(u.name)
    : esc(u.name);
  left.innerHTML = '<h2>' + titleHTML + (u.package ? ' <span class="tag tag-neutral">library</span>' : '') + '</h2>' +
    '<p class="center-sub">' + esc(u.summary) + '</p>' +
    '<div class="center-meta">' +
    (u.implements ? '<span class="tag tag-link" data-open-contract="' + esc(u.implements) + '">implements ' + esc(u.implements) + '</span>' : '') +
    (u.requires || []).map(r => '<span class="tag tag-info tag-link" data-open-contract="' + esc(r) + '">requires ' + esc(r) + '</span>').join('') +
    (u.tags || []).map(t => '<span class="tag tag-hash" data-tag="' + esc(t) + '">' + esc(t) + '</span>').join('') +
    '</div>' +
    '<div class="file-path" style="margin-top:8px">' + esc(u.file) + '</div>';
  left.querySelectorAll('[data-open-contract]').forEach(el => {
    el.onclick = () => {
      const c = findContractByName(el.dataset.openContract);
      if (c) selectContract(contractKey(c), false);
    };
  });
  left.querySelectorAll('[data-tag]').forEach(el => {
    el.onclick = () => triggerTagSearch(el.dataset.tag);
  });

  const tools = document.createElement('div');
  tools.className = 'center-tools';
  const fullSrcBtn = document.createElement('button');
  fullSrcBtn.className = 'btn btn-sm';
  fullSrcBtn.textContent = 'View File';
  const expandAllBtn = document.createElement('button');
  expandAllBtn.className = 'btn btn-sm';
  expandAllBtn.textContent = 'Expand Code';
  tools.appendChild(expandAllBtn);
  tools.appendChild(fullSrcBtn);
  head.appendChild(left);
  head.appendChild(tools);
  sb.appendChild(head);

  const fullSrcHost = document.createElement('div');
  fullSrcHost.style.display = 'none';
  fullSrcHost.style.marginBottom = '16px';
  fullSrcBtn.onclick = async () => {
    if (fullSrcHost.style.display === 'none') {
      try {
        const data = await fetchSource({ unit: u.name, pkg: u.package });
        fullSrcHost.innerHTML = '';
        fullSrcHost.appendChild(buildCodeBlock(data.code, data.start_line, data.file + ' (L' + data.start_line + '-' + data.end_line + ')'));
        fullSrcHost.style.display = 'block';
        fullSrcBtn.textContent = 'Hide File';
      } catch (err) {
        showToast(err.message);
      }
    } else {
      fullSrcHost.style.display = 'none';
      fullSrcBtn.textContent = 'View File';
    }
  };
  sb.appendChild(fullSrcHost);

  const stepLoaders = [];
  const stepElements = {};

  (u.fns || []).forEach(fn => {
    const fnBox = document.createElement('div');
    fnBox.className = 'fn-block';
    fnBox.id = 'fn-' + fn.name;
    fnBox.innerHTML = '<div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap">' +
      '<div class="fn-sig">' + renderFnSignatureHTML(fn) + '</div>' +
      '<div class="badges" style="margin-top:0">' + renderUsesBadge(fn.uses) +
      (fn.entry_step ? '<span class="tag tag-neutral">entry ' + esc(fn.entry_step) + '</span>' : '') +
      '</div></div>' +
      '<p class="fn-intent">' + esc(fn.intent) + '</p>';

    // Interactive step flow bar
    if (fn.steps && fn.steps.length) {
      const flow = document.createElement('div');
      flow.className = 'flow-bar';
      fn.steps.forEach((st, idx) => {
        if (idx > 0) {
          const arr = document.createElement('span');
          arr.className = 'flow-arrow';
          arr.textContent = '→';
          flow.appendChild(arr);
        }
        const node = document.createElement('button');
        node.type = 'button';
        node.className = 'flow-node' +
          (st.id === fn.entry_step ? ' entry' : '') +
          (st.can_fail ? ' has-fail' : '') +
          (st.can_done ? ' has-done' : '');
        node.textContent = st.id;
        node.title = st.summary;
        node.onclick = () => focusStep(fn.name + '.' + st.id, false);
        flow.appendChild(node);
      });
      fnBox.appendChild(flow);
    }

    (fn.steps || []).forEach(st => {
      const sid = fn.name + '.' + st.id;
      const card = document.createElement('div');
      card.className = 'step-card';
      card.id = 'step-' + sid;
      stepElements[sid] = card;

      const sHead = document.createElement('div');
      sHead.className = 'step-head';
      const sLeft = document.createElement('div');
      sLeft.innerHTML = '<span class="step-id">' + esc(st.id) + '</span>' +
        '<span class="step-summary">' + esc(st.summary) + '</span>';

      const sActions = document.createElement('div');
      sActions.className = 'step-actions';
      if (st.line) {
        const lnSpan = document.createElement('span');
        lnSpan.className = 'step-line';
        lnSpan.textContent = 'L' + st.line + (st.end_line && st.end_line > st.line ? '-' + st.end_line : '');
        sActions.appendChild(lnSpan);
      }
      const codeBtn = document.createElement('button');
      codeBtn.className = 'btn btn-sm';
      codeBtn.textContent = '</>';
      codeBtn.title = 'Toggle syntax-highlighted source';
      sActions.appendChild(codeBtn);
      sHead.appendChild(sLeft);
      sHead.appendChild(sActions);
      card.appendChild(sHead);

      if ((st.inputs && st.inputs.length) || st.output) {
        const ports = document.createElement('div');
        ports.className = 'step-ports';
        (st.inputs || []).forEach(p => {
          const pc = document.createElement('span');
          pc.className = 'port-chip';
          pc.innerHTML = highlightUbe((p.loan ? p.loan + ' ' : '') + p.name + ': ' + p.type);
          ports.appendChild(pc);
        });
        if (st.output) {
          const oc = document.createElement('span');
          oc.className = 'port-chip';
          oc.innerHTML = highlightUbe('-> ' + st.output);
          ports.appendChild(oc);
        }
        card.appendChild(ports);
      }

      if (st.tags && st.tags.length) {
        const tb = document.createElement('div');
        tb.className = 'badges';
        tb.innerHTML = st.tags.map(t => '<span class="tag tag-hash" data-tag="' + esc(t) + '">' + esc(t) + '</span>').join('');
        tb.querySelectorAll('[data-tag]').forEach(el => {
          el.onclick = () => triggerTagSearch(el.dataset.tag);
        });
        card.appendChild(tb);
      }

      (st.repeats || []).forEach(rep => {
        const rd = document.createElement('div');
        rd.className = 'repeat-line';
        rd.textContent = '↻ repeat ' + rep;
        card.appendChild(rd);
      });

      if ((st.contract_calls && st.contract_calls.length) || (st.edges && st.edges.length)) {
        const det = document.createElement('div');
        det.className = 'step-detail';
        (st.contract_calls || []).forEach(ref => {
          const chip = document.createElement('span');
          chip.className = 'edge-chip jump';
          chip.innerHTML = highlightUbe('call ' + ref);
          chip.title = 'Inspect contract wall';
          chip.onclick = () => {
            const cname = ref.split('::')[0];
            const c = findContractByName(cname);
            if (c) selectContract(contractKey(c), false);
          };
          det.appendChild(chip);
        });
        (st.edges || []).forEach(edge => {
          const chip = document.createElement('span');
          let cls = 'edge-chip';
          if (edge.kind === 'done') cls += ' done';
          else if (edge.kind === 'fail') cls += ' fail';
          else if (edge.kind === 'branch-true') cls += ' branch-true';
          else if (edge.kind === 'branch-false') cls += ' branch-false';
          else if (edge.kind && edge.kind.indexOf('route:') === 0) cls += ' route';

          if (edge.kind === 'done' || edge.kind === 'fail') {
            chip.textContent = edge.kind;
          } else {
            chip.className = cls + ' jump';
            chip.textContent = edge.kind + ' → ' + edge.target;
            chip.onclick = () => focusStep(fn.name + '.' + edge.target, false);
          }
          if (edge.kind === 'done' || edge.kind === 'fail') chip.className = cls;
          det.appendChild(chip);
        });
        card.appendChild(det);
      }

      const codeHost = document.createElement('div');
      codeHost.style.display = 'none';
      card.appendChild(codeHost);

      let loaded = false;
      const openCode = async (forceOpen) => {
        if (codeHost.style.display === 'none' || forceOpen) {
          if (!loaded) {
            try {
              const data = await fetchSource({ unit: u.name, pkg: u.package, line: st.line, end: st.end_line });
              codeHost.innerHTML = '';
              codeHost.appendChild(buildCodeBlock(data.code, data.start_line, 'step ' + st.id + ' (L' + data.start_line + '-' + data.end_line + ')'));
              loaded = true;
            } catch (err) {
              showToast(err.message);
              return;
            }
          }
          codeHost.style.display = 'block';
          codeBtn.textContent = 'Hide';
        } else {
          codeHost.style.display = 'none';
          codeBtn.textContent = '</>';
        }
      };
      codeBtn.onclick = () => openCode(false);
      stepLoaders.push({ sid, openCode, hide: () => { codeHost.style.display = 'none'; codeBtn.textContent = '</>'; } });
      fnBox.appendChild(card);
    });

    sb.appendChild(fnBox);
  });

  if (u.verifies && u.verifies.length) {
    const vWrap = document.createElement('div');
    vWrap.className = 'fn-block';
    vWrap.innerHTML = '<div class="sec-head" style="margin-bottom:8px"><h3 class="sec-title">Embedded Verify Tests</h3><span class="sec-count">' + u.verifies.length + '</span></div>';
    u.verifies.forEach(v => {
      const card = document.createElement('div');
      card.className = 'step-card';
      card.style.borderLeftColor = 'var(--ok)';
      const vh = document.createElement('div');
      vh.className = 'step-head';
      vh.innerHTML = '<div><span class="tag tag-pure" style="margin-right:6px">verify</span><span style="font-size:13px">' + esc(v.name) + '</span></div>';
      const vb = document.createElement('button');
      vb.className = 'btn btn-sm';
      vb.textContent = '</>';
      const vHost = document.createElement('div');
      vHost.style.display = 'none';
      vb.onclick = async () => {
        if (vHost.style.display === 'none') {
          try {
            const data = await fetchSource({ unit: u.name, pkg: u.package, line: v.line, end: v.end_line });
            vHost.innerHTML = '';
            vHost.appendChild(buildCodeBlock(data.code, data.start_line, 'verify (L' + data.start_line + '-' + data.end_line + ')'));
            vHost.style.display = 'block';
            vb.textContent = 'Hide';
          } catch (err) {
            showToast(err.message);
          }
        } else {
          vHost.style.display = 'none';
          vb.textContent = '</>';
        }
      };
      vh.appendChild(vb);
      card.appendChild(vh);
      card.appendChild(vHost);
      vWrap.appendChild(card);
    });
    sb.appendChild(vWrap);
  }

  let allExpanded = false;
  expandAllBtn.onclick = async () => {
    allExpanded = !allExpanded;
    if (allExpanded) {
      expandAllBtn.textContent = 'Collapse Code';
      await Promise.all(stepLoaders.map(x => x.openCode(true)));
    } else {
      expandAllBtn.textContent = 'Expand Code';
      stepLoaders.forEach(x => x.hide());
    }
  };

  function focusStep(sid, openSnippet) {
    const el = stepElements[sid];
    if (!el) return;
    el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    el.classList.add('highlight');
    setTimeout(() => el.classList.remove('highlight'), 1800);
    if (openSnippet) {
      const loader = stepLoaders.find(x => x.sid === sid);
      if (loader) loader.openCode(true);
    }
  }

  if (impl) {
    renderContractInspector(impl);
  } else {
    document.getElementById('inspector').innerHTML = '<p class="muted">This unit does not declare an implemented contract.</p>';
  }

  if (opts && opts.focusStep) {
    setTimeout(() => focusStep(opts.focusStep, true), 40);
  } else if (opts && opts.focusFn) {
    const fel = document.getElementById('fn-' + opts.focusFn);
    if (fel) setTimeout(() => fel.scrollIntoView({ behavior: 'smooth', block: 'start' }), 40);
  }
}

function selectContract(key, showInCenter) {
  const c = findContractByKey(key);
  if (!c) return;
  ACTIVE_CONTRACT_KEY = key;
  if (showInCenter) {
    ACTIVE_UNIT_KEY = null;
    updateSliceButtonState();
    renderContractInCenter(c);
  }
  renderSidebar();
  renderContractInspector(c);
}

function renderContractInCenter(c) {
  const sb = document.getElementById('storyboard');
  sb.innerHTML = '';
  const head = document.createElement('div');
  head.className = 'center-header';
  const titleHTML = c.package
    ? '<span class="pkg-prefix">' + esc(c.package) + '::</span>' + esc(c.name)
    : esc(c.name);
  head.innerHTML = '<div><h2>' + titleHTML +
    (c.is_foreign ? ' <span class="tag tag-foreign">foreign</span>' : '') +
    '</h2><p class="center-sub">' + esc(c.summary) + '</p>' +
    '<div class="file-path" style="margin-top:8px">' + esc(c.file) + '</div></div>';
  sb.appendChild(head);

  const srcHost = document.createElement('div');
  sb.appendChild(srcHost);
  fetchSource({ contract: c.name, pkg: c.package }).then(data => {
    srcHost.appendChild(buildCodeBlock(data.code, data.start_line, data.file + ' (L' + data.start_line + '-' + data.end_line + ')'));
  }).catch(err => {
    srcHost.innerHTML = '<p class="muted">' + esc(err.message) + '</p>';
  });
}

function renderContractInspector(c) {
  const ins = document.getElementById('inspector');
  ins.innerHTML = '';

  const head = document.createElement('div');
  head.style.marginBottom = '12px';
  const titleHTML = c.package
    ? '<span class="pkg-prefix">' + esc(c.package) + '::</span>' + esc(c.name)
    : esc(c.name);
  head.innerHTML = '<div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap">' +
    '<div style="font-size:15px;font-weight:700">' + titleHTML + '</div>' +
    '<div class="badges" style="margin-top:0">' + (c.is_foreign ? '<span class="tag tag-foreign">foreign</span>' : '<span class="tag">contract</span>') + '</div></div>' +
    '<p class="muted" style="margin:5px 0 8px">' + esc(c.summary) + '</p>' +
    '<div class="file-path">' + esc(c.file) + '</div>';

  const btnRow = document.createElement('div');
  btnRow.style.marginTop = '9px';
  btnRow.style.display = 'flex';
  btnRow.style.gap = '6px';
  const srcBtn = document.createElement('button');
  srcBtn.className = 'btn btn-sm';
  srcBtn.textContent = 'View Contract Source';
  btnRow.appendChild(srcBtn);
  head.appendChild(btnRow);

  const srcHost = document.createElement('div');
  srcHost.style.display = 'none';
  srcBtn.onclick = async () => {
    if (srcHost.style.display === 'none') {
      try {
        const data = await fetchSource({ contract: c.name, pkg: c.package });
        srcHost.innerHTML = '';
        srcHost.appendChild(buildCodeBlock(data.code, data.start_line, c.name + '.ube'));
        srcHost.style.display = 'block';
        srcBtn.textContent = 'Hide Source';
      } catch (err) {
        showToast(err.message);
      }
    } else {
      srcHost.style.display = 'none';
      srcBtn.textContent = 'View Contract Source';
    }
  };
  head.appendChild(srcHost);
  ins.appendChild(head);

  if (c.types && c.types.length) {
    const tBox = document.createElement('div');
    tBox.className = 'badges';
    tBox.style.marginBottom = '12px';
    tBox.innerHTML = c.types.map(t => '<span class="tag tag-info">' + esc(t) + '</span>').join('');
    ins.appendChild(tBox);
  }

  (c.fns || []).forEach(fn => {
    const card = document.createElement('div');
    card.className = 'card';
    let html = '<div class="mono" style="font-size:12px;line-height:1.45">' + renderFnSignatureHTML(fn) + '</div>' +
      '<div class="muted" style="margin-top:4px">' + esc(fn.intent) + '</div>' +
      '<div class="badges">' + renderUsesBadge(fn.uses) + '</div>';
    (fn.requires || []).forEach(req => {
      html += '<div class="clause req"><span class="clause-lbl">require</span> ' + esc(req) + '</div>';
    });
    (fn.ensures || []).forEach(ens => {
      html += '<div class="clause ens"><span class="clause-lbl">ensure</span> ' + esc(ens) + '</div>';
    });
    card.innerHTML = html;
    ins.appendChild(card);
  });

  // Cross-references from MAP.units
  const implBy = (MAP.units || []).filter(u => u.implements === c.name);
  const reqBy = (MAP.units || []).filter(u => (u.requires || []).indexOf(c.name) >= 0);
  if (implBy.length || reqBy.length) {
    const xref = document.createElement('div');
    xref.className = 'xref-box';
    let xhtml = '';
    if (implBy.length) {
      xhtml += '<div class="sec-title" style="margin-bottom:6px">Implemented By</div><div class="badges" style="margin-top:0;margin-bottom:10px">' +
        implBy.map(u => '<span class="tag tag-link" data-jump-unit="' + esc(unitKey(u)) + '">' + esc(unitKey(u)) + '</span>').join('') +
        '</div>';
    }
    if (reqBy.length) {
      xhtml += '<div class="sec-title" style="margin-bottom:6px">Required By</div><div class="badges" style="margin-top:0">' +
        reqBy.map(u => '<span class="tag tag-info tag-link" data-jump-unit="' + esc(unitKey(u)) + '">' + esc(unitKey(u)) + '</span>').join('') +
        '</div>';
    }
    xref.innerHTML = xhtml;
    xref.querySelectorAll('[data-jump-unit]').forEach(el => {
      el.onclick = () => selectUnit(el.dataset.jumpUnit);
    });
    ins.appendChild(xref);
  }
}

function updateSliceButtonState() {
  const btn = document.getElementById('openSlice');
  const u = ACTIVE_UNIT_KEY ? findUnitByKey(ACTIVE_UNIT_KEY) : null;
  if (!u || u.package) {
    btn.disabled = true;
    btn.title = u ? 'Slice is available for root project units' : 'Select a root unit first';
  } else {
    btn.disabled = false;
    btn.title = 'Preview and copy contract-bounded AI slice for ' + u.name;
  }
}

async function runSearch(q) {
  const sb = document.getElementById('storyboard');
  const params = new URLSearchParams({ q });
  if (SEARCH_KIND) params.set('kind', SEARCH_KIND);
  const r = await fetch('/api/search?' + params.toString());
  const hits = await r.json();

  sb.innerHTML = '';
  const head = document.createElement('div');
  head.className = 'center-header';
  head.innerHTML = '<div><h2>Search: ' + esc(q) + '</h2><p class="center-sub">' + hits.length + ' match(es) across narratives, contracts, steps, and #tags</p></div>';
  sb.appendChild(head);

  const fbar = document.createElement('div');
  fbar.className = 'filter-bar';
  const kinds = ['', 'contract', 'contract-fn', 'unit', 'fn', 'step'];
  kinds.forEach(k => {
    const b = document.createElement('button');
    b.className = 'chip-btn' + (SEARCH_KIND === k ? ' active' : '');
    b.textContent = k || 'all';
    b.onclick = () => { SEARCH_KIND = k; runSearch(q); };
    fbar.appendChild(b);
  });
  sb.appendChild(fbar);

  if (!hits.length) {
    const em = document.createElement('div');
    em.className = 'empty';
    em.textContent = 'No matches for "' + q + '".';
    sb.appendChild(em);
    return;
  }

  hits.forEach(h => {
    const card = document.createElement('div');
    card.className = 'step-card';
    card.style.cursor = 'pointer';
    card.innerHTML = '<div class="step-head">' +
      '<div><span class="tag tag-neutral" style="margin-right:6px">' + esc(h.kind) + '</span>' +
      '<strong>' + esc(h.owner) + '</strong> <span style="color:var(--subtle)">::</span> ' +
      '<span class="step-id">' + esc(h.name) + '</span></div>' +
      '<span class="step-line">L' + esc(h.line || 1) + '</span></div>' +
      '<div class="muted" style="margin-top:4px">' + esc(h.summary) + '</div>' +
      (h.tags && h.tags.length ? '<div class="badges">' + h.tags.map(t => '<span class="tag tag-hash">' + esc(t) + '</span>').join('') + '</div>' : '');
    card.onclick = () => navigateSearchHit(h);
    sb.appendChild(card);
  });
}

function navigateSearchHit(h) {
  if (h.kind === 'contract' || h.kind === 'contract-fn') {
    const c = findContractByName(h.owner);
    if (c) selectContract(contractKey(c), !(MAP.units && MAP.units.length));
    return;
  }
  if (h.kind === 'unit') {
    const u = (MAP.units || []).find(x => x.name === h.name);
    if (u) selectUnit(unitKey(u));
    return;
  }
  if (h.kind === 'fn') {
    const u = (MAP.units || []).find(x => x.name === h.owner);
    if (u) selectUnit(unitKey(u), { focusFn: h.name });
    return;
  }
  if (h.kind === 'step') {
    const parts = (h.owner || '').split('::');
    const u = (MAP.units || []).find(x => x.name === parts[0]);
    if (u) selectUnit(unitKey(u), { focusStep: parts[1] + '.' + h.name });
  }
}

function updateSearchControls() {
  const val = document.getElementById('search').value;
  document.getElementById('searchClear').style.display = val ? 'block' : 'none';
  document.getElementById('searchKbd').style.display = val ? 'none' : 'block';
}

function clearSearch() {
  document.getElementById('search').value = '';
  SEARCH_KIND = '';
  updateSearchControls();
  renderSidebar();
  if (ACTIVE_UNIT_KEY) selectUnit(ACTIVE_UNIT_KEY);
  else if (ACTIVE_CONTRACT_KEY) selectContract(ACTIVE_CONTRACT_KEY, true);
}

function renderSlicePreview(text) {
  const body = document.getElementById('sliceModalBody');
  body.innerHTML = '';
  const fence = '\x60\x60\x60';
  const lines = text.split('\n');
  let i = 0;
  while (i < lines.length) {
    const ln = lines[i];
    if (ln.indexOf(fence) === 0) {
      const lang = ln.slice(3).trim() || 'ube';
      const buf = [];
      i++;
      while (i < lines.length && lines[i].indexOf(fence) !== 0) {
        buf.push(lines[i]);
        i++;
      }
      body.appendChild(buildCodeBlock(buf.join('\n'), 1, lang));
      i++;
      continue;
    }
    const el = document.createElement('div');
    if (ln.indexOf('#') === 0) {
      el.className = 'md-h';
      el.textContent = ln;
    } else if (ln.trim()) {
      el.className = 'md-p';
      el.textContent = ln;
    }
    body.appendChild(el);
    i++;
  }
}

async function openSliceModal() {
  const u = ACTIVE_UNIT_KEY ? findUnitByKey(ACTIVE_UNIT_KEY) : null;
  if (!u || u.package) return;
  const r = await fetch('/api/slice?unit=' + encodeURIComponent(u.name));
  if (!r.ok) {
    showToast('Failed to load AI slice');
    return;
  }
  LAST_SLICE_TEXT = await r.text();
  const lineCount = LAST_SLICE_TEXT.split('\n').length;
  const estTokens = Math.max(1, Math.round(LAST_SLICE_TEXT.length / 4));
  document.getElementById('sliceModalTitle').textContent = 'AI Slice — ' + u.name;
  document.getElementById('sliceStats').textContent = lineCount + ' lines · ~' + estTokens + ' tokens';
  renderSlicePreview(LAST_SLICE_TEXT);
  document.getElementById('sliceModal').classList.add('open');
}

async function openApiModal() {
  const r = await fetch('/api');
  const info = await r.json();
  const body = document.getElementById('apiModalBody');
  body.innerHTML = (info.philosophy ? '<p style="margin:0 0 10px;color:var(--accent-hi);font-size:12.5px">' + esc(info.philosophy) + '</p>' : '') +
    '<p class="muted" style="margin-top:0">Build your own UI against Ube Lens using headless mode (CORS enabled by default):</p>' +
    '<div class="code-wrap" style="margin-bottom:14px"><div class="code-scroll"><div class="code-line"><span class="ln">$</span><span class="lc">ube ui . --headless --addr 127.0.0.1:7777</span></div></div></div>' +
    (info.endpoints || []).map(ep =>
      '<div class="api-row">' +
      '<span class="api-method">' + esc(ep.method) + '</span>' +
      '<a class="api-path" href="' + esc(ep.path.replace(/\{[^}]+\}/g, '')) + '" target="_blank" rel="noopener">' + esc(ep.path) + '</a>' +
      '<div><div>' + esc(ep.description) + '</div>' +
      (ep.query ? '<div class="muted mono" style="font-size:11px;margin-top:2px">?' + esc(ep.query) + '</div>' : '') +
      '</div></div>'
    ).join('');
  document.getElementById('apiModal').classList.add('open');
}

document.getElementById('search').addEventListener('input', (e) => {
  updateSearchControls();
  const q = e.target.value.trim();
  clearTimeout(SEARCH_TIMER);
  if (!q) {
    SEARCH_KIND = '';
    renderSidebar();
    if (ACTIVE_UNIT_KEY) selectUnit(ACTIVE_UNIT_KEY);
    else if (ACTIVE_CONTRACT_KEY) selectContract(ACTIVE_CONTRACT_KEY, true);
    return;
  }
  SEARCH_TIMER = setTimeout(() => {
    renderSidebar();
    runSearch(q);
  }, 110);
});
document.getElementById('searchClear').onclick = clearSearch;
document.getElementById('openSlice').onclick = openSliceModal;
document.getElementById('copySliceBtn').onclick = () => copyText(LAST_SLICE_TEXT, 'AI slice copied');
document.getElementById('closeSliceModal').onclick = () => document.getElementById('sliceModal').classList.remove('open');
document.getElementById('sliceModal').onclick = (e) => { if (e.target.id === 'sliceModal') e.currentTarget.classList.remove('open'); };
document.getElementById('openApi').onclick = openApiModal;
document.getElementById('closeApiModal').onclick = () => document.getElementById('apiModal').classList.remove('open');
document.getElementById('apiModal').onclick = (e) => { if (e.target.id === 'apiModal') e.currentTarget.classList.remove('open'); };

document.addEventListener('keydown', (e) => {
  const inInput = document.activeElement && (document.activeElement.tagName === 'INPUT' || document.activeElement.tagName === 'TEXTAREA');
  if ((e.key === '/' && !inInput) || ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k')) {
    e.preventDefault();
    document.getElementById('search').focus();
    document.getElementById('search').select();
  } else if (e.key === 'Escape') {
    document.getElementById('sliceModal').classList.remove('open');
    document.getElementById('apiModal').classList.remove('open');
    if (document.getElementById('search').value) {
      clearSearch();
      document.getElementById('search').blur();
    }
  }
});

init();
</script>
</body>
</html>
`
