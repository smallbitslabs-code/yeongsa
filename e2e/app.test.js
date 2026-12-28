// End to end: generate tiny videos, run prep, start the server, use a browser.
import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const root = new URL('..', import.meta.url).pathname;
const work = mkdtempSync(join(tmpdir(), 'yeongsa-e2e-'));
const media = join(work, 'media');

function video(path, languages = []) {
  const audio = languages.length ? languages : ['eng'];
  const inputs = audio.flatMap((_, i) => ['-f', 'lavfi', '-i', `sine=frequency=${440 + 200 * i}:duration=40`]);
  const maps = audio.flatMap((lang, i) => ['-map', `${i + 1}:a`, `-metadata:s:a:${i}`, `language=${lang}`]);
  execFileSync('ffmpeg', ['-v', 'error', '-y', '-f', 'lavfi', '-i', 'testsrc=size=320x180:rate=25:duration=40',
    ...inputs, '-map', '0:v', ...maps, '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-g', '50', '-c:a', 'aac',
    '-movflags', '+faststart', path]);
}

let server, browser, base;

test.before(async () => {
  const film = join(media, 'movies', 'Test Film (2020)');
  const season = join(media, 'tv', 'Test Show (2021)', 'Season 1');
  mkdirSync(film, { recursive: true });
  mkdirSync(season, { recursive: true });
  video(join(film, 'Test Film (2020).mp4'));
  writeFileSync(join(film, 'Test Film (2020).en.srt'), '1\n00:00:01,000 --> 00:00:30,000\nHello, world\n');
  video(join(season, 'Test Show S01E01 - Pilot.mp4'), ['eng', 'rus']);
  video(join(season, 'Test Show S01E02.mp4'));

  for (const name of ['web', 'prep']) {
    execFileSync('go', ['build', '-o', join(work, name), `./cmd/${name}`], { cwd: root });
  }
  execFileSync(join(work, 'prep'), ['-media', media], { env: { PATH: process.env.PATH } });

  server = spawn(join(work, 'web'), ['-media', media, '-listen', '127.0.0.1:0'],
    { env: { PATH: process.env.PATH, TZ: 'Asia/Seoul' } });
  base = await new Promise((resolve, reject) => {
    let log = '';
    server.stderr.on('data', (chunk) => {
      log += chunk;
      const match = log.match(/listening on (\S+)/);
      if (match) resolve(`http://${match[1]}`);
    });
    server.on('exit', () => reject(new Error(log)));
  });
  browser = await chromium.launch();
});

test.after(async () => {
  await browser?.close();
  server?.kill();
  rmSync(work, { recursive: true, force: true });
});

async function open() {
  const context = await browser.newContext({ colorScheme: 'light' });
  const page = await context.newPage();
  const problems = [];
  page.on('console', (m) => m.type() === 'error' && problems.push(m.text()));
  page.on('pageerror', (e) => problems.push(e.message));
  await page.goto(base);
  return { page, problems, context };
}

const names = (page) => page.locator('.grid .name').allTextContents();
const playing = (page) =>
  page.waitForFunction(() => document.querySelector('video')?.currentTime > 0.5, null, { timeout: 15000 });
const seek = (page, seconds) =>
  page.evaluate(async (s) => {
    const v = document.querySelector('video');
    v.pause();
    await new Promise((r) => { v.addEventListener('seeked', r, { once: true }); v.currentTime = s; });
  }, seconds);

test('browse, filter and switch theme', async () => {
  const { page, problems, context } = await open();
  await page.waitForSelector('.grid .card');
  assert.deepEqual(await names(page), ['Test Film', 'Test Show']);
  assert.equal(await page.locator('.continue').count(), 0);
  assert.equal(await page.locator('.card .badge').textContent(), '2');

  await page.click('text=Movies');
  await page.waitForFunction(() => document.querySelectorAll('.grid .card').length === 1);
  assert.deepEqual(await names(page), ['Test Film']);

  await page.click('#theme');
  await page.reload();
  assert.equal(await page.getAttribute('html', 'data-theme'), 'dark');
  assert.deepEqual(problems, []);
  await context.close();
});

