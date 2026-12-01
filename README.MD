# Hawking

Discord bot dalam Go. Repo ini baru di-reset jadi kerangka kosong: koneksi Discord, router slash command, loader config, dan koneksi Postgres. Belum ada fitur.

## Struktur

```
Hawking/
├── backend/              # module Go (jalankan semua perintah dari sini)
│   ├── cmd/bot/          # main
│   ├── internal/
│   │   ├── app/          # wiring + graceful shutdown
│   │   ├── config/       # baca env
│   │   └── discord/      # client + router
│   ├── Dockerfile
│   └── railway.toml
└── docker-compose.yml    # postgres + bot
```

## Menjalankan

Module Go ada di `backend/`, jadi semua perintah dijalankan dari sana.

```bash
cd backend
go run ./cmd/bot
```

Lewat Docker:

```bash
docker compose up -d --build
```

`docker compose` membaca `.env` untuk `DISCORD_TOKEN` dan `GUILD_ID`, dan memakai Postgres di dalam compose.

## Konfigurasi

Salin `.env.example` ke `.env`.

| Variabel | Wajib | Keterangan |
|---|---|---|
| `DISCORD_TOKEN` | ya | Token bot. Bot berhenti kalau kosong. |
| `DATABASE_URL` | ya | Koneksi Postgres. Fallback ke `SUPABASE_DB_URL`. Bot berhenti kalau keduanya kosong. |
| `GUILD_ID` | tidak | Isi untuk mendaftarkan command ke satu server (langsung aktif). Kosong = command global, propagasi bisa sampai 1 jam. |

Database hanya dibuka dan di-ping saat start. Belum ada migrasi atau tabel.

## Menambah command

Router memakai `ApplicationCommandBulkOverwrite`, jadi daftar command di Discord selalu sama persis dengan yang didaftarkan di kode. Command yang dihapus dari kode ikut hilang dari Discord.

Contoh, taruh di `internal/app/app.go` sebelum `client.Connect()`:

```go
router := discord.NewRouter(cfg.GuildID)

router.Register(&discordgo.ApplicationCommand{
	Name:        "hello",
	Description: "Balas dengan sapaan",
}, func(s *discordgo.Session, i *discordgo.InteractionCreate) {
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: "Halo!"},
	})
})

client, err := discord.NewClient(cfg.DiscordToken, router)
```

Handler untuk pesan teks (`ping` → `pong!`) ada di `internal/discord/client.go`.
