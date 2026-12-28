// Package prep makes a media folder ready for the web server: it repackages
// videos without re-encoding them, extracts subtitles and fetches artwork.
// It only adds files. It never changes or deletes originals.
package prep

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"yeongsa/internal/library"
	"yeongsa/internal/naming"
	"yeongsa/internal/tmdb"
)

// Config says what to prepare.
type Config struct {
	Media string
	TMDB  *tmdb.Client // nil skips artwork and titles
	Log   *log.Logger
}

type runner struct {
	Config
	root     *os.Root // all of our own reads and writes stay inside the media folder
	failures int      // TMDB failures in a row
}

// Run prepares everything. Problems with single files are logged, not
// returned, so that one bad file never stops the web server from starting.
func Run(ctx context.Context, cfg Config) error {
	abs, err := filepath.Abs(cfg.Media)
	if err != nil {
		return err
	}
	cfg.Media = abs
	root, err := os.OpenRoot(abs)
	if err != nil {
		return fmt.Errorf("open media folder: %w", err)
	}
	defer root.Close()
	r := &runner{Config: cfg, root: root}

	tree := library.Discover(root.FS())
	r.Log.Printf("found %d movies and %d shows", len(tree.Movies), len(tree.Shows))
	// Artwork first: it is quick, repackaging can take a while.
	if r.TMDB != nil {
		for _, f := range tree.Movies {
			r.movieInfo(ctx, f)
		}
		for _, f := range tree.Shows {
			r.showInfo(ctx, f)
		}
	}
	for _, folders := range [][]library.Folder{tree.Movies, tree.Shows} {
		for _, f := range folders {
			for _, v := range f.Videos {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err := r.video(ctx, v); err != nil {
					r.Log.Printf("%s: %v", v.Path, err)
				}
			}
		}
	}
	r.Log.Print("done")
	return nil
}

func (r *runner) video(ctx context.Context, v library.VideoFile) error {
	r.checkSubtitles(v)
	info, err := r.root.Stat(v.Path)
	if err != nil {
		return err
	}
	final := library.PrepDir(v.Path)
	var old library.PrepInfo
	if library.ReadJSON(r.root.FS(), path.Join(final, "media.json"), &old) &&
		old.Version == library.PrepVersion && old.Size == info.Size() && old.ModTime == info.ModTime().Unix() {
		return nil // already prepared
	}

	source := filepath.Join(r.Media, filepath.FromSlash(v.Path))
	probed, err := probe(ctx, source)
	if err != nil {
		return err
	}
	faststart := false
	if f, err := r.root.Open(v.Path); err == nil {
		faststart = isFastStart(f)
		f.Close()
	}
	p := makePlan(probed, strings.ToLower(path.Ext(v.Path)), faststart)
	for _, w := range p.warnings {
		r.Log.Printf("%s: %s", v.Path, w)
	}

	// Build in a temporary folder and rename it, so that an interrupted run
	// leaves nothing half-done.
	work := final + ".tmp"
	if err := r.root.RemoveAll(work); err != nil {
		return err
	}
	if err := r.root.MkdirAll(work, 0o755); err != nil {
		return err
	}
	defer r.root.RemoveAll(work)
	workDir := filepath.Join(r.Media, filepath.FromSlash(work))

	duration, _ := strconv.ParseFloat(probed.Format.Duration, 64)
	out := library.PrepInfo{
		Version: library.PrepVersion, Mode: p.mode, Size: info.Size(), ModTime: info.ModTime().Unix(),
		Duration: duration, Warnings: p.warnings,
	}
	switch p.mode {
	case library.ModeRemux:
		r.Log.Printf("%s: repackaging", v.Path)
		if err := remux(ctx, workDir, source, p); err != nil {
			return err
		}
	case library.ModeHLS:
		r.Log.Printf("%s: preparing %d audio languages", v.Path, len(p.audio))
		if err := r.root.Mkdir(path.Join(work, "hls"), 0o755); err != nil {
			return err
		}
		if err := hls(ctx, filepath.Join(workDir, "hls"), source, p); err != nil {
			return err
		}
	}
	for i, s := range p.subtitles {
		file := fmt.Sprintf("sub.%d.srt", i)
		if err := extractSubtitle(ctx, workDir, source, s.Index, file); err != nil {
			r.Log.Printf("%s: could not extract a subtitle: %v", v.Path, err)
			continue
		}
		out.Subtitles = append(out.Subtitles, library.PrepSubtitle{File: file, Lang: language(s), Label: s.Tags["title"]})
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	if err := r.root.WriteFile(path.Join(work, "media.json"), data, 0o644); err != nil {
		return err
	}
	if err := r.root.RemoveAll(final); err != nil {
		return err
	}
	return r.root.Rename(work, final)
}

// checkSubtitles warns about subtitle files that browsers would garble.
func (r *runner) checkSubtitles(v library.VideoFile) {
	dir := path.Dir(v.Path)
	d, err := r.root.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	names, _ := d.Readdirnames(-1)
	for _, name := range names {
		if _, ok := naming.SubtitleLang(path.Base(v.Path), name); !ok {
			continue
		}
		f, err := r.root.Open(path.Join(dir, name))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, 4<<20))
		f.Close()
		if err == nil && !utf8.Valid(data) {
			r.Log.Printf("%s: not UTF-8, so accented or non-Latin letters will be wrong. Save it again as UTF-8", path.Join(dir, name))
		}
	}
}

