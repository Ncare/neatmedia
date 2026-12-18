package organizer

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"neatmedia/internal/config"
	"neatmedia/internal/douban"
	"neatmedia/internal/mediaprobe"
	"neatmedia/internal/nfo"
	"neatmedia/internal/parser"
	"neatmedia/internal/template"
	"neatmedia/internal/tmdb"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusMatched   Status = "matched"
	StatusScraped   Status = "scraped"
	StatusRenamed   Status = "renamed"
	StatusMoved     Status = "moved"
	StatusSkipped   Status = "skipped"
	StatusUnmatched Status = "unmatched"
)

type CompanionFiles struct {
	NFO    string `json:"nfo,omitempty"`
	Poster string `json:"poster,omitempty"`
	Fanart string `json:"fanart,omitempty"`
}

type MovieItem struct {
	ID            string            `json:"id"`
	ScanOrder     int               `json:"-"`
	SourceDir     string            `json:"sourceDir"`
	FilePath      string            `json:"filePath"`
	FileName      string            `json:"fileName"`
	Ext           string            `json:"ext"`
	Size          int64             `json:"size"`
	ParsedTitle   string            `json:"parsedTitle"`
	ParsedYear    int               `json:"parsedYear"`
	MediaInfo     parser.MediaInfo  `json:"mediaInfo"`
	Status        Status            `json:"status"`
	Error         string            `json:"error,omitempty"`
	Conflict      bool              `json:"conflict"`
	FromLocalNFO  bool              `json:"fromLocalNfo"`
	RenamePreview string            `json:"renamePreview"`
	MovePreview   string            `json:"movePreview"`
	Meta          *tmdb.MovieDetail `json:"meta,omitempty"`
	Companions    CompanionFiles    `json:"companions"`
}

type TVEpisodeItem struct {
	FilePath      string              `json:"filePath"`
	FileName      string              `json:"fileName"`
	Ext           string              `json:"ext"`
	Size          int64               `json:"size"`
	Season        int                 `json:"season"`
	Episode       int                 `json:"episode"`
	MediaInfo     parser.MediaInfo    `json:"mediaInfo"`
	Meta          *tmdb.EpisodeDetail `json:"meta,omitempty"`
	NFOPath       string              `json:"nfoPath,omitempty"`
	ThumbPath     string              `json:"thumbPath,omitempty"`
	RenamePreview string              `json:"renamePreview"`
	MovePreview   string              `json:"movePreview"`
	Conflict      bool                `json:"conflict"`
}

type TVShowItem struct {
	ID            string            `json:"id"`
	ScanOrder     int               `json:"-"`
	SourceDir     string            `json:"sourceDir"`
	ShowDir       string            `json:"showDir"`
	DirName       string            `json:"dirName"`
	TotalSize     int64             `json:"totalSize"`
	ParsedTitle   string            `json:"parsedTitle"`
	ParsedYear    int               `json:"parsedYear"`
	MediaInfo     parser.MediaInfo  `json:"mediaInfo"`
	Status        Status            `json:"status"`
	Error         string            `json:"error,omitempty"`
	Conflict      bool              `json:"conflict"`
	FromLocalNFO  bool              `json:"fromLocalNfo"`
	Meta          *tmdb.TVDetail    `json:"meta,omitempty"`
	Episodes      []*TVEpisodeItem  `json:"episodes"`
	Companions    CompanionFiles    `json:"companions"`
	SeasonPosters map[int]string    `json:"seasonPosters,omitempty"`
}

type HistoryEntry struct {
	ID        string `json:"id"`
	Time      string `json:"time"`
	MediaType string `json:"mediaType"` // movie | tv
	Step      string `json:"step"`      // scrape | rename | move
	Title     string `json:"title"`
	Status    string `json:"status"` // success | skipped | error
	Detail    string `json:"detail"`
}

type ScanProgress struct {
	Running   bool   `json:"running"`
	MediaType string `json:"mediaType"`
	Total     int    `json:"total"`
	Done      int    `json:"done"`
	Found     int    `json:"found"`
	Current   string `json:"current"`
}

type MoveProgress struct {
	Running    bool   `json:"running"`
	MediaType  string `json:"mediaType"`
	Title      string `json:"title"`
	Current    string `json:"current"`
	FilesTotal int    `json:"filesTotal"`
	FilesDone  int    `json:"filesDone"`
	TotalBytes int64  `json:"totalBytes"`
	DoneBytes  int64  `json:"doneBytes"`
	SpeedBps   int64  `json:"speedBps"`
	startedAt  time.Time
}

type Engine struct {
	mu         sync.RWMutex
	store      *config.Store
	movies     map[string]*MovieItem
	tvShows    map[string]*TVShowItem
	history    []HistoryEntry
	scanProg   ScanProgress
	moveProgMu sync.RWMutex
	moveProg   MoveProgress
}

func NewEngine(store *config.Store) *Engine {
	return &Engine{
		store:   store,
		movies:  make(map[string]*MovieItem),
		tvShows: make(map[string]*TVShowItem),
		history: make([]HistoryEntry, 0),
	}
}

func makeID(s string) string {
	sum := sha1.Sum([]byte(strings.ToLower(filepath.Clean(s))))
	return hex.EncodeToString(sum[:8])
}

func (e *Engine) addHistory(mediaType, step, title, status, detail string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	entry := HistoryEntry{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		Time:      time.Now().Format("15:04:05"),
		MediaType: mediaType,
		Step:      step,
		Title:     title,
		Status:    status,
		Detail:    detail,
	}
	e.history = append([]HistoryEntry{entry}, e.history...)
	if len(e.history) > 200 {
		e.history = e.history[:200]
	}
}

func (e *Engine) GetHistory() []HistoryEntry {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]HistoryEntry, len(e.history))
	copy(out, e.history)
	return out
}

func (e *Engine) ClearHistory() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.history = e.history[:0]
}

func (e *Engine) ListMovies() []*MovieItem {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cfg := e.store.Get()
	out := make([]*MovieItem, 0, len(e.movies))
	for _, m := range e.movies {
		e.refreshMoviePreviewsLocked(m, cfg)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ScanOrder != out[j].ScanOrder {
			return out[i].ScanOrder < out[j].ScanOrder
		}
		return strings.ToLower(out[i].FileName) < strings.ToLower(out[j].FileName)
	})
	return out
}

func (e *Engine) ListTVShows() []*TVShowItem {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cfg := e.store.Get()
	out := make([]*TVShowItem, 0, len(e.tvShows))
	for _, tv := range e.tvShows {
		e.refreshTVPreviewsLocked(tv, cfg)
		out = append(out, tv)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ScanOrder != out[j].ScanOrder {
			return out[i].ScanOrder < out[j].ScanOrder
		}
		return strings.ToLower(out[i].DirName) < strings.ToLower(out[j].DirName)
	})
	return out
}

func (e *Engine) GetScanProgress() ScanProgress {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.scanProg
}

func (e *Engine) setScanProgress(p ScanProgress) {
	e.mu.Lock()
	e.scanProg = p
	e.mu.Unlock()
}

func (e *Engine) GetMoveProgress() MoveProgress {
	e.moveProgMu.RLock()
	defer e.moveProgMu.RUnlock()
	return e.moveProg
}

func (e *Engine) startMoveProgress(mediaType, title, current string, filesTotal int, totalBytes int64) {
	e.moveProgMu.Lock()
	e.moveProg = MoveProgress{
		Running:    true,
		MediaType:  mediaType,
		Title:      title,
		Current:    current,
		FilesTotal: filesTotal,
		TotalBytes: totalBytes,
		startedAt:  time.Now(),
	}
	e.moveProgMu.Unlock()
}

func (e *Engine) updateMoveCurrent(current string, filesDone int) {
	e.moveProgMu.Lock()
	e.moveProg.Current = current
	e.moveProg.FilesDone = filesDone
	e.moveProgMu.Unlock()
}

func (e *Engine) addMoveBytes(delta int64) {
	if delta <= 0 {
		return
	}
	e.moveProgMu.Lock()
	e.moveProg.DoneBytes += delta
	if e.moveProg.TotalBytes > 0 && e.moveProg.DoneBytes > e.moveProg.TotalBytes {
		e.moveProg.DoneBytes = e.moveProg.TotalBytes
	}
	elapsed := time.Since(e.moveProg.startedAt).Seconds()
	if elapsed > 0.05 {
		e.moveProg.SpeedBps = int64(float64(e.moveProg.DoneBytes) / elapsed)
	}
	e.moveProgMu.Unlock()
}

