import { connect, DEFAULT_BROKER, isAddress } from './signal.js';
import { InputController } from './input.js';
import { KeyboardController } from './keyboard.js';
import { Features } from './features.js';

const $ = (id) => document.getElementById(id);
const store = {
  get computers() { return JSON.parse(localStorage.getItem('computers') || '[]'); },
  set computers(v) { localStorage.setItem('computers', JSON.stringify(v)); },
  get settings() {
    return { mode: 'trackpad', speed: 1.6, broker: DEFAULT_BROKER, ...JSON.parse(localStorage.getItem('settings') || '{}') };
  },
  set settings(v) { localStorage.setItem('settings', JSON.stringify(v)); },
};

let session = null;     // { pc, input, stream, channels }
let computer = null;    // the computer we are connected to
let cancelled = false;
let reconnecting = false;
let editing = -1;

// ---------- Home ----------

function renderComputers() {
  const list = store.computers;
  $('computers').innerHTML = '';
  $('empty').hidden = list.length > 0;
  list.forEach((c, i) => {
    const li = document.createElement('li');
    li.innerHTML = `<span class="pc">🖥</span><div class="info"><div class="name"></div><div class="target"></div></div>
      <button class="icon" aria-label="Sửa">✎</button><button class="primary">Kết nối</button>`;
    li.querySelector('.name').textContent = c.name || 'Máy tính';
    li.querySelector('.target').textContent = isAddress(c.target) ? 'Mạng LAN: ' + c.target : 'ID: ' + formatId(c.target);
    li.querySelector('.info').onclick = () => start(c);
    li.querySelector('.primary').onclick = () => start(c);
    li.querySelector('.icon').onclick = () => openEditor(i);
    $('computers').appendChild(li);
  });
}

function formatId(id) {
  const d = id.replace(/\D/g, '');
  return d.length === 9 ? `${d.slice(0, 3)} ${d.slice(3, 6)} ${d.slice(6)}` : id;
}

function openEditor(index, preset = {}) {
  editing = index;
  const c = index >= 0 ? store.computers[index] : preset;
  const f = $('editorForm');
  f.name.value = c.name || '';
  f.target.value = c.target || '';
  f.password.value = c.password || '';
  $('editorTitle').textContent = index >= 0 ? 'Sửa máy tính' : 'Thêm máy tính';
  $('deleteComputer').hidden = index < 0;
  $('editor').showModal();
}

$('addComputer').onclick = () => openEditor(-1);
$('editor').addEventListener('close', () => {
  if ($('editor').returnValue !== 'save') return;
  const f = $('editorForm');
  const c = { name: f.name.value.trim(), target: f.target.value.trim(), password: f.password.value.trim() };
  if (!isAddress(c.target)) c.target = c.target.replace(/\D/g, '');
  const list = store.computers;
  if (editing >= 0) list[editing] = c; else list.push(c);
  store.computers = list;
  renderComputers();
});
$('deleteComputer').onclick = () => {
  const list = store.computers;
  list.splice(editing, 1);
  store.computers = list;
  $('editor').close('cancel');
  renderComputers();
};

$('openSettings').onclick = () => {
  const s = store.settings, f = $('settingsForm');
  f.mode.value = s.mode;
  f.speed.value = s.speed;
  f.broker.value = s.broker;
  $('settings').showModal();
};
$('settings').addEventListener('close', () => {
  if ($('settings').returnValue !== 'save') return;
  const f = $('settingsForm');
  store.settings = { mode: f.mode.value, speed: Number(f.speed.value), broker: f.broker.value.trim() || DEFAULT_BROKER };
});

// ---------- Connecting ----------

async function start(target) {
  $('homeError').textContent = '';
  cancelled = false;
  computer = target;
  features.forget();
  $('connecting').hidden = false;
  $('connectingText').textContent = 'Đang kết nối...';
  try {
    const s = await connect(target, {
      broker: store.settings.broker,
      onState: (text) => { $('connectingText').textContent = text; },
    });
    if (cancelled) { s.pc.close(); return; }
    showViewer(s, store.settings.mode);
  } catch (err) {
    if (!cancelled) $('homeError').textContent = err.message || String(err);
  } finally {
    $('connectingText').textContent = '';
    $('connecting').hidden = true;
  }
}

