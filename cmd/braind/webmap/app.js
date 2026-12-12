// brain's Op-surface map. Vanilla canvas, no external library and no network call other than
// this server's own /v1/* routes (phase-2 brief item 7: "No network calls from the page"; "use a
// plain grid background unless a local tile file is configured" — no tile file is configured
// here, so a plain lat/lon grid is drawn). Phase 7 (Instrument shell): every DOM write of
// server- or model-origin text goes through escapeHTML; every click handler is attached with
// addEventListener — never an inline onclick="..." attribute string — so the strict
// Content-Security-Policy server.go's cspMiddleware sets (script-src 'self', no
// 'unsafe-inline') is something this page can actually satisfy, not just declare.

function escapeHTML(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

// ---------------------------------------------------------------------------
// Rail / surface switching
// ---------------------------------------------------------------------------

const SURFACES = ['op', 'replay', 'feeds', 'system', 'provision'];
let currentSurface = 'op';

function selectSurface(name) {
  if (!SURFACES.includes(name)) return;
  currentSurface = name;
  for (const s of SURFACES) {
    document.getElementById('surface-' + s).hidden = (s !== name);
  }
  for (const row of document.querySelectorAll('#rail .rail-row')) {
    row.classList.toggle('selected', row.getAttribute('data-surface') === name);
  }
  resizeMapCanvas();
  if (name === 'feeds') loadFeeds();
  if (name === 'system') loadSystem();
  if (name === 'provision') loadProvision();
  if (name === 'replay' && typeof loadReplayTimeline === 'function') loadReplayTimeline();
}

for (const row of document.querySelectorAll('#rail .rail-row')) {
  row.addEventListener('click', () => selectSurface(row.getAttribute('data-surface')));
}

// ---------------------------------------------------------------------------
// Op surface: map
// ---------------------------------------------------------------------------

const canvas = document.getElementById('map');
const ctx = canvas.getContext('2d');
const DOOR_COLOR = { tak: '#6fb3dc', 'tak-stream': '#6fb3dc', 'tak-multicast': '#6fb3dc', kafka: '#dca86f' };
const VIDEO_TRACK_COLOR = '#c678dd';

let bounds = null; // {minLat,maxLat,minLon,maxLon} fit to the tracks seen so far
let voiceMarkers = []; // [{x,y,entry}] screen positions from the last paint, for click hit-testing
let detMarkers = []; // [{x,y,entry}] geo-registered video track markers, for click hit-testing

function resizeMapCanvas() {
  if (currentSurface !== 'op') return;
  const area = document.getElementById('map-area');
  canvas.width = area.clientWidth;
  canvas.height = area.clientHeight;
}
window.addEventListener('resize', resizeMapCanvas);
resizeMapCanvas();

function project(lat, lon) {
  const pad = 40;
  const w = canvas.width - pad * 2, h = canvas.height - pad * 2;
  const x = pad + ((lon - bounds.minLon) / (bounds.maxLon - bounds.minLon || 1)) * w;
  const y = pad + (1 - (lat - bounds.minLat) / (bounds.maxLat - bounds.minLat || 1)) * h;
  return [x, y];
}

function fitBounds(tracks, voice, detections) {
  let minLat = 90, maxLat = -90, minLon = 180, maxLon = -180;
  for (const t of tracks) {
    for (const [lat, lon] of t.trail) {
      minLat = Math.min(minLat, lat); maxLat = Math.max(maxLat, lat);
      minLon = Math.min(minLon, lon); maxLon = Math.max(maxLon, lon);
    }
  }
  for (const v of voice) {
    if (v.lat == null) continue;
    minLat = Math.min(minLat, v.lat); maxLat = Math.max(maxLat, v.lat);
    minLon = Math.min(minLon, v.lon); maxLon = Math.max(maxLon, v.lon);
  }
  for (const d of detections) {
    for (const [lat, lon] of (d.trail || [])) {
      minLat = Math.min(minLat, lat); maxLat = Math.max(maxLat, lat);
      minLon = Math.min(minLon, lon); maxLon = Math.max(maxLon, lon);
    }
  }
  if (minLat > maxLat) return; // nothing to show yet
  const latPad = Math.max((maxLat - minLat) * 0.15, 0.002);
  const lonPad = Math.max((maxLon - minLon) * 0.15, 0.002);
  bounds = { minLat: minLat - latPad, maxLat: maxLat + latPad, minLon: minLon - lonPad, maxLon: maxLon + lonPad };
}

function drawGrid(c, canv) {
  c.fillStyle = '#0f1217';
  c.fillRect(0, 0, canv.width, canv.height);
  if (!bounds) return;
  c.strokeStyle = '#2a3340';
  c.lineWidth = 1;
  const lines = 10;
  for (let i = 0; i <= lines; i++) {
    const lat = bounds.minLat + (bounds.maxLat - bounds.minLat) * i / lines;
    const lon = bounds.minLon + (bounds.maxLon - bounds.minLon) * i / lines;
    const [x1, y1] = project(lat, bounds.minLon);
    const [x2, y2] = project(lat, bounds.maxLon);
    c.beginPath(); c.moveTo(x1, y1); c.lineTo(x2, y2); c.stroke();
    const [x3, y3] = project(bounds.minLat, lon);
    const [x4, y4] = project(bounds.maxLat, lon);
    c.beginPath(); c.moveTo(x3, y3); c.lineTo(x4, y4); c.stroke();
  }
}

function drawTracks(c, tracks) {
  for (const t of tracks) {
    const color = DOOR_COLOR[t.door] || '#cccccc';
    c.strokeStyle = color;
    c.lineWidth = 1.5;
    c.beginPath();
    t.trail.forEach(([lat, lon], i) => {
      const [x, y] = project(lat, lon);
      if (i === 0) c.moveTo(x, y); else c.lineTo(x, y);
    });
    c.stroke();

    const [x, y] = project(t.lat, t.lon);
    c.fillStyle = color;
    c.beginPath(); c.arc(x, y, 5, 0, Math.PI * 2); c.fill();
    c.fillStyle = '#e6e9ef';
    c.font = '12px "IBM Plex Sans", -apple-system, sans-serif';
    c.fillText(`${t.callsign || t.uid} [${t.door}]`, x + 8, y - 8);
  }
}

// drawVoice renders a pin for every voice entry with a derivable position: a diamond when the
// position came from a spoken grid, a ring when it fell back to the speaker's last known CoT
// position — never anything for an entry with no position at all (an unplaceable grid stays
// cited in /v1/voice's data but is not drawn here, honestly, rather than guessed at).
function drawVoice(c, voice, markersOut) {
  for (const v of voice) {
    if (v.lat == null) continue;
    const [x, y] = project(v.lat, v.lon);
    c.strokeStyle = '#f0b43c';
    c.fillStyle = '#f0b43c';
    c.lineWidth = 1.5;
    if (v.position_source === 'grid') {
      c.beginPath();
      c.moveTo(x, y - 6); c.lineTo(x + 6, y); c.lineTo(x, y + 6); c.lineTo(x - 6, y);
      c.closePath();
      c.fill();
    } else {
      c.beginPath();
      c.arc(x, y, 6, 0, Math.PI * 2);
      c.stroke();
    }
    markersOut.push({ x, y, entry: v });
  }
}

function drawDetections(c, detections, markersOut) {
  for (const d of detections) {
    const trail = d.trail || [];
    if (trail.length === 0) continue;
    c.strokeStyle = VIDEO_TRACK_COLOR;
    c.lineWidth = 1.5;
    c.beginPath();
    trail.forEach(([lat, lon], i) => {
      const [x, y] = project(lat, lon);
      if (i === 0) c.moveTo(x, y); else c.lineTo(x, y);
    });
    c.stroke();

    const [lat, lon] = trail[trail.length - 1];
    const [x, y] = project(lat, lon);
    c.fillStyle = VIDEO_TRACK_COLOR;
    c.beginPath();
    c.moveTo(x, y - 7); c.lineTo(x + 7, y + 6); c.lineTo(x - 7, y + 6);
    c.closePath();
    c.fill();
    c.fillStyle = '#e6e9ef';
    c.font = '12px "IBM Plex Sans", -apple-system, sans-serif';
    c.fillText(`${d.label || 'object'} [${d.stream_id}]`, x + 9, y - 6);

    markersOut.push({ x, y, entry: d });
  }
}

function showTrackPanel(entry) {
  const panel = document.getElementById('track-panel');
  const img = entry.evidence_id
    ? `<img src="/v1/keyframe?evidence_id=${encodeURIComponent(entry.evidence_id)}" alt="keyframe">`
    : '';
  panel.innerHTML = `<span class="close" data-close="track-panel">&#10005;</span>` +
    `<b>${escapeHTML(entry.label)}</b> &middot; conf ${escapeHTML((entry.confidence ?? 0).toFixed(2))} &middot; ${escapeHTML(entry.model_name)}` +
    `${img}` +
    `<div class="evidence">${escapeHTML(entry.evidence_id)} &middot; err ~${escapeHTML((entry.last_err_m ?? 0).toFixed(1))}m</div>`;
  panel.hidden = false;
}

function showVoicePanel(entry) {
  const panel = document.getElementById('voice-panel');
  const who = entry.callsign || entry.mumble_user;
  panel.innerHTML = `<span class="close" data-close="voice-panel">&#10005;</span>` +
    `<b>${escapeHTML(who)}</b> &middot; ${escapeHTML(entry.channel)} &middot; ${escapeHTML(entry.start)}<br>${escapeHTML(entry.text)}` +
    `<div class="evidence">${escapeHTML(entry.evidence_id)}</div>`;
  panel.hidden = false;
}

// Event delegation for every "close" button the panels above render (data-close names the panel
// id) — never an inline onclick attribute.
document.addEventListener('click', (ev) => {
  const closeId = ev.target && ev.target.getAttribute && ev.target.getAttribute('data-close');
  if (closeId) document.getElementById(closeId).hidden = true;
});

canvas.addEventListener('click', (ev) => {
  const rect = canvas.getBoundingClientRect();
  const x = ev.clientX - rect.left, y = ev.clientY - rect.top;
  let nearest = null, nearestDist = 12; // px hit-test radius
  let nearestIsDetection = false;
  for (const m of voiceMarkers) {
    const d = Math.hypot(m.x - x, m.y - y);
    if (d < nearestDist) { nearest = m; nearestDist = d; nearestIsDetection = false; }
  }
  for (const m of detMarkers) {
    const d = Math.hypot(m.x - x, m.y - y);
    if (d < nearestDist) { nearest = m; nearestDist = d; nearestIsDetection = true; }
  }
  if (nearest) {
    if (nearestIsDetection) showTrackPanel(nearest.entry); else showVoicePanel(nearest.entry);
  }
});

async function tick() {
  if (currentSurface !== 'op') return;
  try {
    const [tracksRes, statusRes, voiceRes, detRes, insightsRes] = await Promise.all([
      fetch('/v1/tracks'), fetch('/v1/status'), fetch('/v1/voice'), fetch('/v1/detections'), fetch('/v1/insights'),
    ]);
    const tracks = await tracksRes.json();
    const status = await statusRes.json();
    const voice = (await voiceRes.json()) || [];
    const detections = (await detRes.json()) || [];
    const insights = (await insightsRes.json()) || [];
    fitBounds(tracks || [], voice, detections);
    drawGrid(ctx, canvas);
    drawTracks(ctx, tracks || []);
    voiceMarkers = []; drawVoice(ctx, voice, voiceMarkers);
    detMarkers = []; drawDetections(ctx, detections, detMarkers);
    renderStatusStrip(status);
    renderInsights(insights);
  } catch (e) {
    document.getElementById('status-strip').textContent = 'braind unreachable: ' + e;
  }
}

// renderInsights draws the newest-first insight list: one line per insight; clicking a line
// opens its evidence (a keyframe image when it cites one, plus every cited evidence ID as
// plain, escaped text — never raw HTML from the server). The grounding-class badge (phase-7
// brief item 1: teal measured / blue computed / amber inferred / red UNKNOWN) replaces the
// plain class text phase-6 rendered.
let insightsOpen = new Set(); // evidence IDs the analyst has expanded, preserved across ticks
function badgeHTML(cls) {
  const known = ['measured', 'computed', 'inferred'];
  const safe = known.includes(cls) ? cls : 'unknown';
  return `<span class="badge badge-${safe}">${escapeHTML(cls || 'unknown')}</span>`;
}

function renderInsights(insights) {
  const panel = document.getElementById('insights-panel');
  panel.innerHTML = insights.map(ins => {
    const open = insightsOpen.has(ins.evidence_id);
    const img = (open && ins.keyframe_evidence_id)
      ? `<img src="/v1/keyframe?evidence_id=${encodeURIComponent(ins.keyframe_evidence_id)}" alt="keyframe">`
      : '';
    const attribution = ins.model_name ? ` &middot; ${escapeHTML(ins.model_name)}` : (ins.rule_id ? ` &middot; ${escapeHTML(ins.rule_id)}` : '');
    const join = ins.join ? ` &middot; ${escapeHTML(ins.join.distance_m.toFixed(0))}m/${escapeHTML(ins.join.time_gap_s.toFixed(0))}s` : '';
    const evidence = open
      ? `<div class="evidence">${escapeHTML(ins.evidence_id)}<br>cites: ${ins.cited_evidence_ids.map(escapeHTML).join(', ')}</div>${img}`
      : '';
    return `<div class="insight" data-ev="${escapeHTML(ins.evidence_id)}">` +
      `<span class="kind">${escapeHTML(ins.kind)}</span> ${badgeHTML(ins.class)}${attribution}${join}<br>` +
      `${escapeHTML(ins.text)}${evidence}</div>`;
  }).join('') || '<div class="insight">no insights yet</div>';

  for (const el of panel.querySelectorAll('.insight[data-ev]')) {
    el.addEventListener('click', () => {
      const ev = el.getAttribute('data-ev');
      if (insightsOpen.has(ev)) insightsOpen.delete(ev); else insightsOpen.add(ev);
      renderInsights(insights);
    });
  }
}

function renderStatusStrip(s) {
  const parts = [];
  const door = (name, d) => {
    if (!d) return;
    const cls = d.connected ? (d.stale ? 'stale' : 'ok') : 'bad';
    parts.push(`<span><span class="dot ${cls}"></span>${escapeHTML(name)}: in ${d.events_in} &middot; rejected ${d.rejected}</span>`);
  };
  door('TAK stream', s.tak_stream);
  door('TAK mesh', s.tak_multicast);
  door('Kafka', s.kafka);
  for (const [channel, m] of Object.entries(s.mumble || {})) {
    door('Mumble/' + channel, m);
  }
  for (const [name, v] of Object.entries(s.video || {})) {
    const cls = v.connected ? 'ok' : 'bad';
    parts.push(`<span><span class="dot ${cls}"></span>Video/${escapeHTML(name)}: ${v.fps_decoded.toFixed(1)}fps decoded &middot; ${v.fps_detected.toFixed(1)}fps detected</span>`);
  }
  document.getElementById('status-strip').innerHTML = parts.join('') || '<span>no doors configured</span>';
}

// ---------------------------------------------------------------------------
// Rail footer: custody + mission, from /v1/magazine (phase-7 brief item 1, P2's rail footer
// pattern) — drawn only from live state, never cached across a tick it did not come from.
// ---------------------------------------------------------------------------

async function loadRailFooter() {
  try {
    const res = await fetch('/v1/magazine');
    const m = await res.json();
    document.getElementById('rail-footer').innerHTML =
      `<div class="footer-row"><span class="footer-label">Custody</span><span>${escapeHTML(m.custody_mode || 'unknown')}</span></div>`;
  } catch (e) { /* rail footer is best-effort; the status strip already reports unreachable */ }
}

// ---------------------------------------------------------------------------
// Feeds surface: every door and stream (brief item 1) — a table render of /v1/status.
// ---------------------------------------------------------------------------

async function loadFeeds() {
  const page = document.getElementById('feeds-page');
  page.innerHTML = '<div class="empty-note">loading&hellip;</div>';
  try {
    const s = await (await fetch('/v1/status')).json();
    let html = '<h2>CoT / Kafka</h2><table><tr><th>Door</th><th>Connected</th><th>Events in</th><th>Rejected</th><th>Bytes sent to server</th></tr>';
    const row = (name, d) => d ? `<tr><td>${escapeHTML(name)}</td><td>${d.connected ? (d.stale ? 'stale' : 'connected') : 'down'}</td>` +
      `<td>${d.events_in}</td><td>${d.rejected}</td><td class="mono">${d.bytes_sent_to_server ?? 0}</td></tr>` : '';
    html += row('TAK stream', s.tak_stream) + row('TAK mesh', s.tak_multicast) + row('Kafka', s.kafka);
    html += '</table>';

    html += '<h2>Voice (Mumble)</h2><table><tr><th>Channel</th><th>Connected</th><th>Events in</th><th>Rejected</th><th>Audio bytes sent</th></tr>';
    for (const [ch, m] of Object.entries(s.mumble || {})) {
      html += `<tr><td>${escapeHTML(ch)}</td><td>${m.connected ? 'connected' : 'down'}</td><td>${m.events_in}</td><td>${m.rejected}</td><td class="mono">${m.audio_bytes_sent}</td></tr>`;
    }
    html += '</table>';

    html += '<h2>Video</h2><table><tr><th>Stream</th><th>Connected</th><th>FPS decoded</th><th>FPS detected</th><th>KLV ok/rejected</th><th>KLV bytes sent</th></tr>';
    for (const [name, v] of Object.entries(s.video || {})) {
      html += `<tr><td>${escapeHTML(name)}</td><td>${v.connected ? 'connected' : 'down'}</td><td>${v.fps_decoded.toFixed(1)}</td>` +
        `<td>${v.fps_detected.toFixed(1)}</td><td>${v.klv_ok}/${v.klv_rejected}</td><td class="mono">${v.klv_bytes_sent}</td></tr>`;
    }
    html += '</table>';
    page.innerHTML = html;
  } catch (e) {
    page.innerHTML = `<div class="empty-note">braind unreachable: ${escapeHTML(String(e))}</div>`;
  }
}

// ---------------------------------------------------------------------------
// System surface: the magazine (brief item 1).
// ---------------------------------------------------------------------------

async function loadSystem() {
  const page = document.getElementById('system-page');
  page.innerHTML = '<div class="empty-note">loading&hellip;</div>';
  try {
    const m = await (await fetch('/v1/magazine')).json();
    let html = '<h2>Seal &amp; key custody</h2>';
    html += `<table><tr><th>DEK custody mode</th><td class="mono">${escapeHTML(m.custody_mode || 'unknown')}</td></tr></table>`;

    html += '<h2>brain’s Ollama</h2><table><tr><th>Endpoint</th><th>Reachable</th></tr>';
    for (const o of (m.ollama || [])) {
      html += `<tr><td class="mono">${escapeHTML(o.endpoint)}</td><td>${o.reachable ? 'reachable' : 'unreachable'}</td></tr>`;
    }
    html += '</table>';

    html += '<h2>Magazine</h2>';
    if (!m.loadout_provisioned) {
      html += '<div class="empty-note">no loadout provisioned (~/.brain/loadout.json not found or not readable)</div>';
    } else {
      html += '<table><tr><th>Name</th><th>Capability</th><th>Tier</th><th>Origin</th><th>Licence</th><th>Grade</th><th>Resident</th><th>Digest</th></tr>';
      for (const e of (m.entries || [])) {
        html += `<tr><td>${escapeHTML(e.name)}${e.magazine ? ' <span class="badge badge-inferred">catalog</span>' : ''}</td>` +
          `<td>${escapeHTML(e.capability)}</td><td>${escapeHTML(e.tier)}</td><td>${escapeHTML(e.origin)}</td>` +
          `<td>${escapeHTML(e.license)}</td><td>${escapeHTML(e.grade || '—')}</td><td>${e.resident ? 'yes' : 'no'}</td>` +
          `<td class="mono">${escapeHTML((e.digest || '').slice(0, 16))}&hellip;</td></tr>`;
      }
      html += '</table>';
    }
    page.innerHTML = html;
  } catch (e) {
    page.innerHTML = `<div class="empty-note">braind unreachable: ${escapeHTML(String(e))}</div>`;
  }
}

// ---------------------------------------------------------------------------
// Provision surface: the op-start settings the operator set (brief item 1) — shown, not
// editable from this loopback page (they are set once in ~/.brain/config.json before braind
// starts; server.go's handleProvision doc comment records this as a deliberate phase-7 scope
// decision).
// ---------------------------------------------------------------------------

async function loadProvision() {
  const page = document.getElementById('provision-page');
  page.innerHTML = '<div class="empty-note">loading&hellip;</div>';
  try {
    const p = await (await fetch('/v1/provision')).json();
    let html = `<h2>Mission</h2><table><tr><th>Mission ID</th><td class="mono">${escapeHTML(p.mission_id)}</td></tr></table>`;

    html += '<h2>Speaker &#8596; callsign binding</h2>';
    if (!(p.speaker_bindings || []).length) {
      html += '<div class="empty-note">no bindings configured</div>';
    } else {
      html += '<table><tr><th>Mumble user</th><th>Callsign</th><th>CoT UID</th></tr>';
      for (const b of p.speaker_bindings) {
        html += `<tr><td>${escapeHTML(b.mumble_user)}</td><td>${escapeHTML(b.callsign)}</td><td class="mono">${escapeHTML(b.cot_uid)}</td></tr>`;
      }
      html += '</table>';
    }

    html += '<h2>Named areas</h2>';
    if (!(p.areas || []).length) {
      html += '<div class="empty-note">no named areas configured</div>';
    } else {
      html += '<table><tr><th>Name</th><th>Center</th><th>Radius (m)</th></tr>';
      for (const a of p.areas) {
        html += `<tr><td>${escapeHTML(a.name)}</td><td class="mono">${a.center_lat.toFixed(5)}, ${a.center_lon.toFixed(5)}</td><td>${a.radius_m}</td></tr>`;
      }
      html += '</table>';
    }

    html += '<h2>Video streams</h2>';
    if (!(p.video_streams || []).length) {
      html += '<div class="empty-note">no video streams configured</div>';
    } else {
      html += '<table><tr><th>Name</th><th>RTSP source</th><th>Detect rate</th></tr>';
      for (const v of p.video_streams) {
        html += `<tr><td>${escapeHTML(v.name)}</td><td class="mono">${escapeHTML(v.rtsp_url)}</td><td>${v.detect_rate}</td></tr>`;
      }
      html += '</table>';
    }
    page.innerHTML = html;
  } catch (e) {
    page.innerHTML = `<div class="empty-note">braind unreachable: ${escapeHTML(String(e))}</div>`;
  }
}

// ---------------------------------------------------------------------------
// Ask box + SITREP/Timeline buttons (brief item 1: "one Ask box that also produces reports").
// Every value rendered below is plain data from /v1/ask or /v1/report, escaped with the SAME
// escapeHTML() every other surface uses — an UNKNOWN line is styled distinctly (`.line.unknown`)
// so it is never mistaken for a cited answer at a glance.
// ---------------------------------------------------------------------------

function renderLines(lines) {
  if (!lines || lines.length === 0) {
    return '<div class="line unknown">UNKNOWN (nothing retrieved)</div>';
  }
  return lines.map(l => {
    if (l.unknown) {
      return `<div class="line unknown">UNKNOWN${l.failed_check ? ' — ' + escapeHTML(l.failed_check) : ''}</div>`;
    }
    const cites = (l.cited_evidence_ids || []).map(escapeHTML).join(', ');
    return `<div class="line">${badgeHTML(l.class)} ${escapeHTML(l.text)}` +
      `<div class="evidence">cites: ${cites}</div></div>`;
  }).join('');
}

async function postJSON(url, body) {
  const res = await fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(`${res.status}: ${text}`);
  }
  return res.json();
}

