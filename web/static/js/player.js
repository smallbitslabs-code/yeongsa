// The video page: resume, progress, subtitles and audio language.

import { languageLabel, trackLabels } from './catalog.js';
import { WATCHED_AT } from './progress.js';

const SAVE_EVERY_SECONDS = 30;
let hlsLibrary;

// hls.js is only fetched for videos with several audio languages, in browsers
// that cannot switch them natively (Chrome, Firefox, Edge).
function loadHls() {
  hlsLibrary ??= new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = '/vendor/hls.min.js';
    script.onload = () => resolve(window.Hls);
    script.onerror = () => {
      hlsLibrary = undefined;
      reject(new Error('could not load the player'));
    };
    document.head.append(script);
  });
  return hlsLibrary;
}

export function createPlayer({ item, groupId, poster, progress, storage }) {
  const video = document.createElement('video');
  video.controls = true;
  video.playsInline = true;
  video.preload = 'metadata';
  if (poster) video.poster = poster;

  const audio = document.createElement('select');
  const audioLabel = document.createElement('label');
  audioLabel.className = 'audio';
  audioLabel.hidden = true;
  audioLabel.append('Language ', audio);

  const preferredSubtitle = storage.getItem('yeongsa.subtitles');
  for (const subtitle of item.subtitles ?? []) {
    const track = document.createElement('track');
    track.kind = 'subtitles';
    track.src = subtitle.url;
    if (subtitle.lang) track.srclang = subtitle.lang;
    track.label = subtitle.label || languageLabel(subtitle.lang, 'Subtitles');
    if (preferredSubtitle && (subtitle.lang ?? '') === preferredSubtitle) track.default = true;
    video.append(track);
  }

  const saved = progress.get(groupId, item.id);
  const resumeAt = saved && !saved.done ? saved.t : 0;
  let lastSaved = resumeAt;
  let hls;
  let destroyed = false;
  let ready = false; // nothing is saved until the resume position is applied

  function save() {
    if (!ready) return;
    lastSaved = video.currentTime;
    progress.record(groupId, item.id, video.currentTime, video.duration);
  }

  video.addEventListener('loadedmetadata', () => {
    if (resumeAt && video.currentTime < 1) video.currentTime = resumeAt;
    ready = true;
  }, { once: true });
  video.addEventListener('timeupdate', () => {
    const finished = video.currentTime / video.duration >= WATCHED_AT && !progress.get(groupId, item.id)?.done;
    if (finished || Math.abs(video.currentTime - lastSaved) >= SAVE_EVERY_SECONDS) save();
  });
  video.addEventListener('pause', save);
  video.addEventListener('seeked', save);
  const onHide = () => save();
  window.addEventListener('pagehide', onHide);
  document.addEventListener('visibilitychange', onHide);

  const onSubtitleChange = () => {
    const showing = [...video.textTracks].find((t) => t.mode === 'showing');
    storage.setItem('yeongsa.subtitles', showing ? showing.language : 'off');
  };
  // Tracks fire "change" while loading; only react once the video is ready.
  video.addEventListener('playing', () => video.textTracks.addEventListener('change', onSubtitleChange), { once: true });

  function showLanguages(tracks, current, select) {
    if (tracks.length < 2) return;
    audio.replaceChildren(...trackLabels(tracks).map((label, i) => new Option(label, i)));
    const preferred = tracks.findIndex((t) => t.lang === storage.getItem('yeongsa.audio'));
    audio.value = String(preferred >= 0 ? preferred : current);
    if (preferred >= 0 && preferred !== current) select(preferred);
    audio.onchange = () => {
      const i = Number(audio.value);
      storage.setItem('yeongsa.audio', tracks[i].lang ?? '');
      select(i);
    };
    audioLabel.hidden = false;
  }

  function useNativeAudioTracks() {
    video.addEventListener('loadedmetadata', () => {
      const tracks = [...(video.audioTracks ?? [])];
      showLanguages(
        tracks.map((t) => ({ lang: t.language })),
        Math.max(0, tracks.findIndex((t) => t.enabled)),
        (i) => tracks.forEach((t, n) => { t.enabled = n === i; }),
      );
    }, { once: true });
  }

  async function start() {
    const { type, url } = item.video;
    const native = 'audioTracks' in video && video.canPlayType('application/vnd.apple.mpegurl') !== '';
    if (type === 'hls' && !native) {
      const Hls = await loadHls();
      if (destroyed) return;
      if (Hls.isSupported()) {
        // No worker: the security policy only allows our own script files.
        hls = new Hls({ enableWorker: false, startPosition: resumeAt || -1 });
        hls.on(Hls.Events.AUDIO_TRACKS_UPDATED, () => {
          showLanguages(hls.audioTracks, Math.max(0, hls.audioTrack), (i) => { hls.audioTrack = i; });
        });
        hls.loadSource(url);
        hls.attachMedia(video);
      } else {
        video.src = url;
      }
    } else {
      if (type === 'hls') useNativeAudioTracks();
      video.src = url;
    }
    // Browsers may refuse to start on their own; the play button still works.
    video.play().catch(() => {});
  }

  function destroy() {
    save();
    destroyed = true;
    ready = false;
    window.removeEventListener('pagehide', onHide);
    document.removeEventListener('visibilitychange', onHide);
    video.textTracks.removeEventListener('change', onSubtitleChange);
    hls?.destroy();
    video.removeAttribute('src');
    video.load();
  }

  return { video, audioLabel, start, destroy };
}
