package app

import (
	"database/sql"
	"log"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/jackc/pgx/v5/stdlib"

	"hawking-bot/internal/config"
	"hawking-bot/internal/discord"
)

func Run() {
	cfg := config.Load()

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Error opening database connection: ", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal("Error pinging database: ", err)
	}

	client, err := discord.NewClient(cfg.DiscordToken, discord.NewRouter(cfg.GuildID))
	if err != nil {
		log.Fatal("Error creating discord client: ", err)
	}
	defer client.Close()

	if err := client.Connect(); err != nil {
		log.Fatal("Error connecting discord client: ", err)
	}

	log.Println("Bot is running. Waiting for SIGINT/SIGTERM...")

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	log.Println("Shutting down...")
}
