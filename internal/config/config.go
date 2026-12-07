package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	DefaultMovieTemplate = "{title} ({year})/{title} ({year}).{ext}"
	DefaultTVTemplate    = "{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}"
	DefaultTMDBAPIBase   = "https://api.themoviedb.org/3"
	DefaultTMDBImageBase = "https://image.tmdb.org/t/p"
)

type Config struct {
	MovieSourceDir  string   `json:"movieSourceDir"`
	MovieTargetDir  string   `json:"movieTargetDir"`
	MovieTargetDirs []string `json:"movieTargetDirs"`
	TVSourceDir     string   `json:"tvSourceDir"`
	TVTargetDir     string   `json:"tvTargetDir"`
	TVTargetDirs    []string `json:"tvTargetDirs"`

	MovieTemplate string `json:"movieTemplate"`
	TVTemplate    string `json:"tvTemplate"`

	TMDBAPIKey    string `json:"tmdbApiKey"`
	TMDBAPIBase   string `json:"tmdbApiBase"`
	TMDBImageBase string `json:"tmdbImageBase"`
	Language      string `json:"language"` // zh-CN, zh-TW, en-US

	ProxyType string `json:"proxyType"` // none, http, socks5
	ProxyURL  string `json:"proxyUrl"`

	GenerateNFO          bool   `json:"generateNfo"`
	DownloadPoster       bool   `json:"downloadPoster"`
	DownloadFanart       bool   `json:"downloadFanart"`
	DownloadSeasonPoster bool   `json:"downloadSeasonPoster"`
	DownloadEpisodeThumb bool   `json:"downloadEpisodeThumb"`
	CleanEmptyDirs       bool   `json:"cleanEmptyDirs"`
	ConflictPolicy       string `json:"conflictPolicy"` // skip, overwrite
	Theme                string `json:"theme"`          // cinema, light, slate
}

func Default() Config {
	return Config{
		MovieTemplate:        DefaultMovieTemplate,
		TVTemplate:           DefaultTVTemplate,
		TMDBAPIBase:          DefaultTMDBAPIBase,
		TMDBImageBase:        DefaultTMDBImageBase,
		Language:             "zh-CN",
		ProxyType:            "none",
		ProxyURL:             "",
		GenerateNFO:          true,
		DownloadPoster:       true,
		DownloadFanart:       true,
		DownloadSeasonPoster: true,
		DownloadEpisodeThumb: true,
		CleanEmptyDirs:       true,
		ConflictPolicy:       "skip",
		Theme:                "cinema",
	}
}

func (c *Config) ApplyDefaults() {
	def := Default()
	if c.MovieTemplate == "" {
		c.MovieTemplate = def.MovieTemplate
	}
	if c.TVTemplate == "" {
		c.TVTemplate = def.TVTemplate
	}
	if c.TMDBAPIBase == "" {
		c.TMDBAPIBase = def.TMDBAPIBase
	}
	if c.TMDBImageBase == "" {
		c.TMDBImageBase = def.TMDBImageBase
	}
	if c.Language == "" {
		c.Language = def.Language
	}
	if c.ProxyType == "" {
		c.ProxyType = def.ProxyType
	}
	if c.ConflictPolicy == "" {
		c.ConflictPolicy = def.ConflictPolicy
	}
	if c.Theme == "" {
		c.Theme = def.Theme
	}
	c.MovieTargetDirs = ensureDirInList(c.MovieTargetDirs, c.MovieTargetDir)
	if c.MovieTargetDir == "" && len(c.MovieTargetDirs) > 0 {
		c.MovieTargetDir = c.MovieTargetDirs[0]
	}
	c.TVTargetDirs = ensureDirInList(c.TVTargetDirs, c.TVTargetDir)
	if c.TVTargetDir == "" && len(c.TVTargetDirs) > 0 {
		c.TVTargetDir = c.TVTargetDirs[0]
	}
}

func ensureDirInList(list []string, active string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(list)+1)
	for _, d := range list {
		if d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	if active != "" && !seen[active] {
		out = append([]string{active}, out...)
	}
	return out
}

type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func ResolveConfigPath() string {
	if dir := os.Getenv("NEATMEDIA_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "config.json")
	}
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		return filepath.Join(base, "NeatMedia", "config.json")
	}
	return "config.json"
}

func NewStore(path string) (*Store, error) {
	if path == "" {
		path = ResolveConfigPath()
	}
	s := &Store{
		path: path,
		cfg:  Default(),
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &s.cfg)
		s.cfg.ApplyDefaults()
	}
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) Save(cfg Config) error {
	cfg.ApplyDefaults()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o644); err != nil {
		return err
	}
	s.cfg = cfg
	return nil
}

func (s *Store) Path() string {
	return s.path
}
