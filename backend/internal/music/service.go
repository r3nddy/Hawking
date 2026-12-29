package music

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgolink/v3/disgolink"
	"github.com/disgoorg/disgolink/v3/lavalink"
	"github.com/disgoorg/snowflake/v2"
)

const (
	// maxSpotifyTracks membatasi jumlah lagu per tautan Spotify agar satu perintah tidak terlalu lama.
	maxSpotifyTracks = 100
	// spotifySearchWorkers membatasi pencarian paralel ke Lavalink agar node tidak kewalahan.
	spotifySearchWorkers = 4
	// playbackStartTimeout adalah batas waktu menunggu konfirmasi TrackStart dari Lavalink.
	playbackStartTimeout = 15 * time.Second
	// voiceReadyTimeout adalah batas waktu menunggu koneksi voice Lavalink siap.
	voiceReadyTimeout = 20 * time.Second
)

// NodeConfig adalah konfigurasi koneksi ke node Lavalink.
type NodeConfig struct {
	Host     string
	Port     string
	Password string
	Secure   bool
}

// Service mengelola antrian, pemutaran, dan koneksi voice Lavalink per guild.
type Service struct {
	client  disgolink.Client
	node    disgolink.NodeConfig
	spotify *SpotifyService

	// mu melindungi queues.
	mu     sync.Mutex
	queues map[string][]lavalink.Track

	// locks menserialkan operasi play/skip/stop per guild tanpa menghambat guild lain.
	locksMu sync.Mutex
	locks   map[string]*sync.Mutex

	// waitMu melindungi waiters yang menunggu TrackStart.
	waitMu  sync.Mutex
	waiters map[string]chan error

	// voiceMu melindungi gates; gate memastikan event voice state dan voice server sudah diterima.
	voiceMu sync.Mutex
	gates   map[string]*voiceGate
}

// PlayResult merangkum hasil perintah /play.
type PlayResult struct {
	Started bool           // true jika lagu pertama langsung diputar
	Added   int            // jumlah lagu yang diputar/diantrikan
	Track   lavalink.Track // lagu pertama
}

func NewService(botUserID string, node NodeConfig, spotify *SpotifyService) (*Service, error) {
	botID, err := snowflake.Parse(botUserID)
	if err != nil {
		return nil, fmt.Errorf("ID user bot tidak valid: %w", err)
	}
	if strings.TrimSpace(node.Host) == "" {
		return nil, fmt.Errorf("host Lavalink wajib diisi")
	}
	if spotify == nil {
		spotify = NewSpotifyService()
	}

	s := &Service{
		node: disgolink.NodeConfig{
			Name:     "default",
			Address:  net.JoinHostPort(node.Host, node.Port),
			Password: node.Password,
			Secure:   node.Secure,
		},
		spotify: spotify,
		queues:  make(map[string][]lavalink.Track),
		locks:   make(map[string]*sync.Mutex),
		waiters: make(map[string]chan error),
		gates:   make(map[string]*voiceGate),
	}

	s.client = disgolink.New(botID,
		disgolink.WithListenerFunc(s.onTrackStart),
		disgolink.WithListenerFunc(s.onTrackEnd),
		disgolink.WithListenerFunc(s.onTrackException),
		disgolink.WithListenerFunc(s.onWebSocketClosed),
	)
	return s, nil
}

// Connect membuka koneksi ke node Lavalink. AddNode bawaan disgolink terus mencoba ulang
// sampai ctx dibatalkan, jadi fungsi ini panggil di goroutine saat startup.
func (s *Service) Connect(ctx context.Context) error {
	node, err := s.client.AddNode(ctx, s.node)
	if err != nil {
		return fmt.Errorf("gagal terhubung ke Lavalink: %w", err)
	}

	info, err := node.Info(ctx)
	if err != nil {
		s.client.RemoveNode(s.node.Name)
		return fmt.Errorf("gagal membaca info Lavalink: %w", err)
	}
	if info.Version.Major < 4 || (info.Version.Major == 4 && info.Version.Minor < 2) {
		s.client.RemoveNode(s.node.Name)
		return fmt.Errorf("Lavalink %s tidak didukung; butuh versi 4.2.0+ agar audio DAVE berjalan", versionLabel(info.Version))
	}

	slog.Info("terhubung ke node Lavalink",
		"alamat", s.node.Address,
		"versi", versionLabel(info.Version),
	)
	return nil
}

func (s *Service) Close() {
	if s.client != nil {
		s.client.Close()
	}
}

