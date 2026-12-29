package app

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"hawking-bot/internal/config"
	"hawking-bot/internal/discord"
	"hawking-bot/internal/music"
)

func Run() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("konfigurasi tidak valid", "error", err)
		os.Exit(1)
	}

	router := discord.NewRouter(cfg.GuildID)
	client, err := discord.NewClient(cfg.DiscordToken, router)
	if err != nil {
		slog.Error("gagal membuat discord client", "error", err)
		os.Exit(1)
	}
	defer client.Close()

	// Fitur musik opsional: hanya aktif jika LAVALINK_HOST diisi.
	var musicSvc *music.Service
	if cfg.LavalinkHost != "" {
		// ID bot dibutuhkan disgolink untuk header User-Id saat membuka node.
		me, err := client.Session.User("@me")
		if err != nil {
			slog.Error("gagal mengambil identitas bot dari Discord", "error", err)
			os.Exit(1)
		}
		musicSvc, err = music.NewService(me.ID, music.NodeConfig{
			Host:     cfg.LavalinkHost,
			Port:     cfg.LavalinkPort,
			Password: cfg.LavalinkPassword,
			Secure:   cfg.LavalinkSecure,
		}, music.NewSpotifyService())
		if err != nil {
			slog.Error("gagal menyiapkan layanan musik", "error", err)
			os.Exit(1)
		}
		music.RegisterCommands(router, musicSvc)
		client.SetVoiceEvents(musicSvc)
	} else {
		slog.Warn("fitur musik nonaktif karena LAVALINK_HOST belum diisi")
	}

	if err := client.Connect(); err != nil {
		slog.Error("gagal konek ke discord", "error", err)
		os.Exit(1)
	}

	musicCtx, cancelMusic := context.WithCancel(context.Background())
	defer cancelMusic()
	if musicSvc != nil {
		go func() {
			if err := musicSvc.Connect(musicCtx); err != nil && musicCtx.Err() == nil {
				slog.Error("gagal terhubung ke Lavalink; perintah musik belum bisa dipakai", "error", err)
			}
		}()
	}

	slog.Info("bot berjalan, menunggu SIGINT/SIGTERM")

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	slog.Info("mematikan bot")
	cancelMusic()
	if musicSvc != nil {
		musicSvc.Close()
	}
}
