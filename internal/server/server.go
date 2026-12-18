package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"neatmedia/internal/config"
	"neatmedia/internal/douban"
	"neatmedia/internal/organizer"
	"neatmedia/internal/server/web"
	"neatmedia/internal/tmdb"
)

type DirPickerFunc func(title string, defaultPath string) (string, error)

type Options struct {
	Mode    string // "desktop" or "server"
	Version string
	PickDir DirPickerFunc
	Store   *config.Store
	Engine  *organizer.Engine
}

type Server struct {
	opts Options
	mux  *http.ServeMux
}

func New(opts Options) *Server {
	s := &Server{
		opts: opts,
		mux:  http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/api/info", s.handleInfo)
	s.mux.HandleFunc("/api/config", s.handleConfig)
	s.mux.HandleFunc("/api/proxy/test", s.handleProxyTest)
	s.mux.HandleFunc("/api/dialog/pick-dir", s.handlePickDir)
	s.mux.HandleFunc("/api/fs/list", s.handleFSList)
	s.mux.HandleFunc("/api/local/image", s.handleLocalImage)
	s.mux.HandleFunc("/api/tmdb/image", s.handleTMDBImage)
	s.mux.HandleFunc("/api/tmdb/search", s.handleTMDBSearch)
	s.mux.HandleFunc("/api/tmdb/artwork", s.handleTMDBArtwork)
	s.mux.HandleFunc("/api/douban/search", s.handleDoubanSearch)
	s.mux.HandleFunc("/api/douban/image", s.handleDoubanImage)

	s.mux.HandleFunc("/api/movies", s.handleMoviesList)
	s.mux.HandleFunc("/api/movies/scan", s.handleMoviesScan)
	s.mux.HandleFunc("/api/movies/scrape", s.handleMoviesScrape)
	s.mux.HandleFunc("/api/movies/scrape-douban", s.handleMoviesScrapeDouban)
	s.mux.HandleFunc("/api/movies/rename", s.handleMoviesRename)
	s.mux.HandleFunc("/api/movies/move", s.handleMoviesMove)
	s.mux.HandleFunc("/api/movies/meta", s.handleMoviesMeta)

	s.mux.HandleFunc("/api/tv", s.handleTVList)
	s.mux.HandleFunc("/api/tv/scan", s.handleTVScan)
	s.mux.HandleFunc("/api/tv/scrape", s.handleTVScrape)
	s.mux.HandleFunc("/api/tv/scrape-douban", s.handleTVScrapeDouban)
	s.mux.HandleFunc("/api/tv/rename", s.handleTVRename)
	s.mux.HandleFunc("/api/tv/move", s.handleTVMove)
	s.mux.HandleFunc("/api/tv/meta", s.handleTVMeta)

	s.mux.HandleFunc("/api/history", s.handleHistory)
	s.mux.HandleFunc("/api/scan/progress", s.handleScanProgress)
	s.mux.HandleFunc("/api/move/progress", s.handleMoveProgress)

	sub, _ := fs.Sub(web.FS, ".")
	fileServer := http.FileServer(http.FS(sub))
	s.mux.Handle("/", fileServer)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	ver := s.opts.Version
	if ver == "" {
		ver = "v0.2.2"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":         s.opts.Mode,
		"version":      ver,
		"os":           runtime.GOOS,
		"arch":         runtime.GOARCH,
		"nativeDialog": s.opts.PickDir != nil,
		"configPath":   s.opts.Store.Path(),
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.opts.Store.Get())
	case http.MethodPut, http.MethodPost:
		var cfg config.Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, "配置格式错误: "+err.Error())
			return
		}
		if err := s.opts.Store.Save(cfg); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存配置失败: "+err.Error())
			return
		}
		saved := s.opts.Store.Get()
		if strings.TrimSpace(saved.MovieSourceDir) == "" {
			s.opts.Engine.ClearMovies()
		}
		if strings.TrimSpace(saved.TVSourceDir) == "" {
			s.opts.Engine.ClearTV()
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleProxyTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	cfg := s.opts.Store.Get()
	var override config.Config
	if err := json.NewDecoder(r.Body).Decode(&override); err == nil {
		if override.TMDBAPIKey != "" {
			cfg.TMDBAPIKey = override.TMDBAPIKey
		}
		if override.TMDBAPIBase != "" {
			cfg.TMDBAPIBase = override.TMDBAPIBase
		}
		if override.ProxyType != "" {
			cfg.ProxyType = override.ProxyType
		}
		cfg.ProxyURL = override.ProxyURL
	}
	client, err := tmdb.NewClient(cfg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ms, err := client.TestConnection(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"latencyMs": ms,
	})
}

