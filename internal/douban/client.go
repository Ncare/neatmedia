package douban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"

	"neatmedia/internal/config"
)

type SearchResult struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	Year          int    `json:"year"`
	Type          string `json:"type"` // movie | tv
	Image         string `json:"image"`
}

type Subject struct {
	ID            string   `json:"id"`
	IMDbID        string   `json:"imdbId"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Year          int      `json:"year"`
	ReleaseDate   string   `json:"releaseDate"`
	Runtime       int      `json:"runtime"`
	Rating        float64  `json:"rating"`
	VoteCount     int      `json:"voteCount"`
	Overview      string   `json:"overview"`
	PosterURL     string   `json:"posterUrl"`
	Genres        []string `json:"genres"`
	Countries     []string `json:"countries"`
	Directors     []string `json:"directors"`
	Actors        []string `json:"actors"`
}

type Client struct {
	cfg        config.Config
	httpClient *http.Client
}

func NewClient(cfg config.Config) (*Client, error) {
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        10,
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
			Timeout:   20 * time.Second,
		},
	}, nil
}

func (c *Client) doGet(ctx context.Context, targetURL string, accept string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://movie.douban.com/")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if cookie := strings.TrimSpace(c.cfg.DoubanCookie); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, "", errors.New("豆瓣触发访问频率限制 (403/429)，建议稍后再试或在设置中填写豆瓣 Cookie")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("豆瓣请求失败 (%d)", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	return data, resp.Header.Get("Content-Type"), err
}

var reDoubanID = regexp.MustCompile(`subject/(\d+)`)

func extractDoubanID(q string) string {
	q = strings.TrimSpace(q)
	if m := reDoubanID.FindStringSubmatch(q); m != nil {
		return m[1]
	}
	if len(q) >= 5 && len(q) <= 12 {
		allDigits := true
		for _, r := range q {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return q
		}
	}
	return ""
}

func (c *Client) Search(ctx context.Context, query string) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if id := extractDoubanID(query); id != "" {
		sub, err := c.GetSubject(ctx, id)
		if err != nil {
			return nil, err
		}
		return []SearchResult{{
			ID:            sub.ID,
			Title:         sub.Title,
			OriginalTitle: sub.OriginalTitle,
			Year:          sub.Year,
			Type:          "movie",
			Image:         sub.PosterURL,
		}}, nil
	}

	endpoint := "https://movie.douban.com/j/subject_suggest?q=" + url.QueryEscape(query)
	data, _, err := c.doGet(ctx, endpoint, "application/json, text/plain, */*")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		SubTitle string `json:"sub_title"`
		Year     string `json:"year"`
		Type     string `json:"type"`
		Img      string `json:"img"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errors.New("豆瓣搜索返回格式异常（可能触发了验证），建议在设置中填写豆瓣 Cookie")
	}

	out := make([]SearchResult, 0, len(raw))
	for _, r := range raw {
		if r.ID == "" {
			continue
		}
		yr, _ := strconv.Atoi(strings.TrimSpace(r.Year))
		out = append(out, SearchResult{
			ID:            r.ID,
			Title:         html.UnescapeString(r.Title),
			OriginalTitle: html.UnescapeString(r.SubTitle),
			Year:          yr,
			Type:          r.Type,
			Image:         r.Img,
		})
	}
	return out, nil
}

func (c *Client) GetSubject(ctx context.Context, id string) (*Subject, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("豆瓣条目 ID 不能为空")
	}
	pageURL := fmt.Sprintf("https://movie.douban.com/subject/%s/", id)
	data, _, err := c.doGet(ctx, pageURL, "text/html,application/xhtml+xml")
	if err != nil {
		return nil, err
	}
	return ParseSubjectHTML(id, string(data))
}

func (c *Client) FetchImage(ctx context.Context, imgURL string) ([]byte, string, error) {
	if !strings.HasPrefix(imgURL, "https://") && !strings.HasPrefix(imgURL, "http://") {
		return nil, "", errors.New("invalid image url")
	}
	data, ct, err := c.doGet(ctx, imgURL, "image/*")
	if err != nil {
		return nil, "", err
	}
	if ct == "" {
		ct = "image/jpeg"
	}
	return data, ct, nil
}

func (c *Client) DownloadImage(ctx context.Context, imgURL string, destPath string) error {
	if imgURL == "" {
		return nil
	}
	data, _, err := c.FetchImage(ctx, imgURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, data, 0o644)
}

