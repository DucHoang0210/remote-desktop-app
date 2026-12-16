// Turns touches, mouse and keyboard on the phone into input events for the host.
//
// Trackpad mode (default, like a laptop touchpad):
//   1 finger drag: move the pointer        tap: left click
//   tap then hold and drag: drag            2-finger tap: right click
//   2-finger drag: scroll                   pinch: zoom the view
// Touch mode (point directly at things):
//   tap: click there                        long press: right click there
//   1 finger drag: drag with the left button
//   2-finger drag: scroll (pans instead when zoomed)   pinch: zoom

export const VK = {
  Backspace: 8, Tab: 9, Enter: 13, Shift: 16, Control: 17, Alt: 18, Pause: 19, CapsLock: 20,
  Escape: 27, ' ': 32, PageUp: 33, PageDown: 34, End: 35, Home: 36,
  ArrowLeft: 37, ArrowUp: 38, ArrowRight: 39, ArrowDown: 40, PrintScreen: 44, Insert: 45, Delete: 46,
  Meta: 91, ContextMenu: 93,
  F1: 112, F2: 113, F3: 114, F4: 115, F5: 116, F6: 117, F7: 118, F8: 119, F9: 120, F10: 121, F11: 122, F12: 123,
};
const CODE_VK = {
  Semicolon: 186, Equal: 187, Comma: 188, Minus: 189, Period: 190, Slash: 191, Backquote: 192,
  BracketLeft: 219, Backslash: 220, BracketRight: 221, Quote: 222, Space: 32,
};

export function vkFromKeyboardEvent(e) {
  if (/^Key[A-Z]$/.test(e.code)) return e.code.charCodeAt(3);
  if (/^Digit[0-9]$/.test(e.code)) return e.code.charCodeAt(5);
  if (CODE_VK[e.code]) return CODE_VK[e.code];
  return VK[e.key] || 0;
}

// vkForChar returns the virtual-key code of a letter, digit or space, used for shortcuts like Ctrl+C.
export function vkForChar(ch) {
  const c = ch.toUpperCase();
  if (/^[A-Z0-9]$/.test(c)) return c.charCodeAt(0);
  if (c === ' ') return 32;
  return 0;
}

const TAP_MS = 250, TAP_MOVE = 10, LONG_PRESS_MS = 550, DOUBLE_TAP_MS = 300;

export class InputController {
  constructor({ surface, stage, video, cursor, send }) {
    this.surface = surface;   // element receiving touches (covers the screen)
    this.stage = stage;       // element that is zoomed and panned
    this.video = video;
    this.cursorEl = cursor;   // local pointer shown in trackpad mode
    this.send = send;         // function(eventObject)
    this.mode = 'trackpad';
    this.speed = 1.6;
    this.cursor = { x: 0.5, y: 0.5 };
    this.view = { s: 1, tx: 0, ty: 0 };
    this.touches = null;
    this.lastTapEnd = 0;
    this.pendingMove = null;
    this.bind();
  }

  setMode(mode) {
    this.mode = mode;
    this.cursorEl.hidden = mode !== 'trackpad';
    this.render();
  }

  resetZoom() {
    this.view = { s: 1, tx: 0, ty: 0 };
    this.render();
  }

  // Where the video picture is drawn, in screen pixels, after zoom and pan.
  contentRect() {
    const W = this.surface.clientWidth, H = this.surface.clientHeight;
    const vw = this.video.videoWidth || 16, vh = this.video.videoHeight || 9;
    const scale = Math.min(W / vw, H / vh);
    const w = vw * scale, h = vh * scale;
    const x = (W - w) / 2, y = (H - h) / 2;
    const { s, tx, ty } = this.view;
    return { x: x * s + tx, y: y * s + ty, w: w * s, h: h * s };
  }

  toRemote(px, py) {
    const r = this.contentRect();
    return { x: clamp((px - r.x) / r.w, 0, 1), y: clamp((py - r.y) / r.h, 0, 1) };
  }

  moveTo(x, y) {
    this.cursor = { x, y };
    // Send at most once per animation frame.
    if (!this.pendingMove) {
      this.pendingMove = true;
      requestAnimationFrame(() => {
        this.pendingMove = false;
        this.send({ t: 'move', x: this.cursor.x, y: this.cursor.y });
      });
    }
    this.render();
  }

