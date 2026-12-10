// Exercises the daily calendar through a real browser input path, ending only
// when the rover reaches the finish and its date-specific completion is saved.
// Run with Playwright/Chromium available: node tests/visual/daily-flow.cjs
const { chromium } = require('playwright');
const { spawn } = require('node:child_process');
const { mkdir } = require('node:fs/promises');
const assert = require('node:assert/strict');
const path = require('node:path');

const base = 'http://127.0.0.1:18765';
const output = path.resolve('test-results/visual');
const dates = { heavyWorld: 6, craterCountry: 8, softSand: 9, jumpsAndBanks: 10 };

(async () => {
  await mkdir(output, { recursive: true });
  const server = spawn('python3', ['-m', 'http.server', '18765', '--bind', '127.0.0.1', '--directory', 'web'], { stdio: 'ignore' });
  let browser;
  try {
    for (let i = 0; i < 100; i++) {
      try { if ((await fetch(base)).ok) break; } catch (_) {}
      if (i === 99) throw new Error('Static server did not start');
      await new Promise(r => setTimeout(r, 100));
    }
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || '/usr/bin/chromium', args: ['--no-sandbox', '--use-gl=angle', '--use-angle=swiftshader'] });

    for (const size of [{ name: 'desktop', width: 960, height: 540, touch: false }, { name: 'phone-landscape', width: 844, height: 390, touch: true }]) {
      const context = await browser.newContext({ viewport: { width: size.width, height: size.height }, deviceScaleFactor: 1, hasTouch: size.touch, isMobile: size.touch });
      const page = await context.newPage();
      const cdp = size.touch ? await context.newCDPSession(page) : null;
      await page.addInitScript(() => {
        // Isolated test profile with one campaign win to unlock the real daily
        // entry. It is never connected to a player's saved browser data.
        localStorage.setItem('hm.hm.progress', JSON.stringify({ levels: { '1': { stars: 1, score: 100 } }, labels: {} }));
        let bridge; window.__scenes = [];
        Object.defineProperty(window, 'haphazard', { configurable: true, get: () => bridge, set: value => {
          bridge = value; const emit = value.emit;
          value.emit = (event, payload) => { if (event === 'scene') window.__scenes.push(JSON.parse(payload).name); return emit(event, payload); };
        } });
      });
      const scale = Math.min(size.width / 960, size.height / 540);
      const ox = (size.width - 960 * scale) / 2;
      const oy = (size.height - 540 * scale) / 2;
      const overscanX = (size.width / scale - 960) / 2;
      const overscanY = (size.height / scale - 540) / 2;
      const point = (x, y) => ({ x: ox + x * scale, y: oy + y * scale });
      const datePoint = day => {
        const index = 1 + day - 1; // December 2026 begins on Tuesday, Monday first.
        return [28 + (index % 7) * 82 + 39, 164 + Math.floor(index / 7) * 52 + 24];
      };
      const click = async (x, y) => {
        const p = point(x, y);
        if (cdp) {
          await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ id: 1, x: p.x, y: p.y }] });
          await page.waitForTimeout(100);
        }
        else await page.mouse.move(p.x, p.y), await page.mouse.down();
        if (cdp) await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
        else await page.mouse.up();
        await page.waitForTimeout(220);
      };
      const screenshot = async name => {
        await page.waitForTimeout(350);
        await page.screenshot({ path: path.join(output, `${size.name}-daily-${name}.png`) });
      };
      const waitScene = async name => page.waitForFunction(n => window.__scenes.at(-1) === n, name, { timeout: 30000 });
      await page.goto(`${base}/?scene=map`);
      await page.waitForSelector('canvas', { state: 'visible' });
      await waitScene('map');
      await click(478, 496); // Daily Missions on the actual map entry
      await waitScene('daily');
      await click(...datePoint(6)); // Dec 6: heavy world
      await click(776, 416); // play the selected date
      await waitScene('daily-briefing');
      await screenshot('briefing');
      await click(806, 500); // Start Mission
      await waitScene('build');
      // Assemble a connected rover through the actual tray and grid controls.
      for (const [tx, ty, cx, cy] of [[240, 478, 246, 334], [130, 478, 298, 334], [130, 478, 350, 334], [130, 478, 298, 282], [350, 478, 402, 334], [460, 478, 350, 282]]) {
        await click(tx, ty); await click(cx, cy);
      }
      await click(855, 478); // GO
      await waitScene('launch');
      await click(833, 500); // Send it out
      await waitScene('run');
      await screenshot('venus-rover');
      // Keep the real thumbstick pushed right until the actual finish event.
      if (cdp) {
        const home = point(120 - overscanX, 428 + overscanY);
        const drive = point(170 - overscanX, 428 + overscanY);
        await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ id: 8, x: home.x, y: home.y }] });
        await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ id: 8, x: drive.x, y: drive.y }] });
      } else {
        const home = point(120, 428), drive = point(180, 428);
        await page.mouse.move(home.x, home.y); await page.mouse.down(); await page.mouse.move(drive.x, drive.y, { steps: 4 });
      }
      const until = Date.now() + 50000;
      while (Date.now() < until && await page.evaluate(() => window.__scenes.at(-1)) !== 'result') await page.waitForTimeout(350);
      if (cdp) await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
      else await page.mouse.up();
      await waitScene('result');
      await screenshot('result');
      const progress = await page.evaluate(() => JSON.parse(localStorage.getItem('hm.hm.progress')));
      assert.ok(progress.levels['120261206']?.stars > 0, `${size.name}: daily completion was not saved under Dec 6's stable ID`);
      await click(788, 500); // Back to Daily Missions
      await waitScene('daily');
      await click(...datePoint(6));
      await screenshot('calendar-completed');
      assert.deepEqual((await page.evaluate(() => window.__scenes)).slice(0, 6), ['map', 'daily', 'daily-briefing', 'build', 'launch', 'run']);
      console.log(`PASS ${size.name}: map entry → briefing → build → rover drive → result → saved calendar`);
      await context.close();
    }

    // Render a few other reusable terrain profiles in the actual rover bay so
    // their palette and landforms are inspected alongside the Venus setting.
    const context = await browser.newContext({ viewport: { width: 960, height: 540 }, deviceScaleFactor: 1 });
    const page = await context.newPage();
    await page.addInitScript(() => { let bridge; window.__scenes = []; Object.defineProperty(window, 'haphazard', { configurable: true, get: () => bridge, set: value => { bridge = value; const emit = value.emit; value.emit = (e,p) => { if(e==='scene') window.__scenes.push(JSON.parse(p).name); return emit(e,p); }; } }); });
    const click = async (x,y) => { await page.mouse.click(x,y); await page.waitForTimeout(220); };
    for (const [date, name] of [[8, 'crater'], [9, 'quicksand'], [10, 'jumps-banks']]) {
      await page.goto(`${base}/?scene=daily`); await page.waitForSelector('canvas'); await waitNamed(page, 'daily');
      const index = 1 + date - 1;
      await click(28 + (index % 7) * 82 + 39, 164 + Math.floor(index / 7) * 52 + 24);
      await click(776, 416); await waitNamed(page, 'daily-briefing'); await click(806, 500); await waitNamed(page, 'build');
      await page.waitForTimeout(350); await page.screenshot({ path: path.join(output, `desktop-daily-terrain-${name}.png`) });
    }
    await context.close();
  } finally {
    if (browser) await browser.close();
    server.kill();
  }
})().catch(e => { console.error(e); process.exitCode = 1; });

async function waitNamed(page, name) {
  await page.waitForFunction(n => window.__scenes.at(-1) === n, name, { timeout: 30000 });
}
