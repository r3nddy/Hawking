package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config menyimpan seluruh konfigurasi bot yang dibaca dari environment variable.
type Config struct {
	DiscordToken    string        // token bot, wajib diisi
	GuildID         string        // opsional; kosong = daftarkan slash command secara global
	ShutdownTimeout time.Duration // batas waktu graceful shutdown

	LavalinkHost     string // host node Lavalink; kosong = fitur musik dimatikan
	LavalinkPort     string // port node Lavalink
	LavalinkPassword string // password node Lavalink
	LavalinkSecure   bool   // true jika node memakai HTTPS/WSS
}

// Load membaca file .env (jika ada), lalu memuat dan memvalidasi environment variable.
// Mengembalikan error alih-alih langsung berhenti agar mudah dites dan pesannya jelas.
func Load() (*Config, error) {
	// .env bersifat opsional; di Docker atau production biasanya env diisi langsung.
	if err := godotenv.Load(); err != nil {
		slog.Info("file .env tidak ditemukan, memakai environment variable sistem")
	}

	cfg := &Config{
		DiscordToken:    strings.TrimSpace(os.Getenv("DISCORD_TOKEN")),
		GuildID:         strings.TrimSpace(os.Getenv("GUILD_ID")),
		ShutdownTimeout: 10 * time.Second,
	}

	if cfg.DiscordToken == "" {
		return nil, fmt.Errorf("DISCORD_TOKEN wajib diisi")
	}

	cfg.LavalinkHost = strings.TrimSpace(os.Getenv("LAVALINK_HOST"))
	cfg.LavalinkPort = strings.TrimSpace(os.Getenv("LAVALINK_PORT"))
	if cfg.LavalinkPort == "" {
		cfg.LavalinkPort = "2333"
	}
	port, err := strconv.Atoi(cfg.LavalinkPort)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("LAVALINK_PORT %q harus berupa angka 1-65535", cfg.LavalinkPort)
	}

	cfg.LavalinkPassword = strings.TrimSpace(os.Getenv("LAVALINK_PASSWORD"))
	if cfg.LavalinkPassword == "" {
		cfg.LavalinkPassword = "youshallnotpass"
	}

	if raw := strings.TrimSpace(os.Getenv("LAVALINK_SECURE")); raw != "" {
		secure, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("LAVALINK_SECURE %q harus true atau false", raw)
		}
		cfg.LavalinkSecure = secure
	}

	return cfg, nil
}