$('cancelConnect').onclick = () => {
  cancelled = true;
  $('connecting').hidden = true;
  if (reconnecting) goHome('');
};

// ---------- Reconnecting ----------

const RETRIES = 5;

// connectionLost is called when the link drops without the user asking:
// try to get back to the same computer, keeping the current mode and settings.
async function connectionLost(message) {
  if (!session || reconnecting) return;
  const mode = inputCtl.mode;
  teardown();
  reconnecting = true;
  cancelled = false;
  $('connecting').hidden = false;
  let lastError = message;
  for (let attempt = 1; attempt <= RETRIES && !cancelled; attempt++) {
    $('connectingText').textContent = `Mất kết nối, đang kết nối lại (lần ${attempt}/${RETRIES})...`;
    await new Promise((r) => setTimeout(r, attempt * 1000));
    if (cancelled) break;
    try {
      const s = await connect(computer, { broker: store.settings.broker });
      if (cancelled) { s.pc.close(); break; }
      reconnecting = false;
      $('connecting').hidden = true;
      showViewer(s, mode);
      return;
    } catch (err) {
      lastError = err.message || String(err);
    }
  }
  reconnecting = false;
  $('connecting').hidden = true;
  if (!cancelled) goHome(`${message} Không kết nối lại được: ${lastError}`);
}

// ---------- Viewer ----------

const video = $('video');
const inputCtl = new InputController({
  surface: $('surface'), stage: $('stage'), video, cursor: $('cursor'),
  send: (ev) => { if (session && session.input.readyState === 'open') session.input.send(JSON.stringify(ev)); },
});
const features = new Features();
// Another phone took over the computer: don't fight it with automatic reconnects.
features.onbye = (message) => goHome(message);
const keyboard = new KeyboardController({ textarea: $('kbd'), bar: $('keybar'), send: (ev) => inputCtl.send(ev) });

function showViewer(s, mode) {
  session = s;
  video.srcObject = s.stream;
  video.play().catch(() => {});
  inputCtl.speed = store.settings.speed;
  setMode(mode);
  inputCtl.resetZoom();
  features.attach(s);
  keyboard.active = true;
  $('home').hidden = true;
  $('viewer').hidden = false;
  $('tbItems').hidden = true;
  let unstable = null;
  const lost = (msg) => { if (session === s) connectionLost(msg); };
  s.pc.onconnectionstatechange = () => {
    const st = s.pc.connectionState;
    clearTimeout(unstable);
    if (['failed', 'closed'].includes(st)) lost('Mất kết nối với máy tính.');
    // "disconnected" often recovers by itself (a short drop); give it a few seconds.
    else if (st === 'disconnected') unstable = setTimeout(() => lost('Mất kết nối với máy tính.'), 4000);
  };
  s.input.onclose = () => lost('Máy tính đã ngắt kết nối.');
  stats.last = null;
  stats.timer = setInterval(updateStats, 1000);
  try { screen.orientation && screen.orientation.lock && screen.orientation.lock('landscape').catch(() => {}); } catch (_) { /* not supported */ }
}

// teardown closes the connection but stays on the viewer screen.
function teardown() {
  if (!session) return;
  const s = session;
  session = null;
  clearInterval(stats.timer);
  keyboard.active = false;
  features.detach();
  s.input.onclose = null;
  s.pc.onconnectionstatechange = null;
  s.pc.close();
  $('kbd').blur();
  $('keybar').hidden = true;
}

function goHome(message) {
  teardown();
  video.srcObject = null;
  $('viewer').hidden = true;
  $('home').hidden = false;
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  $('homeError').textContent = typeof message === 'string' ? message : '';
}

// disconnect is the user's choice: no automatic reconnect.
function disconnect(message) {
  if (!session) return;
  goHome(message);
}