  click(button = 0) {
    this.send({ t: 'move', x: this.cursor.x, y: this.cursor.y });
    this.send({ t: 'button', b: button, d: true });
    this.send({ t: 'button', b: button, d: false });
  }

  render() {
    const { s, tx, ty } = this.view;
    this.stage.style.transform = `translate(${tx}px, ${ty}px) scale(${s})`;
    if (this.mode === 'trackpad') {
      const r = this.contentRect();
      this.cursorEl.style.transform = `translate(${r.x + this.cursor.x * r.w}px, ${r.y + this.cursor.y * r.h}px)`;
    }
  }

  // Keep the pointer visible when zoomed in trackpad mode.
  follow() {
    if (this.view.s <= 1) return;
    const r = this.contentRect();
    const px = r.x + this.cursor.x * r.w, py = r.y + this.cursor.y * r.h;
    const W = this.surface.clientWidth, H = this.surface.clientHeight, m = 40;
    if (px < m) this.view.tx += m - px;
    if (px > W - m) this.view.tx -= px - (W - m);
    if (py < m) this.view.ty += m - py;
    if (py > H - m) this.view.ty -= py - (H - m);
    this.clampView();
  }

  clampView() {
    const W = this.surface.clientWidth, H = this.surface.clientHeight, v = this.view;
    v.s = clamp(v.s, 1, 6);
    v.tx = clamp(v.tx, W - W * v.s, 0);
    v.ty = clamp(v.ty, H - H * v.s, 0);
  }

  bind() {
    const el = this.surface;
    const opts = { passive: false };
    el.addEventListener('touchstart', (e) => { e.preventDefault(); this.touchStart(e); }, opts);
    el.addEventListener('touchmove', (e) => { e.preventDefault(); this.touchMove(e); }, opts);
    el.addEventListener('touchend', (e) => { e.preventDefault(); this.touchEnd(e); }, opts);
    el.addEventListener('touchcancel', (e) => { e.preventDefault(); this.touchEnd(e); }, opts);

    // Mouse (computer browser or a mouse connected to the phone/tablet): direct control.
    el.addEventListener('mousemove', (e) => { const p = this.toRemote(e.clientX, e.clientY); this.moveTo(p.x, p.y); });
    el.addEventListener('mousedown', (e) => {
      const p = this.toRemote(e.clientX, e.clientY);
      this.moveTo(p.x, p.y);
      this.send({ t: 'button', b: e.button, d: true });
    });
    el.addEventListener('mouseup', (e) => this.send({ t: 'button', b: e.button, d: false }));
    el.addEventListener('contextmenu', (e) => e.preventDefault());
    el.addEventListener('wheel', (e) => {
      e.preventDefault();
      const unit = e.deltaMode === 1 ? 40 : 1;
      this.send({ t: 'wheel', dx: Math.round(e.deltaX * unit), dy: Math.round(-e.deltaY * unit) });
    }, opts);
  }

  touchStart(e) {
    const pts = points(e.touches);
    const now = performance.now();
    if (!this.touches) {
      this.touches = { start: now, startPts: pts, last: pts, max: pts.length, moved: false, gesture: null, dragging: false };
      if (pts.length === 1) this.oneFingerStart(pts[0], now);
    } else {
      this.touches.max = Math.max(this.touches.max, pts.length);
      this.touches.startPts = pts;
      this.touches.last = pts;
      this.touches.gesture = null;
      clearTimeout(this.longPress);
    }
  }

  oneFingerStart(p, now) {
    const t = this.touches;
    if (this.mode === 'trackpad') {
      // Tap then touch again quickly: start a drag (hold the left button).
      if (now - this.lastTapEnd < DOUBLE_TAP_MS) {
        t.dragging = true;
        this.send({ t: 'button', b: 0, d: true });
      }
    } else {
      this.longPress = setTimeout(() => {
        if (this.touches && !this.touches.moved && this.touches.max === 1) {
          const r = this.toRemote(p.x, p.y);
          this.moveTo(r.x, r.y);
          this.click(2);
          this.touches.handled = true;
          navigator.vibrate && navigator.vibrate(30);
        }
      }, LONG_PRESS_MS);
    }
  }

