package organizer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"neatmedia/internal/config"
	"neatmedia/internal/tmdb"
)

func TestMovieRenameMoveConflictAndCleanup(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src_movies")
	dstDir := filepath.Join(root, "dst_movies")
	cfgPath := filepath.Join(root, "config.json")

	movieFolder := filepath.Join(srcDir, "Interstellar.2014.2160p")
	if err := os.MkdirAll(movieFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	videoFile := filepath.Join(movieFolder, "Interstellar.2014.2160p.mkv")
	if err := os.WriteFile(videoFile, []byte("fake video data"), 0o644); err != nil {
		t.Fatal(err)
	}
	nfoFile := filepath.Join(movieFolder, "movie.nfo")
	posterFile := filepath.Join(movieFolder, "poster.jpg")
	_ = os.WriteFile(nfoFile, []byte("<movie/>"), 0o644)
	_ = os.WriteFile(posterFile, []byte("jpg"), 0o644)

	store, err := config.NewStore(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.MovieSourceDir = srcDir
	cfg.MovieTargetDir = dstDir
	cfg.CleanEmptyDirs = true
	cfg.ConflictPolicy = "skip"
	if err := store.Save(cfg); err != nil {
		t.Fatal(err)
	}

	eng := NewEngine(store)
	items, err := eng.ScanMovies(srcDir)
	if err != nil || len(items) != 1 {
		t.Fatalf("ScanMovies: len=%d err=%v", len(items), err)
	}

	// Simulate Step 1 completed metadata + companions.
	item := items[0]
	item.Meta = &tmdb.MovieDetail{
		ID:            157336,
		Title:         "星际穿越",
		OriginalTitle: "Interstellar",
		Year:          2014,
	}
	item.Companions = CompanionFiles{NFO: nfoFile, Poster: posterFile}
	item.Status = StatusScraped

	// Step 2: Rename in source dir.
	renamed, err := eng.RenameMovie(item.ID)
	if err != nil {
		t.Fatalf("RenameMovie: %v", err)
	}
	wantRenamed := filepath.Join(srcDir, "星际穿越 (2014)", "星际穿越 (2014).mkv")
	if renamed.FilePath != wantRenamed {
		t.Fatalf("renamed path = %q, want %q", renamed.FilePath, wantRenamed)
	}
	if !fileExists(filepath.Join(srcDir, "星际穿越 (2014)", "星际穿越 (2014).nfo")) {
		t.Fatalf("companion movie NFO was not renamed with video")
	}

	// Step 3: Move to target dir & verify empty source folder cleanup.
	moved, err := eng.MoveMovie(item.ID)
	if err != nil {
		t.Fatalf("MoveMovie: %v", err)
	}
	wantTarget := filepath.Join(dstDir, "星际穿越 (2014)", "星际穿越 (2014).mkv")
	if moved.Status != StatusMoved || !fileExists(wantTarget) {
		t.Fatalf("expected moved file at %q, status=%s", wantTarget, moved.Status)
	}
	if !fileExists(filepath.Join(dstDir, "星际穿越 (2014)", "poster.jpg")) {
		t.Fatalf("expected poster.jpg in target dir")
	}
	if fileExists(filepath.Join(srcDir, "星际穿越 (2014)")) {
		t.Fatalf("expected empty source folder to be cleaned up")
	}
	if !fileExists(srcDir) {
		t.Fatalf("source root dir must never be deleted")
	}

	// Test conflict skip behavior.
	dupFile := filepath.Join(srcDir, "Interstellar.2014.mkv")
	_ = os.WriteFile(dupFile, []byte("duplicate"), 0o644)
	items2, _ := eng.ScanMovies(srcDir)
	items2[0].Meta = item.Meta
	items2[0].Status = StatusScraped
	skipped, err := eng.MoveMovie(items2[0].ID)
	if err != nil {
		t.Fatalf("MoveMovie conflict: %v", err)
	}
	if skipped.Status != StatusSkipped {
		t.Fatalf("expected conflict status skipped, got %s", skipped.Status)
	}
}

func TestScanPrioritizesLocalNFO(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "movies")
	movieDir := filepath.Join(srcDir, "LocalMovie")
	_ = os.MkdirAll(movieDir, 0o755)
	_ = os.WriteFile(filepath.Join(movieDir, "demo.mkv"), []byte("video"), 0o644)
	_ = os.WriteFile(filepath.Join(movieDir, "poster.jpg"), []byte("img"), 0o644)
	_ = os.WriteFile(filepath.Join(movieDir, "movie.nfo"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>本地测试电影</title>
  <originaltitle>Local Test Movie</originaltitle>
  <year>2021</year>
  <tmdbid>12345</tmdbid>
</movie>`), 0o644)

	store, _ := config.NewStore(filepath.Join(root, "config.json"))
	eng := NewEngine(store)
	items, err := eng.ScanMovies(srcDir)
	if err != nil || len(items) != 1 {
		t.Fatalf("ScanMovies failed: len=%d err=%v", len(items), err)
	}
	got := items[0]
	if !got.FromLocalNFO || got.Status != StatusScraped || got.Meta == nil || got.Meta.Title != "本地测试电影" || got.Meta.ID != 12345 {
		t.Fatalf("expected local NFO loaded, got: %+v (meta=%+v)", got, got.Meta)
	}
	if got.Companions.Poster == "" {
		t.Fatalf("expected local poster.jpg to be detected")
	}

	// Test editing metadata rewrites local NFO and updates rename preview.
	updated, err := eng.UpdateMovieMeta(got.ID, MovieMetaUpdate{
		Title:         "修改后的片名",
		OriginalTitle: "Edited Movie",
		Year:          2025,
		Overview:      "手动编辑后的简介",
		Genres:        []string{"科幻", "剧情"},
		Cast:          []tmdb.Actor{{Name: "张三", Role: "主角"}},
	})
	if err != nil {
		t.Fatalf("UpdateMovieMeta failed: %v", err)
	}
	if updated.Meta.Title != "修改后的片名" || updated.Meta.Year != 2025 {
		t.Fatalf("updated meta mismatch: %+v", updated.Meta)
	}
	// Re-scan should read back the edited local NFO.
	items2, _ := eng.ScanMovies(srcDir)
	if items2[0].Meta.Title != "修改后的片名" || items2[0].Meta.Overview != "手动编辑后的简介" {
		t.Fatalf("edited NFO was not persisted cleanly: %+v", items2[0].Meta)
	}
}

func TestUpdateMetaMediaInfo(t *testing.T) {
	root := t.TempDir()
	movieDir := filepath.Join(root, "movies")
	tvDir := filepath.Join(root, "tv", "DemoShow")
	_ = os.MkdirAll(movieDir, 0o755)
	_ = os.MkdirAll(tvDir, 0o755)
	_ = os.WriteFile(filepath.Join(movieDir, "sample.avi"), []byte("dummy"), 0o644)
	_ = os.WriteFile(filepath.Join(tvDir, "01.avi"), []byte("dummy"), 0o644)
	_ = os.WriteFile(filepath.Join(tvDir, "02.avi"), []byte("dummy"), 0o644)

	store, _ := config.NewStore(filepath.Join(root, "config.json"))
	cfg := config.Default()
	cfg.MovieTemplate = "{title} ({year})/{title} ({year}).{resolution}.{video_codec}.{audio_codec}.{ext}"
	cfg.TVTemplate = "{title} ({year})/Season {season:02d}/{title} - S{season:02d}E{episode:02d}.{resolution}.{video_codec}.{audio_codec}.{ext}"
	_ = store.Save(cfg)

	eng := NewEngine(store)
	movies, err := eng.ScanMovies(movieDir)
	if err != nil || len(movies) != 1 {
		t.Fatalf("ScanMovies failed: len=%d err=%v", len(movies), err)
	}
	res := "1080p"
	vcodec := "HEVC"
	acodec := "AAC"
	mUpd, err := eng.UpdateMovieMeta(movies[0].ID, MovieMetaUpdate{
		Title:      "测试电影",
		Year:       2024,
		Resolution: &res,
		VideoCodec: &vcodec,
		AudioCodec: &acodec,
	})
	if err != nil {
		t.Fatalf("UpdateMovieMeta failed: %v", err)
	}
	if !strings.Contains(mUpd.RenamePreview, "1080p.HEVC.AAC.avi") {
		t.Fatalf("expected movie rename preview to include edited media info, got %q", mUpd.RenamePreview)
	}

	shows, err := eng.ScanTV(filepath.Join(root, "tv"))
	if err != nil || len(shows) != 1 || len(shows[0].Episodes) != 2 {
		t.Fatalf("ScanTV failed: len=%d err=%v", len(shows), err)
	}
	res2 := "2160p"
	vcodec2 := "H264"
	acodec2 := "EAC3"
	tvUpd, err := eng.UpdateTVMeta(shows[0].ID, TVMetaUpdate{
		Title:      "测试剧集",
		Year:       2025,
		Resolution: &res2,
		VideoCodec: &vcodec2,
		AudioCodec: &acodec2,
	})
	if err != nil {
		t.Fatalf("UpdateTVMeta failed: %v", err)
	}
	for _, ep := range tvUpd.Episodes {
		if ep.MediaInfo.Resolution != "2160p" || ep.MediaInfo.VideoCodec != "H264" || ep.MediaInfo.AudioCodec != "EAC3" {
			t.Fatalf("episode mediaInfo not updated: %+v", ep.MediaInfo)
		}
		if !strings.Contains(ep.RenamePreview, "2160p.H264.EAC3.avi") {
			t.Fatalf("expected episode rename preview to include edited media info, got %q", ep.RenamePreview)
		}
	}

	// Omitting media spec fields (nil) should preserve existing episode values.
	tvUpd2, err := eng.UpdateTVMeta(shows[0].ID, TVMetaUpdate{
		Title: "测试剧集改名",
		Year:  2025,
	})
	if err != nil {
		t.Fatalf("UpdateTVMeta preserve failed: %v", err)
	}
	if tvUpd2.Episodes[0].MediaInfo.VideoCodec != "H264" {
		t.Fatalf("expected nil VideoCodec to preserve existing value, got %q", tvUpd2.Episodes[0].MediaInfo.VideoCodec)
	}
}
