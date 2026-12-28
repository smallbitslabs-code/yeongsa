package prep

import (
	"bytes"
	"encoding/binary"
	"testing"

	"yeongsa/internal/library"
)

func vid(codec, pix string) stream { return stream{CodecType: "video", CodecName: codec, PixFmt: pix} }
func aud(codec, lang string) stream {
	return stream{Index: 1, CodecType: "audio", CodecName: codec, Tags: map[string]string{"language": lang}}
}

func TestPlan(t *testing.T) {
	h264 := vid("h264", "yuv420p")
	tests := []struct {
		name      string
		ext       string
		faststart bool
		streams   []stream
		mode      string
		audio     int
		warnings  int
	}{
		{"plain mp4", ".mp4", true, []stream{h264, aud("aac", "eng")}, library.ModeDirect, 1, 0},
		{"silent mp4", ".mp4", true, []stream{h264}, library.ModeDirect, 0, 0},
		{"index at the end", ".mp4", false, []stream{h264, aud("aac", "eng")}, library.ModeRemux, 1, 0},
		{"mkv", ".mkv", false, []stream{h264, aud("aac", "eng")}, library.ModeRemux, 1, 0},
		{"webm", ".webm", false, []stream{vid("vp9", "yuv420p"), aud("vorbis", "")}, library.ModeDirect, 1, 0},
		{"two languages", ".mp4", true, []stream{h264, aud("aac", "eng"), aud("aac", "rus")}, library.ModeHLS, 2, 0},
		{"extra dts track is dropped", ".mkv", false, []stream{h264, aud("dts", "eng"), aud("aac", "rus")}, library.ModeRemux, 1, 1},
		{"only ac3", ".mp4", true, []stream{h264, aud("ac3", "eng")}, library.ModeUnsupported, 0, 1},
		{"10-bit h264", ".mkv", false, []stream{vid("h264", "yuv420p10le"), aud("aac", "")}, library.ModeUnsupported, 0, 1},
		{"hevc plays with a warning", ".mov", false, []stream{vid("hevc", "yuv420p10le"), aud("aac", "")}, library.ModeRemux, 1, 1},
		{"old codec", ".mkv", false, []stream{vid("mpeg4", "yuv420p"), aud("mp3", "")}, library.ModeUnsupported, 0, 1},
		{"cover art is not video", ".mp4", true, []stream{{CodecType: "video", CodecName: "mjpeg", Disposition: map[string]int{"attached_pic": 1}}, aud("aac", "")}, library.ModeUnsupported, 0, 1},
	}
	for _, tt := range tests {
		got := makePlan(probeResult{Streams: tt.streams}, tt.ext, tt.faststart)
		if got.mode != tt.mode || len(got.audio) != tt.audio || len(got.warnings) != tt.warnings {
			t.Errorf("%s: mode=%s audio=%d warnings=%q", tt.name, got.mode, len(got.audio), got.warnings)
		}
	}
}

func TestPlanSubtitlesAndBitrate(t *testing.T) {
	got := makePlan(probeResult{
		Streams: []stream{vid("h264", "yuv420p"),
			{Index: 2, CodecType: "subtitle", CodecName: "subrip", Tags: map[string]string{"language": "fre", "title": "Forced"}},
			{Index: 3, CodecType: "subtitle", CodecName: "hdmv_pgs_subtitle"}},
		Format: format{BitRate: "20000000"},
	}, ".mp4", true)
	if len(got.subtitles) != 1 || got.subtitles[0].Index != 2 || len(got.warnings) != 2 {
		t.Errorf("subtitles=%+v warnings=%q", got.subtitles, got.warnings)
	}
}

func TestLanguageTagsCannotInjectOptions(t *testing.T) {
	for in, want := range map[string]string{"eng": "eng", "pt-BR": "pt-BR", "und": "", "en,default:yes": "", "a b": "", "": ""} {
		if got := language(aud("aac", in)); got != want {
			t.Errorf("language(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsFastStart(t *testing.T) {
	box := func(name string, size int) []byte {
		b := make([]byte, size)
		binary.BigEndian.PutUint32(b, uint32(size))
		copy(b[4:], name)
		return b
	}
	join := func(b ...[]byte) *bytes.Reader { return bytes.NewReader(bytes.Join(b, nil)) }
	large := make([]byte, 24) // a box with a 64-bit size
	binary.BigEndian.PutUint32(large, 1)
	copy(large[4:], "free")
	binary.BigEndian.PutUint64(large[8:], 24)

	if !isFastStart(join(box("ftyp", 16), large, box("moov", 8), box("mdat", 32))) {
		t.Error("moov first should be fast start")
	}
	if isFastStart(join(box("ftyp", 16), box("mdat", 32), box("moov", 8))) {
		t.Error("mdat first is not fast start")
	}
	for _, junk := range [][]byte{nil, []byte("not a video file"), {0, 0, 0, 0, 'f', 'r', 'e', 'e'}, {0, 0, 0, 1, 'f', 'r', 'e', 'e', 255, 255, 255, 255, 255, 255, 255, 255}} {
		if isFastStart(bytes.NewReader(junk)) {
			t.Errorf("junk %v", junk)
		}
	}
}
