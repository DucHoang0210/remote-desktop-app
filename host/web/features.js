// Features that use the "control" and "file" data channels: clipboard sync,
// picture quality, monitor choice and sending files to the computer.
// Hosts older than v2 don't open these channels; their buttons stay hidden.
// Message formats: specs/001-v2-upgrade/contracts/datachannels.md

export const QUALITY = [
  { id: 'low', name: 'Tiết kiệm', hint: '30 khung/giây · hợp với 4G yếu', fps: 30, kbps: 2500 },
  { id: 'balanced', name: 'Cân bằng', hint: '60 khung/giây', fps: 60, kbps: 5000 },
  { id: 'high', name: 'Cao', hint: '60 khung/giây · Wi‑Fi', fps: 60, kbps: 10000 },
  { id: 'max', name: 'Tối đa', hint: '60 khung/giây · Wi‑Fi mạnh, cùng mạng LAN', fps: 60, kbps: 20000 },
];

const CHUNK = 64 * 1024;
const HIGH_WATER = 1024 * 1024;

const $ = (id) => document.getElementById(id);

export class Features {
  constructor() {
    this.control = null;
    this.file = null;
    this.info = null;
    this.prefs = {};        // choices kept across automatic reconnects
    this.clipText = '';
    this.queue = Promise.resolve();
    this.waiting = new Map(); // file id -> resolve
    this.onbye = null;        // the host closed this session on purpose
    this.bindUI();
  }

  // ---------- connection ----------

  attach(session) {
    const take = (ch) => {
      if (ch.label === 'control') this.useControl(ch);
      if (ch.label === 'file') this.useFile(ch);
    };
    Object.values(session.channels).forEach(take);
    session.onchannel = take;
    this.updateButtons();
  }

  detach() {
    if (this.control) this.control.onmessage = this.control.onopen = null;
    if (this.file) { this.file.onmessage = null; this.file.onclose = null; }
    this.control = this.file = this.info = null;
    for (const done of this.waiting.values()) done({ t: 'error', message: 'Mất kết nối' });
    this.waiting.clear();
    this.updateButtons();
    ['clipDialog', 'pictureDialog'].forEach((id) => { if ($(id).open) $(id).close(); });
  }

  // forget resets choices when the user starts a new connection by hand.
  forget() { this.prefs = {}; }

  useControl(ch) {
    this.control = ch;
    ch.onmessage = (e) => {
      let m;
      try { m = JSON.parse(e.data); } catch (_) { return; }
      if (m.t === 'info') this.onInfo(m);
      else if (m.t === 'clip') this.onClip(m.s);
      else if (m.t === 'error') toast(m.message);
      else if (m.t === 'bye' && this.onbye) this.onbye(m.message);
    };
    const ready = () => {
      // Re-apply what the user chose before an automatic reconnect.
      if (this.prefs.quality) this.sendQuality(this.prefs.quality, true);
      if (this.prefs.monitor != null) this.sendControl({ t: 'monitor', i: this.prefs.monitor });
      this.updateButtons();
    };
    if (ch.readyState === 'open') ready(); else ch.onopen = ready;
  }

  useFile(ch) {
    this.file = ch;
    ch.binaryType = 'arraybuffer';
    ch.bufferedAmountLowThreshold = 256 * 1024;
    ch.onmessage = (e) => {
      let m;
      try { m = JSON.parse(e.data); } catch (_) { return; }
      const done = this.waiting.get(m.id);
      if (done) { this.waiting.delete(m.id); done(m); }
    };
    this.updateButtons();
  }

  sendControl(msg) {
    if (!this.control || this.control.readyState !== 'open') return false;
    this.control.send(JSON.stringify(msg));
    return true;
  }

  updateButtons() {
    $('tbClipboard').hidden = !this.control;
    $('tbPicture').hidden = !this.control;
    $('tbFile').hidden = !this.file;
  }

  // ---------- clipboard ----------

  onClip(text) {
    this.clipText = text;
    $('clipFromPC').value = text;
    $('clipCopy').disabled = !text;
    toast('📋 Đã nhận clipboard từ máy tính. Chạm để chép.', () => this.copyToPhone());
  }