async function runAsk() {
  const input = document.getElementById('ask-input');
  const out = document.getElementById('analyst-result');
  const question = input.value.trim();
  if (!question) return;
  out.innerHTML = '<div class="meta">asking&hellip;</div>';
  try {
    const res = await postJSON('/v1/ask', { question });
    let html = renderLines(res.lines);
    html += `<div class="meta">considered ${res.observations_considered || 0} observation(s)` +
      (res.matched_terms && res.matched_terms.length ? `; matched: ${res.matched_terms.map(escapeHTML).join(', ')}` : '') +
      (res.truncated ? ' &middot; retrieval truncated' : '') + '</div>';
    out.innerHTML = html;
  } catch (e) {
    out.innerHTML = `<div class="meta">brain could not answer: ${escapeHTML(String(e))}</div>`;
  }
}

async function runReport(kind, label) {
  const out = document.getElementById('analyst-result');
  out.innerHTML = `<div class="meta">drafting ${escapeHTML(label)}&hellip;</div>`;
  try {
    const res = await postJSON('/v1/report', { kind });
    let html = (res.sections || []).map(sec =>
      `<div class="section-label">${escapeHTML(sec.label)}</div>${renderLines(sec.lines)}`
    ).join('');
    html += `<div class="meta">${res.truncated ? 'retrieval truncated' : ''}</div>`;
    html += `<div class="export-row"><button data-export-kind="${escapeHTML(kind)}">Export PDF</button></div>`;
    out.innerHTML = html;
    const btn = out.querySelector('[data-export-kind]');
    if (btn) btn.addEventListener('click', () => exportPDF(res));
  } catch (e) {
    out.innerHTML = `<div class="meta">brain could not draft a ${escapeHTML(label)}: ${escapeHTML(String(e))}</div>`;
  }
}

