package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"

	"neatmedia/internal/config"
)

type Actor struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	ProfilePath string `json:"profilePath"`
	Order       int    `json:"order"`
}

type ArtworkOption struct {
	FilePath string  `json:"filePath"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Lang     string  `json:"lang"`
	VoteAvg  float64 `json:"voteAverage"`
}

type SearchResult struct {
	ID            int     `json:"id"`
	MediaType     string  `json:"mediaType"` // movie | tv
	Title         string  `json:"title"`
	OriginalTitle string  `json:"originalTitle"`
	Year          int     `json:"year"`
	ReleaseDate   string  `json:"releaseDate"`
	Overview      string  `json:"overview"`
	Rating        float64 `json:"rating"`
	PosterPath    string  `json:"posterPath"`
	BackdropPath  string  `json:"backdropPath"`
}

type MovieDetail struct {
	ID            int             `json:"id"`
	IMDbID        string          `json:"imdbId"`
	Title         string          `json:"title"`
	OriginalTitle string          `json:"originalTitle"`
	Tagline       string          `json:"tagline"`
	Overview      string          `json:"overview"`
	ReleaseDate   string          `json:"releaseDate"`
	Year          int             `json:"year"`
	Runtime       int             `json:"runtime"`
	Rating        float64         `json:"rating"`
	VoteCount     int             `json:"voteCount"`
	Genres        []string        `json:"genres"`
	Countries     []string        `json:"countries"`
	Studios       []string        `json:"studios"`
	Directors     []string        `json:"directors"`
	Writers       []string        `json:"writers"`
	Certification string          `json:"certification"`
	PosterPath    string          `json:"posterPath"`
	BackdropPath  string          `json:"backdropPath"`
	Cast          []Actor         `json:"cast"`
	Posters       []ArtworkOption `json:"posters"`
	Backdrops     []ArtworkOption `json:"backdrops"`
}

type SeasonInfo struct {
	SeasonNumber int    `json:"seasonNumber"`
	Name         string `json:"name"`
	Overview     string `json:"overview"`
	AirDate      string `json:"airDate"`
	EpisodeCount int    `json:"episodeCount"`
	PosterPath   string `json:"posterPath"`
}

type EpisodeDetail struct {
	ID            int     `json:"id"`
	SeasonNumber  int     `json:"seasonNumber"`
	EpisodeNumber int     `json:"episodeNumber"`
	Name          string  `json:"name"`
	Overview      string  `json:"overview"`
	AirDate       string  `json:"airDate"`
	Runtime       int     `json:"runtime"`
	Rating        float64 `json:"rating"`
	VoteCount     int     `json:"voteCount"`
	StillPath     string  `json:"stillPath"`
}

type TVDetail struct {
	ID               int             `json:"id"`
	IMDbID           string          `json:"imdbId"`
	Title            string          `json:"title"`
	OriginalTitle    string          `json:"originalTitle"`
	Tagline          string          `json:"tagline"`
	Overview         string          `json:"overview"`
	FirstAirDate     string          `json:"firstAirDate"`
	Year             int             `json:"year"`
	Status           string          `json:"status"`
	NumberOfSeasons  int             `json:"numberOfSeasons"`
	NumberOfEpisodes int             `json:"numberOfEpisodes"`
	Rating           float64         `json:"rating"`
	VoteCount        int             `json:"voteCount"`
	Genres           []string        `json:"genres"`
	Countries        []string        `json:"countries"`
	Networks         []string        `json:"networks"`
	Creators         []string        `json:"creators"`
	PosterPath       string          `json:"posterPath"`
	BackdropPath     string          `json:"backdropPath"`
	Cast             []Actor         `json:"cast"`
	Seasons          []SeasonInfo    `json:"seasons"`
	Posters          []ArtworkOption `json:"posters"`
	Backdrops        []ArtworkOption `json:"backdrops"`
}

type Client struct {
	cfg        config.Config
	httpClient *http.Client
}

func NewClient(cfg config.Config) (*Client, error) {
	cfg.ApplyDefaults()
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        20,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 12 * time.Second,
	}

	if cfg.ProxyType != "" && cfg.ProxyType != "none" && strings.TrimSpace(cfg.ProxyURL) != "" {
		rawURL := strings.TrimSpace(cfg.ProxyURL)
		if !strings.Contains(rawURL, "://") {
			rawURL = cfg.ProxyType + "://" + rawURL
		}
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return nil, fmt.Errorf("代理地址格式错误: %w", err)
		}
		if strings.HasPrefix(strings.ToLower(parsed.Scheme), "socks") {
			dialer, err := proxy.FromURL(parsed, proxy.Direct)
			if err != nil {
				return nil, fmt.Errorf("SOCKS 代理初始化失败: %w", err)
			}
			transport.Proxy = nil
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if cd, ok := dialer.(proxy.ContextDialer); ok {
					return cd.DialContext(ctx, network, addr)
				}
				return dialer.Dial(network, addr)
			}
		} else {
			transport.Proxy = http.ProxyURL(parsed)
		}
	}

	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   25 * time.Second,
		},
	}, nil
}

func (c *Client) apiBase() string {
	return strings.TrimRight(c.cfg.TMDBAPIBase, "/")
}

func (c *Client) imageBase() string {
	return strings.TrimRight(c.cfg.TMDBImageBase, "/")
}

func (c *Client) getJSON(ctx context.Context, endpoint string, params url.Values, out any) error {
	if strings.TrimSpace(c.cfg.TMDBAPIKey) == "" {
		return errors.New("未配置 TMDB API Key，请先在设置中填写")
	}
	if params == nil {
		params = url.Values{}
	}
	params.Set("api_key", strings.TrimSpace(c.cfg.TMDBAPIKey))
	fullURL := fmt.Sprintf("%s%s?%s", c.apiBase(), endpoint, params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("TMDB API Key 无效或未授权 (401)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("TMDB 请求失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) TestConnection(ctx context.Context) (int64, error) {
	start := time.Now()
	var resp map[string]any
	if err := c.getJSON(ctx, "/configuration", nil, &resp); err != nil {
		return 0, err
	}
	return time.Since(start).Milliseconds(), nil
}

func (c *Client) SearchMovies(ctx context.Context, query string, year int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	// Direct TMDB ID lookup if user entered pure digits.
	if id, err := strconv.Atoi(query); err == nil && id > 0 {
		detail, err := c.GetMovieDetails(ctx, id)
		if err == nil && detail != nil {
			return []SearchResult{{
				ID:            detail.ID,
				MediaType:     "movie",
				Title:         detail.Title,
				OriginalTitle: detail.OriginalTitle,
				Year:          detail.Year,
				ReleaseDate:   detail.ReleaseDate,
				Overview:      detail.Overview,
				Rating:        detail.Rating,
				PosterPath:    detail.PosterPath,
				BackdropPath:  detail.BackdropPath,
			}}, nil
		}
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("language", c.cfg.Language)
	params.Set("include_adult", "false")
	if year > 0 {
		params.Set("year", strconv.Itoa(year))
	}

	var raw struct {
		Results []struct {
			ID            int     `json:"id"`
			Title         string  `json:"title"`
			OriginalTitle string  `json:"original_title"`
			ReleaseDate   string  `json:"release_date"`
			Overview      string  `json:"overview"`
			VoteAverage   float64 `json:"vote_average"`
			PosterPath    string  `json:"poster_path"`
			BackdropPath  string  `json:"backdrop_path"`
		} `json:"results"`
	}
	if err := c.getJSON(ctx, "/search/movie", params, &raw); err != nil {
		return nil, err
	}
	// If year-filtered search returned nothing, retry without year constraint.
	if len(raw.Results) == 0 && year > 0 {
		params.Del("year")
		if err := c.getJSON(ctx, "/search/movie", params, &raw); err != nil {
			return nil, err
		}
	}

	out := make([]SearchResult, 0, len(raw.Results))
	for _, r := range raw.Results {
		out = append(out, SearchResult{
			ID:            r.ID,
			MediaType:     "movie",
			Title:         r.Title,
			OriginalTitle: r.OriginalTitle,
			Year:          extractYear(r.ReleaseDate),
			ReleaseDate:   r.ReleaseDate,
			Overview:      r.Overview,
			Rating:        round1(r.VoteAverage),
			PosterPath:    r.PosterPath,
			BackdropPath:  r.BackdropPath,
		})
	}
	return out, nil
}

func (c *Client) SearchTV(ctx context.Context, query string, year int) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if id, err := strconv.Atoi(query); err == nil && id > 0 {
		detail, err := c.GetTVDetails(ctx, id)
		if err == nil && detail != nil {
			return []SearchResult{{
				ID:            detail.ID,
				MediaType:     "tv",
				Title:         detail.Title,
				OriginalTitle: detail.OriginalTitle,
				Year:          detail.Year,
				ReleaseDate:   detail.FirstAirDate,
				Overview:      detail.Overview,
				Rating:        detail.Rating,
				PosterPath:    detail.PosterPath,
				BackdropPath:  detail.BackdropPath,
			}}, nil
		}
	}

	params := url.Values{}
	params.Set("query", query)
	params.Set("language", c.cfg.Language)
	params.Set("include_adult", "false")
	if year > 0 {
		params.Set("first_air_date_year", strconv.Itoa(year))
	}

	var raw struct {
		Results []struct {
			ID           int     `json:"id"`
			Name         string  `json:"name"`
			OriginalName string  `json:"original_name"`
			FirstAirDate string  `json:"first_air_date"`
			Overview     string  `json:"overview"`
			VoteAverage  float64 `json:"vote_average"`
			PosterPath   string  `json:"poster_path"`
			BackdropPath string  `json:"backdrop_path"`
		} `json:"results"`
	}
	if err := c.getJSON(ctx, "/search/tv", params, &raw); err != nil {
		return nil, err
	}
	if len(raw.Results) == 0 && year > 0 {
		params.Del("first_air_date_year")
		if err := c.getJSON(ctx, "/search/tv", params, &raw); err != nil {
			return nil, err
		}
	}

	out := make([]SearchResult, 0, len(raw.Results))
	for _, r := range raw.Results {
		out = append(out, SearchResult{
			ID:            r.ID,
			MediaType:     "tv",
			Title:         r.Name,
			OriginalTitle: r.OriginalName,
			Year:          extractYear(r.FirstAirDate),
			ReleaseDate:   r.FirstAirDate,
			Overview:      r.Overview,
			Rating:        round1(r.VoteAverage),
			PosterPath:    r.PosterPath,
			BackdropPath:  r.BackdropPath,
		})
	}
	return out, nil
}

func (c *Client) GetMovieDetails(ctx context.Context, id int) (*MovieDetail, error) {
	params := url.Values{}
	params.Set("language", c.cfg.Language)
	params.Set("append_to_response", "credits,images,release_dates")
	params.Set("include_image_language", c.cfg.Language+",zh,en,null")

	var raw struct {
		ID            int     `json:"id"`
		IMDbID        string  `json:"imdb_id"`
		Title         string  `json:"title"`
		OriginalTitle string  `json:"original_title"`
		Tagline       string  `json:"tagline"`
		Overview      string  `json:"overview"`
		ReleaseDate   string  `json:"release_date"`
		Runtime       int     `json:"runtime"`
		VoteAverage   float64 `json:"vote_average"`
		VoteCount     int     `json:"vote_count"`
		PosterPath    string  `json:"poster_path"`
		BackdropPath  string  `json:"backdrop_path"`
		Genres        []struct {
			Name string `json:"name"`
		} `json:"genres"`
		ProductionCountries []struct {
			Name string `json:"name"`
		} `json:"production_countries"`
		ProductionCompanies []struct {
			Name string `json:"name"`
		} `json:"production_companies"`
		Credits struct {
			Cast []struct {
				ID          int    `json:"id"`
				Name        string `json:"name"`
				Character   string `json:"character"`
				ProfilePath string `json:"profile_path"`
				Order       int    `json:"order"`
			} `json:"cast"`
			Crew []struct {
				Name string `json:"name"`
				Job  string `json:"job"`
			} `json:"crew"`
		} `json:"credits"`
		AggregateCredits struct {
			Crew []struct {
				Name string `json:"name"`
				Jobs []struct {
					Job string `json:"job"`
				} `json:"jobs"`
			} `json:"crew"`
		} `json:"aggregate_credits"`
		Images struct {
			Posters   []rawImage `json:"posters"`
			Backdrops []rawImage `json:"backdrops"`
		} `json:"images"`
		ReleaseDates struct {
			Results []struct {
				ISO31661     string `json:"iso_3166_1"`
				ReleaseDates []struct {
					Certification string `json:"certification"`
				} `json:"release_dates"`
			} `json:"results"`
		} `json:"release_dates"`
	}

	if err := c.getJSON(ctx, fmt.Sprintf("/movie/%d", id), params, &raw); err != nil {
		return nil, err
	}

	// Fallback to English if overview or title is missing in preferred language.
	if (raw.Overview == "" || raw.Title == "") && c.cfg.Language != "en-US" {
		enParams := url.Values{}
		enParams.Set("language", "en-US")
		var enRaw struct {
			Title    string `json:"title"`
			Overview string `json:"overview"`
			Tagline  string `json:"tagline"`
		}
		if err := c.getJSON(ctx, fmt.Sprintf("/movie/%d", id), enParams, &enRaw); err == nil {
			if raw.Title == "" {
				raw.Title = enRaw.Title
			}
			if raw.Overview == "" {
				raw.Overview = enRaw.Overview
			}
			if raw.Tagline == "" {
				raw.Tagline = enRaw.Tagline
			}
		}
	}

	detail := &MovieDetail{
		ID:            raw.ID,
		IMDbID:        raw.IMDbID,
		Title:         raw.Title,
		OriginalTitle: raw.OriginalTitle,
		Tagline:       raw.Tagline,
		Overview:      raw.Overview,
		ReleaseDate:   raw.ReleaseDate,
		Year:          extractYear(raw.ReleaseDate),
		Runtime:       raw.Runtime,
		Rating:        round1(raw.VoteAverage),
		VoteCount:     raw.VoteCount,
		PosterPath:    raw.PosterPath,
		BackdropPath:  raw.BackdropPath,
		Posters:       convertImages(raw.Images.Posters, 12),
		Backdrops:     convertImages(raw.Images.Backdrops, 12),
	}

	for _, g := range raw.Genres {
		detail.Genres = append(detail.Genres, g.Name)
	}
	for _, ct := range raw.ProductionCountries {
		detail.Countries = append(detail.Countries, ct.Name)
	}
	for _, co := range raw.ProductionCompanies {
		detail.Studios = append(detail.Studios, co.Name)
	}
	for _, cr := range raw.Credits.Crew {
		switch cr.Job {
		case "Director":
			detail.Directors = appendUnique(detail.Directors, cr.Name)
		case "Writer", "Screenplay":
			detail.Writers = appendUnique(detail.Writers, cr.Name)
		}
	}
	for i, a := range raw.Credits.Cast {
		if i >= 15 {
			break
		}
		detail.Cast = append(detail.Cast, Actor{
			ID:          a.ID,
			Name:        a.Name,
			Role:        a.Character,
			ProfilePath: a.ProfilePath,
			Order:       a.Order,
		})
	}
	for _, rd := range raw.ReleaseDates.Results {
		if rd.ISO31661 == "US" || detail.Certification == "" {
			for _, item := range rd.ReleaseDates {
				if item.Certification != "" {
					detail.Certification = item.Certification
					if rd.ISO31661 == "US" {
						break
					}
				}
			}
		}
	}
	return detail, nil
}

func (c *Client) GetTVDetails(ctx context.Context, id int) (*TVDetail, error) {
	params := url.Values{}
	params.Set("language", c.cfg.Language)
	params.Set("append_to_response", "credits,aggregate_credits,images,external_ids")
	params.Set("include_image_language", c.cfg.Language+",zh,en,null")

	var raw struct {
		ID               int     `json:"id"`
		Name             string  `json:"name"`
		OriginalName     string  `json:"original_name"`
		Tagline          string  `json:"tagline"`
		Overview         string  `json:"overview"`
		FirstAirDate     string  `json:"first_air_date"`
		Status           string  `json:"status"`
		NumberOfSeasons  int     `json:"number_of_seasons"`
		NumberOfEpisodes int     `json:"number_of_episodes"`
		VoteAverage      float64 `json:"vote_average"`
		VoteCount        int     `json:"vote_count"`
		PosterPath       string  `json:"poster_path"`
		BackdropPath     string  `json:"backdrop_path"`
		ExternalIDs      struct {
			IMDbID string `json:"imdb_id"`
		} `json:"external_ids"`
		Genres []struct {
			Name string `json:"name"`
		} `json:"genres"`
		ProductionCountries []struct {
			Name string `json:"name"`
		} `json:"production_countries"`
		Networks []struct {
			Name string `json:"name"`
		} `json:"networks"`
		CreatedBy []struct {
			Name string `json:"name"`
		} `json:"created_by"`
		Seasons []struct {
			SeasonNumber int    `json:"season_number"`
			Name         string `json:"name"`
			Overview     string `json:"overview"`
			AirDate      string `json:"air_date"`
			EpisodeCount int    `json:"episode_count"`
			PosterPath   string `json:"poster_path"`
		} `json:"seasons"`
		Credits struct {
			Cast []struct {
				ID          int    `json:"id"`
				Name        string `json:"name"`
				Character   string `json:"character"`
				ProfilePath string `json:"profile_path"`
				Order       int    `json:"order"`
			} `json:"cast"`
			Crew []struct {
				Name string `json:"name"`
				Job  string `json:"job"`
			} `json:"crew"`
		} `json:"credits"`
		AggregateCredits struct {
			Crew []struct {
				Name string `json:"name"`
				Jobs []struct {
					Job string `json:"job"`
				} `json:"jobs"`
			} `json:"crew"`
		} `json:"aggregate_credits"`
		Images struct {
			Posters   []rawImage `json:"posters"`
			Backdrops []rawImage `json:"backdrops"`
		} `json:"images"`
	}

	if err := c.getJSON(ctx, fmt.Sprintf("/tv/%d", id), params, &raw); err != nil {
		return nil, err
	}

	if (raw.Overview == "" || raw.Name == "") && c.cfg.Language != "en-US" {
		enParams := url.Values{}
		enParams.Set("language", "en-US")
		var enRaw struct {
			Name     string `json:"name"`
			Overview string `json:"overview"`
		}
		if err := c.getJSON(ctx, fmt.Sprintf("/tv/%d", id), enParams, &enRaw); err == nil {
			if raw.Name == "" {
				raw.Name = enRaw.Name
			}
			if raw.Overview == "" {
				raw.Overview = enRaw.Overview
			}
		}
	}

	detail := &TVDetail{
		ID:               raw.ID,
		IMDbID:           raw.ExternalIDs.IMDbID,
		Title:            raw.Name,
		OriginalTitle:    raw.OriginalName,
		Tagline:          raw.Tagline,
		Overview:         raw.Overview,
		FirstAirDate:     raw.FirstAirDate,
		Year:             extractYear(raw.FirstAirDate),
		Status:           raw.Status,
		NumberOfSeasons:  raw.NumberOfSeasons,
		NumberOfEpisodes: raw.NumberOfEpisodes,
		Rating:           round1(raw.VoteAverage),
		VoteCount:        raw.VoteCount,
		PosterPath:       raw.PosterPath,
		BackdropPath:     raw.BackdropPath,
		Posters:          convertImages(raw.Images.Posters, 12),
		Backdrops:        convertImages(raw.Images.Backdrops, 12),
	}

	for _, g := range raw.Genres {
		detail.Genres = append(detail.Genres, g.Name)
	}
	for _, ct := range raw.ProductionCountries {
		detail.Countries = append(detail.Countries, ct.Name)
	}
	for _, n := range raw.Networks {
		detail.Networks = append(detail.Networks, n.Name)
	}
	for _, cr := range raw.CreatedBy {
		detail.Creators = appendUnique(detail.Creators, cr.Name)
	}
	if len(detail.Creators) == 0 {
		for _, cr := range raw.Credits.Crew {
			switch cr.Job {
			case "Director", "Creator", "Executive Producer", "Series Director", "Writer":
				detail.Creators = appendUnique(detail.Creators, cr.Name)
			}
			if len(detail.Creators) >= 3 {
				break
			}
		}
	}
	if len(detail.Creators) == 0 {
		for _, cr := range raw.AggregateCredits.Crew {
			for _, j := range cr.Jobs {
				switch j.Job {
				case "Director", "Creator", "Series Director", "Executive Producer", "Writer":
					detail.Creators = appendUnique(detail.Creators, cr.Name)
				}
			}
			if len(detail.Creators) >= 3 {
				break
			}
		}
	}
	for _, s := range raw.Seasons {
		detail.Seasons = append(detail.Seasons, SeasonInfo{
			SeasonNumber: s.SeasonNumber,
			Name:         s.Name,
			Overview:     s.Overview,
			AirDate:      s.AirDate,
			EpisodeCount: s.EpisodeCount,
			PosterPath:   s.PosterPath,
		})
	}
	for i, a := range raw.Credits.Cast {
		if i >= 15 {
			break
		}
		detail.Cast = append(detail.Cast, Actor{
			ID:          a.ID,
			Name:        a.Name,
			Role:        a.Character,
			ProfilePath: a.ProfilePath,
			Order:       a.Order,
		})
	}
	return detail, nil
}

func (c *Client) GetSeasonEpisodes(ctx context.Context, tvID int, seasonNum int) ([]EpisodeDetail, error) {
	params := url.Values{}
	params.Set("language", c.cfg.Language)

	var raw struct {
		Episodes []struct {
			ID            int     `json:"id"`
			SeasonNumber  int     `json:"season_number"`
			EpisodeNumber int     `json:"episode_number"`
			Name          string  `json:"name"`
			Overview      string  `json:"overview"`
			AirDate       string  `json:"air_date"`
			Runtime       int     `json:"runtime"`
			VoteAverage   float64 `json:"vote_average"`
			VoteCount     int     `json:"vote_count"`
			StillPath     string  `json:"still_path"`
		} `json:"episodes"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("/tv/%d/season/%d", tvID, seasonNum), params, &raw); err != nil {
		return nil, err
	}

	out := make([]EpisodeDetail, 0, len(raw.Episodes))
	for _, ep := range raw.Episodes {
		out = append(out, EpisodeDetail{
			ID:            ep.ID,
			SeasonNumber:  ep.SeasonNumber,
			EpisodeNumber: ep.EpisodeNumber,
			Name:          ep.Name,
			Overview:      ep.Overview,
			AirDate:       ep.AirDate,
			Runtime:       ep.Runtime,
			Rating:        round1(ep.VoteAverage),
			VoteCount:     ep.VoteCount,
			StillPath:     ep.StillPath,
		})
	}
	return out, nil
}

