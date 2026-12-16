// A tiny MQTT 3.1.1 client over WebSocket: connect, subscribe and publish at QoS 0.
// That is all the signaling needs, and it avoids bundling a large library.

const enc = new TextEncoder();
const dec = new TextDecoder();

export class MqttClient {
  constructor(url) {
    this.url = url;
    this.handlers = new Map(); // topic -> callback(payloadString)
    this.packetId = 1;
    this.buffer = new Uint8Array(0);
    this.onclose = null;
  }

  connect(timeoutMs = 10000) {
    return new Promise((resolve, reject) => {
      const ws = new WebSocket(this.url, ['mqtt']);
      ws.binaryType = 'arraybuffer';
      this.ws = ws;
      const timer = setTimeout(() => { ws.close(); reject(new Error('Không kết nối được tới máy chủ trung gian')); }, timeoutMs);
      this.connack = (ok) => {
        clearTimeout(timer);
        if (ok) {
          this.ping = setInterval(() => this.send(new Uint8Array([0xc0, 0])), 30000);
          resolve();
        } else {
          reject(new Error('Máy chủ trung gian từ chối kết nối'));
        }
      };
      ws.onopen = () => {
        const clientId = 'rdapp-viewer-' + Math.random().toString(36).slice(2, 12);
        const body = concat(str('MQTT'), new Uint8Array([4, 0x02, 0, 60]), str(clientId));
        this.send(packet(0x10, body));
      };
      ws.onmessage = (e) => this.receive(new Uint8Array(e.data));
      ws.onerror = () => { clearTimeout(timer); reject(new Error('Không kết nối được tới máy chủ trung gian')); };
      ws.onclose = () => { clearInterval(this.ping); if (this.onclose) this.onclose(); };
    });
  }

  subscribe(topic, callback) {
    this.handlers.set(topic, callback);
    const id = this.packetId++ & 0xffff;
    const body = concat(new Uint8Array([id >> 8, id & 0xff]), str(topic), new Uint8Array([0]));
    this.send(packet(0x82, body));
  }

  publish(topic, payload) {
    this.send(packet(0x30, concat(str(topic), enc.encode(payload))));
  }

  close() {
    clearInterval(this.ping);
    if (this.ws && this.ws.readyState <= 1) {
      try { this.send(new Uint8Array([0xe0, 0])); } catch (_) { /* ignore */ }
      this.ws.close();
    }
  }

  send(bytes) {
    if (this.ws.readyState === 1) this.ws.send(bytes);
  }

  receive(chunk) {
    this.buffer = concat(this.buffer, chunk);
    for (;;) {
      const parsed = readPacket(this.buffer);
      if (!parsed) return;
      this.buffer = this.buffer.slice(parsed.end);
      this.handle(parsed.type, parsed.flags, parsed.body);
    }
  }

  handle(type, flags, body) {
    if (type === 2) { // CONNACK
      this.connack(body[1] === 0);
    } else if (type === 3) { // PUBLISH
      const len = (body[0] << 8) | body[1];
      const topic = dec.decode(body.slice(2, 2 + len));
      let offset = 2 + len;
      if ((flags >> 1) & 3) offset += 2; // packet id for QoS > 0
      const cb = this.handlers.get(topic);
      if (cb) cb(dec.decode(body.slice(offset)));
    }
  }
}

function str(s) {
  const b = enc.encode(s);
  return concat(new Uint8Array([b.length >> 8, b.length & 0xff]), b);
}

function packet(header, body) {
  const len = [];
  let n = body.length;
  do {
    let byte = n % 128;
    n = Math.floor(n / 128);
    if (n > 0) byte |= 0x80;
    len.push(byte);
  } while (n > 0);
  return concat(new Uint8Array([header, ...len]), body);
}

function readPacket(buf) {
  if (buf.length < 2) return null;
  let mult = 1, len = 0, i = 1, byte;
  do {
    if (i >= buf.length) return null;
    byte = buf[i++];
    len += (byte & 0x7f) * mult;
    mult *= 128;
  } while (byte & 0x80);
  if (buf.length < i + len) return null;
  return { type: buf[0] >> 4, flags: buf[0] & 0x0f, body: buf.slice(i, i + len), end: i + len };
}

function concat(...parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let off = 0;
  for (const p of parts) { out.set(p, off); off += p.length; }
  return out;
}