// exportPDF POSTs the EXACT ReportResult this page already received from /v1/report — never a
// second draft — so the PDF is guaranteed to carry every line /v1/report returned (G-PDF-1).
// The response is a same-origin PDF blob; a temporary <a download> triggers the browser's own
// save dialog. Nothing is sent anywhere else — this is a loopback POST and a local file save.
async function exportPDF(reportResult) {
  try {
    const res = await fetch('/v1/export/pdf', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(reportResult),
    });
    if (!res.ok) throw new Error(`${res.status}: ${await res.text()}`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `brain-${reportResult.kind}-${new Date().toISOString().replace(/[:.]/g, '')}.pdf`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  } catch (e) {
    const out = document.getElementById('analyst-result');
    out.innerHTML += `<div class="meta">PDF export failed: ${escapeHTML(String(e))}</div>`;
  }
}

document.getElementById('ask-button').addEventListener('click', runAsk);
document.getElementById('ask-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') runAsk(); });
document.getElementById('sitrep-button').addEventListener('click', () => runReport('sitrep', 'SITREP'));
document.getElementById('timeline-button').addEventListener('click', () => runReport('timeline', 'timeline'));

// ---------------------------------------------------------------------------
// Replay surface (brief item 2): a scrubber over the sealed store's own timeline. Every frame
// is fetched from /v1/replay/snapshot, which reads ONLY stored observations and insights — it
// never calls the analyst or the fusion engine (server.go's replay.go doc comment) — so nothing
// here ever triggers a model.
// ---------------------------------------------------------------------------

