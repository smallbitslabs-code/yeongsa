// Pure functions over /catalog.json and watch progress.

export function listItems(catalog, filter) {
  const items = [];
  if (filter !== 'tv') items.push(...catalog.movies.map((item) => ({ kind: 'movie', item })));
  if (filter !== 'movies') items.push(...catalog.shows.map((item) => ({ kind: 'show', item })));
  return items.sort((a, b) => a.item.title.localeCompare(b.item.title, undefined, { sensitivity: 'base', numeric: true }));
}

// All episodes of a show in playing order.
export function episodesOf(show) {
  return show.seasons.flatMap((season) => season.episodes.map((episode) => ({ season: season.number, episode })));
}

export function unwatched(show, progress) {
  return episodesOf(show).filter(({ episode }) => !progress.get(show.id, episode.id)?.done).length;
}

// Unfinished movies and, per show, the unfinished or next unwatched episode.
export function continueWatching(catalog, progress) {
  const entries = [];
  for (const movie of catalog.movies) {
    const item = progress.get(movie.id, movie.id);
    if (item && !item.done) {
      entries.push({ kind: 'movie', movie, at: progress.group(movie.id).at });
    }
  }
  for (const show of catalog.shows) {
    const group = progress.group(show.id);
    const next = group && nextEpisode(show, progress, group.last);
    if (next) entries.push({ kind: 'episode', show, ...next, at: group.at });
  }
  return entries.sort((a, b) => b.at - a.at);
}

export function nextEpisode(show, progress, lastId) {
  const all = episodesOf(show);
  const index = all.findIndex(({ episode }) => episode.id === lastId);
  const item = (entry) => progress.get(show.id, entry.episode.id);
  if (index >= 0) {
    const current = all[index];
    if (!item(current)?.done) return current;
    const following = all
      .slice(index + 1)
      .find((entry) => !item(entry)?.done && (entry.season !== 0 || current.season === 0));
    if (following) return following;
  }
  return all.find((entry) => item(entry) && !item(entry).done);
}

export function yearLabel({ year, endYear, ongoing }) {
  if (!year) return '';
  if (ongoing) return `${year} – Present`;
  if (endYear && endYear !== year) return `${year} – ${endYear}`;
  return String(year);
}

export function lengthLabel(seconds) {
  if (!seconds) return '';
  const minutes = Math.max(1, Math.round(seconds / 60));
  const hours = Math.floor(minutes / 60);
  return hours ? `${hours}h ${minutes % 60}m` : `${minutes}m`;
}

let languageNames;
export function languageLabel(code, fallback) {
  if (!code || code === 'und') return fallback;
  try {
    languageNames ??= new Intl.DisplayNames(['en'], { type: 'language' });
    return languageNames.of(code) ?? code;
  } catch {
    return code;
  }
}

// Labels for the audio menu, numbered when a language appears twice.
export function trackLabels(tracks) {
  const seen = new Map();
  return tracks.map((track, i) => {
    const label = languageLabel(track.lang, `Audio ${i + 1}`);
    const count = (seen.get(label) ?? 0) + 1;
    seen.set(label, count);
    return count > 1 ? `${label} ${count}` : label;
  });
}
