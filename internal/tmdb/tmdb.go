// Package tmdb is the small part of The Movie Database API that prep needs.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

const maxImage = 20 << 20

var imagePath = regexp.MustCompile(`^/[A-Za-z0-9_-]+\.(jpg|jpeg|png)$`)

// ErrUnauthorized means the token was refused.
var ErrUnauthorized = errors.New("TMDB refused the token, check TMDB_TOKEN")

// ErrUnreachable means TMDB could not be contacted or is failing.
var ErrUnreachable = errors.New("TMDB is not reachable")

// Client calls TMDB. The token is only ever sent as a header, so it does not
// end up in URLs or error messages.
type Client struct {
	Token  string // the "API Read Access Token"
	API    string
	Images string
	HTTP   *http.Client
}

// New returns a client for the real service.
func New(token string) *Client {
	return &Client{
		Token:  token,
		API:    "https://api.themoviedb.org/3",
		Images: "https://image.tmdb.org/t/p",
		HTTP:   &http.Client{Timeout: 20 * time.Second},
	}
}

// Kind is "movie" or "tv".
type Kind string

const (
	Movie Kind = "movie"
	TV    Kind = "tv"
)

// Details describes a movie or show.
type Details struct {
	Title        string `json:"title"` // movies
	Name         string `json:"name"`  // shows
	ReleaseDate  string `json:"release_date"`
	FirstAirDate string `json:"first_air_date"`
	LastAirDate  string `json:"last_air_date"`
	Status       string `json:"status"`
	PosterPath   string `json:"poster_path"`
	BackdropPath string `json:"backdrop_path"`
}

type result struct {
	ID int `json:"id"`
}

// Search returns the ID of the best match, or 0. year may be 0.
func (c *Client) Search(ctx context.Context, kind Kind, name string, year int) (int, error) {
	q := url.Values{"query": {name}}
	if year != 0 {
		key := "primary_release_year"
		if kind == TV {
			key = "first_air_date_year"
		}
		q.Set(key, strconv.Itoa(year))
	}
	var out struct {
		Results []result `json:"results"`
	}
	if err := c.get(ctx, "/search/"+string(kind)+"?"+q.Encode(), &out); err != nil || len(out.Results) == 0 {
		return 0, err
	}
	return out.Results[0].ID, nil
}

// FindIMDb returns the TMDB ID for an IMDb ID, or 0.
func (c *Client) FindIMDb(ctx context.Context, kind Kind, imdbID string) (int, error) {
	var out struct {
		Movies []result `json:"movie_results"`
		TV     []result `json:"tv_results"`
	}
	if err := c.get(ctx, "/find/"+url.PathEscape(imdbID)+"?external_source=imdb_id", &out); err != nil {
		return 0, err
	}
	found := out.Movies
	if kind == TV {
		found = out.TV
	}
	if len(found) == 0 {
		return 0, nil
	}
	return found[0].ID, nil
}

// Details returns the movie or show with this ID.
func (c *Client) Details(ctx context.Context, kind Kind, id int) (Details, error) {
	var out Details
	err := c.get(ctx, fmt.Sprintf("/%s/%d", kind, id), &out)
	return out, err
}

// Season returns episode titles by episode number.
func (c *Client) Season(ctx context.Context, id, season int) (map[int]string, error) {
	var out struct {
		Episodes []struct {
			Number int    `json:"episode_number"`
			Name   string `json:"name"`
		} `json:"episodes"`
	}
	if err := c.get(ctx, fmt.Sprintf("/tv/%d/season/%d", id, season), &out); err != nil {
		return nil, err
	}
	titles := map[int]string{}
	for _, e := range out.Episodes {
		titles[e.Number] = e.Name
	}
	return titles, nil
}

// Image downloads artwork. size is for example "w500".
func (c *Client) Image(ctx context.Context, size, path string) ([]byte, error) {
	if !imagePath.MatchString(path) {
		return nil, fmt.Errorf("unexpected image path %q", path)
	}
	body, err := c.fetch(ctx, c.Images+"/"+size+path, false)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxImage+1))
	if err == nil && len(data) > maxImage {
		err = errors.New("image is too large")
	}
	return data, err
}

func (c *Client) get(ctx context.Context, path string, v any) error {
	body, err := c.fetch(ctx, c.API+path, true)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(v)
}

func (c *Client) fetch(ctx context.Context, address string, authorise bool) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if authorise {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if res.StatusCode == http.StatusOK {
		return res.Body, nil
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return nil, fmt.Errorf("%w: %s", ErrUnreachable, res.Status)
	}
	return nil, fmt.Errorf("TMDB answered %s", res.Status)
}