func (s *Server) handlePickDir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if s.opts.PickDir == nil {
		writeErr(w, http.StatusNotImplemented, "当前为 Web 模式，请使用内置目录浏览器")
		return
	}
	var req struct {
		Title       string `json:"title"`
		DefaultPath string `json:"defaultPath"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Title == "" {
		req.Title = "选择文件夹"
	}
	chosen, err := s.opts.PickDir(req.Title, req.DefaultPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": chosen,
	})
}

func (s *Server) handleFSList(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimSpace(r.URL.Query().Get("path"))
	if dir == "" {
		if runtime.GOOS == "windows" {
			drives := listWindowsDrives()
			writeJSON(w, http.StatusOK, map[string]any{
				"current": "",
				"parent":  "",
				"entries": drives,
			})
			return
		}
		dir = "/"
	}
	dir = filepath.Clean(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无法读取目录: "+err.Error())
		return
	}
	type dirItem struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	linuxSysDirs := map[string]bool{
		"app": true, "bin": true, "boot": true, "config": true, "dev": true,
		"etc": true, "home": true, "lib": true, "lib64": true, "lost+found": true,
		"opt": true, "proc": true, "root": true, "run": true, "sbin": true,
		"srv": true, "sys": true, "tmp": true, "usr": true, "var": true,
	}
	out := make([]dirItem, 0)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if runtime.GOOS == "linux" && dir == "/" && linuxSysDirs[e.Name()] {
			continue
		}
		out = append(out, dirItem{
			Name: e.Name(),
			Path: filepath.Join(dir, e.Name()),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})

	parent := filepath.Dir(dir)
	if parent == dir {
		if runtime.GOOS == "windows" {
			parent = ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"current": dir,
		"parent":  parent,
		"entries": out,
	})
}

func listWindowsDrives() []map[string]string {
	var out []map[string]string
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + ":\\"
		if _, err := os.Stat(root); err == nil {
			out = append(out, map[string]string{
				"name": root,
				"path": root,
			})
		}
	}
	return out
}

func (s *Server) handleLocalImage(w http.ResponseWriter, r *http.Request) {
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	clean := filepath.Clean(rawPath)
	ext := strings.ToLower(filepath.Ext(clean))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	cfg := s.opts.Store.Get()
	roots := []string{cfg.MovieSourceDir, cfg.MovieTargetDir, cfg.TVSourceDir, cfg.TVTargetDir}
	allowed := false
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		cleanRoot := filepath.Clean(root)
		if strings.HasPrefix(strings.ToLower(clean), strings.ToLower(cleanRoot)) {
			allowed = true
			break
		}
	}
	if !allowed {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, clean)
}

func (s *Server) handleTMDBImage(w http.ResponseWriter, r *http.Request) {
	imgPath := strings.TrimSpace(r.URL.Query().Get("path"))
	size := strings.TrimSpace(r.URL.Query().Get("size"))
	if imgPath == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	client, err := tmdb.NewClient(s.opts.Store.Get())
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, contentType, err := client.FetchImage(ctx, imgPath, size)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) handleTMDBSearch(w http.ResponseWriter, r *http.Request) {
	mediaType := r.URL.Query().Get("type")
	query := r.URL.Query().Get("query")
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))

	client, err := tmdb.NewClient(s.opts.Store.Get())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	var results []tmdb.SearchResult
	if mediaType == "tv" {
		results, err = client.SearchTV(ctx, query, year)
	} else {
		results, err = client.SearchMovies(ctx, query, year)
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleTMDBArtwork(w http.ResponseWriter, r *http.Request) {
	mediaType := r.URL.Query().Get("type")
	if mediaType != "tv" {
		mediaType = "movie"
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))

	client, err := tmdb.NewClient(s.opts.Store.Get())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	if id == 0 && query != "" {
		var results []tmdb.SearchResult
		if mediaType == "tv" {
			results, err = client.SearchTV(ctx, query, year)
		} else {
			results, err = client.SearchMovies(ctx, query, year)
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		if len(results) > 0 {
			id = results[0].ID
		}
	}
	if id == 0 {
		writeErr(w, http.StatusNotFound, "未找到对应的 TMDB 条目，请先手动重新匹配")
		return
	}

	posters, backdrops, err := client.GetArtwork(ctx, mediaType, id)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tmdbId":    id,
		"posters":   posters,
		"backdrops": backdrops,
	})
}

func (s *Server) handleDoubanSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	client, err := douban.NewClient(s.opts.Store.Get())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	results, err := client.Search(ctx, query)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleDoubanImage(w http.ResponseWriter, r *http.Request) {
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	client, err := douban.NewClient(s.opts.Store.Get())
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, ct, err := client.FetchImage(ctx, rawURL)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) handleMoviesScrapeDouban(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       string `json:"id"`
		DoubanID string `json:"doubanId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.opts.Engine.ScrapeMovieFromDouban(r.Context(), req.ID, req.DoubanID); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListMovies()})
}

