// Encryption for messages sent through the public relay. Must match host/secure.go:
// key = PBKDF2-SHA256(password, "rdapp-key:" + id, 200000 iterations), AES-256-GCM,
// message = base64(12-byte nonce || ciphertext).

const enc = new TextEncoder();
const dec = new TextDecoder();
const keyCache = new Map();

export function cryptoAvailable() {
  return !!(globalThis.crypto && crypto.subtle);
}

export async function deriveKey(id, password) {
  const cacheKey = id + '\n' + password;
  if (keyCache.has(cacheKey)) return keyCache.get(cacheKey);
  const base = await crypto.subtle.importKey('raw', enc.encode(password), 'PBKDF2', false, ['deriveKey']);
  const key = await crypto.subtle.deriveKey(
    { name: 'PBKDF2', hash: 'SHA-256', salt: enc.encode('rdapp-key:' + id), iterations: 200000 },
    base, { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
  keyCache.set(cacheKey, key);
  return key;
}

export async function topicFor(id) {
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', enc.encode('rdapp-topic:' + id)));
  return 'rdapp/v1/' + [...hash.slice(0, 16)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

export async function seal(key, obj) {
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const ct = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce }, key, enc.encode(JSON.stringify(obj))));
  const out = new Uint8Array(nonce.length + ct.length);
  out.set(nonce);
  out.set(ct, nonce.length);
  return toBase64(out);
}

export async function open(key, text) {
  const data = fromBase64(text);
  const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: data.slice(0, 12) }, key, data.slice(12));
  return JSON.parse(dec.decode(plain));
}

export function randomId(n = 16) {
  const chars = 'abcdefghijklmnopqrstuvwxyz0123456789';
  const bytes = crypto.getRandomValues(new Uint8Array(n));
  return [...bytes].map((b) => chars[b % chars.length]).join('');
}

function toBase64(bytes) {
  let s = '';
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s);
}

function fromBase64(text) {
  const s = atob(text);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}
