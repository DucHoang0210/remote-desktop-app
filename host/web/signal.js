// Connection setup with the host, either directly on the local network (HTTP)
// or from anywhere through the public relay (MQTT, end-to-end encrypted).
import { MqttClient } from './mqtt.js';
import { deriveKey, topicFor, seal, open, randomId, cryptoAvailable } from './secure.js';

export const DEFAULT_BROKER = 'wss://broker.emqx.io:8084/mqtt';

// Direct mode: computer.host is an address like "192.168.1.10:8080" (or a full URL).
class LanTransport {
  constructor(host, password) {
    let base = host.trim();
    if (!/^https?:\/\//.test(base)) base = 'http://' + base;
    const u = new URL(base);
    if (!u.port && u.protocol === 'http:') u.port = '8080';
    this.url = u.origin + '/api/signal';
    this.password = password;
  }
  async open() {}
  async request(msg) {
    let res;
    try {
      res = await fetch(this.url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ password: this.password, msg }),
      });
    } catch (e) {
      throw new Error('Không kết nối được tới ' + this.url.replace('/api/signal', '') + '. Kiểm tra địa chỉ IP và phần mềm trên máy tính.');
    }
    if (res.status === 401) throw new Error('Sai mật khẩu');
    if (!res.ok) throw new Error(await res.text());
    return res.json();
  }
  close() {}
}

// Internet mode: computer.id is the 9-digit ID shown by the host.
class RelayTransport {
  constructor(id, password, broker) {
    this.id = id.replace(/\D/g, '');
    this.password = password;
    this.broker = broker || DEFAULT_BROKER;
    this.sid = randomId(20);
    this.waiting = null;
  }
  async open() {
    if (!cryptoAvailable()) {
      throw new Error('Trình duyệt này không hỗ trợ mã hoá (cần mở bằng app, HTTPS hoặc localhost).');
    }
    this.key = await deriveKey(this.id, this.password);
    this.topic = await topicFor(this.id);
    this.mqtt = new MqttClient(this.broker);
    await this.mqtt.connect();
    this.mqtt.subscribe(this.topic + '/resp/' + this.sid, async (payload) => {
      let msg;
      try { msg = await open(this.key, payload); } catch (_) { return; }
      if (msg.sid === this.sid && this.waiting) this.waiting(msg);
    });
    // Give the broker a moment to register the subscription before the first request.
    await new Promise((r) => setTimeout(r, 300));
  }
  async request(msg, timeoutMs = 15000) {
    msg = { ...msg, sid: this.sid, ts: Date.now(), nonce: randomId(16) };
    const reply = new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.waiting = null;
        reject(new Error('Máy tính không phản hồi. Kiểm tra ID, mật khẩu và phần mềm trên máy tính có đang chạy không.'));
      }, timeoutMs);
      this.waiting = (m) => { clearTimeout(timer); this.waiting = null; resolve(m); };
    });
    this.mqtt.publish(this.topic + '/req', await seal(this.key, msg));
    return reply;
  }
  close() {
    if (this.mqtt) this.mqtt.close();
  }
}

export function isAddress(target) {
  const t = target.trim();
  return /[.:a-zA-Z]/.test(t.replace(/\s/g, ''));
}

// connect sets up WebRTC with the host and returns { pc, stream, input, channels }.
// channels holds every data channel by label ("input", "control", "file");
// session.onchannel(channel) is called for channels that open later.
// Older hosts only have "input".
export async function connect(computer, { broker, onState } = {}) {
  const transport = isAddress(computer.target)
    ? new LanTransport(computer.target, computer.password)
    : new RelayTransport(computer.target, computer.password, broker);
  const sid = transport.sid || randomId(20);
  const step = (s) => onState && onState(s);

  try {
    step('Đang tìm máy tính...');
    await transport.open();
    const offer = await transport.request({ type: 'hello', sid });
    if (offer.type === 'error') throw new Error(offer.message);

    step('Đang thiết lập kết nối...');
    const pc = new RTCPeerConnection({ iceServers: offer.iceServers || [] });
    const gotStream = new Promise((resolve) => {
      pc.ontrack = (e) => resolve(e.streams[0] || new MediaStream([e.track]));
    });
    const session = { pc, channels: {}, onchannel: null };
    const gotInput = new Promise((resolve) => {
      pc.ondatachannel = (e) => {
        const ch = e.channel;
        session.channels[ch.label] = ch;
        if (ch.label === 'input') resolve(ch);
        else if (session.onchannel) session.onchannel(ch);
      };
    });

    await pc.setRemoteDescription({ type: 'offer', sdp: offer.sdp });
    for (const r of pc.getReceivers()) {
      // Show each frame as soon as it arrives: lowest latency.
      if ('jitterBufferTarget' in r) r.jitterBufferTarget = 0;
      if ('playoutDelayHint' in r) r.playoutDelayHint = 0;
    }
    await pc.setLocalDescription(await pc.createAnswer());
    await iceGatheringComplete(pc, 3000);

    const ok = await transport.request({ type: 'answer', sid, sdp: pc.localDescription.sdp });
    if (ok.type === 'error') { pc.close(); throw new Error(ok.message); }

    step('Đang chờ hình ảnh...');
    const timeout = (ms) => new Promise((_, reject) => setTimeout(() => reject(new Error(
      'Không thiết lập được kết nối trực tiếp tới máy tính (mạng chặn). Xem mục "Khắc phục sự cố" trong hướng dẫn.')), ms));
    const [stream, input] = await Promise.race([Promise.all([gotStream, gotInput]), timeout(20000)]);
    return Object.assign(session, { stream, input });
  } finally {
    transport.close();
  }
}

function iceGatheringComplete(pc, maxMs) {
  if (pc.iceGatheringState === 'complete') return Promise.resolve();
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, maxMs);
    pc.addEventListener('icegatheringstatechange', () => {
      if (pc.iceGatheringState === 'complete') { clearTimeout(timer); resolve(); }
    });
  });
}