const replayCanvas = document.getElementById('replay-map');
const replayCtx = replayCanvas.getContext('2d');
let replayBounds = null;
let replayStartMS = null, replayEndMS = null; // scenario bounds, milliseconds since epoch
let replaySpeed = 1;
let replayPlaying = false;
let replayTimer = null;
let replayInsightsOpen = new Set();

function resizeReplayCanvas() {
  if (currentSurface !== 'replay') return;
  const area = document.getElementById('replay-map-area');
  replayCanvas.width = area.clientWidth;
  replayCanvas.height = area.clientHeight;
}
window.addEventListener('resize', resizeReplayCanvas);

async function loadReplayTimeline() {
  resizeReplayCanvas();
  try {
    const tl = await (await fetch('/v1/replay/timeline')).json();
    if (!tl.has_data) {
      document.getElementById('replay-time').textContent = 'no scenario loaded (empty store)';
      return;
    }
    replayStartMS = Date.parse(tl.start);
    replayEndMS = Date.parse(tl.end);
    document.getElementById('replay-scrubber').value = 0;
    await renderReplayAt(replayStartMS);
  } catch (e) {
    document.getElementById('replay-time').textContent = 'braind unreachable: ' + String(e);
  }
}

function scrubberToMS(v) {
  if (replayStartMS == null) return null;
  const frac = v / 1000;
  return replayStartMS + frac * (replayEndMS - replayStartMS);
}
function msToScrubber(ms) {
  if (replayStartMS == null || replayEndMS === replayStartMS) return 0;
  return Math.round(1000 * (ms - replayStartMS) / (replayEndMS - replayStartMS));
}