  async copyToPhone() {
    const text = this.clipText;
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
    } catch (_) {
      // Older WebViews: copy from a selected text field instead.
      const ta = $('clipFromPC');
      ta.value = text;
      ta.select();
      document.execCommand('copy');
      ta.blur();
    }
    toast('Đã chép vào điện thoại.');
  }

  // ---------- picture: quality and monitor ----------

  onInfo(m) {
    this.info = m;
    const current = QUALITY.find((q) => q.fps === m.fps && q.kbps === m.kbps);
    $('qualityList').querySelectorAll('button').forEach((b) => {
      b.classList.toggle('active', !!current && b.dataset.q === current.id);
    });
    $('pictureCurrent').textContent = `Đang dùng: ${m.fps} khung/giây, ${(m.kbps / 1000).toFixed(1)} Mbps` +
      (m.encoder ? `, bộ mã hoá ${m.encoder}` : '');
    const list = $('monitorList');
    list.innerHTML = '';
    (m.monitors || []).forEach((mon) => {
      const b = document.createElement('button');
      b.textContent = `Màn hình ${mon.i + 1}${mon.primary ? ' (chính)' : ''} · ${mon.w}×${mon.h}`;
      b.classList.toggle('active', mon.i === m.monitor);
      b.onclick = () => {
        this.prefs.monitor = mon.i;
        if (this.sendControl({ t: 'monitor', i: mon.i })) toast('Đang chuyển màn hình...');
        $('pictureDialog').close();
      };
      list.appendChild(b);
    });
    $('monitorSection').hidden = (m.monitors || []).length < 2;
  }

  sendQuality(id, silent) {
    const q = QUALITY.find((x) => x.id === id);
    if (!q) return;
    this.prefs.quality = id;
    if (this.sendControl({ t: 'quality', fps: q.fps, kbps: q.kbps }) && !silent) toast(`Chất lượng: ${q.name}`);
  }

  // ---------- files ----------

  sendFiles(files) {
    for (const f of files) this.queue = this.queue.then(() => this.sendFile(f));
    return this.queue;
  }

  async sendFile(file) {
    const row = document.createElement('div');
    row.className = 'transfer';
    row.innerHTML = '<span class="name"></span><progress max="100" value="0"></progress><span class="pct">0%</span>';
    row.querySelector('.name').textContent = file.name;
    $('transfers').appendChild(row);
    $('transfers').hidden = false;
    const setPct = (p) => { row.querySelector('progress').value = p; row.querySelector('.pct').textContent = p + '%'; };
    const finish = (text, ok) => {
      row.querySelector('.pct').textContent = ok ? '✓' : '✕';
      toast(text);
      setTimeout(() => { row.remove(); if (!$('transfers').children.length) $('transfers').hidden = true; }, ok ? 2500 : 6000);
    };

    const ch = this.file;
    if (!ch || ch.readyState !== 'open') { finish('Chưa kết nối, không gửi được file.', false); return; }
    if (file.size > 4 * 1024 ** 3) { finish(`${file.name}: file lớn hơn 4 GB.`, false); return; }

    const id = Math.random().toString(36).slice(2);
    const reply = new Promise((resolve) => this.waiting.set(id, resolve));
    try {
      ch.send(JSON.stringify({ t: 'start', id, name: file.name, size: file.size }));
      for (let off = 0; off < file.size; off += CHUNK) {
        if (ch.bufferedAmount > HIGH_WATER) await drained(ch);
        if (ch.readyState !== 'open') throw new Error('Mất kết nối');
        ch.send(await file.slice(off, off + CHUNK).arrayBuffer());
        setPct(Math.floor(Math.min(off + CHUNK, file.size) / file.size * 100));
      }
      ch.send(JSON.stringify({ t: 'end', id }));
    } catch (e) {
      this.waiting.delete(id);
      finish(`${file.name}: ${e.message || e}`, false);
      return;
    }
    const m = await reply;
    setPct(100);
    if (m.t === 'ok') finish(`Đã lưu vào máy tính: ${m.path}`, true);
    else finish(`${file.name}: ${m.message}`, false);
  }

  // ---------- UI ----------

  bindUI() {
    $('tbClipboard').onclick = () => {
      $('clipFromPC').value = this.clipText;
      $('clipCopy').disabled = !this.clipText;
      $('tbItems').hidden = true;
      $('clipDialog').showModal();
    };
    $('clipCopy').onclick = () => this.copyToPhone();
    $('clipSend').onclick = () => {
      const text = $('clipToPC').value;
      if (!text) return;
      if (new Blob([text]).size > 1024 * 1024) { toast('Đoạn chữ quá dài (tối đa 1 MB).'); return; }
      if (this.sendControl({ t: 'clip', s: text })) {
        toast('Đã gửi. Bấm Ctrl+V trên máy tính để dán.');
        $('clipToPC').value = '';
        $('clipDialog').close();
      }
    };

    const list = $('qualityList');
    QUALITY.forEach((q) => {
      const b = document.createElement('button');
      b.dataset.q = q.id;
      b.innerHTML = '<b></b><small></small>';
      b.querySelector('b').textContent = q.name;
      b.querySelector('small').textContent = q.hint;
      b.onclick = () => { this.sendQuality(q.id); $('pictureDialog').close(); };
      list.appendChild(b);
    });
    $('tbPicture').onclick = () => { $('tbItems').hidden = true; $('pictureDialog').showModal(); };

    $('tbFile').onclick = () => { $('tbItems').hidden = true; $('filePicker').click(); };
    $('filePicker').onchange = () => {
      const files = [...$('filePicker').files];
      $('filePicker').value = '';
      this.sendFiles(files);
    };
  }
}

function drained(ch) {
  return new Promise((resolve) => {
    const done = () => { ch.removeEventListener('bufferedamountlow', done); ch.removeEventListener('close', done); resolve(); };
    ch.addEventListener('bufferedamountlow', done);
    ch.addEventListener('close', done);
  });
}

let toastTimer = null;

// toast shows a short message at the bottom of the screen; onTap makes it clickable.
export function toast(text, onTap) {
  const el = $('toast');
  el.textContent = text;
  el.hidden = false;
  el.onclick = () => { el.hidden = true; if (onTap) onTap(); };
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, onTap ? 6000 : 3500);
}
