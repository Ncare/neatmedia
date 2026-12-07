package nfo

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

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
	Ratings       *ratings   `xml:"ratings,omitempty"`
	Genres        []string   `xml:"genre,omitempty"`
	Countries     []string   `xml:"country,omitempty"`
	Studios       []string   `xml:"studio,omitempty"`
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
		Genres:        tv.Genres,
		Countries:     tv.Countries,
		Studios:       tv.Networks,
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