async function renderReplayAt(ms) {
  if (replayStartMS == null) return;
  ms = Math.min(Math.max(ms, replayStartMS), replayEndMS);
  const t = new Date(ms).toISOString();
  document.getElementById('replay-time').textContent = t;
  document.getElementById('replay-scrubber').value = msToScrubber(ms);
  try {
    const snap = await (await fetch('/v1/replay/snapshot?t=' + encodeURIComponent(t))).json();
    replayBounds = null;
    const savedBounds = bounds; // project() reads the module-level `bounds`; swap it for the replay draw
    bounds = null;
    fitBoundsInto(snap.tracks || [], snap.voice || [], snap.detections || []);
    drawGrid(replayCtx, replayCanvas);
    drawTracks(replayCtx, snap.tracks || []);
    drawVoice(replayCtx, snap.voice || [], []);
    drawDetections(replayCtx, snap.detections || [], []);
    bounds = savedBounds;
    renderReplayInsights(snap.insights || []);
    renderReplayTranscript(snap.transcript || []);
    return ms;
  } catch (e) {
    document.getElementById('replay-time').textContent = 'braind unreachable: ' + String(e);
  }
}

// fitBoundsInto mirrors fitBounds() but sets the module-level `bounds` the shared project()
// function reads — kept as a tiny wrapper (rather than parameterising project() itself) so the
// Op surface's own live-tick code above is untouched by replay's addition.
function fitBoundsInto(tracks, voice, detections) {
  fitBounds(tracks, voice, detections);
}