function setMode(mode) {
  inputCtl.setMode(mode);
  $('tbMode').textContent = mode === 'trackpad' ? '🖱 Chế độ: Trackpad' : '👆 Chế độ: Chạm';
}

video.addEventListener('resize', () => inputCtl.render());
window.addEventListener('resize', () => { inputCtl.clampView(); inputCtl.render(); });

$('tbMenu').onclick = () => { $('tbItems').hidden = !$('tbItems').hidden; };
$('tbKeyboard').onclick = () => {
  $('keybar').hidden = false;
  keyboard.toggle();
  $('tbItems').hidden = true;
};
$('kbd').addEventListener('blur', () => setTimeout(() => {
  if (document.activeElement !== $('kbd')) $('keybar').hidden = true;
}, 200));
$('tbMode').onclick = () => setMode(inputCtl.mode === 'trackpad' ? 'touch' : 'trackpad');
$('tbZoom').onclick = () => inputCtl.resetZoom();
$('tbFull').onclick = () => {
  const el = document.documentElement;
  if (document.fullscreenElement) document.exitFullscreen();
  else if (el.requestFullscreen) el.requestFullscreen().catch(() => {});
  $('tbItems').hidden = true;
};
$('tbStats').onclick = () => { $('stats').hidden = !$('stats').hidden; };
$('tbDisconnect').onclick = () => disconnect();

// ---------- Stats ----------

const stats = { timer: null, last: null };

async function updateStats() {
  if (!session || $('stats').hidden) { stats.last = null; return; }
  const report = await session.pc.getStats();
  let v = null, pair = null;
  report.forEach((s) => {
    if (s.type === 'inbound-rtp' && s.kind === 'video') v = s;
    if (s.type === 'candidate-pair' && s.nominated && s.state === 'succeeded') pair = s;
  });
  if (!v) return;
  let route = '';
  if (pair) {
    const local = report.get(pair.localCandidateId);
    const remote = report.get(pair.remoteCandidateId);
    const types = [local && local.candidateType, remote && remote.candidateType];
    route = types.includes('relay') ? 'qua máy chủ chuyển tiếp' : types.every((t) => t === 'host') ? 'trực tiếp (LAN)' : 'trực tiếp (Internet)';
  }
  const now = { t: v.timestamp, bytes: v.bytesReceived, jb: v.jitterBufferDelay || 0, jbn: v.jitterBufferEmittedCount || 0,
    dec: v.totalDecodeTime || 0, frames: v.framesDecoded || 0 };
  const l = stats.last;
  if (l) {
    const dt = (now.t - l.t) / 1000;
    const mbps = ((now.bytes - l.bytes) * 8 / dt / 1e6).toFixed(1);
    const jb = now.jbn > l.jbn ? (now.jb - l.jb) / (now.jbn - l.jbn) * 1000 : 0;
    const dec = now.frames > l.frames ? (now.dec - l.dec) / (now.frames - l.frames) * 1000 : 0;
    const rtt = pair && pair.currentRoundTripTime != null ? pair.currentRoundTripTime * 1000 : 0;
    $('stats').textContent =
      `${v.frameWidth || '?'}x${v.frameHeight || '?'}  ${v.framesPerSecond || 0} fps  ${mbps} Mbps\n` +
      `RTT ${rtt.toFixed(0)} ms · đệm ${jb.toFixed(0)} ms · giải mã ${dec.toFixed(1)} ms\n` +
      `Độ trễ ước tính ~${(rtt / 2 + jb + dec).toFixed(0)} ms · mất gói ${v.packetsLost || 0}\n` +
      `Kết nối: ${route}`;
  }
  stats.last = now;
}

// ---------- Start ----------

renderComputers();
// Opened from the computer's own address on the local network: offer to add it.
const servedByHost = location.protocol === 'http:' && !['localhost', '127.0.0.1'].includes(location.hostname);
if (servedByHost && !store.computers.some((c) => c.target === location.host)) {
  openEditor(-1, { name: 'Máy tính này (LAN)', target: location.host });
}
// Expose for automated tests.
window.rdapp = { start, disconnect, features, get session() { return session; } };
