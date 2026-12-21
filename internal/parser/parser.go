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

type MediaInfo struct {
	Resolution string `json:"resolution,omitempty"`
	VideoCodec string `json:"videoCodec,omitempty"`
	AudioCodec string `json:"audioCodec,omitempty"`
	HDR        string `json:"hdr,omitempty"`
	Source     string `json:"source,omitempty"`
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
	reAudioChannels   = regexp.MustCompile(`(?i)\b[257]\.[01]\b`)
	reBitDepth        = regexp.MustCompile(`(?i)\b(?:8|10|12)[\s._\-]?bit\b`)
	rePureNumber      = regexp.MustCompile(`^\s*(\d{1,3})\s*$`)
	reBracketEpisode  = regexp.MustCompile(`(?:\[|【|\(|（)\s*(\d{1,3})(?:v\d+)?\s*(?:\]|】|\)|）)`)
	reBareNumber      = regexp.MustCompile(`(?:^|[\s._\-])(\d{1,3})(?:v\d+)?(?:$|[\s._\-])`)
	reTrailingBareEp  = regexp.MustCompile(`(?:[\s._\-]+\d{1,3}|[\s._\-]*(?:\[|【|\(|（)\s*\d{1,3}(?:v\d+)?\s*(?:\]|】|\)|）))\s*$`)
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
	cleaned = reTrailingBareEp.ReplaceAllString(cleaned, "")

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
		} else {
			episode = parseBareEpisodeNumber(base)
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

// parseBareEpisodeNumber extracts a plain sequential episode number such as
// "01", "Show 02", "Show - 03 [1080p]", "[Sub][Show][04][1080p]", or "05 - Title".
func parseBareEpisodeNumber(base string) int {
	// 1. Pure numeric filename: "01", "02", ..., "30"
	if m := rePureNumber.FindStringSubmatch(base); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}

	// 2. Explicit bracketed/parenthesized episode number like "[01]", "【12】", "(3)", or "（30）"
	if matches := reBracketEpisode.FindAllStringSubmatch(base, -1); len(matches) > 0 {
		for i := len(matches) - 1; i >= 0; i-- {
			if n, err := strconv.Atoi(matches[i][1]); err == nil && n > 0 && !isTechNumber(n) {
				return n
			}
		}
	}

	// 3. Strip bracketed tags, release suffix, years, bit-depth, and audio channels,
	//    then pick the last standalone 1-3 digit number.
	cleaned := reBracketTags.ReplaceAllString(base, " ")
	if loc := reReleaseCutoff.FindStringIndex(cleaned); loc != nil && loc[0] > 0 {
		cleaned = cleaned[:loc[0]]
	}
	cleaned = reYear.ReplaceAllString(cleaned, " ")
	cleaned = reAudioChannels.ReplaceAllString(cleaned, " ")
	cleaned = reBitDepth.ReplaceAllString(cleaned, " ")

	matches := reBareNumber.FindAllStringSubmatch(cleaned, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		if n, err := strconv.Atoi(matches[i][1]); err == nil && n > 0 && !isTechNumber(n) {
			return n
		}
	}
	return 0
}

func isTechNumber(n int) bool {
	switch n {
	case 264, 265, 480, 576, 720:
		return true
	default:
		return false
	}
}

