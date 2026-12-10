// brain's map page. Vanilla canvas, no external library and no network call other than this
// server's own /v1/tracks and /v1/status (phase-2 brief item 7: "No network calls from the
// page"; "use a plain grid background unless a local tile file is configured" — no tile file is
// configured here, so a plain lat/lon grid is drawn).

const canvas = document.getElementById('map');
const ctx = canvas.getContext('2d');
const DOOR_COLOR = { tak: '#6fb3dc', 'tak-stream': '#6fb3dc', 'tak-multicast': '#6fb3dc', kafka: '#dca86f' };

let bounds = null; // {minLat,maxLat,minLon,maxLon} fit to the tracks seen so far
let voiceMarkers = []; // [{x,y,entry}] screen positions from the last paint, for click hit-testing

function resize() {
  canvas.width = window.innerWidth;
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

function fitBounds(tracks, voice) {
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
  for (const m of voiceMarkers) {
    const d = Math.hypot(m.x - x, m.y - y);
    if (d < nearestDist) { nearest = m; nearestDist = d; }
  }
  if (nearest) showVoicePanel(nearest.entry);
});

async function tick() {
  try {
    const [tracksRes, statusRes, voiceRes] = await Promise.all([
      fetch('/v1/tracks'), fetch('/v1/status'), fetch('/v1/voice'),
    ]);
    const tracks = await tracksRes.json();
    const status = await statusRes.json();
    const voice = (await voiceRes.json()) || [];
    fitBounds(tracks || [], voice);
    drawGrid();
    drawTracks(tracks || []);
    drawVoice(voice);
    renderStatus(status);
  } catch (e) {
    document.getElementById('status').textContent = 'braind unreachable: ' + e;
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
  document.getElementById('status').innerHTML = parts.join('') || 'no doors configured';
}

tick();
setInterval(tick, 2000);