func (e *Engine) finishMoveProgress() {
	e.moveProgMu.Lock()
	e.moveProg.Running = false
	e.moveProg.DoneBytes = e.moveProg.TotalBytes
	e.moveProg.FilesDone = e.moveProg.FilesTotal
	e.moveProgMu.Unlock()
}

func (e *Engine) ClearMovies() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.movies = make(map[string]*MovieItem)
}

func (e *Engine) ClearTV() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tvShows = make(map[string]*TVShowItem)
}

func (e *Engine) ScanMovies(sourceDir string) ([]*MovieItem, error) {
	sourceDir = strings.TrimSpace(sourceDir)
	if sourceDir == "" {
		sourceDir = strings.TrimSpace(e.store.Get().MovieSourceDir)
	}
	if sourceDir == "" {
		e.ClearMovies()
		return []*MovieItem{}, nil
	}
	info, err := os.Stat(sourceDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("电影源目录不存在或无法访问: %s", sourceDir)
	}

	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, err
	}

	e.setScanProgress(ScanProgress{
		Running:   true,
		MediaType: "movie",
		Total:     len(entries),
	})
	defer e.setScanProgress(ScanProgress{Running: false, MediaType: "movie", Total: len(entries), Done: len(entries)})

	scanned := make(map[string]*MovieItem)
	for idx, entry := range entries {
		e.setScanProgress(ScanProgress{
			Running:   true,
			MediaType: "movie",
			Total:     len(entries),
			Done:      idx + 1,
			Found:     len(scanned),
			Current:   entry.Name(),
		})
		full := filepath.Join(sourceDir, entry.Name())
		if !entry.IsDir() {
			if !parser.IsVideoFile(entry.Name()) {
				continue
			}
			fi, err := entry.Info()
			if err != nil {
				continue
			}
			parsed := parser.ParseMovie(entry.Name())
			id := makeID(full)
			scanned[id] = &MovieItem{
				ID:          id,
				SourceDir:   sourceDir,
				FilePath:    full,
				FileName:    entry.Name(),
				Ext:         strings.TrimPrefix(filepath.Ext(entry.Name()), "."),
				Size:        fi.Size(),
				ParsedTitle: parsed.Title,
				ParsedYear:  parsed.Year,
				MediaInfo:   mediaprobe.Merge(parser.ParseMediaInfo(entry.Name()), mediaprobe.ProbeFile(full)),
				Status:      StatusPending,
			}
			continue
		}

		// Subfolder: find the largest video file inside (skips trailers/samples).
		var bestPath string
		var bestSize int64
		_ = filepath.WalkDir(full, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if !parser.IsVideoFile(d.Name()) {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			if fi.Size() > bestSize {
				bestSize = fi.Size()
				bestPath = p
			}
			return nil
		})
		if bestPath == "" {
			continue
		}
		parsed := parser.ParseMovie(entry.Name())
		if parsed.Title == "" {
			parsed = parser.ParseMovie(filepath.Base(bestPath))
		}
		id := makeID(bestPath)
		scanned[id] = &MovieItem{
			ID:          id,
			SourceDir:   sourceDir,
			FilePath:    bestPath,
			FileName:    filepath.Base(bestPath),
			Ext:         strings.TrimPrefix(filepath.Ext(bestPath), "."),
			Size:        bestSize,
			ParsedTitle: parsed.Title,
			ParsedYear:  parsed.Year,
			MediaInfo:   mediaprobe.Merge(parser.ParseMediaInfo(filepath.Base(bestPath), entry.Name()), mediaprobe.ProbeFile(bestPath)),
			Status:      StatusPending,
		}
	}

	// Assign stable scan order so scraping/renaming never causes rows to jump.
	orderedMovies := make([]*MovieItem, 0, len(scanned))
	for _, item := range scanned {
		orderedMovies = append(orderedMovies, item)
	}
	sort.Slice(orderedMovies, func(i, j int) bool {
		return strings.ToLower(orderedMovies[i].FileName) < strings.ToLower(orderedMovies[j].FileName)
	})
	for idx, item := range orderedMovies {
		item.ScanOrder = idx + 1
	}

	e.mu.Lock()
	// Prioritize local NFO on disk; preserve in-memory state if already freshly scraped.
	for id, item := range scanned {
		loadLocalMovieMetadata(item)
		if existing, ok := e.movies[id]; ok && existing.Meta != nil && !existing.FromLocalNFO {
			item.Meta = existing.Meta
			item.Status = existing.Status
			item.Companions = existing.Companions
			item.FromLocalNFO = false
		}
	}
	e.movies = scanned
	e.mu.Unlock()

	return e.ListMovies(), nil
}

func (e *Engine) ScanTV(sourceDir string) ([]*TVShowItem, error) {
	sourceDir = strings.TrimSpace(sourceDir)
	if sourceDir == "" {
		sourceDir = strings.TrimSpace(e.store.Get().TVSourceDir)
	}
	if sourceDir == "" {
		e.ClearTV()
		return []*TVShowItem{}, nil
	}
	info, err := os.Stat(sourceDir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("剧集源目录不存在或无法访问: %s", sourceDir)
	}

	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, err
	}

	e.setScanProgress(ScanProgress{
		Running:   true,
		MediaType: "tv",
		Total:     len(entries),
	})
	defer e.setScanProgress(ScanProgress{Running: false, MediaType: "tv", Total: len(entries), Done: len(entries)})

	scanned := make(map[string]*TVShowItem)
	looseGroups := make(map[string]*TVShowItem)

	for idx, entry := range entries {
		e.setScanProgress(ScanProgress{
			Running:   true,
			MediaType: "tv",
			Total:     len(entries),
			Done:      idx + 1,
			Found:     len(scanned),
			Current:   entry.Name(),
		})
		full := filepath.Join(sourceDir, entry.Name())
		if entry.IsDir() {
			showTitle, showYear := parser.ParseTVShowName(entry.Name())
			var episodes []*TVEpisodeItem
			var totalSize int64
			_ = filepath.WalkDir(full, func(p string, d os.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !parser.IsVideoFile(d.Name()) {
					return nil
				}
				fi, err := d.Info()
				if err != nil {
					return nil
				}
				epParsed := parser.ParseEpisode(p, showTitle, showYear)
				totalSize += fi.Size()
				episodes = append(episodes, &TVEpisodeItem{
					FilePath: p,
					FileName: d.Name(),
					Ext:      strings.TrimPrefix(filepath.Ext(d.Name()), "."),
					Size:     fi.Size(),
					Season:    epParsed.Season,
					Episode:   epParsed.Episode,
					MediaInfo: mediaprobe.Merge(parser.ParseMediaInfo(d.Name(), entry.Name()), mediaprobe.ProbeFile(p)),
				})
				return nil
			})
			if len(episodes) == 0 {
				continue
			}
			sort.Slice(episodes, func(i, j int) bool {
				if episodes[i].Season != episodes[j].Season {
					return episodes[i].Season < episodes[j].Season
				}
				if episodes[i].Episode != episodes[j].Episode {
					return episodes[i].Episode < episodes[j].Episode
				}
				return episodes[i].FileName < episodes[j].FileName
			})
			id := makeID(full)
			scanned[id] = &TVShowItem{
				ID:            id,
				SourceDir:     sourceDir,
				ShowDir:       full,
				DirName:       entry.Name(),
				TotalSize:     totalSize,
				ParsedTitle:   showTitle,
				ParsedYear:    showYear,
				Status:        StatusPending,
				Episodes:      episodes,
				SeasonPosters: make(map[int]string),
			}
		} else if parser.IsVideoFile(entry.Name()) {
			fi, err := entry.Info()
			if err != nil {
				continue
			}
			epParsed := parser.ParseEpisode(full, "", 0)
			groupKey := strings.ToLower(epParsed.ShowTitle)
			if groupKey == "" {
				groupKey = entry.Name()
			}
			grp, ok := looseGroups[groupKey]
			if !ok {
				id := makeID(filepath.Join(sourceDir, groupKey))
				grp = &TVShowItem{
					ID:            id,
					SourceDir:     sourceDir,
					ShowDir:       sourceDir,
					DirName:       epParsed.ShowTitle,
					ParsedTitle:   epParsed.ShowTitle,
					ParsedYear:    epParsed.Year,
					Status:        StatusPending,
					SeasonPosters: make(map[int]string),
				}
				looseGroups[groupKey] = grp
				scanned[id] = grp
			}
			grp.TotalSize += fi.Size()
			grp.Episodes = append(grp.Episodes, &TVEpisodeItem{
				FilePath: full,
				FileName: entry.Name(),
				Ext:      strings.TrimPrefix(filepath.Ext(entry.Name()), "."),
				Size:     fi.Size(),
				Season:    epParsed.Season,
				Episode:   epParsed.Episode,
				MediaInfo: mediaprobe.Merge(parser.ParseMediaInfo(entry.Name()), mediaprobe.ProbeFile(full)),
			})
		}
	}

	// Assign stable scan order so scraping/renaming never causes rows to jump.
	orderedTV := make([]*TVShowItem, 0, len(scanned))
	for _, item := range scanned {
		orderedTV = append(orderedTV, item)
	}
	sort.Slice(orderedTV, func(i, j int) bool {
		return strings.ToLower(orderedTV[i].DirName) < strings.ToLower(orderedTV[j].DirName)
	})
	for idx, item := range orderedTV {
		item.ScanOrder = idx + 1
	}

	e.mu.Lock()
	for id, item := range scanned {
		loadLocalTVMetadata(item)
		if existing, ok := e.tvShows[id]; ok && existing.Meta != nil && !existing.FromLocalNFO {
			item.Meta = existing.Meta
			item.Status = existing.Status
			item.Companions = existing.Companions
			item.SeasonPosters = existing.SeasonPosters
			item.FromLocalNFO = false
		}
	}
	e.tvShows = scanned
	e.mu.Unlock()

	return e.ListTVShows(), nil
}