test('play a film, resume it and finish it', async () => {
  const { page, problems, context } = await open();
  await page.click('.card:has-text("Test Film")');
  await playing(page);
  assert.equal(await page.locator('video track').getAttribute('srclang'), 'en');
  await seek(page, 20);
  await page.click('.back');

  await page.waitForSelector('.continue .card');
  assert.equal(await page.locator('.grid .card:has-text("Test Film") .line').count(), 1);
  await page.click('.continue .card');
  await page.waitForFunction(() => document.querySelector('video')?.currentTime >= 20);

  await seek(page, 39);
  await page.click('.back');
  await page.waitForSelector('.grid .card:has-text("Test Film") .check');
  assert.equal(await page.locator('.continue').count(), 0);
  assert.deepEqual(problems, []);
  await context.close();
});

test('play an episode with two languages, then offer the next one', async () => {
  const { page, problems, context } = await open();
  await page.click('.card:has-text("Test Show")');
  await page.waitForSelector('.episode');
  assert.equal(await page.locator('.episode').count(), 2);

  await page.click('.episode:has-text("Pilot")');
  await playing(page);
  await page.waitForSelector('.audio select');
  assert.deepEqual(await page.locator('.audio option').allTextContents(), ['English', 'Russian']);
  await page.selectOption('.audio select', { label: 'Russian' });
  const before = await page.evaluate(() => document.querySelector('video').currentTime);
  await page.waitForFunction((t) => document.querySelector('video').currentTime > t + 1, before);

  await seek(page, 39);
  await page.goto(base);
  await page.waitForSelector('.continue .card');
  assert.match(await page.locator('.continue .card .sub').textContent(), /S1:E2/);
  assert.equal(await page.locator('.grid .card:has-text("Test Show") .badge').textContent(), '1');

  await page.click('.continue-toggle');
  await page.reload();
  await page.waitForSelector('.grid .card');
  assert.equal(await page.getAttribute('.continue-toggle', 'aria-expanded'), 'false');
  assert.deepEqual(problems, []);
  await context.close();
});

test('footer names the app, its version and when the library was scanned', async () => {
  const { page, problems, context } = await open();
  await page.waitForSelector('.grid .card');
  assert.match(await page.locator('#about').textContent(),
    /^Yeongsa \(영사\) is Korean for film projection · version \d+\.\d+\.\d+\S* · library updated \d{1,2} \w{3} \d{4}, \d\d:\d\d KST$/);
  assert.equal(await page.locator('footer details').count(), 0);
  assert.deepEqual(problems, []);
  await context.close();
});

test('a large library wraps into rows and every tile is the same poster shape', async () => {
  for (const width of [1280, 390]) {
    const context = await browser.newContext({ viewport: { width, height: 800 } });
    const page = await context.newPage();
    await page.route('**/catalog.json', async (route) => {
      const catalog = await (await route.fetch()).json();
      const [film] = catalog.movies;
      catalog.movies = Array.from({ length: 30 }, (_, i) => ({ ...film, id: `m${i}`, title: `Film ${i}` }));
      await route.fulfill({ json: catalog });
    });
    await page.addInitScript(() => localStorage.setItem('yeongsa.progress.v1', JSON.stringify(
      Object.fromEntries(Array.from({ length: 12 }, (_, i) =>
        [`m${i}`, { at: Date.now() - i, last: `m${i}`, items: { [`m${i}`]: { t: 20, done: false } } }])))));
    await page.goto(base);
    await page.waitForSelector('.continue .card');

    const boxes = (selector) => page.locator(selector).evaluateAll((nodes) => nodes.map((n) => {
      const r = n.getBoundingClientRect();
      return { top: Math.round(r.top), width: Math.round(r.width), height: Math.round(r.height) };
    }));
    const grid = await boxes('.grid .art');
    const row = await boxes('.continue .art');
    assert.ok(new Set(grid.map((b) => b.top)).size > 3, `library rows at ${width}px`);
    assert.equal(new Set(row.map((b) => b.top)).size, 1, 'continue watching stays on one line');
    const sizes = new Set([...grid, ...row].map((b) => `${b.width}x${b.height}`));
    assert.equal(sizes.size, 1, `tile sizes at ${width}px: ${[...sizes]}`);
    assert.ok(Math.abs(grid[0].height / grid[0].width - 1.5) < 0.02, 'portrait 2:3');
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
    assert.ok(overflow <= 0, `page scrolls sideways by ${overflow}px`);
    await context.close();
  }
});

