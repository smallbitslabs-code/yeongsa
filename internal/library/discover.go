package library

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"yeongsa/internal/naming"
)

// Media folder names under the media root.
const (
	MoviesDir = "movies"
	TVDir     = "tv"
)

// VideoFile is one video found on disk.
type VideoFile struct {
	Path    string // slash-separated, relative to the media root
	Size    int64
	Episode naming.Episode // only set for TV
}

// Folder is one movie or show folder.
type Folder struct {
	Dir    string // relative to the media root
	Name   string
	Videos []VideoFile // a movie has exactly one
}

// Tree is everything found under the media root.
type Tree struct {
	Movies []Folder
	Shows  []Folder
}

// Discover walks movies/* and tv/*. Folders without videos are left out.
func Discover(fsys fs.FS) Tree {
	var t Tree
	for _, dir := range subdirs(fsys, MoviesDir) {
		name := path.Base(dir)
		if v, ok := mainVideo(videos(fsys, dir), name); ok {
			t.Movies = append(t.Movies, Folder{Dir: dir, Name: name, Videos: []VideoFile{v}})
		}
	}
	for _, dir := range subdirs(fsys, TVDir) {
		show := Folder{Dir: dir, Name: path.Base(dir)}
		for _, v := range videos(fsys, dir) {
			if e, ok := naming.ParseEpisode(path.Base(v.Path)); ok {
				v.Episode = e
				show.Videos = append(show.Videos, v)
			}
		}
		for _, season := range subdirs(fsys, dir) {
			number, isSeason := naming.ParseSeason(path.Base(season))
			if !isSeason {
				continue
			}
			for _, v := range videos(fsys, season) {
				if e, ok := naming.ParseEpisode(path.Base(v.Path)); ok {
					e.Season = number // the folder wins over the file name
					v.Episode = e
					show.Videos = append(show.Videos, v)
				}
			}
		}
		if len(show.Videos) > 0 {
			t.Shows = append(t.Shows, show)
		}
	}
	return t
}

// mainVideo picks the file named like the folder, otherwise the largest one.
func mainVideo(all []VideoFile, folder string) (VideoFile, bool) {
	if len(all) == 0 {
		return VideoFile{}, false
	}
	for _, v := range all {
		if naming.Stem(path.Base(v.Path)) == folder {
			return v, true
		}
	}
	return slices.MaxFunc(all, func(a, b VideoFile) int { return int(min(max(a.Size-b.Size, -1), 1)) }), true
}

// entries lists a folder, skipping hidden names. Unreadable folders are empty.
func entries(fsys fs.FS, dir string) []fs.FileInfo {
	list, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil
	}
	var out []fs.FileInfo
	for _, e := range list {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// Stat follows symlinks. os.Root refuses ones that leave the root.
		info, err := fs.Stat(fsys, path.Join(dir, e.Name()))
		if err == nil {
			out = append(out, info)
		}
	}
	return out
}

func subdirs(fsys fs.FS, dir string) []string {
	var out []string
	for _, e := range entries(fsys, dir) {
		if e.IsDir() {
			out = append(out, path.Join(dir, e.Name()))
		}
	}
	return out
}

func videos(fsys fs.FS, dir string) []VideoFile {
	var out []VideoFile
	for _, e := range entries(fsys, dir) {
		if e.Mode().IsRegular() && naming.IsVideo(e.Name()) {
			out = append(out, VideoFile{Path: path.Join(dir, e.Name()), Size: e.Size()})
		}
	}
	return out
}
