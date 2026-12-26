import test from 'node:test';
import assert from 'node:assert/strict';
import { createProgress } from '../static/js/progress.js';
import { listItems, continueWatching, unwatched, yearLabel, lengthLabel, trackLabels } from '../static/js/catalog.js';

const episode = (id, number) => ({ id, number });
const show = {
  id: 's1', title: 'Beta', year: 2021, endYear: 2024,
  seasons: [
    { number: 1, episodes: [episode('a', 1), episode('b', 2)] },
    { number: 2, episodes: [episode('c', 1)] },
    { number: 0, episodes: [episode('x', 1)] },
  ],
};
const movie = { id: 'm1', title: 'alpha', year: 2026 };
const catalog = { movies: [movie], shows: [show] };

function progress() {
  let now = 0;
  const data = new Map();
  return createProgress({ getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) }, () => ++now);
}

const summary = (p) =>
  continueWatching(catalog, p).map((c) => (c.kind === 'movie' ? c.movie.id : c.episode.id));

test('filters and sorts by title', () => {
  assert.deepEqual(listItems(catalog, 'all').map((i) => i.item.title), ['alpha', 'Beta']);
  assert.deepEqual(listItems(catalog, 'movies').map((i) => i.kind), ['movie']);
  assert.deepEqual(listItems(catalog, 'tv').map((i) => i.kind), ['show']);
});

test('counts unwatched episodes', () => {
  const p = progress();
  assert.equal(unwatched(show, p), 4);
  p.record('s1', 'a', 100, 100);
  assert.equal(unwatched(show, p), 3);
});

test('continue watching is empty at first', () => {
  assert.deepEqual(summary(progress()), []);
});

test('lists unfinished items, newest first, and drops finished movies', () => {
  const p = progress();
  p.record('m1', 'm1', 50, 100);
  p.record('s1', 'a', 50, 100);
  assert.deepEqual(summary(p), ['a', 'm1']);
  p.record('m1', 'm1', 100, 100);
  assert.deepEqual(summary(p), ['a']);
});

test('offers the next unwatched episode across seasons', () => {
  const p = progress();
  p.record('s1', 'b', 100, 100);
  assert.deepEqual(summary(p), ['c']);
});

test('goes back to an unfinished episode when nothing comes next', () => {
  const p = progress();
  p.record('s1', 'a', 50, 100);
  p.record('s1', 'c', 100, 100);
  assert.deepEqual(summary(p), ['a']);
});

test('does not push specials after the last episode', () => {
  const p = progress();
  p.record('s1', 'c', 100, 100);
  assert.deepEqual(summary(p), []);
});

test('ignores progress for files that no longer exist', () => {
  const p = progress();
  p.record('s1', 'gone', 50, 100);
  p.record('gone', 'gone', 50, 100);
  assert.deepEqual(summary(p), []);
});

test('labels', () => {
  assert.equal(yearLabel(show), '2021 – 2024');
  assert.equal(yearLabel({ year: 2024, ongoing: true }), '2024 – Present');
  assert.equal(yearLabel({ year: 2026, endYear: 2026 }), '2026');
  assert.equal(yearLabel({}), '');
  assert.equal(lengthLabel(5400), '1h 30m');
  assert.equal(lengthLabel(1500), '25m');
  assert.equal(lengthLabel(20), '1m');
  assert.equal(lengthLabel(undefined), '');
});

test('tells apart two tracks in the same language', () => {
  assert.deepEqual(trackLabels([{ lang: 'eng' }, { lang: 'eng' }, { lang: 'rus' }, {}]),
    ['English', 'English 2', 'Russian', 'Audio 4']);
});
