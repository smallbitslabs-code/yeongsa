package prep

import (
	"encoding/binary"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"yeongsa/internal/library"
)

// maxBitrate is where buffering becomes likely for a viewer far away.
const maxBitrate = 8_000_000

type stream struct {
	Index       int               `json:"index"`
	CodecType   string            `json:"codec_type"`
	CodecName   string            `json:"codec_name"`
	CodecTag    string            `json:"codec_tag_string"`
	PixFmt      string            `json:"pix_fmt"`
	Disposition map[string]int    `json:"disposition"`
	Tags        map[string]string `json:"tags"`
}

type format struct {
	Duration string `json:"duration"`
	BitRate  string `json:"bit_rate"`
}

type probeResult struct {
	Streams []stream `json:"streams"`
	Format  format   `json:"format"`
}

// plan is what to do with one video.
type plan struct {
	mode      string
	video     stream
	audio     []stream // the playable audio tracks, in file order
	subtitles []stream // text subtitles to extract
	warnings  []string
}

var (
	playableAudio = []string{"aac", "mp3", "opus", "flac"}
	textSubtitles = []string{"subrip", "srt", "ass", "ssa", "mov_text", "webvtt", "text"}
	languageRe    = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,4})?$`)
)

// language returns the track's language code. Anything unusual is dropped
// because the value ends up in an ffmpeg option.
func language(s stream) string {
	l := s.Tags["language"]
	if l == "und" || !languageRe.MatchString(l) {
		return ""
	}
	return l
}

func (p *plan) warn(format string, args ...any) {
	p.warnings = append(p.warnings, fmt.Sprintf(format, args...))
}

// makePlan decides how a file becomes playable without re-encoding.
func makePlan(probe probeResult, ext string, faststart bool) plan {
	var p plan
	webm := ext == ".webm"
	haveVideo := false
	var audio int
	var dropped []string
	for _, s := range probe.Streams {
		switch s.CodecType {
		case "video":
			if !haveVideo && s.Disposition["attached_pic"] == 0 {
				p.video, haveVideo = s, true
			}
		case "audio":
			audio++
			if slices.Contains(playableAudio, s.CodecName) || (webm && s.CodecName == "vorbis") {
				p.audio = append(p.audio, s)
			} else {
				dropped = append(dropped, s.CodecName)
			}
		case "subtitle":
			if slices.Contains(textSubtitles, s.CodecName) {
				p.subtitles = append(p.subtitles, s)
			} else {
				p.warn("picture-based subtitles (%s) cannot be shown in a browser", s.CodecName)
			}
		}
	}

	unsupported := func(format string, args ...any) plan {
		p.warn(format, args...)
		p.mode, p.audio, p.subtitles = library.ModeUnsupported, nil, nil
		return p
	}
	switch p.video.CodecName {
	case "h264":
		if pix := p.video.PixFmt; pix != "" && pix != "yuv420p" && pix != "yuvj420p" {
			return unsupported("H.264 in %s format does not play in browsers", pix)
		}
	case "hevc":
		p.warn("HEVC (H.265) video does not play in every browser")
	case "vp8", "vp9", "av1":
	case "":
		return unsupported("no video found")
	default:
		return unsupported("%s video does not play in browsers", p.video.CodecName)
	}
	if audio > 0 && len(p.audio) == 0 {
		return unsupported("%s audio does not play in browsers", strings.Join(dropped, ", "))
	}
	if len(dropped) > 0 {
		p.warn("left out %s audio, which browsers cannot play", strings.Join(dropped, ", "))
	}
	if rate, _ := strconv.Atoi(probe.Format.BitRate); rate > maxBitrate {
		p.warn("bitrate is %.0f Mbit/s and may buffer for someone far away", float64(rate)/1e6)
	}

	appleHEVC := p.video.CodecName != "hevc" || p.video.CodecTag == "hvc1"
	mp4 := ext == ".mp4" || ext == ".m4v"
	switch {
	case len(p.audio) > 1 && p.video.CodecName != "vp8":
		p.mode = library.ModeHLS
	case webm && len(dropped) == 0:
		p.mode = library.ModeDirect
	case mp4 && faststart && len(dropped) == 0 && appleHEVC && p.video.CodecName != "vp8":
		p.mode = library.ModeDirect
	case p.video.CodecName == "vp8":
		return unsupported("VP8 video only plays from a .webm file")
	default:
		p.mode = library.ModeRemux
	}
	return p
}

// isFastStart reports whether an MP4's index (moov) comes before its media
// data, so that playback can start without reading to the end.
func isFastStart(r io.ReadSeeker) bool {
	var header [16]byte
	for range 1000 {
		if _, err := io.ReadFull(r, header[:8]); err != nil {
			return false
		}
		size, read := int64(binary.BigEndian.Uint32(header[:4])), int64(8)
		switch string(header[4:8]) {
		case "moov":
			return true
		case "mdat":
			return false
		}
		if size == 1 {
			if _, err := io.ReadFull(r, header[8:]); err != nil {
				return false
			}
			size, read = int64(binary.BigEndian.Uint64(header[8:])), 16
		}
		if size < read {
			return false
		}
		if _, err := r.Seek(size-read, io.SeekCurrent); err != nil {
			return false
		}
	}
	return false
}