var (
	reJSONLD    = regexp.MustCompile(`(?s)<script\s+type="application/ld\+json">\s*(\{.*?\})\s*</script>`)
	reIMDb      = regexp.MustCompile(`IMDb:</span>\s*(tt\d+)`)
	reCountry   = regexp.MustCompile(`制片国家/地区:</span>\s*([^<\n]+)`)
	reDuration  = regexp.MustCompile(`PT(?:(\d+)H)?(?:(\d+)M)?`)
	reNewlines  = regexp.MustCompile(`[\r\n]+`)
)

func ParseSubjectHTML(id string, htmlStr string) (*Subject, error) {
	m := reJSONLD.FindStringSubmatch(htmlStr)
	if m == nil {
		return nil, errors.New("未能解析豆瓣页面数据（可能触发了登录或反爬验证，请在设置中配置豆瓣 Cookie）")
	}
	// Douban occasionally embeds raw newlines inside JSON-LD description strings.
	jsonBody := reNewlines.ReplaceAllString(m[1], " ")

	var ld struct {
		Name          string   `json:"name"`
		Image         string   `json:"image"`
		DatePublished string   `json:"datePublished"`
		Genre         []string `json:"genre"`
		Duration      string   `json:"duration"`
		Description   string   `json:"description"`
		Director      []struct {
			Name string `json:"name"`
		} `json:"director"`
		Actor []struct {
			Name string `json:"name"`
		} `json:"actor"`
		AggregateRating struct {
			RatingValue string `json:"ratingValue"`
			RatingCount string `json:"ratingCount"`
		} `json:"aggregateRating"`
	}
	if err := json.Unmarshal([]byte(jsonBody), &ld); err != nil {
		return nil, fmt.Errorf("解析豆瓣 JSON-LD 失败: %w", err)
	}

	title, orig := splitDoubanTitle(html.UnescapeString(strings.TrimSpace(ld.Name)))
	year := 0
	if len(ld.DatePublished) >= 4 {
		year, _ = strconv.Atoi(ld.DatePublished[:4])
	}
	rating, _ := strconv.ParseFloat(strings.TrimSpace(ld.AggregateRating.RatingValue), 64)
	votes, _ := strconv.Atoi(strings.TrimSpace(ld.AggregateRating.RatingCount))

	sub := &Subject{
		ID:            id,
		Title:         title,
		OriginalTitle: orig,
		Year:          year,
		ReleaseDate:   strings.TrimSpace(ld.DatePublished),
		Runtime:       parseISODurationMinutes(ld.Duration),
		Rating:        rating,
		VoteCount:     votes,
		Overview:      html.UnescapeString(strings.TrimSpace(ld.Description)),
		PosterURL:     strings.TrimSpace(ld.Image),
		Genres:        ld.Genre,
	}

	for _, d := range ld.Director {
		if name := cleanPersonName(d.Name); name != "" {
			sub.Directors = append(sub.Directors, name)
		}
	}
	for i, a := range ld.Actor {
		if i >= 15 {
			break
		}
		if name := cleanPersonName(a.Name); name != "" {
			sub.Actors = append(sub.Actors, name)
		}
	}
	if im := reIMDb.FindStringSubmatch(htmlStr); im != nil {
		sub.IMDbID = im[1]
	}
	if cm := reCountry.FindStringSubmatch(htmlStr); cm != nil {
		for _, part := range strings.Split(cm[1], "/") {
			if p := strings.TrimSpace(part); p != "" {
				sub.Countries = append(sub.Countries, p)
			}
		}
	}
	return sub, nil
}

func splitDoubanTitle(raw string) (string, string) {
	parts := strings.SplitN(raw, " ", 2)
	if len(parts) == 2 && strings.TrimSpace(parts[1]) != "" {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return raw, raw
}

func cleanPersonName(raw string) string {
	raw = html.UnescapeString(strings.TrimSpace(raw))
	// Douban often formats names as "克里斯托弗·诺兰 Christopher Nolan" — keep the Chinese part if present.
	if idx := strings.Index(raw, " "); idx > 0 {
		prefix := raw[:idx]
		for _, r := range prefix {
			if r > 127 {
				return strings.TrimSpace(prefix)
			}
		}
	}
	return raw
}

func parseISODurationMinutes(d string) int {
	m := reDuration.FindStringSubmatch(d)
	if m == nil {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return h*60 + min
}
