package naming

import "testing"

func TestParseTitle(t *testing.T) {
	tests := []struct {
		in   string
		want Title
	}{
		{"Inception (2010)", Title{Name: "Inception", Year: 2010}},
		{"Breaking Bad (2008) [tt0903747]", Title{Name: "Breaking Bad", Year: 2008, IMDbID: "tt0903747"}},
		{"Inception [tmdb-27205]", Title{Name: "Inception", TMDbID: 27205}},
		{"Blade Runner 2049 (2017)", Title{Name: "Blade Runner 2049", Year: 2017}},
		{"Holiday Films", Title{Name: "Holiday Films"}},
		{"  Spaced   (1999)  ", Title{Name: "Spaced", Year: 1999}},
		{"[tmdb-5]", Title{Name: "[tmdb-5]", TMDbID: 5}},
	}
	for _, tt := range tests {
		if got := ParseTitle(tt.in); got != tt.want {
			t.Errorf("ParseTitle(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestParseSeason(t *testing.T) {
	tests := []struct {
		in   string
		want int
		ok   bool
	}{
		{"Season 1", 1, true},
		{"season 01", 1, true},
		{"Season13", 13, true},
		{"Specials", 0, true},
		{"Extras", 0, false},
		{"Season", 0, false},
	}
	for _, tt := range tests {
		got, ok := ParseSeason(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseSeason(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	tests := []struct {
		in      string
		season  int
		episode int
		title   string
		ok      bool
	}{
		{"Show S01E02.mp4", 1, 2, "", true},
		{"show.s1e3.1080p.mkv", 1, 3, "", true},
		{"Show 2x05.mp4", 2, 5, "", true},
		{"Show S01.E02.mp4", 1, 2, "", true},
		{"show.s01.e03.1080p.mkv", 1, 3, "", true},
		{"Show S01.E04 - The Return.mp4", 1, 4, "The Return", true},
		{"S01E01 - The Sorting Hat.mp4", 1, 1, "The Sorting Hat", true},
		{"Clip 1920x1080.mp4", 0, 0, "", false},
		{"Holiday.mp4", 0, 0, "", false},
	}
	for _, tt := range tests {
		got, ok := ParseEpisode(tt.in)
		want := Episode{Season: tt.season, Number: tt.episode, Title: tt.title}
		if ok != tt.ok || got != want {
			t.Errorf("ParseEpisode(%q) = %+v, %v; want %+v, %v", tt.in, got, ok, want, tt.ok)
		}
	}
}

func TestSubtitleLang(t *testing.T) {
	tests := []struct {
		video, file, lang string
		ok                bool
	}{
		{"Film.mp4", "Film.srt", "", true},
		{"Film.mp4", "Film.en.srt", "en", true},
		{"Film.mp4", "Film.pt-BR.SRT", "pt-BR", true},
		{"Film.mp4", "Film 2.en.srt", "", false},
		{"Film.mp4", "Film.directors.cut.srt", "", false},
		{"Film.mp4", "Film.en.vtt", "", false},
	}
	for _, tt := range tests {
		lang, ok := SubtitleLang(tt.video, tt.file)
		if lang != tt.lang || ok != tt.ok {
			t.Errorf("SubtitleLang(%q, %q) = %q, %v; want %q, %v", tt.video, tt.file, lang, ok, tt.lang, tt.ok)
		}
	}
}

func TestIsVideo(t *testing.T) {
	for name, want := range map[string]bool{"a.mp4": true, "a.MKV": true, "a.mov": true, "a.webm": true, "a.jpg": false, ".hidden.mp4": false} {
		if got := IsVideo(name); got != want {
			t.Errorf("IsVideo(%q) = %v, want %v", name, got, want)
		}
	}
}

func FuzzParsers(f *testing.F) {
	for _, s := range []string{"Inception (2010) [tt1375666]", "Season 99999999999999999999", "S01E01.mp4", "1x01", "[tmdb-99999999999999999999]"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		ParseTitle(s)
		ParseSeason(s)
		ParseEpisode(s)
		SubtitleLang(s, s+".en.srt")
	})
}