// Step 1: Match & Scrape Movie (writes NFO + downloads poster & fanart in source dir).
func (e *Engine) ScrapeMovie(ctx context.Context, id string, manualTMDBID int, posterPath string, backdropPath string) (*MovieItem, error) {
	cfg := e.store.Get()
	client, err := tmdb.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	e.mu.RLock()
	item, ok := e.movies[id]
	e.mu.RUnlock()
	if !ok {
		return nil, errors.New("未找到该电影项目")
	}

	tmdbID := manualTMDBID
	if tmdbID == 0 {
		if item.Meta != nil && item.Meta.ID > 0 {
			tmdbID = item.Meta.ID
		} else {
			queryTitle := item.ParsedTitle
			queryYear := item.ParsedYear
			if item.Meta != nil && item.Meta.Title != "" {
				queryTitle = item.Meta.Title
				if item.Meta.Year > 0 {
					queryYear = item.Meta.Year
				}
			}
			results, err := client.SearchMovies(ctx, queryTitle, queryYear)
			if err != nil {
				e.setMovieError(id, err.Error())
				return nil, err
			}
			if len(results) == 0 {
				e.mu.Lock()
				item.Status = StatusUnmatched
				item.Error = "TMDB 未搜索到匹配结果，请尝试手动搜索"
				e.mu.Unlock()
				return item, nil
			}
			tmdbID = results[0].ID
		}
	}

	detail, err := client.GetMovieDetails(ctx, tmdbID)
	if err != nil {
		e.setMovieError(id, err.Error())
		return nil, err
	}
	if posterPath != "" {
		detail.PosterPath = posterPath
	}
	if backdropPath != "" {
		detail.BackdropPath = backdropPath
	}

	// Write NFO and download artwork in source directory.
	videoDir := filepath.Dir(item.FilePath)
	isLoose := filepath.Clean(videoDir) == filepath.Clean(item.SourceDir)
	baseName := strings.TrimSuffix(filepath.Base(item.FilePath), filepath.Ext(item.FilePath))

	var comp CompanionFiles
	if cfg.GenerateNFO {
		nfoPath := filepath.Join(videoDir, baseName+".nfo")
		if err := nfo.WriteMovieNFO(nfoPath, detail, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入电影 NFO 失败: %w", err)
		}
		comp.NFO = nfoPath
	}
	if cfg.DownloadPoster && detail.PosterPath != "" {
		pPath := filepath.Join(videoDir, "poster.jpg")
		if isLoose {
			pPath = filepath.Join(videoDir, baseName+"-poster.jpg")
		}
		if err := client.DownloadImage(ctx, detail.PosterPath, "w780", pPath); err == nil {
			comp.Poster = pPath
		}
	}
	if cfg.DownloadFanart && detail.BackdropPath != "" {
		fPath := filepath.Join(videoDir, "fanart.jpg")
		if isLoose {
			fPath = filepath.Join(videoDir, baseName+"-fanart.jpg")
		}
		if err := client.DownloadImage(ctx, detail.BackdropPath, "w1280", fPath); err == nil {
			comp.Fanart = fPath
		}
	}

	e.mu.Lock()
	item.Meta = detail
	item.Companions = comp
	item.Status = StatusScraped
	item.FromLocalNFO = false
	item.Error = ""
	e.refreshMoviePreviewsLocked(item, cfg)
	e.mu.Unlock()

	e.addHistory("movie", "scrape", fmt.Sprintf("%s (%d)", detail.Title, detail.Year), "success",
		"第 1 步 [匹配刮削] · 已写入 NFO 并下载海报/背景图")
	return item, nil
}

// Step 1: Match & Scrape TV Show (writes tvshow.nfo, season posters, episode NFOs & episode thumbs).
func (e *Engine) ScrapeTV(ctx context.Context, id string, manualTMDBID int, posterPath string, backdropPath string) (*TVShowItem, error) {
	cfg := e.store.Get()
	client, err := tmdb.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	e.mu.RLock()
	item, ok := e.tvShows[id]
	e.mu.RUnlock()
	if !ok {
		return nil, errors.New("未找到该剧集项目")
	}

	tmdbID := manualTMDBID
	if tmdbID == 0 {
		if item.Meta != nil && item.Meta.ID > 0 {
			tmdbID = item.Meta.ID
		} else {
			queryTitle := item.ParsedTitle
			queryYear := item.ParsedYear
			if item.Meta != nil && item.Meta.Title != "" {
				queryTitle = item.Meta.Title
				if item.Meta.Year > 0 {
					queryYear = item.Meta.Year
				}
			}
			results, err := client.SearchTV(ctx, queryTitle, queryYear)
			if err != nil {
				e.setTVError(id, err.Error())
				return nil, err
			}
			if len(results) == 0 {
				e.mu.Lock()
				item.Status = StatusUnmatched
				item.Error = "TMDB 未搜索到匹配剧集，请尝试手动搜索"
				e.mu.Unlock()
				return item, nil
			}
			tmdbID = results[0].ID
		}
	}

	detail, err := client.GetTVDetails(ctx, tmdbID)
	if err != nil {
		e.setTVError(id, err.Error())
		return nil, err
	}
	if posterPath != "" {
		detail.PosterPath = posterPath
	}
	if backdropPath != "" {
		detail.BackdropPath = backdropPath
	}

	// Collect unique seasons present in episodes.
	seasonSet := make(map[int]bool)
	for _, ep := range item.Episodes {
		if ep.Season > 0 {
			seasonSet[ep.Season] = true
		}
	}

	seasonEpMap := make(map[int]map[int]*tmdb.EpisodeDetail)
	for sNum := range seasonSet {
		eps, err := client.GetSeasonEpisodes(ctx, tmdbID, sNum)
		if err != nil {
			continue
		}
		m := make(map[int]*tmdb.EpisodeDetail, len(eps))
		for i := range eps {
			epCopy := eps[i]
			m[epCopy.EpisodeNumber] = &epCopy
		}
		seasonEpMap[sNum] = m
	}

	showRoot := item.ShowDir
	var comp CompanionFiles
	seasonPosters := make(map[int]string)

	if cfg.GenerateNFO {
		nfoPath := filepath.Join(showRoot, "tvshow.nfo")
		if err := nfo.WriteTVShowNFO(nfoPath, detail, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入 tvshow.nfo 失败: %w", err)
		}
		comp.NFO = nfoPath
	}
	if cfg.DownloadPoster && detail.PosterPath != "" {
		pPath := filepath.Join(showRoot, "poster.jpg")
		if err := client.DownloadImage(ctx, detail.PosterPath, "w780", pPath); err == nil {
			comp.Poster = pPath
		}
	}
	if cfg.DownloadFanart && detail.BackdropPath != "" {
		fPath := filepath.Join(showRoot, "fanart.jpg")
		if err := client.DownloadImage(ctx, detail.BackdropPath, "w1280", fPath); err == nil {
			comp.Fanart = fPath
		}
	}
	if cfg.DownloadSeasonPoster {
		for _, s := range detail.Seasons {
			if seasonSet[s.SeasonNumber] && s.PosterPath != "" {
				spPath := filepath.Join(showRoot, fmt.Sprintf("season%02d-poster.jpg", s.SeasonNumber))
				if err := client.DownloadImage(ctx, s.PosterPath, "w780", spPath); err == nil {
					seasonPosters[s.SeasonNumber] = spPath
				}
			}
		}
	}

	for _, ep := range item.Episodes {
		if m, ok := seasonEpMap[ep.Season]; ok {
			if epMeta, ok := m[ep.Episode]; ok {
				ep.Meta = epMeta
				epBase := strings.TrimSuffix(ep.FilePath, filepath.Ext(ep.FilePath))
				if cfg.GenerateNFO {
					epNFO := epBase + ".nfo"
					if err := nfo.WriteEpisodeNFO(epNFO, detail.Title, epMeta); err == nil {
						ep.NFOPath = epNFO
					}
				}
				if cfg.DownloadEpisodeThumb {
					thumb := epBase + "-thumb.jpg"
					if epMeta.StillPath != "" {
						if err := client.DownloadImage(ctx, epMeta.StillPath, "w500", thumb); err == nil {
							ep.ThumbPath = thumb
						}
					} else if comp.Fanart != "" && fileExists(comp.Fanart) {
						if err := copyFile(comp.Fanart, thumb); err == nil {
							ep.ThumbPath = thumb
						}
					} else if detail.BackdropPath != "" {
						if err := client.DownloadImage(ctx, detail.BackdropPath, "w500", thumb); err == nil {
							ep.ThumbPath = thumb
						}
					}
				}
			}
		}
	}

	e.mu.Lock()
	item.Meta = detail
	item.Companions = comp
	item.SeasonPosters = seasonPosters
	item.Status = StatusScraped
	item.FromLocalNFO = false
	item.Error = ""
	e.refreshTVPreviewsLocked(item, cfg)
	e.mu.Unlock()

	e.addHistory("tv", "scrape", fmt.Sprintf("%s (%d)", detail.Title, detail.Year), "success",
		fmt.Sprintf("第 1 步 [匹配刮削] · 已写入 tvshow.nfo、季海报及 %d 集单集 NFO/剧照", len(item.Episodes)))
	return item, nil
}

