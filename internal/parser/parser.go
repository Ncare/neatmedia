package parser

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var videoExtensions = map[string]bool{
	".mkv":  true,
	".mp4":  true,
	".avi":  true,
	".mov":  true,
	".wmv":  true,
	".flv":  true,
	".ts":   true,
	".m2ts": true,
	".m4v":  true,
	".webm": true,
	".rmvb": true,
	".iso":  true,
}

func IsVideoFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return videoExtensions[ext]
}

type ParsedMovie struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
}

type ParsedEpisode struct {
	ShowTitle string `json:"showTitle"`
	Year      int    `json:"year"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
}

var (
	reSeasonEpisode   = regexp.MustCompile(`(?i)\bS(\d{1,2})\s*E(\d{1,3})\b`)
	reAltSeasonEp     = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,3})\b`)
	reChineseSeasonEp = regexp.MustCompile(`第\s*(\d{1,2})\s*季.*?第\s*(\d{1,3})\s*[集话話]`)
	reChineseEpOnly   = regexp.MustCompile(`第\s*(\d{1,3})\s*[集话話]`)
	reEPOnly          = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(?:EP?|Episode)[\s._\-]?(\d{1,3})(?:$|[\s._\-\]\)])`)
	reSeasonFolder    = regexp.MustCompile(`(?i)(?:^|[\s._\-])(?:Season[\s._\-]*(\d{1,2})|S(\d{1,2}))(?:$|[\s._\-])`)
	reChineseSeason   = regexp.MustCompile(`第\s*(\d{1,2})\s*季`)
	reYear            = regexp.MustCompile(`(?:^|[\s._\-\(\[])((?:19|20)\d{2})(?:$|[\s._\-\)\]])`)
	reBracketTags     = regexp.MustCompile(`\[[^\]]*\]|【[^】]*】|\([^\)]*(?:1080p|2160p|720p|4K|WEB|BluRay|HEVC|x264|x265|HDR)[^\)]*\)`)
	reReleaseCutoff   = regexp.MustCompile(`(?i)(?:^|[\s._\-])(2160p|1080p|720p|480p|4k|uhd|bluray|blu-ray|bdrip|remux|web-dl|webdl|webrip|hdtv|x264|x265|h264|h265|hevc|avc|10bit|hdr10|hdr|dv|dolby|atmos|dts|aac|flac|truehd|ddp|nf|amzn|atvp|dsnp|proper|repack|extended|uncut|directors?[\s._\-]?cut|internal)(?:$|[\s._\-])`)
	reMultiSpace      = regexp.MustCompile(`\s+`)
)

// ParseMovie extracts a clean movie title and optional year from a filename or folder name.
func ParseMovie(name string) ParsedMovie {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	cleaned := reBracketTags.ReplaceAllString(base, " ")

	year := 0
	if loc := reYear.FindStringSubmatchIndex(cleaned); loc != nil {
		y, _ := strconv.Atoi(cleaned[loc[2]:loc[3]])
		if y >= 1900 && y <= 2099 {
			year = y
			// Usually the title precedes the year.
			if loc[0] > 0 {
				cleaned = cleaned[:loc[0]]
			} else {
				cleaned = cleaned[:loc[0]] + " " + cleaned[loc[1]:]
			}
		}
	}

	if loc := reReleaseCutoff.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	}

	title := cleanTitle(cleaned)
	return ParsedMovie{
		Title: title,
		Year:  year,
	}
}

// ParseTVShowName extracts the show title and optional year from a folder or filename.
func ParseTVShowName(name string) (string, int) {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	cleaned := reBracketTags.ReplaceAllString(base, " ")

	if loc := reSeasonEpisode.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	} else if loc := reAltSeasonEp.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	} else if loc := reSeasonFolder.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	} else if loc := reChineseSeason.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	} else if loc := reChineseEpOnly.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	}

	year := 0
	if loc := reYear.FindStringSubmatchIndex(cleaned); loc != nil {
		y, _ := strconv.Atoi(cleaned[loc[2]:loc[3]])
		if y >= 1900 && y <= 2099 {
			year = y
			if loc[0] > 0 {
				cleaned = cleaned[:loc[0]]
			}
		}
	}

	if loc := reReleaseCutoff.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	}

	return cleanTitle(cleaned), year
}

// ParseEpisode extracts season and episode numbers from a video path (relative or absolute).
func ParseEpisode(filePath string, fallbackShowTitle string, fallbackYear int) ParsedEpisode {
	base := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	dir := filepath.Base(filepath.Dir(filePath))

	season := 0
	episode := 0

	if m := reSeasonEpisode.FindStringSubmatch(base); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
	} else if m := reAltSeasonEp.FindStringSubmatch(base); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
	} else if m := reChineseSeasonEp.FindStringSubmatch(base); m != nil {
		season, _ = strconv.Atoi(m[1])
		episode, _ = strconv.Atoi(m[2])
	} else {
		if m := reChineseEpOnly.FindStringSubmatch(base); m != nil {
			episode, _ = strconv.Atoi(m[1])
		} else if m := reEPOnly.FindStringSubmatch(base); m != nil {
			episode, _ = strconv.Atoi(m[1])
		}
		season = parseSeasonFromDir(dir)
		if season == 0 && episode > 0 {
			season = 1
		}
	}

	showTitle := fallbackShowTitle
	year := fallbackYear
	if showTitle == "" {
		showTitle, year = ParseTVShowName(base)
	}

	return ParsedEpisode{
		ShowTitle: showTitle,
		Year:      year,
		Season:    season,
		Episode:   episode,
	}
}

func parseSeasonFromDir(dir string) int {
	if m := reSeasonFolder.FindStringSubmatch(dir); m != nil {
		if m[1] != "" {
			s, _ := strconv.Atoi(m[1])
			return s
		}
		if m[2] != "" {
			s, _ := strconv.Atoi(m[2])
			return s
		}
	}
	if m := reChineseSeason.FindStringSubmatch(dir); m != nil {
		s, _ := strconv.Atoi(m[1])
		return s
	}
	return 0
}

func cleanTitle(s string) string {
	r := strings.NewReplacer(".", " ", "_", " ", "-", " ")
	s = r.Replace(s)
	s = strings.Trim(s, " ()[]【】-")
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
