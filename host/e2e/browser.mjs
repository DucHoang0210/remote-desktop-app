// Drives the web client in headless Chrome. Started by TestBrowserEndToEnd.
// Usage: node browser.mjs <pageURL> <brokerURL> <id> <password> <lanHost>
import puppeteer from 'puppeteer-core';
import { randomBytes } from 'node:crypto';
import { readFileSync, writeFileSync, mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const [pageURL, brokerURL, id, password, lanHost] = process.argv.slice(2);
const chrome = process.env.CHROME_PATH || '/usr/bin/google-chrome';

const browser = await puppeteer.launch({
  executablePath: chrome,
  headless: true,
  args: ['--no-sandbox', '--no-proxy-server', '--autoplay-policy=no-user-gesture-required',
    '--disable-features=WebRtcHideLocalIpsWithMdns', '--touch-events=enabled'],
});

function step(msg) { console.log('•', msg); }

try {
  const page = await browser.newPage();
  page.on('console', (m) => console.log('  [page]', m.text()));
  page.on('pageerror', (e) => console.log('  [page error]', e.message));
  await page.setViewport({ width: 844, height: 390, isMobile: true, hasTouch: true });

  await page.goto(pageURL);
  await page.evaluate((broker, id, password, lanHost) => {
    localStorage.setItem('settings', JSON.stringify({ broker, mode: 'trackpad', speed: 1.6 }));
    localStorage.setItem('computers', JSON.stringify([
      { name: 'Qua Internet', target: id, password },
      { name: 'Qua LAN', target: lanHost, password },
    ]));
  }, brokerURL, id, password, lanHost);
  await page.reload();

  async function connectTo(index) {
    await page.evaluate((i) => document.querySelectorAll('#computers li .primary')[i].click(), index);
    await page.waitForFunction(() => {
      const v = document.getElementById('video');
      return !document.getElementById('viewer').hidden && v.videoWidth > 0 && v.currentTime > 0.2;
    }, { timeout: 30000 }).catch(async (e) => {
      const err = await page.$eval('#homeError', (el) => el.textContent);
      throw new Error('video did not start: ' + (err || e.message));
    });
    const size = await page.$eval('#video', (v) => `${v.videoWidth}x${v.videoHeight}`);
    step(`video playing ${size}`);
  }

  const cdp = await page.createCDPSession();
  async function touch(type, pts) {
    await cdp.send('Input.dispatchTouchEvent', { type, touchPoints: pts.map(([x, y], i) => ({ x, y, id: i })) });
  }

  const shots = process.env.SCREENSHOT_DIR;
  if (shots) await page.screenshot({ path: shots + '/home.png' });

  // ---- Internet mode (through the relay) ----
  await connectTo(0);

  // Trackpad: tap = left click.
  await touch('touchStart', [[400, 200]]);
  await touch('touchEnd', []);
  await new Promise((r) => setTimeout(r, 400));
  // Two-finger tap = right click.
  await touch('touchStart', [[400, 200], [460, 200]]);
  await touch('touchEnd', []);
  // Two-finger drag = scroll.
  await touch('touchStart', [[400, 150], [460, 150]]);
  for (let y = 150; y <= 260; y += 10) await touch('touchMove', [[400, y], [460, y]]);
  await touch('touchEnd', []);
  step('touch gestures sent');

  // On-screen keyboard: type Vietnamese text, then Enter.
  await page.evaluate(() => document.getElementById('tbKeyboard').click());
  await page.focus('#kbd');
  await page.keyboard.sendCharacter('Việt');
  await page.keyboard.press('Enter');
  step('keyboard input sent');
  if (shots) {
    await page.evaluate(() => { document.getElementById('tbMenu').click(); document.getElementById('stats').hidden = false; });
    await new Promise((r) => setTimeout(r, 2500));
    await page.screenshot({ path: shots + '/viewer.png' });
  }
  await new Promise((r) => setTimeout(r, 500));

  // ---- v2: control and file channels ----
  await page.waitForFunction(() => !document.getElementById('tbClipboard').hidden &&
    !document.getElementById('tbFile').hidden, { timeout: 10000 });

  // Clipboard, computer -> phone (the Go test writes it after the Enter key above).
  await page.waitForFunction(() => document.getElementById('clipFromPC').value === 'chữ từ máy tính', { timeout: 10000 });
  step('clipboard received from computer');
  // Clipboard, phone -> computer.
  await page.evaluate(() => {
    document.getElementById('tbClipboard').click();
    document.getElementById('clipToPC').value = 'chữ từ điện thoại';
  });
  if (shots) { await new Promise((r) => setTimeout(r, 300)); await page.screenshot({ path: shots + '/clipboard.png' }); }
  await page.evaluate(() => document.getElementById('clipSend').click());
  step('clipboard sent to computer');

  // Picture quality: switch preset, the video must keep playing on the same connection.
  const pcBefore = await page.evaluate(() => window.rdapp.session.pc.connectionState);
  await page.evaluate(() => document.getElementById('tbPicture').click());
  if (shots) { await new Promise((r) => setTimeout(r, 300)); await page.screenshot({ path: shots + '/picture.png' }); }
  await page.evaluate(() => document.querySelector('#qualityList button[data-q="low"]').click());
  await page.waitForFunction(() => document.getElementById('pictureCurrent').textContent.includes('2.5 Mbps'), { timeout: 10000 });
  const t0 = await page.$eval('#video', (v) => v.currentTime);
  await page.waitForFunction((t) => document.getElementById('video').currentTime > t + 1, { timeout: 10000 }, t0);
  step(`quality changed, video still playing (connection ${pcBefore})`);

  // Send a 3 MB file and compare what the computer saved.
  const dir = mkdtempSync(join(tmpdir(), 'rd-e2e-'));
  const src = join(dir, 'tai-lieu.bin'); // ASCII: puppeteer's uploadFile drops non-ASCII paths
  const content = randomBytes(3 * 1024 * 1024 + 123);
  writeFileSync(src, content);
  const picker = await page.$('#filePicker');
  await picker.uploadFile(src);
  await page.waitForFunction(() => document.getElementById('toast').textContent.startsWith('Đã lưu vào máy tính: '), { timeout: 30000 })
    .catch(async (e) => {
      const info = await page.evaluate(() => document.getElementById('toast').textContent + ' | ' + document.getElementById('transfers').textContent);
      throw new Error('file not saved: ' + info);
    });
  const saved = (await page.$eval('#toast', (el) => el.textContent)).replace('Đã lưu vào máy tính: ', '');
  if (!readFileSync(saved).equals(content)) throw new Error('saved file differs: ' + saved);
  step('file sent: ' + saved);

  // Automatic reconnect: drop the connection without the user asking.
  await page.evaluate(() => { window.rdapp.features.prefs.quality = 'low'; window.rdapp.session.input.close(); });
  await page.waitForFunction(() => document.getElementById('connectingText').textContent.includes('kết nối lại'), { timeout: 5000 });
  step('reconnecting...');
  await page.waitForFunction(() => {
    const v = document.getElementById('video');
    return window.rdapp.session && window.rdapp.session.input.readyState === 'open' && v.currentTime > 0.2 &&
      document.getElementById('connecting').hidden && !document.getElementById('viewer').hidden;
  }, { timeout: 30000 });
  await page.waitForFunction(() => document.getElementById('pictureCurrent').textContent.includes('2.5 Mbps'), { timeout: 10000 });
  step('reconnected automatically, quality kept');

  await page.evaluate(() => document.getElementById('tbDisconnect').click());
  await new Promise((r) => setTimeout(r, 1500));
  if (await page.$eval('#home', (el) => el.hidden)) throw new Error('did not go home after disconnect');
  step('disconnected');

  // ---- LAN mode (direct HTTP) ----
  await connectTo(1);
  await page.evaluate(() => document.getElementById('tbDisconnect').click());
  step('LAN mode OK');
} finally {
  await browser.close();
}