// ScrapeMovieFromDouban populates movie metadata and poster from a Douban subject ID.
func (e *Engine) ScrapeMovieFromDouban(ctx context.Context, id string, doubanID string) (*MovieItem, error) {
	cfg := e.store.Get()
	client, err := douban.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	e.mu.RLock()
	item, ok := e.movies[id]
	e.mu.RUnlock()
	if !ok {
		return nil, errors.New("未找到该电影项目")
	}

	sub, err := client.GetSubject(ctx, doubanID)
	if err != nil {
		return nil, err
	}

	detail := &tmdb.MovieDetail{
		IMDbID:        sub.IMDbID,
		Title:         sub.Title,
		OriginalTitle: sub.OriginalTitle,
		Overview:      sub.Overview,
		ReleaseDate:   sub.ReleaseDate,
		Year:          sub.Year,
		Runtime:       sub.Runtime,
		Rating:        sub.Rating,
		VoteCount:     sub.VoteCount,
		Genres:        sub.Genres,
		Countries:     sub.Countries,
		Directors:     sub.Directors,
	}
	if item.Meta != nil && item.Meta.ID > 0 {
		detail.ID = item.Meta.ID
		detail.BackdropPath = item.Meta.BackdropPath
	}
	for i, name := range sub.Actors {
		detail.Cast = append(detail.Cast, tmdb.Actor{Name: name, Order: i})
	}

	videoDir := filepath.Dir(item.FilePath)
	isLoose := filepath.Clean(videoDir) == filepath.Clean(item.SourceDir)
	baseName := strings.TrimSuffix(filepath.Base(item.FilePath), filepath.Ext(item.FilePath))

	comp := item.Companions
	if cfg.GenerateNFO {
		nfoPath := filepath.Join(videoDir, baseName+".nfo")
		if err := nfo.WriteMovieNFO(nfoPath, detail, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入电影 NFO 失败: %w", err)
		}
		comp.NFO = nfoPath
	}
	if cfg.DownloadPoster && sub.PosterURL != "" {
		pPath := filepath.Join(videoDir, "poster.jpg")
		if isLoose {
			pPath = filepath.Join(videoDir, baseName+"-poster.jpg")
		}
		if err := client.DownloadImage(ctx, sub.PosterURL, pPath); err == nil {
			comp.Poster = pPath
		}
	}

	e.mu.Lock()
	item.Meta = detail
	item.Companions = comp
	item.Status = StatusScraped
	item.FromLocalNFO = false
	item.Error = ""
	e.refreshMoviePreviewsLocked(item, cfg)
	e.mu.Unlock()

	e.addHistory("movie", "scrape", fmt.Sprintf("%s (%d)", detail.Title, detail.Year), "success",
		fmt.Sprintf("第 1 步 [豆瓣刮削 #%s] · 已写入 NFO 并下载海报", sub.ID))
	return item, nil
}

// ScrapeTVFromDouban populates TV show metadata and poster from a Douban subject ID.
func (e *Engine) ScrapeTVFromDouban(ctx context.Context, id string, doubanID string) (*TVShowItem, error) {
	cfg := e.store.Get()
	client, err := douban.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	e.mu.RLock()
	item, ok := e.tvShows[id]
	e.mu.RUnlock()
	if !ok {
		return nil, errors.New("未找到该剧集项目")
	}

	sub, err := client.GetSubject(ctx, doubanID)
	if err != nil {
		return nil, err
	}

	seasonSet := make(map[int]bool)
	for _, ep := range item.Episodes {
		if ep.Season > 0 {
			seasonSet[ep.Season] = true
		}
	}

	detail := &tmdb.TVDetail{
		IMDbID:           sub.IMDbID,
		Title:            sub.Title,
		OriginalTitle:    sub.OriginalTitle,
		Overview:         sub.Overview,
		FirstAirDate:     sub.ReleaseDate,
		Year:             sub.Year,
		NumberOfSeasons:  max(1, len(seasonSet)),
		NumberOfEpisodes: len(item.Episodes),
		Rating:           sub.Rating,
		VoteCount:        sub.VoteCount,
		Genres:           sub.Genres,
		Countries:        sub.Countries,
		Creators:         sub.Directors,
	}
	if item.Meta != nil && item.Meta.ID > 0 {
		detail.ID = item.Meta.ID
		detail.BackdropPath = item.Meta.BackdropPath
	}
	for i, name := range sub.Actors {
		detail.Cast = append(detail.Cast, tmdb.Actor{Name: name, Order: i})
	}

	showRoot := item.ShowDir
	comp := item.Companions
	if cfg.GenerateNFO {
		nfoPath := filepath.Join(showRoot, "tvshow.nfo")
		if err := nfo.WriteTVShowNFO(nfoPath, detail, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入 tvshow.nfo 失败: %w", err)
		}
		comp.NFO = nfoPath
	}
	if cfg.DownloadPoster && sub.PosterURL != "" {
		pPath := filepath.Join(showRoot, "poster.jpg")
		if err := client.DownloadImage(ctx, sub.PosterURL, pPath); err == nil {
			comp.Poster = pPath
		}
	}

	e.mu.Lock()
	item.Meta = detail
	item.Companions = comp
	item.Status = StatusScraped
	item.FromLocalNFO = false
	item.Error = ""
	e.refreshTVPreviewsLocked(item, cfg)
	e.mu.Unlock()

	e.addHistory("tv", "scrape", fmt.Sprintf("%s (%d)", detail.Title, detail.Year), "success",
		fmt.Sprintf("第 1 步 [豆瓣刮削 #%s] · 已写入 tvshow.nfo 并下载海报", sub.ID))
	return item, nil
}

