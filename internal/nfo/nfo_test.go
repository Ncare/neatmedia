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
}
