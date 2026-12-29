package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// SpotifyKind membedakan jenis tautan Spotify yang didukung.
type SpotifyKind string

const (
	SpotifyTrack    SpotifyKind = "track"
	SpotifyAlbum    SpotifyKind = "album"
	SpotifyPlaylist SpotifyKind = "playlist"
)

// SpotifyRef adalah hasil parsing tautan atau URI Spotify.
type SpotifyRef struct {
	Kind SpotifyKind
	ID   string
}

// SpotifyItem adalah metadata satu lagu Spotify untuk dicarikan audionya di Lavalink.
type SpotifyItem struct {
	Title  string
	Artist string
}

// SpotifyCollection adalah hasil resolve satu tautan Spotify.
type SpotifyCollection struct {
	Name  string
	Kind  SpotifyKind
	Items []SpotifyItem
}

var (
	// errSpotifyNotFound dipakai saat halaman embed tidak memuat entity yang diminta.
	errSpotifyNotFound = errors.New("lagu, album, atau playlist Spotify tidak ditemukan atau bersifat privat")
	// errSpotifyEmpty dipakai saat album/playlist tidak punya lagu yang bisa dibaca.
	errSpotifyEmpty = errors.New("album atau playlist Spotify kosong atau tidak bisa dibaca")
)

const (
	defaultSpotifyBaseURL = "https://open.spotify.com"
	spotifyUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	spotifyMaxBodyBytes   = 4 << 20
)