// Step 2: Rename Movie inside source directory (syncs companion NFO & artwork).
func (e *Engine) RenameMovie(id string) (*MovieItem, error) {
	cfg := e.store.Get()
	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.movies[id]
	if !ok {
		return nil, errors.New("未找到该电影项目")
	}
	if item.Meta == nil {
		return nil, errors.New("请先完成第 1 步「匹配刮削」")
	}

	rel := renderMovieRelPath(cfg.MovieTemplate, item)
	newVideoPath := filepath.Join(item.SourceDir, rel)
	newDir := filepath.Dir(newVideoPath)
	oldDir := filepath.Dir(item.FilePath)

	if filepath.Clean(item.FilePath) != filepath.Clean(newVideoPath) {
		if err := moveFileSafe(item.FilePath, newVideoPath, true); err != nil {
			return nil, fmt.Errorf("重命名视频失败: %w", err)
		}
	}

	if item.Companions.NFO != "" {
		newBase := strings.TrimSuffix(newVideoPath, filepath.Ext(newVideoPath))
		dst := newBase + ".nfo"
		if filepath.Clean(item.Companions.NFO) != filepath.Clean(dst) {
			if err := moveFileSafe(item.Companions.NFO, dst, true); err == nil {
				item.Companions.NFO = dst
			}
		}
	}
	if item.Companions.Poster != "" {
		dst := filepath.Join(newDir, "poster.jpg")
		if filepath.Clean(item.Companions.Poster) != filepath.Clean(dst) {
			if err := moveFileSafe(item.Companions.Poster, dst, true); err == nil {
				item.Companions.Poster = dst
			}
		}
	}
	if item.Companions.Fanart != "" {
		dst := filepath.Join(newDir, "fanart.jpg")
		if filepath.Clean(item.Companions.Fanart) != filepath.Clean(dst) {
			if err := moveFileSafe(item.Companions.Fanart, dst, true); err == nil {
				item.Companions.Fanart = dst
			}
		}
	}

	item.FilePath = newVideoPath
	item.FileName = filepath.Base(newVideoPath)
	item.Status = StatusRenamed
	item.Error = ""
	if cfg.CleanEmptyDirs {
		cleanupEmptyDirs(oldDir, item.SourceDir)
	}
	e.refreshMoviePreviewsLocked(item, cfg)

	go e.addHistory("movie", "rename", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success",
		"第 2 步 [重命名] · 已按模板重命名视频及伴随 NFO/图片: "+rel)
	return item, nil
}

// Step 2: Rename TV Show inside source directory (syncs episodes, episode NFO/thumb, tvshow.nfo, posters).
func (e *Engine) RenameTV(id string) (*TVShowItem, error) {
	cfg := e.store.Get()
	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.tvShows[id]
	if !ok {
		return nil, errors.New("未找到该剧集项目")
	}
	if item.Meta == nil {
		return nil, errors.New("请先完成第 1 步「匹配刮削」")
	}

	oldShowDir := item.ShowDir
	var newShowRoot string

	for _, ep := range item.Episodes {
		rel := renderTVRelPath(cfg.TVTemplate, item.Meta, ep)
		newPath := filepath.Join(item.SourceDir, rel)
		if newShowRoot == "" {
			// First segment of rendered template is the show root folder.
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) > 1 {
				newShowRoot = filepath.Join(item.SourceDir, parts[0])
			} else {
				newShowRoot = filepath.Dir(newPath)
			}
		}
		oldEpDir := filepath.Dir(ep.FilePath)
		if filepath.Clean(ep.FilePath) != filepath.Clean(newPath) {
			if err := moveFileSafe(ep.FilePath, newPath, true); err != nil {
				return nil, fmt.Errorf("重命名剧集文件失败: %w", err)
			}
		}
		newBase := strings.TrimSuffix(newPath, filepath.Ext(newPath))
		if ep.NFOPath != "" {
			dst := newBase + ".nfo"
			if filepath.Clean(ep.NFOPath) != filepath.Clean(dst) {
				if err := moveFileSafe(ep.NFOPath, dst, true); err == nil {
					ep.NFOPath = dst
				}
			}
		}
		if ep.ThumbPath != "" {
			dst := newBase + "-thumb.jpg"
			if filepath.Clean(ep.ThumbPath) != filepath.Clean(dst) {
				if err := moveFileSafe(ep.ThumbPath, dst, true); err == nil {
					ep.ThumbPath = dst
				}
			}
		}
		ep.FilePath = newPath
		ep.FileName = filepath.Base(newPath)
		if cfg.CleanEmptyDirs {
			cleanupEmptyDirs(oldEpDir, item.SourceDir)
		}
	}

	if newShowRoot != "" {
		if item.Companions.NFO != "" {
			dst := filepath.Join(newShowRoot, "tvshow.nfo")
			if filepath.Clean(item.Companions.NFO) != filepath.Clean(dst) {
				if err := moveFileSafe(item.Companions.NFO, dst, true); err == nil {
					item.Companions.NFO = dst
				}
			}
		}
		if item.Companions.Poster != "" {
			dst := filepath.Join(newShowRoot, "poster.jpg")
			if filepath.Clean(item.Companions.Poster) != filepath.Clean(dst) {
				if err := moveFileSafe(item.Companions.Poster, dst, true); err == nil {
					item.Companions.Poster = dst
				}
			}
		}
		if item.Companions.Fanart != "" {
			dst := filepath.Join(newShowRoot, "fanart.jpg")
			if filepath.Clean(item.Companions.Fanart) != filepath.Clean(dst) {
				if err := moveFileSafe(item.Companions.Fanart, dst, true); err == nil {
					item.Companions.Fanart = dst
				}
			}
		}
		for sNum, sp := range item.SeasonPosters {
			dst := filepath.Join(newShowRoot, fmt.Sprintf("season%02d-poster.jpg", sNum))
			if filepath.Clean(sp) != filepath.Clean(dst) {
				if err := moveFileSafe(sp, dst, true); err == nil {
					item.SeasonPosters[sNum] = dst
				}
			}
		}
		item.ShowDir = newShowRoot
		item.DirName = filepath.Base(newShowRoot)
	}

	if cfg.CleanEmptyDirs {
		cleanupEmptyDirs(oldShowDir, item.SourceDir)
	}
	item.Status = StatusRenamed
	item.Error = ""
	e.refreshTVPreviewsLocked(item, cfg)

	go e.addHistory("tv", "rename", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success",
		fmt.Sprintf("第 2 步 [重命名] · 已按模板重命名 %d 集视频及伴随 NFO/剧照", len(item.Episodes)))
	return item, nil
}