func (c *Client) GetArtwork(ctx context.Context, mediaType string, id int) ([]ArtworkOption, []ArtworkOption, error) {
	params := url.Values{}
	params.Set("include_image_language", c.cfg.Language+",zh,en,null")
	endpoint := fmt.Sprintf("/movie/%d/images", id)
	if mediaType == "tv" {
		endpoint = fmt.Sprintf("/tv/%d/images", id)
	}
	var raw struct {
		Posters   []rawImage `json:"posters"`
		Backdrops []rawImage `json:"backdrops"`
	}
	if err := c.getJSON(ctx, endpoint, params, &raw); err != nil {
		return nil, nil, err
	}
	return convertImages(raw.Posters, 24), convertImages(raw.Backdrops, 24), nil
}

func (c *Client) FetchImage(ctx context.Context, imagePath string, size string) ([]byte, string, error) {
	if imagePath == "" {
		return nil, "", errors.New("empty image path")
	}
	if size == "" {
		size = "original"
	}
	if !strings.HasPrefix(imagePath, "/") {
		imagePath = "/" + imagePath
	}
	imgURL := fmt.Sprintf("%s/%s%s", c.imageBase(), size, imagePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("image download failed (%d)", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpeg"
	}
	return data, contentType, nil
}

func (c *Client) DownloadImage(ctx context.Context, imagePath string, size string, destPath string) error {
	if imagePath == "" {
		return nil
	}
	data, _, err := c.FetchImage(ctx, imagePath, size)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, data, 0o644)
}

type rawImage struct {
	FilePath    string  `json:"file_path"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	ISO6391     string  `json:"iso_639_1"`
	VoteAverage float64 `json:"vote_average"`
}

func convertImages(in []rawImage, limit int) []ArtworkOption {
	out := make([]ArtworkOption, 0, min(len(in), limit))
	for i, img := range in {
		if i >= limit {
			break
		}
		out = append(out, ArtworkOption{
			FilePath: img.FilePath,
			Width:    img.Width,
			Height:   img.Height,
			Lang:     img.ISO6391,
			VoteAvg:  round1(img.VoteAverage),
		})
	}
	return out
}

func extractYear(dateStr string) int {
	if len(dateStr) >= 4 {
		y, _ := strconv.Atoi(dateStr[:4])
		return y
	}
	return 0
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}