func versionLabel(v lavalink.Version) string {
	if v.Semver != "" {
		return v.Semver
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Play menyelesaikan query lalu memutar lagu pertama atau menambahkannya ke antrian.
// channelID adalah voice channel tempat bot seharusnya terhubung.
func (s *Service) Play(ctx context.Context, guildID, channelID, rawQuery string) (*PlayResult, error) {
	if strings.TrimSpace(channelID) == "" {
		return nil, fmt.Errorf("voice channel tidak valid")
	}
	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild ID tidak valid: %w", err)
	}

	// Kunci per guild menjaga urutan antrian saat ada beberapa /play bersamaan.
	lock := s.guildLock(guildID)
	lock.Lock()
	defer lock.Unlock()

	tracks, err := s.resolve(ctx, rawQuery)
	if err != nil {
		return nil, err
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("tidak ada lagu yang bisa diputar")
	}

	player := s.client.ExistingPlayer(sfGuildID)
	if player != nil && (player.Track() != nil || s.queueLen(guildID) > 0) {
		s.enqueue(guildID, tracks...)
		return &PlayResult{Started: false, Added: len(tracks), Track: tracks[0]}, nil
	}

	if err := s.waitForVoice(ctx, guildID, sfGuildID, channelID); err != nil {
		return nil, err
	}

	waitPlayback, cleanup := s.registerPlayWait(guildID)
	defer cleanup()

	if err := s.playTrack(ctx, sfGuildID, tracks[0]); err != nil {
		return nil, err
	}
	if err := waitPlayback(ctx); err != nil {
		return nil, err
	}

	if len(tracks) > 1 {
		s.enqueue(guildID, tracks[1:]...)
	}
	return &PlayResult{Started: true, Added: len(tracks), Track: tracks[0]}, nil
}

func (s *Service) Pause(ctx context.Context, guildID string) error {
	player, err := s.player(guildID)
	if err != nil {
		return err
	}
	if player.Track() == nil {
		return fmt.Errorf("tidak ada lagu yang sedang diputar")
	}
	if player.Paused() {
		return nil
	}
	return player.Update(ctx, lavalink.WithPaused(true))
}

func (s *Service) Resume(ctx context.Context, guildID string) error {
	player, err := s.player(guildID)
	if err != nil {
		return err
	}
	if player.Track() == nil {
		return fmt.Errorf("tidak ada lagu yang sedang diputar")
	}
	if !player.Paused() {
		return nil
	}
	return player.Update(ctx, lavalink.WithPaused(false))
}

// Skip memutar lagu berikutnya dari antrian; mengembalikan nil jika antrian habis.
func (s *Service) Skip(ctx context.Context, guildID string) (*lavalink.Track, error) {
	lock := s.guildLock(guildID)
	lock.Lock()
	defer lock.Unlock()

	player, err := s.player(guildID)
	if err != nil {
		return nil, err
	}
	if player.Track() == nil {
		return nil, fmt.Errorf("tidak ada lagu yang sedang diputar")
	}

	next, ok := s.dequeue(guildID)
	if !ok {
		if err := player.Update(ctx, lavalink.WithNullTrack()); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if err := s.playTrack(ctx, player.GuildID(), next); err != nil {
		return nil, err
	}
	return &next, nil
}

func (s *Service) Stop(ctx context.Context, guildID string) error {
	lock := s.guildLock(guildID)
	lock.Lock()
	defer lock.Unlock()

	s.clearQueue(guildID)

	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return fmt.Errorf("guild ID tidak valid: %w", err)
	}
	player := s.client.ExistingPlayer(sfGuildID)
	if player == nil || player.Track() == nil {
		return nil
	}
	return player.Update(ctx, lavalink.WithNullTrack())
}

func (s *Service) GetQueue(guildID string) []lavalink.Track {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]lavalink.Track(nil), s.queues[guildID]...)
}

func (s *Service) GetNowPlaying(guildID string) (*lavalink.Track, bool, lavalink.Duration) {
	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, false, 0
	}
	player := s.client.ExistingPlayer(sfGuildID)
	if player == nil || player.Track() == nil {
		return nil, false, 0
	}
	return player.Track(), player.Paused(), player.Position()
}

// ResetVoiceGate dipanggil sebelum bot bergabung/moving voice channel.
func (s *Service) ResetVoiceGate(guildID string) {
	s.voiceMu.Lock()
	defer s.voiceMu.Unlock()
	s.gates[guildID] = newVoiceGate()
}

