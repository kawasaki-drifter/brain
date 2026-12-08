// brain's map page. Vanilla canvas, no external library and no network call other than this
// server's own /v1/tracks and /v1/status (phase-2 brief item 7: "No network calls from the
// page"; "use a plain grid background unless a local tile file is configured" — no tile file is
// configured here, so a plain lat/lon grid is drawn).

const canvas = document.getElementById('map');
const ctx = canvas.getContext('2d');
const DOOR_COLOR = { tak: '#6fb3dc', 'tak-stream': '#6fb3dc', 'tak-multicast': '#6fb3dc', kafka: '#dca86f' };

let bounds = null; // {minLat,maxLat,minLon,maxLon} fit to the tracks seen so far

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

function fitBounds(tracks) {
  let minLat = 90, maxLat = -90, minLon = 180, maxLon = -180;
  for (const t of tracks) {
    for (const [lat, lon] of t.trail) {
      minLat = Math.min(minLat, lat); maxLat = Math.max(maxLat, lat);
      minLon = Math.min(minLon, lon); maxLon = Math.max(maxLon, lon);
    }
  }
  if (minLat > maxLat) return; // no tracks yet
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

async function tick() {
  try {
    const [tracksRes, statusRes] = await Promise.all([
      fetch('/v1/tracks'), fetch('/v1/status'),
    ]);
    const tracks = await tracksRes.json();
    const status = await statusRes.json();
    fitBounds(tracks || []);
    drawGrid();
    drawTracks(tracks || []);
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
  document.getElementById('status').innerHTML = parts.join('') || 'no doors configured';
}

tick();
setInterval(tick, 2000);
