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

  server = spawn(join(work, 'web'), ['-media', media, '-listen', '127.0.0.1:0']);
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
