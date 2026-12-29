package music

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/disgoorg/disgolink/v3/lavalink"
	"hawking-bot/internal/discord"
)

// RegisterCommands mendaftarkan seluruh slash command musik ke router.
func RegisterCommands(router *discord.Router, svc *Service) {
	router.Register(&discordgo.ApplicationCommand{
		Name:        "play",
		Description: "Putar lagu dari Spotify, YouTube, SoundCloud, atau kata kunci",
		Options: []*discordgo.ApplicationCommandOption{
			{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "query",
				Description: "Link Spotify/YouTube/SoundCloud atau kata kunci",
				Required:    true,
			},
		},
	}, svc.handlePlay)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "pause",
		Description: "Jeda lagu yang sedang diputar",
	}, svc.handlePause)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "resume",
		Description: "Lanjutkan lagu yang sedang dijeda",
	}, svc.handleResume)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "skip",
		Description: "Lewati lagu saat ini dan putar antrian berikutnya",
	}, svc.handleSkip)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "stop",
		Description: "Hentikan pemutaran dan kosongkan antrian",
	}, svc.handleStop)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "queue",
		Description: "Tampilkan lagu yang sedang diputar dan antrian",
	}, svc.handleQueue)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "nowplaying",
		Description: "Tampilkan detail lagu yang sedang diputar",
	}, svc.handleNowPlaying)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "join",
		Description: "Buat bot masuk ke voice channel kamu",
	}, svc.handleJoin)

	router.Register(&discordgo.ApplicationCommand{
		Name:        "leave",
		Description: "Buat bot keluar dari voice channel",
	}, svc.handleLeave)
}

func (s *Service) handlePlay(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	userID := interactionUserID(i)
	if userID == "" {
		respond(ds, i, "Tidak bisa membaca data pengguna.")
		return
	}

	vs, err := ds.State.VoiceState(i.GuildID, userID)
	if err != nil || vs == nil || vs.ChannelID == "" {
		respond(ds, i, "Kamu harus masuk ke voice channel terlebih dahulu.")
		return
	}

	if err := s.ensureVoice(ds, i.GuildID, vs.ChannelID); err != nil {
		respond(ds, i, "Gagal bergabung ke voice channel: "+err.Error())
		return
	}

	if err := ds.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
	}); err != nil {
		slog.Warn("gagal menunda respons /play", "error", err)
		return
	}

	query := i.ApplicationCommandData().Options[0].StringValue()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	result, err := s.Play(ctx, i.GuildID, vs.ChannelID, query)
	if err != nil {
		editResponse(ds, i, "Gagal memutar lagu: "+err.Error())
		return
	}

	switch {
	case result.Started:
		msg := "Memutar: " + formatTrack(result.Track)
		if result.Added > 1 {
			msg += fmt.Sprintf("\n%d lagu lain masuk ke antrian.", result.Added-1)
		}
		editResponse(ds, i, msg)
	case result.Added > 1:
		editResponse(ds, i, fmt.Sprintf("%d lagu ditambahkan ke antrian. Berikutnya: %s", result.Added, formatTrack(result.Track)))
	default:
		editResponse(ds, i, "Ditambahkan ke antrian: "+formatTrack(result.Track))
	}
}

func (s *Service) handlePause(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Pause(ctx, i.GuildID); err != nil {
		respond(ds, i, "Gagal menjeda musik: "+err.Error())
		return
	}
	respond(ds, i, "Musik dijeda.")
}

func (s *Service) handleResume(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Resume(ctx, i.GuildID); err != nil {
		respond(ds, i, "Gagal melanjutkan musik: "+err.Error())
		return
	}
	respond(ds, i, "Musik dilanjutkan.")
}

func (s *Service) handleSkip(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	next, err := s.Skip(ctx, i.GuildID)
	if err != nil {
		respond(ds, i, "Gagal melewati lagu: "+err.Error())
		return
	}
	if next == nil {
		respond(ds, i, "Lagu dilewati. Antrian kosong.")
		return
	}
	respond(ds, i, "Melewati lagu. Berikutnya: "+formatTrack(*next))
}

func (s *Service) handleStop(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := s.Stop(ctx, i.GuildID); err != nil {
		respond(ds, i, "Gagal menghentikan musik: "+err.Error())
		return
	}
	respond(ds, i, "Pemutaran dihentikan dan antrian dikosongkan.")
}

