package prep

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"

	"yeongsa/internal/library"
	"yeongsa/internal/naming"
	"yeongsa/internal/tmdb"
)

// generatedBy marks an info.json that prep may rewrite.
const generatedBy = "yeongsa-prep"

// After this many failures in a row TMDB is left alone, so that an outage does
// not delay the web server.
const giveUpAfter = 3

func (r *runner) movieInfo(ctx context.Context, f library.Folder) {
	r.fetchInfo(ctx, tmdb.Movie, f)
}

func (r *runner) showInfo(ctx context.Context, f library.Folder) {
	r.fetchInfo(ctx, tmdb.TV, f)
}

// fetchInfo adds whatever is missing from a folder. It never replaces a
// picture, or an info.json that somebody else wrote.
func (r *runner) fetchInfo(ctx context.Context, kind tmdb.Kind, f library.Folder) {
	if r.TMDB == nil {
		return
	}
	infoFile := path.Join(f.Dir, "info.json")
	var old library.Info
	library.ReadJSON(r.root.FS(), infoFile, &old)
	haveInfo := r.exists(infoFile)
	ours := !haveInfo || old.GeneratedBy == generatedBy
	needPoster := !r.hasPicture(f.Dir, "poster")
	needBackdrop := !r.hasPicture(f.Dir, "backdrop")

	missingTitles := map[int][]int{} // season -> episode numbers
	if kind == tmdb.TV && ours {
		for _, v := range f.Videos {
			e := v.Episode
			if old.Episodes[library.EpisodeKey(e.Season, e.Number)].Title == "" {
				missingTitles[e.Season] = append(missingTitles[e.Season], e.Number)
			}
		}
	}
	if !needPoster && !needBackdrop && haveInfo && len(missingTitles) == 0 {
		return
	}

	id, err := r.match(ctx, kind, naming.ParseTitle(f.Name), old.TMDbID)
	if r.failed(f.Dir, err) {
		return
	}
	if id == 0 {
		r.Log.Printf("%s: no match on TMDB, using the folder name", f.Dir)
		return
	}
	d, err := r.TMDB.Details(ctx, kind, id)
	if r.failed(f.Dir, err) {
		return
	}

	if needPoster {
		r.picture(ctx, f.Dir, "poster", "w500", d.PosterPath)
	}
	if needBackdrop {
		r.picture(ctx, f.Dir, "backdrop", "w1280", d.BackdropPath)
	}
	if !ours || r.TMDB == nil {
		return
	}

	out := library.Info{Title: d.Title, Year: year(d.ReleaseDate), TMDbID: id, GeneratedBy: generatedBy}
	if kind == tmdb.TV {
		out.Title, out.Year = d.Name, year(d.FirstAirDate)
		out.Ongoing = d.Status == "Returning Series" || d.Status == "In Production"
		if !out.Ongoing {
			out.EndYear = year(d.LastAirDate)
		}
		out.Episodes = old.Episodes
		if out.Episodes == nil {
			out.Episodes = map[string]library.EpisodeInfo{}
		}
		seasons := make([]int, 0, len(missingTitles))
		for s := range missingTitles {
			seasons = append(seasons, s)
		}
		slices.Sort(seasons)
		for _, season := range seasons {
			if r.TMDB == nil {
				break
			}
			titles, err := r.TMDB.Season(ctx, id, season)
			if r.failed(f.Dir, err) {
				continue
			}
			for _, n := range missingTitles[season] {
				if titles[n] != "" {
					out.Episodes[library.EpisodeKey(season, n)] = library.EpisodeInfo{Title: titles[n]}
				}
			}
		}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err == nil {
		err = r.write(infoFile, data)
	}
	if err != nil {
		r.Log.Printf("%s: %v", infoFile, err)
	}
}

// match finds the TMDB ID: an ID in the folder name first, then one already in
// info.json, then a search by name and year.
func (r *runner) match(ctx context.Context, kind tmdb.Kind, t naming.Title, known int) (int, error) {
	switch {
	case t.TMDbID != 0:
		return t.TMDbID, nil
	case t.IMDbID != "":
		return r.TMDB.FindIMDb(ctx, kind, t.IMDbID)
	case known != 0:
		return known, nil
	}
	return r.TMDB.Search(ctx, kind, t.Name, t.Year)
}

// failed logs an error and stops using TMDB when it is clearly not working.
func (r *runner) failed(dir string, err error) bool {
	if err == nil {
		r.failures = 0
		return false
	}
	r.Log.Printf("%s: %v", dir, err)
	r.failures++
	if errors.Is(err, tmdb.ErrUnauthorized) || (errors.Is(err, tmdb.ErrUnreachable) && r.failures >= giveUpAfter) {
		r.Log.Print("skipping TMDB for the rest of this run")
		r.TMDB = nil
	}
	return true
}

func (r *runner) picture(ctx context.Context, dir, name, size, remote string) {
	if remote == "" || r.TMDB == nil {
		return
	}
	data, err := r.TMDB.Image(ctx, size, remote)
	if err == nil {
		ext := path.Ext(remote)
		err = r.write(path.Join(dir, name+ext), data)
	}
	if err != nil {
		r.Log.Printf("%s: %s: %v", dir, name, err)
	}
}

// write creates a file in one step.
func (r *runner) write(name string, data []byte) error {
	tmp := path.Join(path.Dir(name), "."+path.Base(name)+".tmp")
	if err := r.root.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return r.root.Rename(tmp, name)
}

func (r *runner) exists(name string) bool {
	_, err := r.root.Lstat(name)
	return !errors.Is(err, fs.ErrNotExist)
}

func (r *runner) hasPicture(dir, name string) bool {
	return slices.ContainsFunc([]string{".jpg", ".jpeg", ".png"}, func(ext string) bool {
		return r.exists(path.Join(dir, name+ext))
	})
}

// year reads the year of a "2010-07-01" date.
func year(date string) int {
	if len(date) < 4 {
		return 0
	}
	n, _ := strconv.Atoi(date[:4])
	return n
}
