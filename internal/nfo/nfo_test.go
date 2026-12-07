package nfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"neatmedia/internal/tmdb"
)

func TestWriteMovieAndTVNFO(t *testing.T) {
	tmp := t.TempDir()

	moviePath := filepath.Join(tmp, "movie.nfo")
	err := WriteMovieNFO(moviePath, &tmdb.MovieDetail{
		ID:            157336,
		IMDbID:        "tt0816692",
		Title:         "星际穿越",
		OriginalTitle: "Interstellar",
		Year:          2014,
		Rating:        8.4,
		Directors:     []string{"Christopher Nolan"},
		Cast:          []tmdb.Actor{{Name: "Matthew McConaughey", Role: "Cooper", ProfilePath: "/abc.jpg"}},
	}, "https://image.tmdb.org/t/p")
	if err != nil {
		t.Fatalf("WriteMovieNFO: %v", err)
	}
	data, _ := os.ReadFile(moviePath)
	xmlStr := string(data)
	for _, needle := range []string{"<movie>", "星际穿越", "tt0816692", "Matthew McConaughey", "<actor>"} {
		if !strings.Contains(xmlStr, needle) {
			t.Errorf("movie.nfo missing %q", needle)
		}
	}

	epPath := filepath.Join(tmp, "S01E01.nfo")
	err = WriteEpisodeNFO(epPath, "人生切割术", &tmdb.EpisodeDetail{
		ID:            999,
		SeasonNumber:  1,
		EpisodeNumber: 1,
		Name:          "关于地狱的好消息",
	})
	if err != nil {
		t.Fatalf("WriteEpisodeNFO: %v", err)
	}
	epData, _ := os.ReadFile(epPath)
	if !strings.Contains(string(epData), "<episodedetails>") || !strings.Contains(string(epData), "关于地狱的好消息") {
		t.Errorf("episode.nfo invalid content: %s", string(epData))
	}

	// Verify round-trip ReadMovieNFO and ReadEpisodeNFO.
	readMovie, err := ReadMovieNFO(moviePath)
	if err != nil {
		t.Fatalf("ReadMovieNFO: %v", err)
	}
	if readMovie.Title != "星际穿越" || readMovie.ID != 157336 || readMovie.IMDbID != "tt0816692" || len(readMovie.Cast) != 1 || readMovie.Cast[0].ProfilePath != "/abc.jpg" {
		t.Errorf("ReadMovieNFO mismatch: %+v", readMovie)
	}

	readEp, err := ReadEpisodeNFO(epPath)
	if err != nil {
		t.Fatalf("ReadEpisodeNFO: %v", err)
	}
	if readEp.Name != "关于地狱的好消息" || readEp.SeasonNumber != 1 || readEp.EpisodeNumber != 1 {
		t.Errorf("ReadEpisodeNFO mismatch: %+v", readEp)
	}
}
