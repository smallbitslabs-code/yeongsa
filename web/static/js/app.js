// Pages: library (#/, #/movies, #/tv), show (#/show/id/season) and
// player (#/play/id). Text is only ever inserted as text nodes.

import { continueWatching, episodesOf, lengthLabel, listItems, nextEpisode, unwatched, yearLabel } from './catalog.js';
import { createPlayer } from './player.js';
import { createProgress } from './progress.js';

const storage = {
  getItem(key) {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  },
  setItem(key, value) {
    try {
      localStorage.setItem(key, value);
    } catch {
      // Not saved; nothing else depends on it.
    }
  },
};

const view = document.getElementById('view');
let catalog;
let progress;
let player;

function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children.filter(Boolean));
  return node;
}

function art(picture, title, year) {
  const placeholder = () => el('span', { className: 'placeholder' }, title, year && el('small', {}, String(year)));
  const box = el('span', { className: 'art' });
  if (!picture) {
    box.append(placeholder());
    return box;
  }
  const img = el('img', { src: picture, alt: '', loading: 'lazy' });
  img.addEventListener('error', () => img.replaceWith(placeholder()), { once: true });
  box.append(img);
  return box;
}

const check = () => el('span', { className: 'check', title: 'Watched' }, '✓');
const line = () => el('span', { className: 'line', title: 'In progress' });

function mark(groupId, itemId) {
  const item = progress.get(groupId, itemId);
  if (!item) return null;
  return item.done ? check() : line();
}

function posterCard({ kind, item }) {
  const picture = art(item.poster, item.title, item.year);
  if (kind === 'movie') {
    picture.append(mark(item.id, item.id) ?? '');
  } else {
    const left = unwatched(item, progress);
    picture.append(left ? el('span', { className: 'badge', title: 'Unwatched episodes' }, String(left)) : check());
    if (episodesOf(item).some(({ episode }) => progress.get(item.id, episode.id)?.done === false)) picture.append(line());
  }
  return el('a', { className: 'card', href: kind === 'movie' ? `#/play/${item.id}` : `#/show/${item.id}` },
    picture,
    el('span', { className: 'name' }, item.title),
    el('span', { className: 'sub' }, yearLabel(item)));
}

function episodeName({ season, episode }) {
  return `S${season}:E${episode.number}${episode.title ? ` - ${episode.title}` : ''}`;
}

function continueCard(entry) {
  const owner = entry.movie ?? entry.show;
  const id = entry.movie?.id ?? entry.episode.id;
  const picture = art(owner.poster, owner.title, owner.year);
  if (progress.get(owner.id, id)?.done === false) picture.append(line());
  return el('a', { className: 'card', href: `#/play/${id}` },
    picture,
    el('span', { className: 'name' }, owner.title),
    el('span', { className: 'sub' }, entry.movie ? yearLabel(owner) : episodeName(entry)));
}

// A slider that scrolls a one-line row. Unlike a browser scrollbar, which
// phones hide, it looks the same everywhere.
function scroller(row) {
  const bar = el('input', { type: 'range', className: 'scroller', min: '0', value: '0' });
  bar.setAttribute('aria-label', 'Scroll Continue Watching');
  const update = () => {
    const hidden = row.scrollWidth - row.clientWidth <= 1;
    bar.hidden = hidden;
    if (hidden) return;
    bar.max = String(row.scrollWidth - row.clientWidth);
    bar.value = String(row.scrollLeft);
    bar.style.setProperty('--thumb', `${Math.max(15, (100 * row.clientWidth) / row.scrollWidth)}%`);
  };
  bar.addEventListener('input', () => { row.scrollLeft = Number(bar.value); });
  row.addEventListener('scroll', update, { passive: true });
  // Also runs when the row is first drawn, folded or resized.
  new ResizeObserver(update).observe(row);
  return bar;
}

function continueSection(filter) {
  const entries = continueWatching(catalog, progress)
    .filter((e) => filter === 'all' || (filter === 'movies') === (e.kind === 'movie'));
  if (!entries.length) return null;
  const row = el('div', { className: 'row', id: 'continue-row' }, ...entries.map(continueCard));
  const toggle = el('button', { type: 'button', className: 'continue-toggle' }, 'Continue Watching');
  const apply = (open) => {
    row.hidden = !open;
    toggle.setAttribute('aria-expanded', String(open));
  };
  apply(storage.getItem('yeongsa.continue') !== 'folded');
  toggle.addEventListener('click', () => {
    const open = row.hidden;
    storage.setItem('yeongsa.continue', open ? 'open' : 'folded');
    apply(open);
  });
  return el('section', { className: 'continue' }, toggle, row, scroller(row));
}

