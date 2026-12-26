package prep

import (
	"context"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"yeongsa/internal/library"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("CI") != "" {
				t.Fatalf("%s is required in CI", tool)
			}
			t.Skipf("%s is not installed", tool)
		}
	}
}

// makeVideo writes a two second clip with one audio track per language.
func makeVideo(t *testing.T, path, audioCodec string, subtitle string, languages ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x90:rate=25:duration=2"}
	for range languages {
		args = append(args, "-f", "lavfi", "-i", "sine=duration=2")
	}
	if subtitle != "" {
		args = append(args, "-i", subtitle)
	}
	args = append(args, "-map", "0:v")
	for i, lang := range languages {
		n := string(rune('0' + i))
		args = append(args, "-map", string(rune('1'+i))+":a", "-metadata:s:a:"+n, "language="+lang)
	}
	if subtitle != "" {
		args = append(args, "-map", string(rune('1'+len(languages)))+":s", "-c:s", "srt", "-metadata:s:s:0", "language=ger")
	}
	args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", audioCodec, path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
}

func snapshot(t *testing.T, dir string) map[string]int64 {
	t.Helper()
	files := map[string]int64{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(p, dir+"/")] = info.ModTime().UnixNano()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func run(t *testing.T, media string) string {
	t.Helper()
	var out strings.Builder
	if err := Run(context.Background(), Config{Media: media, Log: log.New(&out, "", 0)}); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRunPreparesEveryKindOfFile(t *testing.T) {
	needFFmpeg(t)
	media := t.TempDir()
	srt := filepath.Join(t.TempDir(), "in.srt")
	if err := os.WriteFile(srt, []byte("1\n00:00:00,500 --> 00:00:01,500\nHallo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := func(name string) string { return filepath.Join(media, "movies", name, name+".mkv") }
	makeVideo(t, p("Multi"), "aac", "", "eng", "rus")
	makeVideo(t, p("Subbed: it's [1] 100%"), "aac", srt, "eng")
	makeVideo(t, p("Surround"), "ac3", "", "eng")
	plain := filepath.Join(media, "movies", "Plain", "Plain.mp4")
	makeVideo(t, plain, "aac", "", "eng")
	if err := os.WriteFile(filepath.Join(media, "movies", "Plain", "Plain.srt"), []byte{0xcf, 0xf0, 0xe8}, 0o644); err != nil {
		t.Fatal(err)
	}
	sources := snapshot(t, media)

	logged := run(t, media)
	for _, want := range []string{"Surround", "ac3", "not UTF-8"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log lacks %q:\n%s", want, logged)
		}
	}

	lib := library.Build(os.DirFS(media))
	got := map[string]library.Movie{}
	for _, m := range lib.Catalog.Movies {
		got[m.Title] = m
	}
	if len(got) != 3 {
		t.Fatalf("movies %+v, skipped %v\n%s", lib.Catalog.Movies, lib.Skipped, logged)
	}
	for title, m := range got {
		if m.Duration < 1.5 || m.Duration > 3 {
			t.Errorf("%s duration %v", title, m.Duration)
		}
	}
	multi := got["Multi"]
	if multi.Video.Type != "hls" {
		t.Fatalf("multi = %+v", multi.Video)
	}
	master, err := os.ReadFile(filepath.Join(media, lib.Assets[multi.Video.URL].File))
	if err != nil || !strings.Contains(string(master), `LANGUAGE="rus"`) {
		t.Errorf("master playlist: %v\n%s", err, master)
	}
	subbed := got["Subbed: it's [1] 100%"]
	if subbed.Video.Type != "file" || len(subbed.Subtitles) != 1 || subbed.Subtitles[0].Lang != "ger" {
		t.Errorf("subbed = %+v", subbed)
	}
	if f := lib.Assets[got["Plain"].Video.URL].File; f != "movies/Plain/Plain.mp4" {
		// ffmpeg writes the index last by default, so this one is repackaged.
		if f != "movies/Plain/.prep/Plain/video.mp4" {
			t.Errorf("plain served from %s", f)
		}
	}

	after := snapshot(t, media)
	for name, mtime := range sources {
		if after[name] != mtime {
			t.Errorf("original %s was touched", name)
		}
	}

	run(t, media)
	for name, mtime := range snapshot(t, media) {
		if after[name] != mtime {
			t.Errorf("second run rewrote %s", name)
		}
	}
}

func TestRunRemovesGeneratedFilesOfReplacedVideo(t *testing.T) {
	needFFmpeg(t)
	media := t.TempDir()
	film := filepath.Join(media, "movies", "F", "F.mkv")
	makeVideo(t, film, "aac", "", "eng", "rus")
	run(t, media)
	if err := os.Remove(film); err != nil {
		t.Fatal(err)
	}
	makeVideo(t, film, "aac", "", "eng")
	run(t, media)
	if _, err := os.Stat(filepath.Join(media, "movies", "F", ".prep", "F", "hls")); !os.IsNotExist(err) {
		t.Errorf("old streams were kept: %v", err)
	}
}

func TestRunSurvivesBrokenFiles(t *testing.T) {
	needFFmpeg(t)
	media := t.TempDir()
	dir := filepath.Join(media, "movies", "Broken")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A playlist disguised as a video must not make ffmpeg fetch anything.
	playlist := "#EXTM3U\n#EXTINF:1,\nhttp://127.0.0.1:1/x.ts\n#EXT-X-ENDLIST\n"
	if err := os.WriteFile(filepath.Join(dir, "Broken.mkv"), []byte(playlist), 0o644); err != nil {
		t.Fatal(err)
	}
	if logged := run(t, media); !strings.Contains(logged, "Broken.mkv") {
		t.Errorf("no message about the broken file:\n%s", logged)
	}
}