function renderReplayInsights(insights) {
  const panel = document.getElementById('insights-panel-replay');
  panel.innerHTML = insights.map(ins => {
    const open = replayInsightsOpen.has(ins.evidence_id);
    const img = (open && ins.keyframe_evidence_id)
      ? `<img src="/v1/keyframe?evidence_id=${encodeURIComponent(ins.keyframe_evidence_id)}" alt="keyframe">`
      : '';
    const evidence = open
      ? `<div class="evidence">${escapeHTML(ins.evidence_id)}<br>cites: ${(ins.cited_evidence_ids || []).map(escapeHTML).join(', ')}</div>${img}`
      : '';
    return `<div class="insight" data-ev="${escapeHTML(ins.evidence_id)}">` +
      `<span class="kind">${escapeHTML(ins.kind)}</span> ${badgeHTML(ins.class)}<br>` +
      `${escapeHTML(ins.text)}${evidence}</div>`;
  }).join('') || '<div class="insight">no insights by this time</div>';

  for (const el of panel.querySelectorAll('.insight[data-ev]')) {
    el.addEventListener('click', () => {
      const ev = el.getAttribute('data-ev');
      if (replayInsightsOpen.has(ev)) replayInsightsOpen.delete(ev); else replayInsightsOpen.add(ev);
      renderReplayInsights(insights);
    });
  }
}

