// Drives the web client in headless Chrome. Started by TestBrowserEndToEnd.
// Usage: node browser.mjs <pageURL> <brokerURL> <id> <password> <lanHost>
import puppeteer from 'puppeteer-core';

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

  await page.evaluate(() => document.getElementById('tbDisconnect').click());
  step('disconnected');

  // ---- LAN mode (direct HTTP) ----
  await connectTo(1);
  await page.evaluate(() => document.getElementById('tbDisconnect').click());
  step('LAN mode OK');
} finally {
  await browser.close();
}
