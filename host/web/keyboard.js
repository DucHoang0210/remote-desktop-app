// Keyboard input: the phone's on-screen keyboard (including Vietnamese input
// methods), a bar of special keys with sticky modifiers, and physical keyboards.
import { VK, vkFromKeyboardEvent, vkForChar } from './input.js';

const SENTINEL = ' '; // keeps something in the box so Backspace always produces an event

export class KeyboardController {
  constructor({ textarea, bar, send }) {
    this.box = textarea;
    this.bar = bar;
    this.send = send;
    this.sticky = new Set(); // VK codes of modifiers waiting for the next key
    this.prev = SENTINEL;
    this.composing = false;
    this.reset();
    this.bindTextarea();
    this.bindBar();
    this.bindPhysical();
  }

  toggle() {
    if (document.activeElement === this.box) this.box.blur();
    else this.box.focus();
  }

  reset() {
    this.box.value = SENTINEL;
    this.prev = SENTINEL;
  }

  key(vk) {
    this.send({ t: 'key', vk, d: true });
    this.send({ t: 'key', vk, d: false });
  }

  // Press vk together with the sticky modifiers (and extra ones), then release everything.
  combo(vk, extra = []) {
    const mods = [...new Set([...this.sticky, ...extra])];
    for (const m of mods) this.send({ t: 'key', vk: m, d: true });
    this.key(vk);
    for (const m of mods.reverse()) this.send({ t: 'key', vk: m, d: false });
    this.clearSticky();
  }

  clearSticky() {
    this.sticky.clear();
    this.bar.querySelectorAll('[data-mod]').forEach((b) => b.classList.remove('active'));
  }

  typeText(text) {
    if (!text) return;
    if (this.sticky.size && text.length === 1 && vkForChar(text)) {
      this.combo(vkForChar(text));
    } else {
      this.send({ t: 'text', s: text });
    }
  }

  bindTextarea() {
    const box = this.box;
    box.addEventListener('compositionstart', () => { this.composing = true; });
    box.addEventListener('compositionend', () => { this.composing = false; this.sync(); });
    box.addEventListener('input', () => this.sync());
    box.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        this.sticky.size ? this.combo(VK.Enter) : this.key(VK.Enter);
        this.reset();
      } else if (e.key === 'Tab') {
        e.preventDefault();
        this.combo(VK.Tab);
      } else if (e.key.startsWith('Arrow') || e.key === 'Escape' || e.key === 'Delete') {
        e.preventDefault();
        this.combo(VK[e.key]);
      }
    });
    box.addEventListener('blur', () => this.reset());
  }

  // Compare the box with what it held before and replay the difference on the
  // computer: backspaces for removed characters, then the new text. This works
  // with input methods that rewrite earlier letters (e.g. Telex "aa" -> "â").
  sync() {
    const now = this.box.value;
    const old = this.prev;
    let i = 0;
    while (i < old.length && i < now.length && old[i] === now[i]) i++;
    const removed = [...old.slice(i)].length;
    const added = now.slice(i);
    for (let k = 0; k < removed; k++) this.key(VK.Backspace);
    this.typeText(added);
    this.prev = now;
    if (!now.startsWith(SENTINEL) || (!this.composing && now.length > 200)) this.reset();
  }

  bindBar() {
    this.bar.addEventListener('click', (e) => {
      const b = e.target.closest('button');
      if (!b) return;
      e.preventDefault();
      if (b.dataset.mod) {
        const vk = Number(b.dataset.mod);
        if (this.sticky.has(vk)) this.sticky.delete(vk); else this.sticky.add(vk);
        b.classList.toggle('active', this.sticky.has(vk));
      } else if (b.dataset.key) {
        this.combo(VK[b.dataset.key] || Number(b.dataset.key));
      } else if (b.dataset.combo) {
        const keys = b.dataset.combo.split('+').map((k) => VK[k] || vkForChar(k));
        const main = keys.pop();
        this.combo(main, keys);
      }
    });
    // Keep the on-screen keyboard open when tapping the bar.
    this.bar.addEventListener('mousedown', (e) => e.preventDefault());
    this.bar.addEventListener('touchstart', (e) => { if (e.target.closest('button')) e.preventDefault(); e.target.closest('button')?.click(); }, { passive: false });
  }

  // A physical keyboard (computer browser, or Bluetooth keyboard on the phone)
  // when the text box is not focused: send real key presses.
  bindPhysical() {
    const handler = (e, down) => {
      if (document.activeElement === this.box || !this.active) return;
      if (e.target.closest && e.target.closest('input, textarea, select')) return;
      const vk = vkFromKeyboardEvent(e);
      if (!vk) return;
      e.preventDefault();
      this.send({ t: 'key', vk, d: down });
    };
    window.addEventListener('keydown', (e) => handler(e, true));
    window.addEventListener('keyup', (e) => handler(e, false));
  }
}
