// Package naming reads titles, seasons, episodes and subtitle languages from
// file and folder names.
package naming

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Title is what a movie or show folder name says about its content.
type Title struct {
	Name   string
	Year   int
	IMDbID string
	TMDbID int
}

// Episode is what an episode file name says about its content.
type Episode struct {
	Season int
	Number int
	Title  string
}

var (
	imdbRe   = regexp.MustCompile(`(?i)\[(tt\d{5,10})\]`)
	tmdbRe   = regexp.MustCompile(`(?i)\[tmdb-(\d{1,10})\]`)
	yearRe   = regexp.MustCompile(`\(((?:19|20)\d{2})\)\s*$`)
	seasonRe = regexp.MustCompile(`(?i)^season\s*(\d{1,4})$`)
	sxxexxRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,4})[ ._-]?e(\d{1,4})`)
	nxnnRe   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(\d{1,2})x(\d{2,3})(?:$|[^0-9])`)
	langRe   = regexp.MustCompile(`^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,4})?$`)
)

// ParseTitle parses "Title (Year) [tt1234567]" or "Title (Year) [tmdb-123]".
// Year and ID are optional.
func ParseTitle(folder string) Title {
	var t Title
	rest := folder
	if m := imdbRe.FindStringSubmatch(rest); m != nil {
		t.IMDbID = strings.ToLower(m[1])
		rest = imdbRe.ReplaceAllString(rest, "")
	}
	if m := tmdbRe.FindStringSubmatch(rest); m != nil {
		t.TMDbID, _ = strconv.Atoi(m[1])
		rest = tmdbRe.ReplaceAllString(rest, "")
	}
	rest = strings.TrimSpace(rest)
	if m := yearRe.FindStringSubmatch(rest); m != nil {
		t.Year, _ = strconv.Atoi(m[1])
		rest = yearRe.ReplaceAllString(rest, "")
	}
	t.Name = strings.TrimSpace(rest)
	if t.Name == "" {
		t.Name = strings.TrimSpace(folder)
	}
	return t
}

// ParseSeason parses a season folder name. "Specials" is season 0.
func ParseSeason(folder string) (int, bool) {
	name := strings.TrimSpace(folder)
	if strings.EqualFold(name, "specials") {
		return 0, true
	}
	m := seasonRe.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// ParseEpisode finds S01E02 or 1x02 in a file name. Text after a " - "
// following the number is taken as the episode title.
func ParseEpisode(filename string) (Episode, bool) {
	stem := Stem(filename)
	loc := sxxexxRe.FindStringSubmatchIndex(stem)
	if loc == nil {
		loc = nxnnRe.FindStringSubmatchIndex(stem)
	}
	if loc == nil {
		return Episode{}, false
	}
	var e Episode
	e.Season, _ = strconv.Atoi(stem[loc[2]:loc[3]])
	e.Number, _ = strconv.Atoi(stem[loc[4]:loc[5]])
	if after, ok := strings.CutPrefix(stem[loc[5]:], " - "); ok {
		e.Title = strings.TrimSpace(after)
	}
	return e, true
}

// Stem is the file name without its extension.
func Stem(filename string) string {
	return strings.TrimSuffix(filename, path.Ext(filename))
}

// IsVideo reports whether name looks like a video file we handle.
func IsVideo(name string) bool {
	if strings.HasPrefix(name, ".") {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".mp4", ".m4v", ".mkv", ".mov", ".webm":
		return true
	}
	return false
}

// SubtitleLang reports whether file is an .srt for video, and its language
// code if the name carries one ("Film.en.srt").
func SubtitleLang(video, file string) (string, bool) {
	if !strings.EqualFold(path.Ext(file), ".srt") {
		return "", false
	}
	vstem, sstem := Stem(video), Stem(file)
	if sstem == vstem {
		return "", true
	}
	lang, ok := strings.CutPrefix(sstem, vstem+".")
	if !ok || !langRe.MatchString(lang) {
		return "", false
	}
	return lang, true
}
