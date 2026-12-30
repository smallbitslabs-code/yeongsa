package prep

// Tests for scripts/convert-audio.sh. They live here so that what the script
// produces is checked against what prep accepts.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"yeongsa/internal/library"
)

type testAudio struct {
	codec, lang, disposition string
	channels                 int
}

// makeAudioVideo writes a one second video with the given audio tracks.
func makeAudioVideo(t *testing.T, file, videoCodec string, tracks ...testAudio) {
	t.Helper()
	args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc=duration=1:size=128x72"}
	for range tracks {
		args = append(args, "-f", "lavfi", "-i", "sine=duration=1:sample_rate=48000")
	}
	args = append(args, "-map", "0:v")
	for i := range tracks {
		args = append(args, "-map", strconv.Itoa(i+1)+":a")
	}
	args = append(args, "-c:v", videoCodec, "-pix_fmt", "yuv420p")
	for i, a := range tracks {
		n := strconv.Itoa(i)
		args = append(args, "-c:a:"+n, a.codec, "-ac:a:"+n, strconv.Itoa(max(a.channels, 2)))
		if a.lang != "" {
			args = append(args, "-metadata:s:a:"+n, "language="+a.lang)
		}
		disposition := a.disposition
		if disposition == "" {
			disposition = "0"
		}
		args = append(args, "-disposition:a:"+n, disposition)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("ffmpeg", append(args, "file:"+file)...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, out)
	}
}

func convertAudio(t *testing.T, args ...string) (string, error) {
	t.Helper()
	script, err := filepath.Abs("../../scripts/convert-audio.sh")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(script, args...).CombinedOutput()
	return string(out), err
}

func audioOf(t *testing.T, file string) (tracks []string, p plan) {
	t.Helper()
	probed, err := probe(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range probed.Streams {
		if s.CodecType == "audio" {
			tracks = append(tracks, s.CodecName+":"+language(s))
		}
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return tracks, makePlan(probed, filepath.Ext(file), isFastStart(f))
}

func readFile(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func needTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"bash", "ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
}

func TestConvertAudio(t *testing.T) {
	needTools(t)
	for _, c := range []struct {
		name, file string
		tracks     []testAudio
		want       []string
		mode       string
	}{
		{"AC-3 only", "Film.mkv",
			[]testAudio{{codec: "ac3", lang: "eng", channels: 6}},
			[]string{"aac:eng"}, library.ModeRemux},
		{"an MP4 stays playable without repackaging", "Film.mp4",
			[]testAudio{{codec: "ac3", lang: "eng"}},
			[]string{"aac:eng"}, library.ModeDirect},
		{"a second language would have been left out", "Film.mkv",
			[]testAudio{{codec: "aac", lang: "eng"}, {codec: "eac3", lang: "fre"}},
			[]string{"aac:eng", "aac:fre"}, library.ModeHLS},
		{"commentary does not count as that language", "Film.mkv",
			[]testAudio{{codec: "ac3", lang: "eng"}, {codec: "aac", lang: "eng", disposition: "comment"}},
			[]string{"aac:eng", "aac:eng"}, library.ModeHLS},
		{"untagged tracks may be different languages", "Film.mkv",
			[]testAudio{{codec: "aac"}, {codec: "mp2"}},
			[]string{"aac:", "aac:"}, library.ModeHLS},
		{"a name that looks like an option or a protocol", "-pipe:1 (2000).mkv",
			[]testAudio{{codec: "ac3"}},
			[]string{"aac:"}, library.ModeRemux},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "Season  1", c.file)
			makeAudioVideo(t, file, "libx264", c.tracks...)
			before := readFile(t, file)

			if out, err := convertAudio(t, "--apply", dir); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			got, p := audioOf(t, file)
			if !slices.Equal(got, c.want) || p.mode != c.mode {
				t.Errorf("audio %v, mode %q; want %v, %q", got, p.mode, c.want, c.mode)
			}
			if readFile(t, file+".orig") != before {
				t.Error("the original was not kept")
			}
			entries, err := os.ReadDir(filepath.Dir(file))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 {
				t.Errorf("leftover files: %v", entries)
			}
		})
	}
}

func TestConvertAudioLeavesAlone(t *testing.T) {
	needTools(t)
	for _, c := range []struct {
		name, video string
		tracks      []testAudio
		args        []string
		says        string
	}{
		{"without --apply", "libx264", []testAudio{{codec: "ac3"}}, nil, "Nothing was changed"},
		{"playable audio", "libx264", []testAudio{{codec: "aac"}}, []string{"--apply"}, "0 to convert"},
		{"a playable track in the same language", "libx264",
			[]testAudio{{codec: "ac3", lang: "eng"}, {codec: "aac", lang: "eng"}},
			[]string{"--apply"}, "0 to convert"},
		{"video that browsers cannot play", "mpeg4", []testAudio{{codec: "ac3"}},
			[]string{"--apply"}, "mpeg4 video"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "Film.mkv")
			makeAudioVideo(t, file, c.video, c.tracks...)
			before := readFile(t, file)

			out, err := convertAudio(t, append(c.args, file)...)
			if err != nil || !strings.Contains(out, c.says) {
				t.Errorf("error %v, output %q, want it to say %q", err, out, c.says)
			}
			if readFile(t, file) != before {
				t.Error("the file was changed")
			}
			if _, err := os.Stat(file + ".orig"); err == nil {
				t.Error("a backup was made")
			}
		})
	}
}

