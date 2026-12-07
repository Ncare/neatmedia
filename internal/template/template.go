package template

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Vars struct {
	Title         string
	OriginalTitle string
	Year          int
	TMDBID        int
	Season        int
	Episode       int
	EpisodeTitle  string
	Ext           string
}

var (
	reIllegalChars = regexp.MustCompile(`[\\/:*?"<>|]+`)
	reSpaces       = regexp.MustCompile(`\s+`)
)

// SanitizeSegment removes characters forbidden in Windows/macOS/Linux filenames.
func SanitizeSegment(s string) string {
	s = reIllegalChars.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	s = strings.Trim(s, " .")
	return s
}

// Render renders a relative path template into clean OS-specific path segments.
func Render(tpl string, v Vars) string {
	ext := strings.TrimPrefix(v.Ext, ".")
	yearStr := ""
	if v.Year > 0 {
		yearStr = strconv.Itoa(v.Year)
	}
	tmdbStr := ""
	if v.TMDBID > 0 {
		tmdbStr = strconv.Itoa(v.TMDBID)
	}

	replacer := strings.NewReplacer(
		"{title}", SanitizeSegment(v.Title),
		"{original_title}", SanitizeSegment(v.OriginalTitle),
		"{year}", yearStr,
		"{tmdb_id}", tmdbStr,
		"{season:02d}", fmt.Sprintf("%02d", v.Season),
		"{season}", strconv.Itoa(v.Season),
		"{episode:02d}", fmt.Sprintf("%02d", v.Episode),
		"{episode}", strconv.Itoa(v.Episode),
		"{episode_title}", SanitizeSegment(v.EpisodeTitle),
		"{ext}", SanitizeSegment(ext),
	)

	normalized := strings.ReplaceAll(tpl, "\\", "/")
	parts := strings.Split(normalized, "/")
	cleanParts := make([]string, 0, len(parts))
	for _, p := range parts {
		rendered := replacer.Replace(p)
		rendered = strings.ReplaceAll(rendered, "()", "")
		rendered = strings.ReplaceAll(rendered, " - .", ".")
		rendered = strings.TrimSuffix(rendered, " -")
		rendered = reSpaces.ReplaceAllString(rendered, " ")
		rendered = strings.Trim(rendered, " ")
		if rendered == "" || rendered == "." || rendered == ".." {
			continue
		}
		// Keep extension dot intact while trimming trailing dots/spaces
		rendered = strings.TrimRight(rendered, " .")
		cleanParts = append(cleanParts, rendered)
	}
	return filepath.Join(cleanParts...)
}
