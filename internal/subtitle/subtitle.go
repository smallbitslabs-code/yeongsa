// Package subtitle converts SubRip subtitles to WebVTT.
package subtitle

import (
	"bytes"
	"regexp"
)

var timingRe = regexp.MustCompile(`(?m)^(\d{1,2}:\d{2}:\d{2}),(\d{3})[ \t]*-->[ \t]*(\d{1,2}:\d{2}:\d{2}),(\d{3})`)

// ToVTT converts SRT to WebVTT. Only timing lines are rewritten, so commas in
// the dialogue are kept.
func ToVTT(srt []byte) []byte {
	body := bytes.TrimPrefix(srt, []byte("\ufeff"))
	body = bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n"))
	body = timingRe.ReplaceAll(body, []byte("$1.$2 --> $3.$4"))
	return append([]byte("WEBVTT\n\n"), body...)
}
