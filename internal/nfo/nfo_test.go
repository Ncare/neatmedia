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

	// Verify tolerant parsing of third-party NFO with BOM, empty numeric tags, and actors.
	thirdPartyPath := filepath.Join(tmp, "thirdparty.nfo")
	bomXML := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>测试第三方NFO</title>
  <runtime>120 min</runtime>
  <year></year>
  <premiered>2020-05-01</premiered>
  <rating>8.8</rating>
  <actor>
    <name>张译</name>
    <role>主角</role>
    <order></order>
    <type>Actor</type>
  </actor>
</movie>`)...)
	_ = os.WriteFile(thirdPartyPath, bomXML, 0o644)
	tp, err := ReadMovieNFO(thirdPartyPath)
	if err != nil {
		t.Fatalf("ReadMovieNFO thirdparty failed: %v", err)
	}
	if tp.Year != 2020 || tp.Runtime != 120 || tp.Rating != 8.8 || len(tp.Cast) != 1 || tp.Cast[0].Name != "张译" {
		t.Fatalf("thirdparty NFO parsed unexpectedly: %+v", tp)
	}

	// Verify round-trip WriteTVShowNFO -> ReadTVShowNFO preserves directors, seasons, and cast.
	tvNFOPath := filepath.Join(tmp, "tvshow.nfo")
	err = WriteTVShowNFO(tvNFOPath, &tmdb.TVDetail{
		ID:               307853,
		IMDbID:           "tt36982492",
		Title:            "今天是太阳雨",
		OriginalTitle:    "今天是太阳雨",
		Year:             2026,
		FirstAirDate:     "2026-11-06",
		Status:           "Ended",
		NumberOfSeasons:  1,
		NumberOfEpisodes: 24,
		Rating:           8.6,
		Creators:         []string{"某导演"},
		Cast: []tmdb.Actor{
			{Name: "演员A", Role: "郑雨", Order: 0, ProfilePath: "/a.jpg"},
			{Name: "演员B", Role: "陈砚周", Order: 1, ProfilePath: "/b.jpg"},
		},
	}, "https://image.tmdb.org/t/p")
	if err != nil {
		t.Fatalf("WriteTVShowNFO: %v", err)
	}
	readTV, err := ReadTVShowNFO(tvNFOPath)
	if err != nil {
		t.Fatalf("ReadTVShowNFO: %v", err)
	}
	if len(readTV.Creators) != 1 || readTV.Creators[0] != "某导演" || len(readTV.Cast) != 2 || readTV.Cast[0].Name != "演员A" || readTV.NumberOfSeasons != 1 {
		t.Fatalf("ReadTVShowNFO round-trip mismatch: %+v", readTV)
	}
}
