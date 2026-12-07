package nfo

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"neatmedia/internal/tmdb"
)

type uniqueID struct {
	Type    string `xml:"type,attr"`
	Default bool   `xml:"default,attr,omitempty"`
	Value   string `xml:",chardata"`
}

type ratingEntry struct {
	Name    string  `xml:"name,attr"`
	Max     int     `xml:"max,attr"`
	Default bool    `xml:"default,attr,omitempty"`
	Value   float64 `xml:"value"`
	Votes   int     `xml:"votes,omitempty"`
}

type ratings struct {
	Items []ratingEntry `xml:"rating"`
}

type actorXML struct {
	Name  string `xml:"name"`
	Role  string `xml:"role,omitempty"`
	Order int    `xml:"order"`
	Thumb string `xml:"thumb,omitempty"`
}

type movieNFO struct {
	XMLName       xml.Name   `xml:"movie"`
	Title         string     `xml:"title"`
	OriginalTitle string     `xml:"originaltitle,omitempty"`
	Tagline       string     `xml:"tagline,omitempty"`
	Plot          string     `xml:"plot,omitempty"`
	Outline       string     `xml:"outline,omitempty"`
	Runtime       int        `xml:"runtime,omitempty"`
	MPAA          string     `xml:"mpaa,omitempty"`
	UniqueIDs     []uniqueID `xml:"uniqueid"`
	TMDBID        int        `xml:"tmdbid,omitempty"`
	IMDbID        string     `xml:"imdbid,omitempty"`
	Year          int        `xml:"year,omitempty"`
	Premiered     string     `xml:"premiered,omitempty"`
	Ratings       *ratings   `xml:"ratings,omitempty"`
	Genres        []string   `xml:"genre,omitempty"`
	Countries     []string   `xml:"country,omitempty"`
	Studios       []string   `xml:"studio,omitempty"`
	Directors     []string   `xml:"director,omitempty"`
	Credits       []string   `xml:"credits,omitempty"`
	Actors        []actorXML `xml:"actor,omitempty"`
}

type tvshowNFO struct {
	XMLName       xml.Name   `xml:"tvshow"`
	Title         string     `xml:"title"`
	OriginalTitle string     `xml:"originaltitle,omitempty"`
	Tagline       string     `xml:"tagline,omitempty"`
	Plot          string     `xml:"plot,omitempty"`
	UniqueIDs     []uniqueID `xml:"uniqueid"`
	TMDBID        int        `xml:"tmdbid,omitempty"`
	IMDbID        string     `xml:"imdbid,omitempty"`
	Year          int        `xml:"year,omitempty"`
	Premiered     string     `xml:"premiered,omitempty"`
	Status        string     `xml:"status,omitempty"`
	Season        int        `xml:"season,omitempty"`
	Episode       int        `xml:"episode,omitempty"`
	Ratings       *ratings   `xml:"ratings,omitempty"`
	Genres        []string   `xml:"genre,omitempty"`
	Countries     []string   `xml:"country,omitempty"`
	Studios       []string   `xml:"studio,omitempty"`
	Directors     []string   `xml:"director,omitempty"`
	Credits       []string   `xml:"credits,omitempty"`
	Actors        []actorXML `xml:"actor,omitempty"`
}

type episodeNFO struct {
	XMLName   xml.Name   `xml:"episodedetails"`
	Title     string     `xml:"title"`
	ShowTitle string     `xml:"showtitle,omitempty"`
	Season    int        `xml:"season"`
	Episode   int        `xml:"episode"`
	Plot      string     `xml:"plot,omitempty"`
	Aired     string     `xml:"aired,omitempty"`
	Runtime   int        `xml:"runtime,omitempty"`
	UniqueIDs []uniqueID `xml:"uniqueid,omitempty"`
	Ratings   *ratings   `xml:"ratings,omitempty"`
}