// inputArgs only lets ffmpeg read local files, so a playlist posing as a video
// cannot make it fetch from the network.
func inputArgs(source string) []string {
	return []string{"-protocol_whitelist", "file", "-i", source}
}

func probe(ctx context.Context, source string) (probeResult, error) {
	var p probeResult
	args := append([]string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams"}, inputArgs(source)...)
	cmd := exec.CommandContext(ctx, "ffprobe", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return p, fmt.Errorf("cannot read this file: %s", strings.TrimSpace(stderr.String()))
	}
	return p, json.Unmarshal(out, &p)
}

// ffmpeg runs inside dir, so output names never contain anything from the
// source path.
func ffmpeg(ctx context.Context, dir, source string, args ...string) error {
	all := append([]string{"-nostdin", "-v", "error"}, inputArgs(source)...)
	cmd := exec.CommandContext(ctx, "ffmpeg", append(all, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func streamMaps(p plan) []string {
	args := []string{"-map", "0:" + strconv.Itoa(p.video.Index)}
	for _, a := range p.audio {
		args = append(args, "-map", "0:"+strconv.Itoa(a.Index))
	}
	args = append(args, "-c", "copy")
	if p.video.CodecName == "hevc" {
		args = append(args, "-tag:v", "hvc1") // required by Apple devices
	}
	return args
}

func remux(ctx context.Context, dir, source string, p plan) error {
	return ffmpeg(ctx, dir, source, append(streamMaps(p), "-movflags", "+faststart", "video.mp4")...)
}

// hls writes one video stream and one stream per audio language, each in a
// single file that the player reads in ranges.
func hls(ctx context.Context, dir, source string, p plan) error {
	variants := []string{"v:0,agroup:aud"}
	for i, a := range p.audio {
		v := fmt.Sprintf("a:%d,agroup:aud", i)
		if l := language(a); l != "" {
			v += ",language:" + l
		}
		if i == 0 {
			v += ",default:yes"
		}
		variants = append(variants, v)
	}
	return ffmpeg(ctx, dir, source, append(streamMaps(p),
		"-f", "hls", "-hls_time", "6", "-hls_playlist_type", "vod",
		"-hls_segment_type", "fmp4", "-hls_flags", "single_file+independent_segments",
		"-var_stream_map", strings.Join(variants, " "),
		"-master_pl_name", "master.m3u8",
		"-hls_segment_filename", "stream_%v.m4s", "stream_%v.m3u8")...)
}

func extractSubtitle(ctx context.Context, dir, source string, index int, file string) error {
	return ffmpeg(ctx, dir, source, "-map", "0:"+strconv.Itoa(index), "-c:s", "srt", "-f", "srt", file)
}