func TestConvertAudioOriginals(t *testing.T) {
	needTools(t)

	t.Run("an earlier backup is never overwritten", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "Film.mkv")
		makeAudioVideo(t, file, "libx264", testAudio{codec: "ac3"})
		before := readFile(t, file)
		if err := os.WriteFile(file+".orig", []byte("keep me"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := convertAudio(t, "--apply", file); err == nil {
			t.Errorf("want an error, got %s", out)
		}
		if readFile(t, file) != before || readFile(t, file+".orig") != "keep me" {
			t.Error("a file was changed")
		}
	})

	t.Run("--delete-originals", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "Film.mkv")
		makeAudioVideo(t, file, "libx264", testAudio{codec: "ac3"})
		if err := os.Chmod(file, 0o640); err != nil {
			t.Fatal(err)
		}
		if out, err := convertAudio(t, "--apply", "--delete-originals", file); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if _, err := os.Stat(file + ".orig"); err == nil {
			t.Error("the original was kept")
		}
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("permissions: %v %v", info, err)
		}
	})

	t.Run("a broken file does not stop the rest", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.mkv"), []byte("not a video"), 0o644); err != nil {
			t.Fatal(err)
		}
		good := filepath.Join(dir, "b.mkv")
		makeAudioVideo(t, good, "libx264", testAudio{codec: "ac3"})
		if out, err := convertAudio(t, "--apply", dir); err == nil {
			t.Errorf("want an error, got %s", out)
		}
		if got, _ := audioOf(t, good); !slices.Equal(got, []string{"aac:"}) {
			t.Errorf("audio %v", got)
		}
	})
}

func TestConvertAudioChannels(t *testing.T) {
	needTools(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "stereo"},
		{[]string{"--surround"}, "5.1"},
	} {
		file := filepath.Join(t.TempDir(), "Film.mkv")
		makeAudioVideo(t, file, "libx264", testAudio{codec: "ac3", channels: 6})
		if out, err := convertAudio(t, append(c.args, "--apply", file)...); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a",
			"-show_entries", "stream=channel_layout", "-of", "csv=p=0", file).Output()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("%v: layout %q %v, want %q", c.args, out, err, c.want)
		}
	}
}

// makeAVI writes what an old download usually holds: MPEG-4 video, which
// browsers cannot play, and two audio tracks without language names.
func makeAVI(t *testing.T, file string) {
	t.Helper()
	makeAudioVideo(t, file, "mpeg4", testAudio{codec: "libmp3lame"}, testAudio{codec: "ac3", channels: 6})
}

func TestConvertAVI(t *testing.T) {
	needTools(t)
	dir := t.TempDir()
	avi := filepath.Join(dir, "Season 1", "Show.S01.E01.Rus.Eng.AVI")
	mp4 := filepath.Join(dir, "Season 1", "Show.S01.E01.Rus.Eng.mp4")
	makeAVI(t, avi)
	before := readFile(t, avi)

	out, err := convertAudio(t, "--apply", "--languages", "rus,eng", dir)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, p := audioOf(t, mp4)
	if want := []string{"aac:rus", "aac:eng"}; !slices.Equal(got, want) || p.mode != library.ModeHLS {
		t.Errorf("audio %v, mode %q; want %v, %q", got, p.mode, want, library.ModeHLS)
	}
	if p.video.CodecName != "h264" || p.video.PixFmt != "yuv420p" {
		t.Errorf("video %s %s", p.video.CodecName, p.video.PixFmt)
	}
	if readFile(t, avi+".orig") != before {
		t.Error("the original was not kept")
	}
	entries, err := os.ReadDir(filepath.Dir(avi))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestConvertAVIOptions(t *testing.T) {
	needTools(t)

	t.Run("without --apply", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "Film.avi")
		makeAVI(t, file)
		before := readFile(t, file)
		out, err := convertAudio(t, file)
		if err != nil || !strings.Contains(out, "1 to convert") || !strings.Contains(out, "--languages") {
			t.Errorf("error %v, output %q", err, out)
		}
		entries, _ := os.ReadDir(filepath.Dir(file))
		if len(entries) != 1 || readFile(t, file) != before {
			t.Errorf("something was changed: %v", entries)
		}
	})

	t.Run("an existing MP4 is never overwritten", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "Film.avi")
		makeAVI(t, file)
		before := readFile(t, file)
		if err := os.WriteFile(filepath.Join(dir, "Film.mp4"), []byte("keep me"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := convertAudio(t, "--apply", file)
		if err != nil || !strings.Contains(out, "already exists") {
			t.Errorf("error %v, output %q", err, out)
		}
		if readFile(t, file) != before || readFile(t, filepath.Join(dir, "Film.mp4")) != "keep me" {
			t.Error("a file was changed")
		}
	})

	t.Run("--delete-originals", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "Film.avi")
		makeAVI(t, file)
		if err := os.Chmod(file, 0o640); err != nil {
			t.Fatal(err)
		}
		if out, err := convertAudio(t, "--apply", "--delete-originals", file); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 || entries[0].Name() != "Film.mp4" {
			t.Fatalf("files: %v", entries)
		}
		if info, err := entries[0].Info(); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("permissions: %v %v", info, err)
		}
	})

	t.Run("a broken file is left as it was", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.avi"), []byte("not a video"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := convertAudio(t, "--apply", dir); err == nil {
			t.Errorf("want an error, got %s", out)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 1 {
			t.Errorf("files: %v", entries)
		}
	})

	t.Run("language names are checked", func(t *testing.T) {
		for _, bad := range []string{"", "ru,en", "rus;eng", "rus,"} {
			if out, err := convertAudio(t, "--languages", bad, t.TempDir()); err == nil {
				t.Errorf("%q was accepted: %s", bad, out)
			}
		}
	})
}