// VoiceStateUpdate meneruskan event voice state bot ke Lavalink.
func (s *Service) VoiceStateUpdate(guildID, channelID, sessionID string) {
	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return
	}

	if channelID == "" {
		// Keluar dari voice channel: minta disgolink menghapus player yang ada.
		if s.client.ExistingPlayer(sfGuildID) != nil {
			s.client.OnVoiceStateUpdate(context.Background(), sfGuildID, nil, "")
		}
		return
	}

	sfChannelID, err := snowflake.Parse(channelID)
	if err != nil {
		return
	}
	s.NotifyVoiceState(guildID)
	s.client.OnVoiceStateUpdate(context.Background(), sfGuildID, &sfChannelID, sessionID)
}

// VoiceServerUpdate meneruskan token/endpoint voice server bot ke Lavalink.
func (s *Service) VoiceServerUpdate(guildID, token, endpoint string) {
	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return
	}
	s.NotifyVoiceServer(guildID)
	s.client.OnVoiceServerUpdate(context.Background(), sfGuildID, token, endpoint)
}

// NotifyVoiceState menandai event voice state sudah diterima.
func (s *Service) NotifyVoiceState(guildID string) {
	s.getVoiceGate(guildID).markState()
}

// NotifyVoiceServer menandai event voice server sudah diterima.
func (s *Service) NotifyVoiceServer(guildID string) {
	s.getVoiceGate(guildID).markServer()
}

func (s *Service) resolve(ctx context.Context, rawQuery string) ([]lavalink.Track, error) {
	query := strings.TrimSpace(rawQuery)
	if query == "" {
		return nil, fmt.Errorf("kata kunci atau URL tidak boleh kosong")
	}

	if ref, ok := ParseSpotifyRef(query); ok {
		collection, err := s.spotify.Resolve(ctx, ref)
		if err != nil {
			return nil, err
		}
		return s.resolveSpotifyCollection(ctx, collection)
	}

	track, err := s.loadFirst(ctx, identifierFor(query))
	if err != nil {
		return nil, err
	}
	return []lavalink.Track{track}, nil
}

func (s *Service) resolveSpotifyCollection(ctx context.Context, collection *SpotifyCollection) ([]lavalink.Track, error) {
	items := collection.Items
	if len(items) > maxSpotifyTracks {
		slog.Info("tautan Spotify dipotong sesuai batas maksimal",
			"nama", collection.Name,
			"jenis", collection.Kind,
			"total", len(items),
			"maksimal", maxSpotifyTracks,
		)
		items = items[:maxSpotifyTracks]
	}

	results := make([]*lavalink.Track, len(items))
	var (
		resultMu sync.Mutex
		firstErr error
	)

	workers := spotifySearchWorkers
	if len(items) < workers {
		workers = len(items)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				track, err := s.resolveSpotifyItem(ctx, items[idx])
				resultMu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
					}
					slog.Warn("gagal mencari audio untuk lagu Spotify",
						"judul", items[idx].Title,
						"artis", items[idx].Artist,
						"error", err,
					)
				} else {
					t := track
					results[idx] = &t
				}
				resultMu.Unlock()
			}
		}()
	}
	for idx := range items {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	tracks := make([]lavalink.Track, 0, len(items))
	for _, track := range results {
		if track != nil {
			tracks = append(tracks, *track)
		}
	}
	if len(tracks) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, fmt.Errorf("tidak ada lagu Spotify yang bisa diputar")
	}
	if skipped := len(items) - len(tracks); skipped > 0 {
		slog.Warn("sebagian lagu Spotify dilewati karena tidak ditemukan", "jumlah", skipped)
	}
	return tracks, nil
}

func (s *Service) resolveSpotifyItem(ctx context.Context, item SpotifyItem) (lavalink.Track, error) {
	search := strings.TrimSpace(item.Title + " " + item.Artist)
	if search == "" {
		return lavalink.Track{}, fmt.Errorf("metadata lagu Spotify kosong")
	}

	track, ytErr := s.loadFirst(ctx, "ytsearch:"+search)
	if ytErr == nil {
		return track, nil
	}
	if ctx.Err() != nil {
		return lavalink.Track{}, ctx.Err()
	}

	// Fallback ke SoundCloud bila YouTube tidak menemukan/mengembalikan hasil.
	track, scErr := s.loadFirst(ctx, "scsearch:"+search)
	if scErr == nil {
		return track, nil
	}
	return lavalink.Track{}, fmt.Errorf("gagal mencari %q (YouTube: %v; SoundCloud: %v)", search, ytErr, scErr)
}

