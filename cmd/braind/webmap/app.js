// brain's map page. Vanilla canvas, no external library and no network call other than this
// server's own /v1/tracks and /v1/status (phase-2 brief item 7: "No network calls from the
// page"; "use a plain grid background unless a local tile file is configured" — no tile file is
// configured here, so a plain lat/lon grid is drawn).

const canvas = document.getElementById('map');
const ctx = canvas.getContext('2d');
const DOOR_COLOR = { tak: '#6fb3dc', 'tak-stream': '#6fb3dc', 'tak-multicast': '#6fb3dc', kafka: '#dca86f' };

let bounds = null; // {minLat,maxLat,minLon,maxLon} fit to the tracks seen so far
let voiceMarkers = []; // [{x,y,entry}] screen positions from the last paint, for click hit-testing
let detMarkers = []; // [{x,y,entry}] geo-registered video track markers, for click hit-testing

const INSIGHTS_PANEL_WIDTH = 320;

function resize() {
  canvas.width = window.innerWidth - INSIGHTS_PANEL_WIDTH;
  canvas.height = window.innerHeight - 34;
}
window.addEventListener('resize', resize);
resize();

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

function drawGrid() {
  ctx.fillStyle = '#0b0f10';
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  if (!bounds) return;
  ctx.strokeStyle = '#1c2a2e';
  ctx.lineWidth = 1;
  const lines = 10;
  for (let i = 0; i <= lines; i++) {
    const lat = bounds.minLat + (bounds.maxLat - bounds.minLat) * i / lines;
    const lon = bounds.minLon + (bounds.maxLon - bounds.minLon) * i / lines;
    const [x1, y1] = project(lat, bounds.minLon);
    const [x2, y2] = project(lat, bounds.maxLon);
    ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(x2, y2); ctx.stroke();
    const [x3, y3] = project(bounds.minLat, lon);
    const [x4, y4] = project(bounds.maxLat, lon);
    ctx.beginPath(); ctx.moveTo(x3, y3); ctx.lineTo(x4, y4); ctx.stroke();
  }
}

