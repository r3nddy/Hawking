package music

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSpotifyRef(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   SpotifyRef
		wantOK bool
	}{
		{"url track", "https://open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT?si=abc", SpotifyRef{SpotifyTrack, "4cOdK2wGLETKBW3PvgPWqT"}, true},
		{"url intl", "https://open.spotify.com/intl-id/album/1DFixLWuPkv3KT3TnV35m3", SpotifyRef{SpotifyAlbum, "1DFixLWuPkv3KT3TnV35m3"}, true},
		{"url embed", "https://open.spotify.com/embed/playlist/37i9dQZF1DXcBWIGoYBM5M", SpotifyRef{SpotifyPlaylist, "37i9dQZF1DXcBWIGoYBM5M"}, true},
		{"url user playlist", "https://open.spotify.com/user/budi/playlist/37i9dQZF1DXcBWIGoYBM5M", SpotifyRef{SpotifyPlaylist, "37i9dQZF1DXcBWIGoYBM5M"}, true},
		{"uri track", "spotify:track:4cOdK2wGLETKBW3PvgPWqT", SpotifyRef{SpotifyTrack, "4cOdK2wGLETKBW3PvgPWqT"}, true},
		{"uri playlist user", "spotify:user:budi:playlist:37i9dQZF1DXcBWIGoYBM5M", SpotifyRef{SpotifyPlaylist, "37i9dQZF1DXcBWIGoYBM5M"}, true},
		{"sudut discord", "<https://open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT>", SpotifyRef{SpotifyTrack, "4cOdK2wGLETKBW3PvgPWqT"}, true},
		{"tanpa skema", "open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT", SpotifyRef{SpotifyTrack, "4cOdK2wGLETKBW3PvgPWqT"}, true},
		{"bukan spotify", "https://youtu.be/dQw4w9WgXcQ", SpotifyRef{}, false},
		{"jenis tidak didukung", "https://open.spotify.com/artist/0gxyHStUsqpMadRV0Di1Qt", SpotifyRef{}, false},
		{"id kosong", "https://open.spotify.com/track/", SpotifyRef{}, false},
		{"kata kunci", "never gonna give you up", SpotifyRef{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseSpotifyRef(tt.input)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("ParseSpotifyRef(%q) = %+v, %v; mau %+v, %v", tt.input, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func embedHTML(payload string) string {
	return fmt.Sprintf(`<!DOCTYPE html><html><head><script id="__NEXT_DATA__" type="application/json">%s</script></head><body></body></html>`, payload)
}

func TestSpotifyResolveTrack(t *testing.T) {
	payload := `{"props":{"pageProps":{"state":{"data":{"entity":{
		"type":"track","name":"Never Gonna Give You Up","title":"Never Gonna Give You Up",
		"uri":"spotify:track:4cOdK2wGLETKBW3PvgPWqT",
		"artists":[{"name":"Rick Astley"}]
	}}}}}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embed/track/4cOdK2wGLETKBW3PvgPWqT" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, embedHTML(payload))
	}))
	defer srv.Close()

	svc := NewSpotifyService()
	svc.baseURL = srv.URL
	svc.client = srv.Client()

	got, err := svc.Resolve(context.Background(), SpotifyRef{Kind: SpotifyTrack, ID: "4cOdK2wGLETKBW3PvgPWqT"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Never Gonna Give You Up" || len(got.Items) != 1 {
		t.Fatalf("hasil salah: %+v", got)
	}
	if got.Items[0].Title != "Never Gonna Give You Up" || got.Items[0].Artist != "Rick Astley" {
		t.Fatalf("item salah: %+v", got.Items[0])
	}
}

func TestSpotifyResolvePlaylist(t *testing.T) {
	payload := `{"props":{"pageProps":{"state":{"data":{"entity":{
		"type":"playlist","name":"Today's Top Hits","uri":"spotify:playlist:37i9dQZF1DXcBWIGoYBM5M",
		"trackList":[
			{"uri":"spotify:track:a","title":"Lagu Satu","subtitle":"Artis A,\u00a0Artis B","entityType":"track"},
			{"uri":"spotify:local:x:y:0","title":"File Lokal","subtitle":"X","entityType":"track"},
			{"uri":"spotify:episode:abc","title":"Podcast","subtitle":"Orang","entityType":"episode"},
			{"uri":"spotify:track:b","title":"  Lagu   Dua ","subtitle":"Artis C","entityType":"track"}
		]
	}}}}}}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, embedHTML(payload))
	}))
	defer srv.Close()

	svc := NewSpotifyService()
	svc.baseURL = srv.URL
	svc.client = srv.Client()

	got, err := svc.Resolve(context.Background(), SpotifyRef{Kind: SpotifyPlaylist, ID: "37i9dQZF1DXcBWIGoYBM5M"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Today's Top Hits" || len(got.Items) != 2 {
		t.Fatalf("hasil salah: %+v", got)
	}
	if got.Items[0].Title != "Lagu Satu" || got.Items[0].Artist != "Artis A, Artis B" {
		t.Fatalf("item pertama salah: %+v", got.Items[0])
	}
	if got.Items[1].Title != "Lagu Dua" || got.Items[1].Artist != "Artis C" {
		t.Fatalf("item kedua salah: %+v", got.Items[1])
	}
}

func TestSpotifyResolveErrors(t *testing.T) {
	emptyEntity := `{"props":{"pageProps":{"state":{"data":{"entity":{}}}}}}`
	tests := []struct {
		name    string
		body    string
		status  int
		ref     SpotifyRef
		wantErr error
	}{
		{"track tidak ada", embedHTML(emptyEntity), http.StatusOK, SpotifyRef{SpotifyTrack, "abc"}, errSpotifyNotFound},
		{"playlist kosong", embedHTML(emptyEntity), http.StatusOK, SpotifyRef{SpotifyPlaylist, "abc"}, errSpotifyEmpty},
		{"tanpa next data", "<html><body>bukan spotify</body></html>", http.StatusOK, SpotifyRef{SpotifyTrack, "abc"}, nil},
		{"status error", "oops", http.StatusInternalServerError, SpotifyRef{SpotifyTrack, "abc"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer srv.Close()

			svc := NewSpotifyService()
			svc.baseURL = srv.URL
			svc.client = srv.Client()

			_, err := svc.Resolve(context.Background(), tt.ref)
			if err == nil {
				t.Fatal("harus error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v; mau %v", err, tt.wantErr)
			}
		})
	}
}