  touchMove(e) {
    const t = this.touches;
    if (!t) return;
    const pts = points(e.touches);
    if (pts.length !== t.last.length) { t.last = pts; return; }

    if (!t.moved && dist(pts[0], t.startPts[0]) > TAP_MOVE) {
      t.moved = true;
      clearTimeout(this.longPress);
      if (this.mode === 'touch' && pts.length === 1 && !t.handled) {
        const r = this.toRemote(t.startPts[0].x, t.startPts[0].y);
        this.moveTo(r.x, r.y);
        this.send({ t: 'move', x: r.x, y: r.y });
        this.send({ t: 'button', b: 0, d: true });
        t.dragging = true;
      }
    }

    if (pts.length === 1) {
      if (this.mode === 'trackpad') {
        const r = this.contentRect();
        const dx = (pts[0].x - t.last[0].x) * this.speed / r.w * this.view.s;
        const dy = (pts[0].y - t.last[0].y) * this.speed / r.h * this.view.s;
        this.moveTo(clamp(this.cursor.x + dx, 0, 1), clamp(this.cursor.y + dy, 0, 1));
        this.follow();
        this.render();
      } else if (t.dragging) {
        const r = this.toRemote(pts[0].x, pts[0].y);
        this.moveTo(r.x, r.y);
      }
    } else if (pts.length >= 2) {
      t.moved = true;
      const d0 = dist(t.last[0], t.last[1]), d1 = dist(pts[0], pts[1]);
      const m0 = mid(t.last[0], t.last[1]), m1 = mid(pts[0], pts[1]);
      if (!t.gesture) {
        const pinch = Math.abs(dist(pts[0], pts[1]) - dist(t.startPts[0], t.startPts[1]));
        const pan = dist(mid(pts[0], pts[1]), mid(t.startPts[0], t.startPts[1]));
        if (pinch > 25) t.gesture = 'zoom';
        else if (pan > 12) t.gesture = (this.mode === 'touch' && this.view.s > 1) ? 'pan' : 'scroll';
      }
      if (t.gesture === 'zoom') {
        const v = this.view, s0 = v.s;
        v.s = clamp(s0 * d1 / d0, 1, 6);
        v.tx = m1.x - (m0.x - v.tx) * (v.s / s0);
        v.ty = m1.y - (m0.y - v.ty) * (v.s / s0);
        this.clampView();
        this.render();
      } else if (t.gesture === 'pan') {
        this.view.tx += m1.x - m0.x;
        this.view.ty += m1.y - m0.y;
        this.clampView();
        this.render();
      } else if (t.gesture === 'scroll') {
        this.scrollAcc = (this.scrollAcc || { x: 0, y: 0 });
        this.scrollAcc.x += (m1.x - m0.x) * 3;
        this.scrollAcc.y += (m1.y - m0.y) * 3;
        const dx = Math.trunc(this.scrollAcc.x), dy = Math.trunc(this.scrollAcc.y);
        if (dx || dy) {
          this.send({ t: 'wheel', dx: -dx, dy });
          this.scrollAcc.x -= dx;
          this.scrollAcc.y -= dy;
        }
      }
    }
    t.last = pts;
  }

  touchEnd(e) {
    const t = this.touches;
    if (!t) return;
    if (e.touches.length > 0) { t.last = points(e.touches); return; }
    clearTimeout(this.longPress);
    const now = performance.now();
    const quick = now - t.start < TAP_MS;

    if (t.dragging) {
      this.send({ t: 'button', b: 0, d: false });
      // A quick tap-tap without movement is a double click.
      if (!t.moved && this.mode === 'trackpad') this.lastTapEnd = 0;
    } else if (!t.moved && !t.handled && quick) {
      if (t.max >= 2) {
        if (this.mode === 'touch') {
          const r = this.toRemote(t.startPts[0].x, t.startPts[0].y);
          this.moveTo(r.x, r.y);
        }
        this.click(2);
      } else if (this.mode === 'trackpad') {
        this.click(0);
        this.lastTapEnd = now;
      } else {
        const r = this.toRemote(t.startPts[0].x, t.startPts[0].y);
        this.moveTo(r.x, r.y);
        this.click(0);
      }
    }
    this.touches = null;
    this.scrollAcc = null;
  }
}

function points(list) {
  return [...list].map((t) => ({ x: t.clientX, y: t.clientY }));
}
function dist(a, b) { return Math.hypot(a.x - b.x, a.y - b.y); }
function mid(a, b) { return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; }
function clamp(v, lo, hi) { return Math.min(Math.max(v, lo), hi); }