func (s *Service) handleQueue(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	queue := s.GetQueue(i.GuildID)
	nowPlaying, paused, position := s.GetNowPlaying(i.GuildID)
	if nowPlaying == nil && len(queue) == 0 {
		respond(ds, i, "Antrian kosong.")
		return
	}

	var b strings.Builder
	if nowPlaying != nil {
		status := "Sedang diputar"
		if paused {
			status = "Dijeda"
		}
		fmt.Fprintf(&b, "%s: %s (%s)\n", status, formatTrack(*nowPlaying), formatDuration(position))
	}
	if len(queue) > 0 {
		fmt.Fprintf(&b, "Antrian (%d lagu):\n", len(queue))
		const maxShown = 10
		for idx, track := range queue {
			if idx >= maxShown {
				fmt.Fprintf(&b, "...dan %d lagu lainnya.", len(queue)-maxShown)
				break
			}
			fmt.Fprintf(&b, "%d. %s\n", idx+1, formatTrack(track))
		}
	}
	respond(ds, i, b.String())
}

func (s *Service) handleNowPlaying(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	track, paused, position := s.GetNowPlaying(i.GuildID)
	if track == nil {
		respond(ds, i, "Tidak ada lagu yang sedang diputar.")
		return
	}

	status := "Sedang diputar"
	if paused {
		status = "Dijeda"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", status, formatTrack(*track))
	if track.Info.IsStream {
		fmt.Fprintf(&b, "Posisi: %s (live)", formatDuration(position))
	} else {
		fmt.Fprintf(&b, "Posisi: %s / %s", formatDuration(position), formatDuration(track.Info.Length))
	}
	respond(ds, i, b.String())
}

func (s *Service) handleJoin(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}

	userID := interactionUserID(i)
	if userID == "" {
		respond(ds, i, "Tidak bisa membaca data pengguna.")
		return
	}
	vs, err := ds.State.VoiceState(i.GuildID, userID)
	if err != nil || vs == nil || vs.ChannelID == "" {
		respond(ds, i, "Kamu harus masuk ke voice channel terlebih dahulu.")
		return
	}

	if err := s.ensureVoice(ds, i.GuildID, vs.ChannelID); err != nil {
		respond(ds, i, "Gagal bergabung ke voice channel: "+err.Error())
		return
	}
	respond(ds, i, fmt.Sprintf("Bergabung ke voice channel <#%s>.", vs.ChannelID))
}

func (s *Service) handleLeave(ds *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" {
		respond(ds, i, "Perintah ini hanya bisa dipakai di dalam server.")
		return
	}
	if ds.State.User == nil {
		respond(ds, i, "Bot belum siap.")
		return
	}

	botVS, err := ds.State.VoiceState(i.GuildID, ds.State.User.ID)
	if err != nil || botVS == nil || botVS.ChannelID == "" {
		respond(ds, i, "Bot tidak sedang berada di voice channel.")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Stop(ctx, i.GuildID); err != nil {
		slog.Warn("gagal menghentikan musik sebelum keluar voice", "guild", i.GuildID, "error", err)
	}

	if err := ds.ChannelVoiceJoinManual(i.GuildID, "", false, false); err != nil {
		respond(ds, i, "Gagal keluar dari voice channel: "+err.Error())
		return
	}
	respond(ds, i, "Keluar dari voice channel.")
}

// ensureVoice membuat bot bergabung (atau pindah) ke voice channel tujuan.
func (s *Service) ensureVoice(ds *discordgo.Session, guildID, channelID string) error {
	if ds.State.User != nil {
		if botVS, err := ds.State.VoiceState(guildID, ds.State.User.ID); err == nil && botVS != nil && botVS.ChannelID == channelID {
			return nil
		}
	}
	// Gate di-reset sebelum op4 dikirim karena event voice baru akan menyusul.
	s.ResetVoiceGate(guildID)
	return ds.ChannelVoiceJoinManual(guildID, channelID, false, false)
}

func interactionUserID(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}

func respond(ds *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	if err := ds.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: truncateMessage(content)},
	}); err != nil {
		slog.Warn("gagal mengirim respons interaksi", "error", err)
	}
}

func editResponse(ds *discordgo.Session, i *discordgo.InteractionCreate, content string) {
	content = truncateMessage(content)
	if _, err := ds.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &content}); err != nil {
		slog.Warn("gagal mengubah respons interaksi", "error", err)
	}
}

// truncateMessage menjaga pesan tetap di bawah batas 2000 karakter Discord.
func truncateMessage(msg string) string {
	const maxRunes = 1900
	runes := []rune(msg)
	if len(runes) <= maxRunes {
		return msg
	}
	return string(runes[:maxRunes-3]) + "..."
}

func formatTrack(track lavalink.Track) string {
	title := strings.TrimSpace(track.Info.Title)
	if title == "" {
		title = "Tanpa judul"
	}
	author := strings.TrimSpace(track.Info.Author)
	if author == "" {
		return fmt.Sprintf("**%s**", title)
	}
	return fmt.Sprintf("**%s** — %s", title, author)
}

func formatDuration(d lavalink.Duration) string {
	total := d.Seconds()
	if total < 0 {
		total = 0
	}
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