func WriteMovieNFO(destPath string, m *tmdb.MovieDetail, imageBase string) error {
	doc := movieNFO{
		Title:         m.Title,
		OriginalTitle: m.OriginalTitle,
		Tagline:       m.Tagline,
		Plot:          m.Overview,
		Outline:       m.Overview,
		Runtime:       m.Runtime,
		MPAA:          m.Certification,
		TMDBID:        m.ID,
		IMDbID:        m.IMDbID,
		Year:          m.Year,
		Premiered:     m.ReleaseDate,
		Genres:        m.Genres,
		Countries:     m.Countries,
		Studios:       m.Studios,
		Directors:     m.Directors,
		Credits:       m.Writers,
	}
	if m.ID > 0 {
		doc.UniqueIDs = append(doc.UniqueIDs, uniqueID{Type: "tmdb", Default: true, Value: strconv.Itoa(m.ID)})
	}
	if m.IMDbID != "" {
		doc.UniqueIDs = append(doc.UniqueIDs, uniqueID{Type: "imdb", Value: m.IMDbID})
	}
	if m.Rating > 0 {
		doc.Ratings = &ratings{Items: []ratingEntry{{Name: "themoviedb", Max: 10, Default: true, Value: m.Rating, Votes: m.VoteCount}}}
	}
	for _, a := range m.Cast {
		thumb := ""
		if a.ProfilePath != "" && imageBase != "" {
			thumb = fmt.Sprintf("%s/w185%s", imageBase, a.ProfilePath)
		}
		doc.Actors = append(doc.Actors, actorXML{
			Name:  a.Name,
			Role:  a.Role,
			Order: a.Order,
			Thumb: thumb,
		})
	}
	return writeXMLFile(destPath, doc)
}

func WriteTVShowNFO(destPath string, tv *tmdb.TVDetail, imageBase string) error {
	doc := tvshowNFO{
		Title:         tv.Title,
		OriginalTitle: tv.OriginalTitle,
		Tagline:       tv.Tagline,
		Plot:          tv.Overview,
		TMDBID:        tv.ID,
		IMDbID:        tv.IMDbID,
		Year:          tv.Year,
		Premiered:     tv.FirstAirDate,
		Status:        tv.Status,
		Season:        tv.NumberOfSeasons,
		Episode:       tv.NumberOfEpisodes,
		Genres:        tv.Genres,
		Countries:     tv.Countries,
		Studios:       tv.Networks,
		Credits:       tv.Creators,
	}
	if tv.ID > 0 {
		doc.UniqueIDs = append(doc.UniqueIDs, uniqueID{Type: "tmdb", Default: true, Value: strconv.Itoa(tv.ID)})
	}
	if tv.IMDbID != "" {
		doc.UniqueIDs = append(doc.UniqueIDs, uniqueID{Type: "imdb", Value: tv.IMDbID})
	}
	if tv.Rating > 0 {
		doc.Ratings = &ratings{Items: []ratingEntry{{Name: "themoviedb", Max: 10, Default: true, Value: tv.Rating, Votes: tv.VoteCount}}}
	}
	for _, a := range tv.Cast {
		thumb := ""
		if a.ProfilePath != "" && imageBase != "" {
			thumb = fmt.Sprintf("%s/w185%s", imageBase, a.ProfilePath)
		}
		doc.Actors = append(doc.Actors, actorXML{
			Name:  a.Name,
			Role:  a.Role,
			Order: a.Order,
			Thumb: thumb,
		})
	}
	return writeXMLFile(destPath, doc)
}

func WriteEpisodeNFO(destPath string, showTitle string, ep *tmdb.EpisodeDetail) error {
	doc := episodeNFO{
		Title:     ep.Name,
		ShowTitle: showTitle,
		Season:    ep.SeasonNumber,
		Episode:   ep.EpisodeNumber,
		Plot:      ep.Overview,
		Aired:     ep.AirDate,
		Runtime:   ep.Runtime,
	}
	if ep.ID > 0 {
		doc.UniqueIDs = append(doc.UniqueIDs, uniqueID{Type: "tmdb", Default: true, Value: strconv.Itoa(ep.ID)})
	}
	if ep.Rating > 0 {
		doc.Ratings = &ratings{Items: []ratingEntry{{Name: "themoviedb", Max: 10, Default: true, Value: ep.Rating, Votes: ep.VoteCount}}}
	}
	return writeXMLFile(destPath, doc)
}

func writeXMLFile(destPath string, doc any) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	data, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	content := append([]byte(xml.Header), data...)
	content = append(content, '\n')
	return os.WriteFile(destPath, content, 0o644)
}