func (s *Server) handleTVScrapeDouban(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID       string `json:"id"`
		DoubanID string `json:"doubanId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.opts.Engine.ScrapeTVFromDouban(r.Context(), req.ID, req.DoubanID); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListTVShows()})
}

func (s *Server) handleMoviesList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListMovies()})
}

func (s *Server) handleMoviesScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SourceDir string `json:"sourceDir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	items, err := s.opts.Engine.ScanMovies(req.SourceDir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleMoviesScrape(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs          []string `json:"ids"`
		ID           string   `json:"id"`
		TMDBID       int      `json:"tmdbId"`
		PosterPath   string   `json:"posterPath"`
		BackdropPath string   `json:"backdropPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ids := req.IDs
	if len(ids) == 0 && req.ID != "" {
		ids = []string{req.ID}
	}
	if len(ids) == 0 {
		writeErr(w, http.StatusBadRequest, "未选择要刮削的电影")
		return
	}
	var lastErr error
	for _, id := range ids {
		if _, err := s.opts.Engine.ScrapeMovie(r.Context(), id, req.TMDBID, req.PosterPath, req.BackdropPath); err != nil {
			lastErr = err
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListMovies()}
	if lastErr != nil {
		resp["error"] = lastErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMoviesRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	for _, id := range req.IDs {
		if _, err := s.opts.Engine.RenameMovie(id); err != nil {
			errs = append(errs, err.Error())
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListMovies()}
	if len(errs) > 0 {
		resp["error"] = strings.Join(errs, "; ")
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMoviesMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	for _, id := range req.IDs {
		if _, err := s.opts.Engine.MoveMovie(id); err != nil {
			errs = append(errs, err.Error())
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListMovies()}
	if len(errs) > 0 {
		resp["error"] = strings.Join(errs, "; ")
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTVList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListTVShows()})
}

func (s *Server) handleTVScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		SourceDir string `json:"sourceDir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	items, err := s.opts.Engine.ScanTV(req.SourceDir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleTVScrape(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs          []string `json:"ids"`
		ID           string   `json:"id"`
		TMDBID       int      `json:"tmdbId"`
		PosterPath   string   `json:"posterPath"`
		BackdropPath string   `json:"backdropPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ids := req.IDs
	if len(ids) == 0 && req.ID != "" {
		ids = []string{req.ID}
	}
	if len(ids) == 0 {
		writeErr(w, http.StatusBadRequest, "未选择要刮削的剧集")
		return
	}
	var lastErr error
	for _, id := range ids {
		if _, err := s.opts.Engine.ScrapeTV(r.Context(), id, req.TMDBID, req.PosterPath, req.BackdropPath); err != nil {
			lastErr = err
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListTVShows()}
	if lastErr != nil {
		resp["error"] = lastErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTVRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	for _, id := range req.IDs {
		if _, err := s.opts.Engine.RenameTV(id); err != nil {
			errs = append(errs, err.Error())
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListTVShows()}
	if len(errs) > 0 {
		resp["error"] = strings.Join(errs, "; ")
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTVMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	for _, id := range req.IDs {
		if _, err := s.opts.Engine.MoveTV(id); err != nil {
			errs = append(errs, err.Error())
		}
	}
	resp := map[string]any{"items": s.opts.Engine.ListTVShows()}
	if len(errs) > 0 {
		resp["error"] = strings.Join(errs, "; ")
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMoviesMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID   string                    `json:"id"`
		Meta organizer.MovieMetaUpdate `json:"meta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "参数格式错误: "+err.Error())
		return
	}
	if _, err := s.opts.Engine.UpdateMovieMeta(req.ID, req.Meta); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListMovies()})
}

func (s *Server) handleTVMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID   string                 `json:"id"`
		Meta organizer.TVMetaUpdate `json:"meta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "参数格式错误: "+err.Error())
		return
	}
	if _, err := s.opts.Engine.UpdateTVMeta(req.ID, req.Meta); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.ListTVShows()})
}

func (s *Server) handleScanProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.opts.Engine.GetScanProgress())
}

func (s *Server) handleMoveProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.opts.Engine.GetMoveProgress())
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"items": s.opts.Engine.GetHistory()})
	case http.MethodDelete:
		s.opts.Engine.ClearHistory()
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	if msg == "" {
		msg = errors.New("未知错误").Error()
	}
	writeJSON(w, status, map[string]any{"error": msg})
}