func (s *Service) loadFirst(ctx context.Context, identifier string) (lavalink.Track, error) {
	node := s.client.BestNode()
	if node == nil {
		return lavalink.Track{}, fmt.Errorf("node Lavalink belum terhubung")
	}

	result, err := node.LoadTracks(ctx, identifier)
	if err != nil {
		return lavalink.Track{}, fmt.Errorf("gagal memuat %q: %w", identifier, err)
	}

	switch data := result.Data.(type) {
	case lavalink.Track:
		return data, nil
	case lavalink.Playlist:
		if len(data.Tracks) > 0 {
			return data.Tracks[0], nil
		}
	case lavalink.Search:
		if len(data) > 0 {
			return data[0], nil
		}
	case lavalink.Exception:
		return lavalink.Track{}, fmt.Errorf("Lavalink gagal memuat %q: %s", identifier, data.Message)
	case lavalink.Empty:
	}
	return lavalink.Track{}, fmt.Errorf("lagu tidak ditemukan untuk: %s", identifier)
}

func identifierFor(query string) string {
	lower := strings.ToLower(query)
	if strings.HasPrefix(lower, "ytsearch:") || strings.HasPrefix(lower, "scsearch:") {
		return query
	}
	if isDirectAudioURL(query) {
		return query
	}
	return "ytsearch:" + query
}

func isDirectAudioURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{"youtube.com", "youtu.be", "soundcloud.com", "bandcamp.com", "twitch.tv", "vimeo.com", "nicovideo.jp"} {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

func (s *Service) waitForVoice(ctx context.Context, guildID string, sfGuildID snowflake.ID, channelID string) error {
	if voiceReady(s.client.ExistingPlayer(sfGuildID), channelID) {
		return nil
	}

	gate := s.getVoiceGate(guildID)
	deadline := time.NewTimer(voiceReadyTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	voiceEventsReady := false
	ready := gate.ready
	for {
		select {
		case <-ready:
			voiceEventsReady = true
			ready = nil
			slog.Debug("event voice Discord diterima", "guild", guildID)
		case <-deadline.C:
			if voiceReady(s.client.ExistingPlayer(sfGuildID), channelID) {
				return nil
			}
			if voiceEventsReady {
				return fmt.Errorf("timeout menunggu Lavalink siap mengirim audio")
			}
			return fmt.Errorf("timeout menunggu koneksi voice (pastikan bot sudah masuk voice channel)")
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if voiceReady(s.client.ExistingPlayer(sfGuildID), channelID) {
				slog.Debug("voice Lavalink terhubung", "guild", guildID)
				return nil
			}
		}
	}
}

// voiceReady memastikan player sudah terhubung ke channel yang diminta, bukan channel lama.
func voiceReady(player disgolink.Player, channelID string) bool {
	return player != nil &&
		player.ChannelID() != nil &&
		player.ChannelID().String() == channelID &&
		player.State().Connected
}

func (s *Service) playTrack(ctx context.Context, guildID snowflake.ID, track lavalink.Track) error {
	player := s.client.Player(guildID)
	slog.Info("memutar lagu", "guild", guildID.String(), "judul", track.Info.Title, "artis", track.Info.Author)
	return player.Update(ctx, lavalink.WithTrack(track), lavalink.WithVolume(100), lavalink.WithPaused(false))
}

func (s *Service) player(guildID string) (disgolink.Player, error) {
	sfGuildID, err := snowflake.Parse(guildID)
	if err != nil {
		return nil, fmt.Errorf("guild ID tidak valid: %w", err)
	}
	player := s.client.ExistingPlayer(sfGuildID)
	if player == nil {
		return nil, fmt.Errorf("bot belum terhubung ke voice channel")
	}
	return player, nil
}

func (s *Service) guildLock(guildID string) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	lock, ok := s.locks[guildID]
	if !ok {
		lock = &sync.Mutex{}
		s.locks[guildID] = lock
	}
	return lock
}

func (s *Service) enqueue(guildID string, tracks ...lavalink.Track) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queues[guildID] = append(s.queues[guildID], tracks...)
}

func (s *Service) dequeue(guildID string) (lavalink.Track, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	queue := s.queues[guildID]
	if len(queue) == 0 {
		return lavalink.Track{}, false
	}
	track := queue[0]
	if len(queue) == 1 {
		delete(s.queues, guildID)
	} else {
		s.queues[guildID] = queue[1:]
	}
	return track, true
}

