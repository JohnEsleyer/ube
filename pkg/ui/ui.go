package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/mapir"
)

// Serve launches the embedded Ube Lens web server (single binary, zero deps).
func Serve(proj *ast.Project, m *mapir.Map, addr string) error {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(indexHTML))
	})

	mux.HandleFunc("/api/map", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(m)
	})

	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mapir.Search(m, q))
	})

	mux.HandleFunc("/api/slice", func(w http.ResponseWriter, r *http.Request) {
		unit := r.URL.Query().Get("unit")
		step := r.URL.Query().Get("step")
		out, err := mapir.SliceForAI(proj, m, unit, step)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})

	mux.HandleFunc("/api/source", func(w http.ResponseWriter, r *http.Request) {
		unit := r.URL.Query().Get("unit")
		line := r.URL.Query().Get("line")
		endLine := r.URL.Query().Get("end")
		up, ok := proj.UnitPrograms[unit]
		if !ok {
			http.Error(w, "unknown unit", http.StatusNotFound)
			return
		}
		raw, err := os.ReadFile(up.File)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		lines := strings.Split(string(raw), "\n")
		var s, e int
		_, _ = fmt.Sscanf(line, "%d", &s)
		_, _ = fmt.Sscanf(endLine, "%d", &e)
		if s < 1 {
			s = 1
		}
		if e < s || e > len(lines) {
			e = len(lines)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(strings.Join(lines[s-1:e], "\n")))
	})

	fmt.Printf("Ube Lens listening at http://%s\n", addr)
	return http.ListenAndServe(addr, mux)
}

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>Ube Lens — 0.0.1-alpha</title>
<style>
  :root { --bg:#0d1117; --panel:#161b22; --border:#30363d; --fg:#e6edf3; --muted:#8b949e; --accent:#58a6ff; --ok:#3fb950; --warn:#d29922; --err:#f85149; }
  * { box-sizing: border-box; }
  body { margin:0; font-family: system-ui, -apple-system, sans-serif; background:var(--bg); color:var(--fg); display:flex; flex-direction:column; height:100vh; }
  header { display:flex; align-items:center; gap:12px; padding:10px 16px; border-bottom:1px solid var(--border); background:var(--panel); }
  header h1 { margin:0; font-size:15px; font-weight:600; color:var(--accent); }
  header input { flex:1; max-width:420px; background:var(--bg); color:var(--fg); border:1px solid var(--border); border-radius:6px; padding:6px 10px; font-size:13px; }
  .layout { display:grid; grid-template-columns: 280px 1fr 320px; flex:1; overflow:hidden; }
  .col { overflow:auto; padding:14px; border-right:1px solid var(--border); }
  .col:last-child { border-right:none; }
  h2 { font-size:12px; text-transform:uppercase; letter-spacing:0.06em; color:var(--muted); margin:0 0 10px; }
  .card { background:var(--panel); border:1px solid var(--border); border-radius:8px; padding:10px 12px; margin-bottom:10px; cursor:pointer; }
  .card:hover, .card.active { border-color:var(--accent); }
  .tag { display:inline-block; font-size:11px; padding:1px 6px; border-radius:10px; background:#1f2937; color:var(--accent); margin-right:4px; }
  .pure { color:var(--ok); }
  .step-card { background:var(--panel); border:1px solid var(--border); border-left:3px solid var(--accent); border-radius:6px; padding:10px 12px; margin-bottom:8px; }
  .step-head { display:flex; justify-content:space-between; align-items:center; gap:8px; }
  .btn { background:#21262d; color:var(--fg); border:1px solid var(--border); border-radius:6px; padding:3px 8px; font-size:12px; cursor:pointer; }
  .btn:hover { border-color:var(--accent); }
  pre { background:var(--bg); border:1px solid var(--border); border-radius:6px; padding:10px; overflow:auto; font-size:12px; margin:8px 0 0; }
  .edge { font-size:12px; color:var(--muted); margin-top:4px; }
  .muted { color:var(--muted); font-size:12px; }
</style>
</head>
<body>
<header>
  <h1>Ube Lens <span class="muted">0.0.1-alpha</span></h1>
  <input id="search" placeholder="Search narratives, #tags, units, contracts..." />
  <button class="btn" id="copySlice">Slice for AI</button>
</header>
<div class="layout">
  <div class="col">
    <h2>World & Units</h2>
    <div id="unitList"></div>
    <h2 style="margin-top:16px">Contracts</h2>
    <div id="contractList"></div>
  </div>
  <div class="col">
    <h2 id="centerTitle">Storyboard (Comments-Only View)</h2>
    <div id="storyboard"></div>
  </div>
  <div class="col">
    <h2>Contract Inspector</h2>
    <div id="inspector"><p class="muted">Select a unit or contract to inspect its wall, preconditions, postconditions, and capabilities.</p></div>
  </div>
</div>
<script>
let MAP = null, ACTIVE_UNIT = null;
async function init() {
  const res = await fetch('/api/map');
  MAP = await res.json();
  renderSidebar();
  if (MAP.units && MAP.units.length) selectUnit(MAP.units[0].name);
}
function renderSidebar() {
  const ul = document.getElementById('unitList');
  ul.innerHTML = '';
  (MAP.units || []).forEach(u => {
    const d = document.createElement('div');
    d.className = 'card' + (ACTIVE_UNIT === u.name ? ' active' : '');
    d.innerHTML = '<strong>' + u.name + '</strong><div class="muted">' + u.summary + '</div>' +
      '<div style="margin-top:6px"><span class="tag">' + (u.implements || 'unit') + '</span>' +
      (u.tags || []).map(t => '<span class="tag">' + t + '</span>').join('') + '</div>';
    d.onclick = () => selectUnit(u.name);
    ul.appendChild(d);
  });
  const cl = document.getElementById('contractList');
  cl.innerHTML = '';
  (MAP.contracts || []).forEach(c => {
    const d = document.createElement('div');
    d.className = 'card';
    d.innerHTML = '<strong>' + c.name + '</strong><div class="muted">' + c.summary + '</div>';
    d.onclick = () => showContract(c);
    cl.appendChild(d);
  });
}
function selectUnit(name) {
  ACTIVE_UNIT = name;
  renderSidebar();
  const u = (MAP.units || []).find(x => x.name === name);
  if (!u) return;
  document.getElementById('centerTitle').textContent = u.name + ' — Storyboard (Comments-Only)';
  const sb = document.getElementById('storyboard');
  sb.innerHTML = '<p class="muted">' + u.summary + '</p>';
  (u.fns || []).forEach(fn => {
    const h = document.createElement('div');
    h.innerHTML = '<h3 style="margin:12px 0 6px;font-size:14px">fn ' + fn.name + ' → ' + fn.return_type +
      ' <span class="tag pure">uses ' + (fn.uses || ['pure']).join(', ') + '</span></h3>' +
      '<p class="muted" style="margin:0 0 8px">' + fn.intent + '</p>';
    sb.appendChild(h);
    (fn.steps || []).forEach(st => {
      const card = document.createElement('div');
      card.className = 'step-card';
      const head = document.createElement('div');
      head.className = 'step-head';
      head.innerHTML = '<div><strong>' + st.id + '</strong> — ' + st.summary + '</div>';
      const btn = document.createElement('button');
      btn.className = 'btn';
      btn.textContent = '</>';
      const codeBox = document.createElement('pre');
      codeBox.style.display = 'none';
      btn.onclick = async () => {
        if (codeBox.style.display === 'none') {
          const r = await fetch('/api/source?unit=' + encodeURIComponent(u.name) + '&line=' + st.line + '&end=' + st.end_line);
          codeBox.textContent = await r.text();
          codeBox.style.display = 'block';
        } else {
          codeBox.style.display = 'none';
        }
      };
      head.appendChild(btn);
      card.appendChild(head);
      if (st.contract_calls && st.contract_calls.length) {
        const cc = document.createElement('div');
        cc.className = 'edge';
        cc.textContent = 'calls wall: ' + st.contract_calls.join(', ');
        card.appendChild(cc);
      }
      if (st.edges && st.edges.length) {
        const ed = document.createElement('div');
        ed.className = 'edge';
        ed.textContent = 'edges: ' + st.edges.map(e => e.kind + ' → ' + e.target).join(' | ');
        card.appendChild(ed);
      }
      card.appendChild(codeBox);
      sb.appendChild(card);
    });
  });
  const c = (MAP.contracts || []).find(x => x.name === u.implements);
  if (c) showContract(c);
}
function showContract(c) {
  const ins = document.getElementById('inspector');
  let html = '<h3>contract ' + c.name + '</h3><p class="muted">' + c.summary + '</p>';
  (c.fns || []).forEach(fn => {
    html += '<div class="card"><strong>' + fn.name + ' → ' + fn.return_type + '</strong>' +
      '<div class="muted">' + fn.intent + '</div>' +
      '<div style="margin-top:6px"><span class="tag pure">uses ' + (fn.uses || ['pure']).join(', ') + '</span></div>';
    if (fn.requires && fn.requires.length) html += '<div class="edge">require: ' + fn.requires.join('; ') + '</div>';
    if (fn.ensures && fn.ensures.length) html += '<div class="edge">ensure: ' + fn.ensures.join('; ') + '</div>';
    html += '</div>';
  });
  ins.innerHTML = html;
}
document.getElementById('search').addEventListener('input', async (e) => {
  const q = e.target.value.trim();
  if (!q) { if (ACTIVE_UNIT) selectUnit(ACTIVE_UNIT); return; }
  const r = await fetch('/api/search?q=' + encodeURIComponent(q));
  const hits = await r.json();
  const sb = document.getElementById('storyboard');
  document.getElementById('centerTitle').textContent = 'Search: ' + q;
  sb.innerHTML = (hits || []).map(h =>
    '<div class="step-card"><strong>[' + h.kind + '] ' + h.owner + ' :: ' + h.name + '</strong>' +
    '<div class="muted">' + h.summary + '</div></div>'
  ).join('') || '<p class="muted">No matches.</p>';
});
document.getElementById('copySlice').addEventListener('click', async () => {
  if (!ACTIVE_UNIT) return;
  const r = await fetch('/api/slice?unit=' + encodeURIComponent(ACTIVE_UNIT));
  const txt = await r.text();
  await navigator.clipboard.writeText(txt);
  alert('Copied contract-bounded AI slice for ' + ACTIVE_UNIT);
});
init();
</script>
</body>
</html>
`
