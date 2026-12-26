package library

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"

	"yeongsa/internal/naming"
)

// PrepDirName is the folder, next to a video, that holds generated files.
const PrepDirName = ".prep"

// PrepVersion changes when generated files must be rebuilt.
const PrepVersion = 1

// Playback modes written by prep.
const (
	ModeDirect      = "direct"      // play the original file
	ModeRemux       = "remux"       // play video.mp4 from the prep folder
	ModeHLS         = "hls"         // play hls/master.m3u8 from the prep folder
	ModeUnsupported = "unsupported" // browsers cannot play it
)

// PrepSubtitle is a subtitle extracted from inside a video.
type PrepSubtitle struct {
	File  string `json:"file"`
	Lang  string `json:"lang,omitempty"`
	Label string `json:"label,omitempty"`
}

// PrepInfo is .prep/<video name>/media.json.
type PrepInfo struct {
	Version   int            `json:"version"`
	Mode      string         `json:"mode"`
	Size      int64          `json:"size"`    // of the source video
	ModTime   int64          `json:"modTime"` // of the source video, Unix seconds
	Duration  float64        `json:"duration"`
	Subtitles []PrepSubtitle `json:"subtitles,omitempty"`
	Warnings  []string       `json:"warnings,omitempty"`
}

// EpisodeInfo is extra data about one episode.
type EpisodeInfo struct {
	Title string `json:"title,omitempty"`
}

// Info is info.json in a movie or show folder. It may be written by prep or by
// hand. Episodes are keyed like "S01E02".
type Info struct {
	Title       string                 `json:"title,omitempty"`
	Year        int                    `json:"year,omitempty"`
	EndYear     int                    `json:"endYear,omitempty"`
	Ongoing     bool                   `json:"ongoing,omitempty"`
	TMDbID      int                    `json:"tmdbId,omitempty"`
	Episodes    map[string]EpisodeInfo `json:"episodes,omitempty"`
	GeneratedBy string                 `json:"generatedBy,omitempty"`
}

// EpisodeKey is the key of an episode in Info.Episodes.
func EpisodeKey(season, episode int) string {
	return fmt.Sprintf("S%02dE%02d", season, episode)
}

// PrepDir is where generated files for a video live.
func PrepDir(video string) string {
	return path.Join(path.Dir(video), PrepDirName, naming.Stem(path.Base(video)))
}

// ReadJSON decodes a small JSON file. It reports false if the file is missing,
// too large or invalid.
func ReadJSON(fsys fs.FS, name string, v any) bool {
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	return err == nil && json.Unmarshal(data, v) == nil
}