func (s *Service) queueLen(guildID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queues[guildID])
}

func (s *Service) clearQueue(guildID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.queues, guildID)
}

func (s *Service) registerPlayWait(guildID string) (func(context.Context) error, func()) {
	ch := make(chan error, 1)
	s.waitMu.Lock()
	s.waiters[guildID] = ch
	s.waitMu.Unlock()

	cleanup := func() {
		s.waitMu.Lock()
		if s.waiters[guildID] == ch {
			delete(s.waiters, guildID)
		}
		s.waitMu.Unlock()
	}

	wait := func(ctx context.Context) error {
		timer := time.NewTimer(playbackStartTimeout)
		defer timer.Stop()
		select {
		case err := <-ch:
			return err
		case <-timer.C:
			return fmt.Errorf("audio tidak mulai diputar; pastikan Lavalink 4.2.0+ dan bot sudah di voice channel")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return wait, cleanup
}

func (s *Service) signalPlayWait(guildID string, err error) {
	s.waitMu.Lock()
	ch, ok := s.waiters[guildID]
	s.waitMu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- err:
	default:
	}
}

func (s *Service) onTrackStart(player disgolink.Player, event lavalink.TrackStartEvent) {
	slog.Info("lagu mulai diputar",
		"guild", player.GuildID().String(),
		"judul", event.Track.Info.Title,
		"artis", event.Track.Info.Author,
	)
	s.signalPlayWait(player.GuildID().String(), nil)
}

func (s *Service) onTrackEnd(player disgolink.Player, event lavalink.TrackEndEvent) {
	guildID := player.GuildID().String()
	slog.Info("lagu selesai",
		"guild", guildID,
		"judul", event.Track.Info.Title,
		"alasan", string(event.Reason),
	)

	if event.Reason == lavalink.TrackEndReasonLoadFailed {
		s.signalPlayWait(guildID, fmt.Errorf("gagal memutar audio"))
	}
	if !event.Reason.MayStartNext() {
		return
	}

	next, ok := s.dequeue(guildID)
	if !ok {
		return
	}
	if err := s.playTrack(context.Background(), player.GuildID(), next); err != nil {
		slog.Error("gagal memutar lagu berikutnya",
			"guild", guildID,
			"judul", next.Info.Title,
			"error", err,
		)
	}
}

func (s *Service) onTrackException(player disgolink.Player, event lavalink.TrackExceptionEvent) {
	slog.Warn("terjadi exception saat memutar lagu",
		"guild", player.GuildID().String(),
		"judul", event.Track.Info.Title,
		"error", event.Exception.Message,
	)
	s.signalPlayWait(player.GuildID().String(), fmt.Errorf("terjadi kesalahan saat memutar lagu: %s", event.Exception.Message))
}

func (s *Service) onWebSocketClosed(player disgolink.Player, event lavalink.WebSocketClosedEvent) {
	guildID := player.GuildID().String()
	slog.Warn("koneksi voice websocket tertutup",
		"guild", guildID,
		"kode", event.Code,
		"alasan", event.Reason,
		"remote", event.ByRemote,
	)

	msg := fmt.Sprintf("koneksi voice terputus: %s (kode %d)", event.Reason, event.Code)
	if event.Code == 4017 {
		msg = "Discord menolak koneksi voice (DAVE/E2EE); node Lavalink harus versi 4.2.0+"
	}
	s.signalPlayWait(guildID, fmt.Errorf("%s", msg))
}

// voiceGate memastikan kedua event voice dari Discord sudah diterima sebelum playback dimulai.
type voiceGate struct {
	mu     sync.Mutex
	state  bool
	server bool
	once   sync.Once
	ready  chan struct{}
}

func newVoiceGate() *voiceGate {
	return &voiceGate{ready: make(chan struct{})}
}

func (g *voiceGate) markState()  { g.mark(true, false) }
func (g *voiceGate) markServer() { g.mark(false, true) }

func (g *voiceGate) mark(state, server bool) {
	g.mu.Lock()
	if state {
		g.state = true
	}
	if server {
		g.server = true
	}
	ready := g.state && g.server
	g.mu.Unlock()
	if ready {
		g.once.Do(func() { close(g.ready) })
	}
}

func (s *Service) getVoiceGate(guildID string) *voiceGate {
	s.voiceMu.Lock()
	defer s.voiceMu.Unlock()
	gate, ok := s.gates[guildID]
	if !ok {
		gate = newVoiceGate()
		s.gates[guildID] = gate
	}
	return gate
}