function renderReplayTranscript(entries) {
  const panel = document.getElementById('replay-transcript');
  panel.innerHTML = entries.map(e => {
    const who = e.callsign || e.mumble_user;
    return `<div class="line"><span class="who">${escapeHTML(who)}</span><span class="t">${escapeHTML(e.start)}</span><br>${escapeHTML(e.text)}</div>`;
  }).join('') || '<div class="line">no transcript by this time</div>';
}

document.getElementById('replay-scrubber').addEventListener('input', (ev) => {
  stopReplayPlayback();
  renderReplayAt(scrubberToMS(Number(ev.target.value)));
});

function stopReplayPlayback() {
  replayPlaying = false;
  document.getElementById('replay-play').innerHTML = '&#9654; play';
  if (replayTimer) { clearInterval(replayTimer); replayTimer = null; }
}

function startReplayPlayback() {
  if (replayStartMS == null) return;
  replayPlaying = true;
  document.getElementById('replay-play').innerHTML = '&#10074;&#10074; pause';
  let ms = scrubberToMS(Number(document.getElementById('replay-scrubber').value));
  const tickMS = 500; // wall-clock cadence; simulated time advances tickMS * replaySpeed per tick
  replayTimer = setInterval(async () => {
    ms += tickMS * replaySpeed;
    if (ms >= replayEndMS) {
      await renderReplayAt(replayEndMS);
      stopReplayPlayback();
      return;
    }
    await renderReplayAt(ms);
  }, tickMS);
}

document.getElementById('replay-play').addEventListener('click', () => {
  if (replayPlaying) stopReplayPlayback(); else startReplayPlayback();
});

for (const speed of [1, 4, 16]) {
  document.getElementById('replay-speed-' + speed).addEventListener('click', () => {
    replaySpeed = speed;
    for (const s of [1, 4, 16]) {
      document.getElementById('replay-speed-' + s).classList.toggle('active', s === speed);
    }
  });
}

loadRailFooter();
tick();
setInterval(tick, 2000);
setInterval(loadRailFooter, 10000);
