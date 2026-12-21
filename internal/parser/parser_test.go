package parser

import "testing"

func TestParseMovie(t *testing.T) {
	cases := []struct {
		in    string
		title string
		year  int
	}{
		{"Interstellar.2014.2160p.UHD.BluRay.x265.mkv", "Interstellar", 2014},
		{"[SubGroup] Dune.Part.Two.2024.1080p.WEB-DL.mkv", "Dune Part Two", 2024},
		{"奥本海默.2023.4K.HDR.mkv", "奥本海默", 2023},
		{"The.Matrix.1999.Remux.mkv", "The Matrix", 1999},
	}
	for _, tc := range cases {
		got := ParseMovie(tc.in)
		if got.Title != tc.title || got.Year != tc.year {
			t.Errorf("ParseMovie(%q) = (%q, %d), want (%q, %d)", tc.in, got.Title, got.Year, tc.title, tc.year)
		}
	}
}

func TestParseEpisode(t *testing.T) {
	cases := []struct {
		path    string
		season  int
		episode int
	}{
		{"Severance.S01E02.1080p.WEB-DL.mkv", 1, 2},
		{"Show.2x05.720p.mkv", 2, 5},
		{"漫长的季节 第1季 第08集.mp4", 1, 8},
		{"Season 02/EP04.mkv", 2, 4},
		{"01.mkv", 1, 1},
		{"Season 02/30.mp4", 2, 30},
		{"今天是太阳雨 05.mkv", 1, 5},
		{"今天是太阳雨.2026.12.2160p.WEB-DL.H265.DDP5.1.mkv", 1, 12},
		{"[SubGroup][AnimeName][07][1080p].mkv", 1, 7},
		{"Brooklyn 99 - 03.mkv", 1, 3},
		{"（1）.mp4", 1, 1},
		{"（2）.mkv", 1, 2},
		{"(3).mp4", 1, 3},
		{"Season 02/(30).mkv", 2, 30},
		{"庆余年（12）.mp4", 1, 12},
		{"狂飙 (08) 1080p.mkv", 1, 8},
	}
	for _, tc := range cases {
		got := ParseEpisode(tc.path, "TestShow", 2024)
		if got.Season != tc.season || got.Episode != tc.episode {
			t.Errorf("ParseEpisode(%q) = S%dE%d, want S%dE%d", tc.path, got.Season, got.Episode, tc.season, tc.episode)
		}
	}
}

func TestParseMediaInfo(t *testing.T) {
	got := ParseMediaInfo("Interstellar.2014.2160p.UHD.BluRay.x265.HDR.TrueHD.7.1.Atmos.mkv")
	if got.Resolution != "2160p" || got.VideoCodec != "HEVC" || got.AudioCodec != "TrueHD Atmos" || got.HDR != "HDR" || got.Source != "BluRay" {
		t.Fatalf("ParseMediaInfo mismatch: %+v", got)
	}
	got2 := ParseMediaInfo("Severance.S01E01.1080p.ATVP.WEB-DL.DDP5.1.DV.H.264.mkv")
	if got2.Resolution != "1080p" || got2.VideoCodec != "H264" || got2.AudioCodec != "EAC3" || got2.HDR != "DV" || got2.Source != "WEB-DL" {
		t.Fatalf("ParseMediaInfo #2 mismatch: %+v", got2)
	}
}