var nextDataPattern = regexp.MustCompile(`(?s)<script[^>]*id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

// SpotifyService mengambil metadata Spotify dari halaman embed publik.
// Web API resmi sejak Februari 2026 membatasi isi playlist untuk pemiliknya saja,
// sedangkan halaman embed tetap menyediakan daftar lagu tanpa kredensial.
type SpotifyService struct {
	client  *http.Client
	baseURL string
	ua      string
}

func NewSpotifyService() *SpotifyService {
	return &SpotifyService{
		client:  &http.Client{Timeout: 10 * time.Second},
		baseURL: defaultSpotifyBaseURL,
		ua:      spotifyUserAgent,
	}
}

// ParseSpotifyRef mengenali URL dan URI Spotify untuk track, album, dan playlist.
func ParseSpotifyRef(raw string) (SpotifyRef, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimSpace(strings.Trim(s, "<>"))
	if s == "" {
		return SpotifyRef{}, false
	}

	if strings.HasPrefix(strings.ToLower(s), "spotify:") {
		parts := strings.Split(s, ":")
		for i := 1; i+1 < len(parts); i++ {
			kind := SpotifyKind(strings.ToLower(parts[i]))
			if !validSpotifyKind(kind) {
				continue
			}
			id := strings.TrimSpace(strings.SplitN(parts[i+1], "?", 2)[0])
			if !validSpotifyID(id) {
				return SpotifyRef{}, false
			}
			return SpotifyRef{Kind: kind, ID: id}, true
		}
		return SpotifyRef{}, false
	}

	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return SpotifyRef{}, false
	}
	host := strings.ToLower(u.Hostname())
	if host != "open.spotify.com" && host != "play.spotify.com" {
		return SpotifyRef{}, false
	}

	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(segments); i++ {
		kind := SpotifyKind(strings.ToLower(segments[i]))
		if !validSpotifyKind(kind) {
			continue
		}
		id := segments[i+1]
		if !validSpotifyID(id) {
			return SpotifyRef{}, false
		}
		return SpotifyRef{Kind: kind, ID: id}, true
	}
	return SpotifyRef{}, false
}

// Resolve mengambil metadata dari halaman embed Spotify lalu menormalkannya.
func (s *SpotifyService) Resolve(ctx context.Context, ref SpotifyRef) (*SpotifyCollection, error) {
	endpoint := fmt.Sprintf("%s/embed/%s/%s", strings.TrimRight(s.baseURL, "/"), ref.Kind, ref.ID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal mengambil data Spotify: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Spotify membalas dengan status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, spotifyMaxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca halaman Spotify: %w", err)
	}
	entity, err := parseEmbedEntity(body)
	if err != nil {
		return nil, err
	}

	switch ref.Kind {
	case SpotifyTrack:
		item, ok := spotifyTrackItem(entity)
		if !ok {
			return nil, errSpotifyNotFound
		}
		return &SpotifyCollection{Name: item.Title, Kind: ref.Kind, Items: []SpotifyItem{item}}, nil

	case SpotifyAlbum, SpotifyPlaylist:
		items := make([]SpotifyItem, 0, len(entity.TrackList))
		for _, entry := range entity.TrackList {
			// Episode podcast dan lagu lokal tidak bisa dicarikan padanan audionya.
			if entry.URI != "" && !strings.HasPrefix(entry.URI, "spotify:track:") {
				continue
			}
			title := cleanSpotifyText(entry.Title)
			if title == "" {
				continue
			}
			items = append(items, SpotifyItem{
				Title:  title,
				Artist: cleanSpotifyText(entry.Subtitle),
			})
		}
		if len(items) == 0 {
			return nil, errSpotifyEmpty
		}
		name := cleanSpotifyText(entity.Name)
		if name == "" {
			name = cleanSpotifyText(entity.Title)
		}
		return &SpotifyCollection{Name: name, Kind: ref.Kind, Items: items}, nil

	default:
		return nil, fmt.Errorf("jenis tautan Spotify %q tidak didukung", ref.Kind)
	}
}

func validSpotifyKind(kind SpotifyKind) bool {
	switch kind {
	case SpotifyTrack, SpotifyAlbum, SpotifyPlaylist:
		return true
	default:
		return false
	}
}

func validSpotifyID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// cleanSpotifyText merapikan spasi dan karakter non-breaking space dari halaman embed.
func cleanSpotifyText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.Join(strings.Fields(s), " ")
}

type embedPage struct {
	Props struct {
		PageProps struct {
			State struct {
				Data struct {
					Entity embedEntity `json:"entity"`
				} `json:"data"`
			} `json:"state"`
		} `json:"pageProps"`
	} `json:"props"`
}

type embedEntity struct {
	Type      string       `json:"type"`
	Name      string       `json:"name"`
	Title     string       `json:"title"`
	URI       string       `json:"uri"`
	Subtitle  string       `json:"subtitle"`
	Artists   []embedName  `json:"artists"`
	TrackList []embedTrack `json:"trackList"`
}

type embedName struct {
	Name string `json:"name"`
}

type embedTrack struct {
	URI      string `json:"uri"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
}

func parseEmbedEntity(body []byte) (embedEntity, error) {
	match := nextDataPattern.FindSubmatch(body)
	if len(match) < 2 {
		return embedEntity{}, fmt.Errorf("data halaman Spotify tidak ditemukan")
	}
	var page embedPage
	if err := json.Unmarshal(match[1], &page); err != nil {
		return embedEntity{}, fmt.Errorf("format data halaman Spotify tidak dikenali: %w", err)
	}
	return page.Props.PageProps.State.Data.Entity, nil
}

func spotifyTrackItem(entity embedEntity) (SpotifyItem, bool) {
	title := cleanSpotifyText(entity.Name)
	if title == "" {
		title = cleanSpotifyText(entity.Title)
	}
	if title == "" {
		return SpotifyItem{}, false
	}

	artists := make([]string, 0, len(entity.Artists))
	for _, artist := range entity.Artists {
		if name := cleanSpotifyText(artist.Name); name != "" {
			artists = append(artists, name)
		}
	}
	artist := strings.Join(artists, " ")
	if artist == "" {
		artist = cleanSpotifyText(entity.Subtitle)
	}
	return SpotifyItem{Title: title, Artist: artist}, true
}
