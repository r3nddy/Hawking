package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken string
	DatabaseURL  string
	GuildID      string // opsional; kosong = daftarkan command secara global
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("Info: .env file not found, relying on system environment variables")
	}

	token := os.Getenv("DISCORD_TOKEN")
	if token == "" {
		log.Fatal("DISCORD_TOKEN not found in environment variables")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = os.Getenv("SUPABASE_DB_URL")
	}
	if dbURL == "" {
		log.Fatal("DATABASE_URL or SUPABASE_DB_URL not found in environment variables")
	}

	return &Config{
		DiscordToken: token,
		DatabaseURL:  dbURL,
		GuildID:      os.Getenv("GUILD_ID"),
	}
}