test('continue watching is one line with its own scroller, above a labelled library', async () => {
  for (const [width, started] of [[1280, 12], [390, 12], [1280, 2]]) {
    const context = await browser.newContext({ viewport: { width, height: 700 } });
    const page = await context.newPage();
    const problems = [];
    page.on('pageerror', (e) => problems.push(e.message));
    page.on('console', (m) => m.type() === 'error' && problems.push(m.text()));
    await page.route('**/catalog.json', async (route) => {
      const catalog = await (await route.fetch()).json();
      const [film] = catalog.movies;
      catalog.movies = Array.from({ length: 30 }, (_, i) => ({ ...film, id: `m${i}`, title: `Film ${i}` }));
      await route.fulfill({ json: catalog });
    });
    await page.addInitScript((n) => localStorage.setItem('yeongsa.progress.v1', JSON.stringify(
      Object.fromEntries(Array.from({ length: n }, (_, i) =>
        [`m${i}`, { at: Date.now() - i, last: `m${i}`, items: { [`m${i}`]: { t: 20, done: false } } }])))), started);
    await page.goto(base);
    await page.waitForSelector('.continue .card');

    assert.equal(await page.locator('h2.heading').textContent(), 'Library');
    assert.ok(await page.evaluate(() => Boolean(document.querySelector('.continue')
      .compareDocumentPosition(document.querySelector('h2.heading')) & Node.DOCUMENT_POSITION_FOLLOWING)));
    const scroller = page.locator('.continue .scroller');
    const scrollLeft = () => page.locator('.row').evaluate((r) => r.scrollLeft);

    if (started === 2) {
      assert.equal(await scroller.isVisible(), false, 'nothing to scroll');
    } else {
      await scroller.waitFor();
      const row = await page.locator('.row').evaluate((r) => ({
        sideways: r.scrollWidth - r.clientWidth, down: r.scrollHeight - r.clientHeight,
        nativeBar: r.offsetHeight - r.clientHeight,
      }));
      assert.ok(row.sideways > 0 && row.down <= 0, JSON.stringify(row));
      assert.equal(row.nativeBar, 0, 'the browser scrollbar is hidden');

      // Dragging the scroller moves the row, and the other way round.
      const box = await scroller.boundingBox();
      await page.mouse.click(box.x + box.width - 3, box.y + box.height / 2);
      await page.waitForFunction(() => document.querySelector('.row').scrollLeft > 0);
      await page.locator('.row').evaluate((r) => { r.scrollLeft = 0; });
      await page.waitForFunction(() => document.querySelector('.scroller').value === '0');
      await scroller.press('End');
      assert.ok(Math.abs((await scrollLeft()) - row.sideways) <= 1);

      await page.click('.continue-toggle');
      await scroller.waitFor({ state: 'hidden' });
      await page.click('.continue-toggle');
      await scroller.waitFor();
    }
    // The library itself scrolls with the page.
    assert.ok(await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight));
    assert.equal(await page.locator('.grid').evaluate((g) => g.scrollHeight - g.clientHeight), 0);
    assert.deepEqual(problems, []);
    await context.close();
  }
});
