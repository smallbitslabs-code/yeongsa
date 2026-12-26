import test from 'node:test';
import assert from 'node:assert/strict';
import { createProgress, EXPIRY_MS } from '../static/js/progress.js';

function memoryStorage() {
  const data = new Map();
  return { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, String(v)) };
}

test('records a position and keeps it across reloads', () => {
  const storage = memoryStorage();
  createProgress(storage).record('show', 'e1', 120, 1000);
  assert.deepEqual(createProgress(storage).get('show', 'e1'), { t: 120, done: false });
});

test('marks watched at 95 percent', () => {
  const p = createProgress(memoryStorage());
  p.record('m', 'm', 949, 1000);
  assert.equal(p.get('m', 'm').done, false);
  p.record('m', 'm', 950, 1000);
  assert.deepEqual(p.get('m', 'm'), { t: 0, done: true });
});

test('opening something briefly changes nothing', () => {
  const p = createProgress(memoryStorage());
  p.record('m', 'm', 5, 1000);
  assert.equal(p.get('m', 'm'), undefined);
  p.record('m', 'm', 1000, 1000);
  p.record('m', 'm', 40, 1000);
  assert.equal(p.get('m', 'm').done, true);
});

test('watching again removes the check mark', () => {
  const p = createProgress(memoryStorage());
  p.record('m', 'm', 1000, 1000);
  p.record('m', 'm', 300, 1000);
  assert.deepEqual(p.get('m', 'm'), { t: 300, done: false });
});

test('expires 30 days after the show was last watched, not per episode', () => {
  const storage = memoryStorage();
  let now = 1_000_000;
  const clock = () => now;
  createProgress(storage, clock).record('show', 'e1', 1000, 1000);
  now += EXPIRY_MS - 1;
  createProgress(storage, clock).record('show', 'e2', 100, 1000);
  now += EXPIRY_MS - 1;
  assert.equal(createProgress(storage, clock).get('show', 'e1').done, true);
  now += 2;
  assert.equal(createProgress(storage, clock).group('show'), undefined);
});

test('survives broken or unavailable storage', () => {
  const broken = { getItem: () => '{oops', setItem: () => { throw new Error('quota'); } };
  const p = createProgress(broken);
  p.record('m', 'm', 100, 1000);
  assert.equal(p.get('m', 'm').t, 100);
  for (const stored of ['null', '[]', '{"x":null}', '{"x":{"at":"no"}}']) {
    const odd = createProgress({ getItem: () => stored, setItem() {} });
    assert.equal(odd.group('x'), undefined, stored);
  }
});

test('ignores unusable numbers', () => {
  const p = createProgress(memoryStorage());
  p.record('m', 'm', NaN, 1000);
  p.record('m', 'm', 100, NaN);
  p.record('m', 'm', 100, Infinity);
  assert.equal(p.group('m'), undefined);
});
