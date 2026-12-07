package template

import (
	"path/filepath"
	"testing"
)

func TestRenderMovieTemplate(t *testing.T) {
	got := Render("{title} ({year})/{title} ({year}).{ext}", Vars{
		Title: "Dune: Part Two?",
		Year:  2024,
		Ext:   "mkv",
	})
	want := filepath.Join("Dune Part Two (2024)", "Dune Part Two (2024).mkv")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderTVTemplate(t *testing.T) {
	got := Render("{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}", Vars{
		Title:        "人生切割术",
		Year:         2022,
		Season:       1,
		Episode:      3,
		EpisodeTitle: "永恒之境",
		Ext:          "mkv",
	})
	want := filepath.Join("人生切割术 (2022)", "Season 01", "人生切割术 S01E03 - 永恒之境.mkv")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderMediaSpecTokens(t *testing.T) {
	got := Render("{title} ({year})/{title} - {original_title} [{resolution}] [{video_codec}] [{audio_codec}] [{hdr}].{ext}", Vars{
		Title:         "星际穿越",
		OriginalTitle: "Interstellar",
		Year:          2014,
		Resolution:    "2160p",
		VideoCodec:    "HEVC",
		AudioCodec:    "TrueHD Atmos",
		HDR:           "",
		Ext:           "mkv",
	})
	want := filepath.Join("星际穿越 (2014)", "星际穿越 - Interstellar [2160p] [HEVC] [TrueHD Atmos].mkv")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