function libraryPage(filter) {
  const items = listItems(catalog, filter);
  return [
    continueSection(filter),
    el('h2', { className: 'heading' }, 'Library'),
    items.length
      ? el('div', { className: 'grid' }, ...items.map(posterCard))
      : el('p', { className: 'error' }, 'Nothing here yet.'),
  ];
}

function showPage(show, wanted) {
  const upNext = nextEpisode(show, progress, progress.group(show.id)?.last);
  const season = show.seasons.find((s) => s.number === Number(wanted ?? upNext?.season)) ?? show.seasons[0];
  const tabs = el('div', { className: 'tabs' }, ...show.seasons.map((s) => {
    const tab = el('a', { href: `#/show/${show.id}/${s.number}` }, s.number ? `Season ${s.number}` : 'Specials');
    if (s === season) tab.setAttribute('aria-current', 'page');
    return tab;
  }));
  const episodes = el('ul', { className: 'episodes' }, ...season.episodes.map((episode) =>
    el('li', {}, el('a', { className: 'episode', href: `#/play/${episode.id}` },
      el('span', { className: 'title' }, `${episode.number}. ${episode.title || `Episode ${episode.number}`}`),
      el('span', { className: 'length' }, lengthLabel(episode.duration)),
      mark(show.id, episode.id)))));
  return [
    el('a', { className: 'back', href: '#/' }, '‹ Library'),
    el('div', { className: 'show' },
      art(show.poster, show.title, show.year),
      el('div', {},
        el('h1', {}, show.title),
        el('p', { className: 'meta' }, yearLabel(show)),
        tabs,
        episodes)),
  ];
}

// Every playable thing by id, with what is needed to draw its page.
function index() {
  const playable = new Map();
  for (const movie of catalog.movies) {
    playable.set(movie.id, {
      item: movie, groupId: movie.id, title: movie.title, detail: yearLabel(movie),
      poster: movie.backdrop, back: '#/',
    });
  }
  for (const show of catalog.shows) {
    const all = episodesOf(show);
    all.forEach(({ season, episode }, i) => {
      playable.set(episode.id, {
        item: episode, groupId: show.id, title: show.title, detail: episodeName({ season, episode }),
        poster: show.backdrop, back: `#/show/${show.id}/${season}`,
        next: all[i + 1]?.season === 0 && season !== 0 ? undefined : all[i + 1]?.episode.id,
      });
    });
  }
  return playable;
}

let playable;

function playerPage(entry) {
  player = createPlayer({ ...entry, progress, storage });
  const next = entry.next && el('a', { className: 'button', href: `#/play/${entry.next}`, hidden: true }, 'Next episode ›');
  if (next) player.video.addEventListener('ended', () => { next.hidden = false; });
  player.start().catch(() => {
    view.append(el('p', { className: 'error' }, 'The video could not be started. Please reload the page.'));
  });
  return [
    el('a', { className: 'back', href: entry.back }, '‹ Back'),
    player.video,
    el('h1', {}, entry.title),
    el('p', { className: 'meta' }, [entry.detail, lengthLabel(entry.item.duration)].filter(Boolean).join(' · ')),
    el('div', { className: 'controls' }, player.audioLabel, next),
  ];
}

function render() {
  player?.destroy();
  player = undefined;
  // Read storage again so other tabs and expiry are taken into account.
  progress = createProgress(storage);

  const [page = '', id, extra] = location.hash.replace(/^#\/?/, '').split('/');
  const filter = page === 'movies' || page === 'tv' ? page : 'all';
  let content;
  if (page === 'show') {
    const show = catalog.shows.find((s) => s.id === id);
    content = show && showPage(show, extra);
  } else if (page === 'play') {
    content = playable.has(id) && playerPage(playable.get(id));
  }
  content ||= libraryPage(filter);

  const onLibrary = page !== 'show' && page !== 'play';
  for (const link of document.querySelectorAll('#filters a')) {
    if (onLibrary && link.dataset.filter === filter) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  }
  view.replaceChildren(...content.filter(Boolean));
  window.scrollTo(0, 0);
}

document.getElementById('theme').addEventListener('click', () => {
  const root = document.documentElement;
  const current = root.dataset.theme ?? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  root.dataset.theme = current === 'dark' ? 'light' : 'dark';
  storage.setItem('yeongsa.theme', root.dataset.theme);
});

const appleTouch = /iPad|iPhone/.test(navigator.userAgent);
document.getElementById('install').hidden = !appleTouch || navigator.standalone === true;

try {
  const response = await fetch('/catalog.json');
  if (!response.ok) throw new Error(response.statusText);
  catalog = await response.json();
  const { version, updated } = catalog.about;
  document.getElementById('about').textContent =
    `Yeongsa (영사) is Korean for film projection · version ${version} · library updated ${updated}`;
  playable = index();
  window.addEventListener('hashchange', render);
  render();
} catch {
  view.replaceChildren(el('p', { className: 'error' }, 'The library could not be loaded. Please try again.'));
}