function drawTracks(tracks) {
  for (const t of tracks) {
    const color = DOOR_COLOR[t.door] || '#cccccc';
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.5;
    ctx.beginPath();
    t.trail.forEach(([lat, lon], i) => {
      const [x, y] = project(lat, lon);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();

    const [x, y] = project(t.lat, t.lon);
    ctx.fillStyle = color;
    ctx.beginPath(); ctx.arc(x, y, 5, 0, Math.PI * 2); ctx.fill();
    ctx.fillStyle = '#d7e0e0';
    ctx.font = '12px -apple-system, sans-serif';
    ctx.fillText(`${t.callsign || t.uid} [${t.door}]`, x + 8, y - 8);
  }
}

// drawVoice renders a pin for every voice entry with a derivable position: a diamond when the
// position came from a spoken grid, a ring when it fell back to the speaker's last known CoT
// position (brief item 7) — never anything for an entry with no position at all (an unplaceable
// grid stays cited in /v1/voice's data but is not drawn here, honestly, rather than guessed at).
function drawVoice(voice) {
  voiceMarkers = [];
  for (const v of voice) {
    if (v.lat == null) continue;
    const [x, y] = project(v.lat, v.lon);
    ctx.strokeStyle = '#e0c36a';
    ctx.fillStyle = '#e0c36a';
    ctx.lineWidth = 1.5;
    if (v.position_source === 'grid') {
      ctx.beginPath();
      ctx.moveTo(x, y - 6); ctx.lineTo(x + 6, y); ctx.lineTo(x, y + 6); ctx.lineTo(x - 6, y);
      ctx.closePath();
      ctx.fill();
    } else {
      ctx.beginPath();
      ctx.arc(x, y, 6, 0, Math.PI * 2);
      ctx.stroke();
    }
    voiceMarkers.push({ x, y, entry: v });
  }
}

// drawDetections renders each geo-registered video track's trail plus a triangle marker at its
// latest point — a marker style distinct from both CoT's circles and voice's diamonds/rings
// (phase-4 brief item 8), in a colour distinct from DOOR_COLOR's tak/kafka palette so a track is
// never mistaken for a CoT source.
const VIDEO_TRACK_COLOR = '#c678dd';

function drawDetections(detections) {
  detMarkers = [];
  for (const d of detections) {
    const trail = d.trail || [];
    if (trail.length === 0) continue;
    ctx.strokeStyle = VIDEO_TRACK_COLOR;
    ctx.lineWidth = 1.5;
    ctx.beginPath();
    trail.forEach(([lat, lon], i) => {
      const [x, y] = project(lat, lon);
      if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
    });
    ctx.stroke();

    const [lat, lon] = trail[trail.length - 1];
    const [x, y] = project(lat, lon);
    ctx.fillStyle = VIDEO_TRACK_COLOR;
    ctx.beginPath();
    ctx.moveTo(x, y - 7); ctx.lineTo(x + 7, y + 6); ctx.lineTo(x - 7, y + 6);
    ctx.closePath();
    ctx.fill();
    ctx.fillStyle = '#d7e0e0';
    ctx.font = '12px -apple-system, sans-serif';
    ctx.fillText(`${d.label || 'object'} [${d.stream_id}]`, x + 9, y - 6);

    detMarkers.push({ x, y, entry: d });
  }
}

function showTrackPanel(entry) {
  const panel = document.getElementById('track-panel');
  const img = entry.evidence_id
    ? `<img src="/v1/keyframe?evidence_id=${encodeURIComponent(entry.evidence_id)}" alt="keyframe">`
    : '';
  panel.innerHTML = `<span class="close" onclick="document.getElementById('track-panel').style.display='none'">✕</span>` +
    `<b>${escapeHTML(entry.label)}</b> · conf ${escapeHTML((entry.confidence ?? 0).toFixed(2))} · ${escapeHTML(entry.model_name)}` +
    `${img}` +
    `<div class="evidence">${escapeHTML(entry.evidence_id)} · err ~${escapeHTML((entry.last_err_m ?? 0).toFixed(1))}m</div>`;
  panel.style.display = 'block';
}

function showVoicePanel(entry) {
  const panel = document.getElementById('voice-panel');
  const who = entry.callsign || entry.mumble_user;
  panel.innerHTML = `<span class="close" onclick="document.getElementById('voice-panel').style.display='none'">✕</span>` +
    `<b>${escapeHTML(who)}</b> · ${escapeHTML(entry.channel)} · ${escapeHTML(entry.start)}<br>${escapeHTML(entry.text)}` +
    `<div class="evidence">${escapeHTML(entry.evidence_id)}</div>`;
  panel.style.display = 'block';
}

function escapeHTML(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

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
    drawGrid();
    drawTracks(tracks || []);
    drawVoice(voice);
    drawDetections(detections);
    renderStatus(status);
    renderInsights(insights);
  } catch (e) {
    document.getElementById('status').textContent = 'braind unreachable: ' + e;
  }
}

// renderInsights draws the newest-first insight list (phase-5 brief, Part B item 5): one line per
// insight; clicking a line opens its evidence (a keyframe image when it cites one, plus every
// cited evidence ID as plain, escaped text — never raw HTML from the server).
let insightsOpen = new Set(); // evidence IDs the analyst has expanded, preserved across ticks
function renderInsights(insights) {
  const panel = document.getElementById('insights-panel');
  panel.innerHTML = insights.map(ins => {
    const open = insightsOpen.has(ins.evidence_id);
    const cls = 'class-' + (ins.class || 'ungrounded');
    const img = (open && ins.keyframe_evidence_id)
      ? `<img src="/v1/keyframe?evidence_id=${encodeURIComponent(ins.keyframe_evidence_id)}" alt="keyframe">`
      : '';
    const attribution = ins.model_name ? ` · ${escapeHTML(ins.model_name)}` : (ins.rule_id ? ` · ${escapeHTML(ins.rule_id)}` : '');
    const join = ins.join ? ` · ${escapeHTML(ins.join.distance_m.toFixed(0))}m/${escapeHTML(ins.join.time_gap_s.toFixed(0))}s` : '';
    const evidence = open
      ? `<div class="evidence">${escapeHTML(ins.evidence_id)}<br>cites: ${ins.cited_evidence_ids.map(escapeHTML).join(', ')}</div>${img}`
      : '';
    return `<div class="insight" data-ev="${escapeHTML(ins.evidence_id)}">` +
      `<span class="kind">${escapeHTML(ins.kind)}<span class="${cls}"> · ${escapeHTML(ins.class)}</span>${attribution}${join}</span><br>` +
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

function renderStatus(s) {
  const parts = [];
  const door = (name, d) => {
    if (!d) return;
    const cls = d.connected ? (d.stale ? 'stale' : 'ok') : 'bad';
    parts.push(`<span class="${cls}">${name}: ${d.connected ? 'connected' : 'down'}${d.stale ? ' (stale)' : ''} · in ${d.events_in} · rejected ${d.rejected}${d.bytes_sent_to_server != null ? ' · sent-to-server ' + d.bytes_sent_to_server + 'B' : ''}</span>`);
  };
  door('TAK stream', s.tak_stream);
  door('TAK mesh', s.tak_multicast);
  door('Kafka', s.kafka);
  for (const [channel, m] of Object.entries(s.mumble || {})) {
    const cls = m.connected ? 'ok' : 'bad';
    parts.push(`<span class="${cls}">Mumble/${escapeHTML(channel)}: ${m.connected ? 'connected' : 'down'} · in ${m.events_in} · rejected ${m.rejected} · audio-sent ${m.audio_bytes_sent}B</span>`);
  }
  for (const [name, v] of Object.entries(s.video || {})) {
    const cls = v.connected ? 'ok' : 'bad';
    parts.push(`<span class="${cls}">Video/${escapeHTML(name)}: ${v.connected ? 'connected' : 'down'} · ${v.fps_decoded.toFixed(1)}fps decoded · ${v.fps_detected.toFixed(1)}fps detected · klv ok ${v.klv_ok}/rejected ${v.klv_rejected} · klv-sent ${v.klv_bytes_sent}B</span>`);
  }
  document.getElementById('status').innerHTML = parts.join('') || 'no doors configured';
}

// --- Phase 6: Ask box + SITREP button (brief item 5) ---
// Every value rendered below is plain data from /v1/ask or /v1/report, escaped with the SAME
// escapeHTML() every other panel on this page already uses — never raw HTML from the server, and
// an UNKNOWN line is styled distinctly (`.line.unknown`) so it is never mistaken for a cited
// answer at a glance.

function renderLines(lines) {
  if (!lines || lines.length === 0) {
    return '<div class="line unknown">UNKNOWN (nothing retrieved)</div>';
  }
  return lines.map(l => {
    if (l.unknown) {
      return `<div class="line unknown">UNKNOWN${l.failed_check ? ' — ' + escapeHTML(l.failed_check) : ''}</div>`;
    }
    const cites = (l.cited_evidence_ids || []).map(escapeHTML).join(', ');
    return `<div class="line">${escapeHTML(l.text)}` +
      `<div class="evidence">${escapeHTML(l.class || '')} · cites: ${cites}</div></div>`;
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
  out.innerHTML = '<div class="meta">asking…</div>';
  try {
    const res = await postJSON('/v1/ask', { question });
    let html = renderLines(res.lines);
    html += `<div class="meta">considered ${res.observations_considered || 0} observation(s)` +
      (res.matched_terms && res.matched_terms.length ? `; matched: ${res.matched_terms.map(escapeHTML).join(', ')}` : '') +
      (res.truncated ? ' · retrieval truncated' : '') + '</div>';
    out.innerHTML = html;
  } catch (e) {
    out.innerHTML = `<div class="meta">brain could not answer: ${escapeHTML(String(e))}</div>`;
  }
}

async function runSITREP() {
  const out = document.getElementById('analyst-result');
  out.innerHTML = '<div class="meta">drafting SITREP…</div>';
  try {
    const res = await postJSON('/v1/report', { kind: 'sitrep' });
    let html = (res.sections || []).map(sec =>
      `<div class="section-label">${escapeHTML(sec.label)}</div>${renderLines(sec.lines)}`
    ).join('');
    html += `<div class="meta">${res.truncated ? 'retrieval truncated' : ''}</div>`;
    out.innerHTML = html;
  } catch (e) {
    out.innerHTML = `<div class="meta">brain could not draft a SITREP: ${escapeHTML(String(e))}</div>`;
  }
}

document.getElementById('ask-button').addEventListener('click', runAsk);
document.getElementById('ask-input').addEventListener('keydown', (ev) => { if (ev.key === 'Enter') runAsk(); });
document.getElementById('sitrep-button').addEventListener('click', runSITREP);

tick();
setInterval(tick, 2000);