func ReadMovieNFO(path string) (*tmdb.MovieDetail, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc movieNFO
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	m := &tmdb.MovieDetail{
		ID:            doc.TMDBID,
		IMDbID:        strings.TrimSpace(doc.IMDbID),
		Title:         strings.TrimSpace(doc.Title),
		OriginalTitle: strings.TrimSpace(doc.OriginalTitle),
		Tagline:       strings.TrimSpace(doc.Tagline),
		Overview:      strings.TrimSpace(firstNonEmpty(doc.Plot, doc.Outline)),
		ReleaseDate:   strings.TrimSpace(doc.Premiered),
		Year:          doc.Year,
		Runtime:       doc.Runtime,
		Certification: strings.TrimSpace(doc.MPAA),
		Genres:        doc.Genres,
		Countries:     doc.Countries,
		Studios:       doc.Studios,
		Directors:     doc.Directors,
		Writers:       doc.Credits,
	}
	for _, uid := range doc.UniqueIDs {
		switch strings.ToLower(uid.Type) {
		case "tmdb":
			if m.ID == 0 {
				m.ID, _ = strconv.Atoi(strings.TrimSpace(uid.Value))
			}
		case "imdb":
			if m.IMDbID == "" {
				m.IMDbID = strings.TrimSpace(uid.Value)
			}
		}
	}
	if m.Year == 0 && len(m.ReleaseDate) >= 4 {
		m.Year, _ = strconv.Atoi(m.ReleaseDate[:4])
	}
	if doc.Ratings != nil && len(doc.Ratings.Items) > 0 {
		m.Rating = doc.Ratings.Items[0].Value
		m.VoteCount = doc.Ratings.Items[0].Votes
	}
	for _, a := range doc.Actors {
		m.Cast = append(m.Cast, tmdb.Actor{
			Name:        strings.TrimSpace(a.Name),
			Role:        strings.TrimSpace(a.Role),
			Order:       a.Order,
			ProfilePath: extractProfilePath(a.Thumb),
		})
	}
	return m, nil
}

func ReadTVShowNFO(path string) (*tmdb.TVDetail, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc tvshowNFO
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	tv := &tmdb.TVDetail{
		ID:               doc.TMDBID,
		IMDbID:           strings.TrimSpace(doc.IMDbID),
		Title:            strings.TrimSpace(doc.Title),
		OriginalTitle:    strings.TrimSpace(doc.OriginalTitle),
		Tagline:          strings.TrimSpace(doc.Tagline),
		Overview:         strings.TrimSpace(doc.Plot),
		FirstAirDate:     strings.TrimSpace(doc.Premiered),
		Year:             doc.Year,
		Status:           strings.TrimSpace(doc.Status),
		NumberOfSeasons:  doc.Season,
		NumberOfEpisodes: doc.Episode,
		Genres:           doc.Genres,
		Countries:        doc.Countries,
		Networks:         doc.Studios,
		Creators:         mergeUniqueStrings(doc.Credits, doc.Directors),
	}
	for _, uid := range doc.UniqueIDs {
		switch strings.ToLower(uid.Type) {
		case "tmdb":
			if tv.ID == 0 {
				tv.ID, _ = strconv.Atoi(strings.TrimSpace(uid.Value))
			}
		case "imdb":
			if tv.IMDbID == "" {
				tv.IMDbID = strings.TrimSpace(uid.Value)
			}
		}
	}
	if tv.Year == 0 && len(tv.FirstAirDate) >= 4 {
		tv.Year, _ = strconv.Atoi(tv.FirstAirDate[:4])
	}
	if doc.Ratings != nil && len(doc.Ratings.Items) > 0 {
		tv.Rating = doc.Ratings.Items[0].Value
		tv.VoteCount = doc.Ratings.Items[0].Votes
	}
	for _, a := range doc.Actors {
		tv.Cast = append(tv.Cast, tmdb.Actor{
			Name:        strings.TrimSpace(a.Name),
			Role:        strings.TrimSpace(a.Role),
			Order:       a.Order,
			ProfilePath: extractProfilePath(a.Thumb),
		})
	}
	return tv, nil
}

func ReadEpisodeNFO(path string) (*tmdb.EpisodeDetail, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc episodeNFO
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	ep := &tmdb.EpisodeDetail{
		SeasonNumber:  doc.Season,
		EpisodeNumber: doc.Episode,
		Name:          strings.TrimSpace(doc.Title),
		Overview:      strings.TrimSpace(doc.Plot),
		AirDate:       strings.TrimSpace(doc.Aired),
		Runtime:       doc.Runtime,
	}
	for _, uid := range doc.UniqueIDs {
		if strings.ToLower(uid.Type) == "tmdb" {
			ep.ID, _ = strconv.Atoi(strings.TrimSpace(uid.Value))
		}
	}
	if doc.Ratings != nil && len(doc.Ratings.Items) > 0 {
		ep.Rating = doc.Ratings.Items[0].Value
		ep.VoteCount = doc.Ratings.Items[0].Votes
	}
	return ep, nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func extractProfilePath(thumb string) string {
	thumb = strings.TrimSpace(thumb)
	if thumb == "" {
		return ""
	}
	if idx := strings.Index(thumb, "/t/p/"); idx >= 0 {
		rest := thumb[idx+len("/t/p/"):]
		if slash := strings.Index(rest, "/"); slash >= 0 {
			return rest[slash:]
		}
	}
	return thumb
}

func mergeUniqueStrings(lists ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range lists {
		for _, s := range list {
			s = strings.TrimSpace(s)
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}