// Step 3: Move Movie to Target Media Directory (respects conflict skip & cleans empty dirs).
func (e *Engine) MoveMovie(id string) (*MovieItem, error) {
	cfg := e.store.Get()
	if strings.TrimSpace(cfg.MovieTargetDir) == "" {
		return nil, errors.New("请先在设置中配置「电影目标媒体库目录」")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.movies[id]
	if !ok {
		return nil, errors.New("未找到该电影项目")
	}
	if item.Meta == nil {
		return nil, errors.New("请先完成第 1 步「匹配刮削」")
	}

	rel := renderMovieRelPath(cfg.MovieTemplate, item)
	targetVideoPath := filepath.Join(cfg.MovieTargetDir, rel)
	targetDir := filepath.Dir(targetVideoPath)
	oldDir := filepath.Dir(item.FilePath)

	overwrite := cfg.ConflictPolicy == "overwrite"
	if fileExists(targetVideoPath) && !overwrite {
		item.Status = StatusSkipped
		item.Conflict = true
		item.Error = "目标目录已存在同名文件，已安全跳过"
		go e.addHistory("movie", "move", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "skipped",
			"第 3 步 [移动入库] · 目标文件已存在，已跳过: "+targetVideoPath)
		return item, nil
	}

	movieBytes := item.Size
	if movieBytes <= 0 {
		if fi, err := os.Stat(item.FilePath); err == nil {
			movieBytes = fi.Size()
		}
	}
	e.startMoveProgress("movie", item.Meta.Title, filepath.Base(item.FilePath), 1, movieBytes)
	defer e.finishMoveProgress()

	if err := moveFileSafeWithProgress(item.FilePath, targetVideoPath, overwrite, e.addMoveBytes); err != nil {
		return nil, fmt.Errorf("移动视频失败: %w", err)
	}
	if item.Companions.NFO != "" && fileExists(item.Companions.NFO) {
		targetBase := strings.TrimSuffix(targetVideoPath, filepath.Ext(targetVideoPath))
		_ = moveFileSafe(item.Companions.NFO, targetBase+".nfo", true)
	}
	if item.Companions.Poster != "" && fileExists(item.Companions.Poster) {
		_ = moveFileSafe(item.Companions.Poster, filepath.Join(targetDir, "poster.jpg"), true)
	}
	if item.Companions.Fanart != "" && fileExists(item.Companions.Fanart) {
		_ = moveFileSafe(item.Companions.Fanart, filepath.Join(targetDir, "fanart.jpg"), true)
	}

	cleanedCount := 0
	if cfg.CleanEmptyDirs {
		cleanedCount = cleanupEmptyDirs(oldDir, item.SourceDir)
	}

	item.FilePath = targetVideoPath
	item.FileName = filepath.Base(targetVideoPath)
	item.Status = StatusMoved
	item.Conflict = false
	item.Error = ""
	delete(e.movies, id)

	detail := fmt.Sprintf("第 3 步 [移动入库] · 已移动至 %s", targetVideoPath)
	if cleanedCount > 0 {
		detail += fmt.Sprintf(" · 清理 %d 个空目录", cleanedCount)
	}
	go e.addHistory("movie", "move", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success", detail)
	return item, nil
}

// Step 3: Move TV Show to Target Media Directory.
func (e *Engine) MoveTV(id string) (*TVShowItem, error) {
	cfg := e.store.Get()
	if strings.TrimSpace(cfg.TVTargetDir) == "" {
		return nil, errors.New("请先在设置中配置「剧集目标媒体库目录」")
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.tvShows[id]
	if !ok {
		return nil, errors.New("未找到该剧集项目")
	}
	if item.Meta == nil {
		return nil, errors.New("请先完成第 1 步「匹配刮削」")
	}

	overwrite := cfg.ConflictPolicy == "overwrite"
	oldShowDir := item.ShowDir
	var targetShowRoot string
	movedCount := 0
	skippedCount := 0

	var totalTVBytes int64
	totalTVFiles := 0
	for _, ep := range item.Episodes {
		rel := renderTVRelPath(cfg.TVTemplate, item.Meta, ep)
		targetPath := filepath.Join(cfg.TVTargetDir, rel)
		if fileExists(targetPath) && !overwrite {
			continue
		}
		totalTVFiles++
		if ep.Size > 0 {
			totalTVBytes += ep.Size
		} else if fi, err := os.Stat(ep.FilePath); err == nil {
			totalTVBytes += fi.Size()
		}
	}
	e.startMoveProgress("tv", item.Meta.Title, "", totalTVFiles, totalTVBytes)
	defer e.finishMoveProgress()

	for _, ep := range item.Episodes {
		rel := renderTVRelPath(cfg.TVTemplate, item.Meta, ep)
		targetPath := filepath.Join(cfg.TVTargetDir, rel)
		if targetShowRoot == "" {
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) > 1 {
				targetShowRoot = filepath.Join(cfg.TVTargetDir, parts[0])
			} else {
				targetShowRoot = filepath.Dir(targetPath)
			}
		}

		if fileExists(targetPath) && !overwrite {
			ep.Conflict = true
			skippedCount++
			continue
		}

		e.updateMoveCurrent(filepath.Base(ep.FilePath), movedCount)
		oldEpDir := filepath.Dir(ep.FilePath)
		if err := moveFileSafeWithProgress(ep.FilePath, targetPath, overwrite, e.addMoveBytes); err != nil {
			return nil, fmt.Errorf("移动剧集文件失败: %w", err)
		}
		targetBase := strings.TrimSuffix(targetPath, filepath.Ext(targetPath))
		if ep.NFOPath != "" && fileExists(ep.NFOPath) {
			_ = moveFileSafe(ep.NFOPath, targetBase+".nfo", true)
			ep.NFOPath = targetBase + ".nfo"
		}
		if ep.ThumbPath != "" && fileExists(ep.ThumbPath) {
			_ = moveFileSafe(ep.ThumbPath, targetBase+"-thumb.jpg", true)
			ep.ThumbPath = targetBase + "-thumb.jpg"
		}
		ep.FilePath = targetPath
		ep.FileName = filepath.Base(targetPath)
		ep.Conflict = false
		movedCount++
		if cfg.CleanEmptyDirs {
			cleanupEmptyDirs(oldEpDir, item.SourceDir)
		}
	}

	if targetShowRoot != "" && movedCount > 0 {
		if item.Companions.NFO != "" && fileExists(item.Companions.NFO) {
			_ = moveFileSafe(item.Companions.NFO, filepath.Join(targetShowRoot, "tvshow.nfo"), true)
		}
		if item.Companions.Poster != "" && fileExists(item.Companions.Poster) {
			_ = moveFileSafe(item.Companions.Poster, filepath.Join(targetShowRoot, "poster.jpg"), true)
		}
		if item.Companions.Fanart != "" && fileExists(item.Companions.Fanart) {
			_ = moveFileSafe(item.Companions.Fanart, filepath.Join(targetShowRoot, "fanart.jpg"), true)
		}
		for sNum, sp := range item.SeasonPosters {
			if fileExists(sp) {
				_ = moveFileSafe(sp, filepath.Join(targetShowRoot, fmt.Sprintf("season%02d-poster.jpg", sNum)), true)
			}
		}
	}

	cleanedCount := 0
	if cfg.CleanEmptyDirs {
		cleanedCount = cleanupEmptyDirs(oldShowDir, item.SourceDir)
	}

	if movedCount == 0 && skippedCount > 0 {
		item.Status = StatusSkipped
		item.Conflict = true
		item.Error = fmt.Sprintf("全部 %d 集目标文件均已存在，已安全跳过", skippedCount)
		go e.addHistory("tv", "move", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "skipped",
			"第 3 步 [移动入库] · "+item.Error)
		return item, nil
	}

	item.Status = StatusMoved
	item.Conflict = skippedCount > 0
	if skippedCount == 0 {
		delete(e.tvShows, id)
	}
	detail := fmt.Sprintf("第 3 步 [移动入库] · 成功移动 %d 集", movedCount)
	if skippedCount > 0 {
		detail += fmt.Sprintf("，跳过 %d 个冲突文件", skippedCount)
	}
	if cleanedCount > 0 {
		detail += fmt.Sprintf(" · 清理 %d 个空目录", cleanedCount)
	}
	go e.addHistory("tv", "move", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success", detail)
	return item, nil
}

type MovieMetaUpdate struct {
	Title         string       `json:"title"`
	OriginalTitle string       `json:"originalTitle"`
	Year          int          `json:"year"`
	ReleaseDate   string       `json:"releaseDate"`
	Runtime       int          `json:"runtime"`
	Rating        float64      `json:"rating"`
	IMDbID        string       `json:"imdbId"`
	Certification string       `json:"certification"`
	Tagline       string       `json:"tagline"`
	Overview      string       `json:"overview"`
	Genres        []string     `json:"genres"`
	Directors     []string     `json:"directors"`
	Countries     []string     `json:"countries"`
	Studios       []string     `json:"studios"`
	Cast          []tmdb.Actor `json:"cast"`
	Resolution    *string      `json:"resolution,omitempty"`
	VideoCodec    *string      `json:"videoCodec,omitempty"`
	AudioCodec    *string      `json:"audioCodec,omitempty"`
}

type EpisodeMetaPatch struct {
	FilePath string `json:"filePath"`
	Name     string `json:"name"`
	AirDate  string `json:"airDate"`
	Overview string `json:"overview"`
}

type TVMetaUpdate struct {
	Title         string             `json:"title"`
	OriginalTitle string             `json:"originalTitle"`
	Year          int                `json:"year"`
	FirstAirDate  string             `json:"firstAirDate"`
	Status        string             `json:"status"`
	Rating        float64            `json:"rating"`
	IMDbID        string             `json:"imdbId"`
	Tagline       string             `json:"tagline"`
	Overview      string             `json:"overview"`
	Genres        []string           `json:"genres"`
	Creators      []string           `json:"creators"`
	Networks      []string           `json:"networks"`
	Countries     []string           `json:"countries"`
	Cast          []tmdb.Actor       `json:"cast"`
	Episodes      []EpisodeMetaPatch `json:"episodes"`
	Resolution    *string            `json:"resolution,omitempty"`
	VideoCodec    *string            `json:"videoCodec,omitempty"`
	AudioCodec    *string            `json:"audioCodec,omitempty"`
}

func (e *Engine) UpdateMovieMeta(id string, upd MovieMetaUpdate) (*MovieItem, error) {
	cfg := e.store.Get()
	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.movies[id]
	if !ok {
		return nil, errors.New("未找到该电影项目")
	}
	if item.Meta == nil {
		item.Meta = &tmdb.MovieDetail{}
	}
	item.Meta.Title = strings.TrimSpace(upd.Title)
	item.Meta.OriginalTitle = strings.TrimSpace(upd.OriginalTitle)
	item.Meta.Year = upd.Year
	item.Meta.ReleaseDate = strings.TrimSpace(upd.ReleaseDate)
	item.Meta.Runtime = upd.Runtime
	item.Meta.Rating = upd.Rating
	item.Meta.IMDbID = strings.TrimSpace(upd.IMDbID)
	item.Meta.Certification = strings.TrimSpace(upd.Certification)
	item.Meta.Tagline = strings.TrimSpace(upd.Tagline)
	item.Meta.Overview = strings.TrimSpace(upd.Overview)
	item.Meta.Genres = cleanStringList(upd.Genres)
	item.Meta.Directors = cleanStringList(upd.Directors)
	item.Meta.Countries = cleanStringList(upd.Countries)
	item.Meta.Studios = cleanStringList(upd.Studios)
	if upd.Cast != nil {
		item.Meta.Cast = upd.Cast
	}
	if upd.Resolution != nil {
		item.MediaInfo.Resolution = strings.TrimSpace(*upd.Resolution)
	}
	if upd.VideoCodec != nil {
		item.MediaInfo.VideoCodec = strings.TrimSpace(*upd.VideoCodec)
	}
	if upd.AudioCodec != nil {
		item.MediaInfo.AudioCodec = strings.TrimSpace(*upd.AudioCodec)
	}

	if cfg.GenerateNFO || item.Companions.NFO != "" {
		nfoPath := item.Companions.NFO
		if nfoPath == "" {
			nfoPath = strings.TrimSuffix(item.FilePath, filepath.Ext(item.FilePath)) + ".nfo"
		}
		if err := nfo.WriteMovieNFO(nfoPath, item.Meta, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入电影 NFO 失败: %w", err)
		}
		item.Companions.NFO = nfoPath
	}

	if item.Status == StatusPending || item.Status == StatusUnmatched {
		item.Status = StatusScraped
	}
	e.refreshMoviePreviewsLocked(item, cfg)
	go e.addHistory("movie", "edit", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success",
		"手动编辑元数据并已同步更新本地 NFO")
	return item, nil
}

func (e *Engine) UpdateTVMeta(id string, upd TVMetaUpdate) (*TVShowItem, error) {
	cfg := e.store.Get()
	e.mu.Lock()
	defer e.mu.Unlock()

	item, ok := e.tvShows[id]
	if !ok {
		return nil, errors.New("未找到该剧集项目")
	}
	if item.Meta == nil {
		item.Meta = &tmdb.TVDetail{}
	}
	item.Meta.Title = strings.TrimSpace(upd.Title)
	item.Meta.OriginalTitle = strings.TrimSpace(upd.OriginalTitle)
	item.Meta.Year = upd.Year
	item.Meta.FirstAirDate = strings.TrimSpace(upd.FirstAirDate)
	item.Meta.Status = strings.TrimSpace(upd.Status)
	item.Meta.Rating = upd.Rating
	item.Meta.IMDbID = strings.TrimSpace(upd.IMDbID)
	item.Meta.Tagline = strings.TrimSpace(upd.Tagline)
	item.Meta.Overview = strings.TrimSpace(upd.Overview)
	item.Meta.Genres = cleanStringList(upd.Genres)
	item.Meta.Creators = cleanStringList(upd.Creators)
	item.Meta.Networks = cleanStringList(upd.Networks)
	item.Meta.Countries = cleanStringList(upd.Countries)
	if upd.Cast != nil {
		item.Meta.Cast = upd.Cast
	}
	if upd.Resolution != nil {
		val := strings.TrimSpace(*upd.Resolution)
		item.MediaInfo.Resolution = val
		for _, ep := range item.Episodes {
			ep.MediaInfo.Resolution = val
		}
	}
	if upd.VideoCodec != nil {
		val := strings.TrimSpace(*upd.VideoCodec)
		item.MediaInfo.VideoCodec = val
		for _, ep := range item.Episodes {
			ep.MediaInfo.VideoCodec = val
		}
	}
	if upd.AudioCodec != nil {
		val := strings.TrimSpace(*upd.AudioCodec)
		item.MediaInfo.AudioCodec = val
		for _, ep := range item.Episodes {
			ep.MediaInfo.AudioCodec = val
		}
	}

	if cfg.GenerateNFO || item.Companions.NFO != "" {
		nfoPath := item.Companions.NFO
		if nfoPath == "" {
			nfoPath = filepath.Join(item.ShowDir, "tvshow.nfo")
		}
		if err := nfo.WriteTVShowNFO(nfoPath, item.Meta, cfg.TMDBImageBase); err != nil {
			return nil, fmt.Errorf("写入 tvshow.nfo 失败: %w", err)
		}
		item.Companions.NFO = nfoPath
	}

	if len(upd.Episodes) > 0 {
		patchByPath := make(map[string]EpisodeMetaPatch, len(upd.Episodes))
		for _, p := range upd.Episodes {
			patchByPath[p.FilePath] = p
		}
		for _, ep := range item.Episodes {
			p, ok := patchByPath[ep.FilePath]
			if !ok {
				continue
			}
			if ep.Meta == nil {
				ep.Meta = &tmdb.EpisodeDetail{
					SeasonNumber:  ep.Season,
					EpisodeNumber: ep.Episode,
				}
			}
			ep.Meta.Name = strings.TrimSpace(p.Name)
			if p.AirDate != "" {
				ep.Meta.AirDate = strings.TrimSpace(p.AirDate)
			}
			if p.Overview != "" {
				ep.Meta.Overview = strings.TrimSpace(p.Overview)
			}
			if cfg.GenerateNFO || ep.NFOPath != "" {
				epNFO := ep.NFOPath
				if epNFO == "" {
					epNFO = strings.TrimSuffix(ep.FilePath, filepath.Ext(ep.FilePath)) + ".nfo"
				}
				if err := nfo.WriteEpisodeNFO(epNFO, item.Meta.Title, ep.Meta); err == nil {
					ep.NFOPath = epNFO
				}
			}
		}
	}

	if item.Status == StatusPending || item.Status == StatusUnmatched {
		item.Status = StatusScraped
	}
	e.refreshTVPreviewsLocked(item, cfg)
	go e.addHistory("tv", "edit", fmt.Sprintf("%s (%d)", item.Meta.Title, item.Meta.Year), "success",
		"手动编辑剧集元数据并已同步更新本地 NFO")
	return item, nil
}

func cleanStringList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (e *Engine) setMovieError(id string, msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if item, ok := e.movies[id]; ok {
		item.Error = msg
	}
}

func (e *Engine) setTVError(id string, msg string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if item, ok := e.tvShows[id]; ok {
		item.Error = msg
	}
}

func (e *Engine) refreshMoviePreviewsLocked(m *MovieItem, cfg config.Config) {
	if m.Meta == nil {
		m.RenamePreview = ""
		m.MovePreview = ""
		m.Conflict = false
		return
	}
	rel := renderMovieRelPath(cfg.MovieTemplate, m)
	m.RenamePreview = filepath.Join(m.SourceDir, rel)
	if cfg.MovieTargetDir != "" {
		m.MovePreview = filepath.Join(cfg.MovieTargetDir, rel)
		if m.Status != StatusMoved {
			m.Conflict = fileExists(m.MovePreview)
		}
	} else {
		m.MovePreview = rel
	}
}

func (e *Engine) refreshTVPreviewsLocked(tv *TVShowItem, cfg config.Config) {
	if tv.Meta == nil {
		tv.Conflict = false
		return
	}
	anyConflict := false
	for _, ep := range tv.Episodes {
		rel := renderTVRelPath(cfg.TVTemplate, tv.Meta, ep)
		ep.RenamePreview = filepath.Join(tv.SourceDir, rel)
		if cfg.TVTargetDir != "" {
			ep.MovePreview = filepath.Join(cfg.TVTargetDir, rel)
			if tv.Status != StatusMoved {
				ep.Conflict = fileExists(ep.MovePreview)
				if ep.Conflict {
					anyConflict = true
				}
			}
		} else {
			ep.MovePreview = rel
		}
	}
	tv.Conflict = anyConflict
}

func renderMovieRelPath(tpl string, item *MovieItem) string {
	return template.Render(tpl, template.Vars{
		Title:         item.Meta.Title,
		OriginalTitle: item.Meta.OriginalTitle,
		Year:          item.Meta.Year,
		TMDBID:        item.Meta.ID,
		Resolution:    item.MediaInfo.Resolution,
		VideoCodec:    item.MediaInfo.VideoCodec,
		AudioCodec:    item.MediaInfo.AudioCodec,
		HDR:           item.MediaInfo.HDR,
		Source:        item.MediaInfo.Source,
		Ext:           item.Ext,
	})
}

func renderTVRelPath(tpl string, meta *tmdb.TVDetail, ep *TVEpisodeItem) string {
	epTitle := ""
	if ep.Meta != nil {
		epTitle = ep.Meta.Name
	}
	return template.Render(tpl, template.Vars{
		Title:         meta.Title,
		OriginalTitle: meta.OriginalTitle,
		Year:          meta.Year,
		TMDBID:        meta.ID,
		Season:        ep.Season,
		Episode:       ep.Episode,
		EpisodeTitle:  epTitle,
		Resolution:    ep.MediaInfo.Resolution,
		VideoCodec:    ep.MediaInfo.VideoCodec,
		AudioCodec:    ep.MediaInfo.AudioCodec,
		HDR:           ep.MediaInfo.HDR,
		Source:        ep.MediaInfo.Source,
		Ext:           ep.Ext,
	})
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func firstExistingFile(paths ...string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func loadLocalMovieMetadata(item *MovieItem) {
	videoDir := filepath.Dir(item.FilePath)
	isLoose := filepath.Clean(videoDir) == filepath.Clean(item.SourceDir)
	baseName := strings.TrimSuffix(filepath.Base(item.FilePath), filepath.Ext(item.FilePath))

	var nfoCandidates []string
	var posterCandidates []string
	var fanartCandidates []string

	if isLoose {
		nfoCandidates = []string{filepath.Join(videoDir, baseName+".nfo")}
		posterCandidates = []string{
			filepath.Join(videoDir, baseName+"-poster.jpg"),
			filepath.Join(videoDir, baseName+"-poster.png"),
		}
		fanartCandidates = []string{
			filepath.Join(videoDir, baseName+"-fanart.jpg"),
			filepath.Join(videoDir, baseName+"-fanart.png"),
		}
	} else {
		nfoCandidates = []string{
			filepath.Join(videoDir, baseName+".nfo"),
			filepath.Join(videoDir, "movie.nfo"),
		}
		posterCandidates = []string{
			filepath.Join(videoDir, "poster.jpg"),
			filepath.Join(videoDir, "poster.png"),
			filepath.Join(videoDir, baseName+"-poster.jpg"),
			filepath.Join(videoDir, baseName+"-poster.png"),
		}
		fanartCandidates = []string{
			filepath.Join(videoDir, "fanart.jpg"),
			filepath.Join(videoDir, "fanart.png"),
			filepath.Join(videoDir, baseName+"-fanart.jpg"),
			filepath.Join(videoDir, baseName+"-fanart.png"),
		}
	}

	item.Companions.Poster = firstExistingFile(posterCandidates...)
	item.Companions.Fanart = firstExistingFile(fanartCandidates...)

	nfoPath := firstExistingFile(nfoCandidates...)
	if nfoPath == "" {
		return
	}
	meta, err := nfo.ReadMovieNFO(nfoPath)
	if err != nil || meta == nil || (meta.Title == "" && meta.OriginalTitle == "") {
		return
	}
	item.Companions.NFO = nfoPath
	item.Meta = meta
	item.Status = StatusScraped
	item.FromLocalNFO = true
}

func loadLocalTVMetadata(item *TVShowItem) {
	showRoot := item.ShowDir
	item.Companions.Poster = firstExistingFile(
		filepath.Join(showRoot, "poster.jpg"),
		filepath.Join(showRoot, "poster.png"),
	)
	item.Companions.Fanart = firstExistingFile(
		filepath.Join(showRoot, "fanart.jpg"),
		filepath.Join(showRoot, "fanart.png"),
	)

	nfoPath := firstExistingFile(filepath.Join(showRoot, "tvshow.nfo"))
	if nfoPath != "" {
		if meta, err := nfo.ReadTVShowNFO(nfoPath); err == nil && meta != nil && (meta.Title != "" || meta.OriginalTitle != "") {
			item.Companions.NFO = nfoPath
			item.Meta = meta
			item.Status = StatusScraped
			item.FromLocalNFO = true
		}
	}

	if item.SeasonPosters == nil {
		item.SeasonPosters = make(map[int]string)
	}
	seasonSeen := make(map[int]bool)
	for _, ep := range item.Episodes {
		if ep.Season > 0 && !seasonSeen[ep.Season] {
			seasonSeen[ep.Season] = true
			sp := firstExistingFile(
				filepath.Join(showRoot, fmt.Sprintf("season%02d-poster.jpg", ep.Season)),
				filepath.Join(showRoot, fmt.Sprintf("season%02d-poster.png", ep.Season)),
			)
			if sp != "" {
				item.SeasonPosters[ep.Season] = sp
			}
		}

		epBase := strings.TrimSuffix(ep.FilePath, filepath.Ext(ep.FilePath))
		epThumb := firstExistingFile(epBase+"-thumb.jpg", epBase+"-thumb.png")
		if epThumb != "" {
			ep.ThumbPath = epThumb
		}
		epNFO := firstExistingFile(epBase + ".nfo")
		if epNFO != "" {
			if epMeta, err := nfo.ReadEpisodeNFO(epNFO); err == nil && epMeta != nil {
				ep.NFOPath = epNFO
				ep.Meta = epMeta
			}
		}
	}

	if item.Meta != nil {
		if item.Meta.NumberOfSeasons == 0 && len(seasonSeen) > 0 {
			item.Meta.NumberOfSeasons = len(seasonSeen)
		}
		if item.Meta.NumberOfEpisodes == 0 && len(item.Episodes) > 0 {
			item.Meta.NumberOfEpisodes = len(item.Episodes)
		}
	}
}

// moveFileSafe moves src to dst, falling back to copy+remove across drives/mount points.
func moveFileSafe(src, dst string, overwrite bool) error {
	return moveFileSafeWithProgress(src, dst, overwrite, nil)
}

func moveFileSafeWithProgress(src, dst string, overwrite bool, onDelta func(delta int64)) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	if fileExists(dst) && !overwrite {
		return fmt.Errorf("目标文件已存在: %s", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if overwrite && fileExists(dst) {
		_ = os.Remove(dst)
	}
	if err := os.Rename(src, dst); err == nil {
		if onDelta != nil {
			if fi, statErr := os.Stat(dst); statErr == nil {
				onDelta(fi.Size())
			}
		}
		return nil
	}

	// Cross-device fallback: stream copy to temp file, verify byte count + sync, then atomic rename & remove src.
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	tmpDst := dst + ".neatmedia.tmp"
	out, err := os.Create(tmpDst)
	if err != nil {
		in.Close()
		return err
	}
	buf := make([]byte, 4*1024*1024)
	var written int64
	var copyErr error
	for {
		nr, rerr := in.Read(buf)
		if nr > 0 {
			nw, werr := out.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
				if onDelta != nil {
					onDelta(int64(nw))
				}
			}
			if werr != nil {
				copyErr = werr
				break
			}
			if nw != nr {
				copyErr = io.ErrShortWrite
				break
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				copyErr = rerr
			}
			break
		}
	}
	var syncErr error
	if copyErr == nil {
		syncErr = out.Sync()
	}
	closeOutErr := out.Close()
	in.Close()
	if copyErr != nil || syncErr != nil || closeOutErr != nil || written != srcInfo.Size() {
		_ = os.Remove(tmpDst)
		if copyErr != nil {
			return copyErr
		}
		if syncErr != nil {
			return syncErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
		return fmt.Errorf("跨盘移动字节数不一致 (期望 %d, 实际 %d)，已保留源文件", srcInfo.Size(), written)
	}
	if err := os.Rename(tmpDst, dst); err != nil {
		_ = os.Remove(tmpDst)
		return err
	}
	return os.Remove(src)
}

// cleanupEmptyDirs removes dir and its empty parent directories up to (but never including) stopRoot.
func cleanupEmptyDirs(dir string, stopRoot string) int {
	stopClean := filepath.Clean(stopRoot)
	cur := filepath.Clean(dir)
	removed := 0
	for cur != "" && cur != stopClean && strings.HasPrefix(strings.ToLower(cur), strings.ToLower(stopClean)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		if err := os.Remove(cur); err != nil {
			break
		}
		removed++
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return removed
}