func cleanTitle(s string) string {
	r := strings.NewReplacer(".", " ", "_", " ", "-", " ")
	s = r.Replace(s)
	s = strings.Trim(s, " ()（）[]【】-")
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

var (
	reRes2160      = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(2160p|4k|uhd)(?:$|[\s._\-\]\)])`)
	reRes1080      = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(1080[pi])(?:$|[\s._\-\]\)])`)
	reRes720       = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(720p)(?:$|[\s._\-\]\)])`)
	reRes480       = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(480p|576p)(?:$|[\s._\-\]\)])`)
	reCodecHEVC    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(x265|h\.?265|hevc)(?:$|[\s._\-\]\)])`)
	reCodecH264    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(x264|h\.?264|avc)(?:$|[\s._\-\]\)])`)
	reCodecAV1     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(av1)(?:$|[\s._\-\]\)])`)
	reCodecVP9     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(vp9)(?:$|[\s._\-\]\)])`)
	reAudioTrueHD  = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(truehd)(?:$|[\s._\-\]\)])`)
	reAudioAtmos   = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(atmos)(?:$|[\s._\-\]\)])`)
	reAudioDTSHDMA = regexp.MustCompile(`(?i)dts[\s._\-]?hd[\s._\-]?ma`)
	reAudioDTSX    = regexp.MustCompile(`(?i)dts[\s._\-]?x(?:$|[\s._\-\]\)])`)
	reAudioDTS     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(dts)(?:$|[\s._\-\]\)])`)
	reAudioEAC3    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(e-?ac-?3|ddp\d*(?:\.\d+)?|dd\+)(?:$|[\s._\-\]\)])`)
	reAudioAC3     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(ac-?3|dd\d*(?:\.\d+)?)(?:$|[\s._\-\]\)])`)
	reAudioFLAC    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(flac)(?:$|[\s._\-\]\)])`)
	reAudioAAC     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(aac)(?:$|[\s._\-\]\)])`)
	reAudioOpus    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(opus)(?:$|[\s._\-\]\)])`)
	reHDRDV        = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(dv|dovi|dolby[\s._\-]?vision)(?:$|[\s._\-\]\)])`)
	reHDR10Plus    = regexp.MustCompile(`(?i)hdr10\+|hdr10plus`)
	reHDR10        = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(hdr10|hdr)(?:$|[\s._\-\]\)])`)
	reSrcRemux     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(remux)(?:$|[\s._\-\]\)])`)
	reSrcBluRay    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(blu-?ray|bdrip|bdremux)(?:$|[\s._\-\]\)])`)
	reSrcWEBDL     = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(web-?dl)(?:$|[\s._\-\]\)])`)
	reSrcWEBRip    = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(webrip)(?:$|[\s._\-\]\)])`)
	reSrcHDTV      = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(hdtv)(?:$|[\s._\-\]\)])`)
)

// ParseMediaInfo extracts resolution, video codec, audio codec, HDR, and source from file/folder names.
func ParseMediaInfo(names ...string) MediaInfo {
	joined := strings.Join(names, " ")
	var info MediaInfo

	switch {
	case reRes2160.MatchString(joined):
		info.Resolution = "2160p"
	case reRes1080.MatchString(joined):
		info.Resolution = "1080p"
	case reRes720.MatchString(joined):
		info.Resolution = "720p"
	case reRes480.MatchString(joined):
		info.Resolution = "480p"
	}

	switch {
	case reCodecHEVC.MatchString(joined):
		info.VideoCodec = "HEVC"
	case reCodecH264.MatchString(joined):
		info.VideoCodec = "H264"
	case reCodecAV1.MatchString(joined):
		info.VideoCodec = "AV1"
	case reCodecVP9.MatchString(joined):
		info.VideoCodec = "VP9"
	}

	hasAtmos := reAudioAtmos.MatchString(joined)
	switch {
	case reAudioTrueHD.MatchString(joined):
		if hasAtmos {
			info.AudioCodec = "TrueHD Atmos"
		} else {
			info.AudioCodec = "TrueHD"
		}
	case reAudioDTSHDMA.MatchString(joined):
		info.AudioCodec = "DTS-HD MA"
	case reAudioDTSX.MatchString(joined):
		info.AudioCodec = "DTS-X"
	case reAudioDTS.MatchString(joined):
		info.AudioCodec = "DTS"
	case reAudioEAC3.MatchString(joined):
		if hasAtmos {
			info.AudioCodec = "EAC3 Atmos"
		} else {
			info.AudioCodec = "EAC3"
		}
	case reAudioAC3.MatchString(joined):
		info.AudioCodec = "AC3"
	case reAudioFLAC.MatchString(joined):
		info.AudioCodec = "FLAC"
	case reAudioAAC.MatchString(joined):
		info.AudioCodec = "AAC"
	case reAudioOpus.MatchString(joined):
		info.AudioCodec = "Opus"
	case hasAtmos:
		info.AudioCodec = "Atmos"
	}

	hasDV := reHDRDV.MatchString(joined)
	hasHDR10Plus := reHDR10Plus.MatchString(joined)
	hasHDR := reHDR10.MatchString(joined)
	switch {
	case hasDV && hasHDR10Plus:
		info.HDR = "DV HDR10+"
	case hasDV && hasHDR:
		info.HDR = "DV HDR"
	case hasDV:
		info.HDR = "DV"
	case hasHDR10Plus:
		info.HDR = "HDR10+"
	case hasHDR:
		info.HDR = "HDR"
	}

	switch {
	case reSrcRemux.MatchString(joined):
		info.Source = "REMUX"
	case reSrcBluRay.MatchString(joined):
		info.Source = "BluRay"
	case reSrcWEBDL.MatchString(joined):
		info.Source = "WEB-DL"
	case reSrcWEBRip.MatchString(joined):
		info.Source = "WEBRip"
	case reSrcHDTV.MatchString(joined):
		info.Source = "HDTV"
	}

	return info
}
