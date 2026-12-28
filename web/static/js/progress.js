// Watch progress, kept only in this browser.
//
// It is grouped by movie or show. A whole group expires 30 days after anything
// in it was last watched.

export const EXPIRY_MS = 30 * 24 * 60 * 60 * 1000;
export const WATCHED_AT = 0.95;

const KEY = 'yeongsa.progress.v1';
const MIN_SECONDS = 10; // less than this is an accidental open
const REWATCH_SECONDS = 60; // before a watched item loses its check mark

export function createProgress(storage, now = () => Date.now()) {
  const groups = load(storage, now());

  function record(groupId, itemId, position, duration) {
    if (!Number.isFinite(position) || !Number.isFinite(duration) || duration <= 0) return;
    const previous = groups[groupId]?.items[itemId];
    let item;
    if (position / duration >= WATCHED_AT) {
      item = { t: 0, done: true };
    } else if (position < (previous?.done ? REWATCH_SECONDS : MIN_SECONDS)) {
      return;
    } else {
      item = { t: Math.floor(position), done: false };
    }
    const group = (groups[groupId] ??= { items: {} });
    group.items[itemId] = item;
    group.last = itemId;
    group.at = now();
    save();
  }

  function save() {
    try {
      storage.setItem(KEY, JSON.stringify(groups));
    } catch {
      // Private browsing or a full disk: progress lasts until the page closes.
    }
  }

  return {
    record,
    group: (groupId) => groups[groupId],
    get: (groupId, itemId) => groups[groupId]?.items[itemId],
  };
}

function load(storage, time) {
  const groups = Object.create(null);
  try {
    const stored = JSON.parse(storage.getItem(KEY) ?? '{}');
    for (const [id, group] of Object.entries(stored ?? {})) {
      if (group && typeof group.items === 'object' && time - group.at <= EXPIRY_MS) {
        groups[id] = group;
      }
    }
  } catch {
    // Unreadable data is dropped.
  }
  return groups;
}
