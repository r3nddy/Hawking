# Hawking

Discord bot dalam Go dengan pemutar musik (Spotify/YouTube/SoundCloud lewat Lavalink).

## Fitur musik

- `/play query` — putar lagu dari tautan Spotify (track, album, playlist), YouTube, SoundCloud, atau kata kunci.
- `/pause`, `/resume`, `/skip`, `/stop`, `/queue`, `/nowplaying`, `/join`, `/leave`.
- Metadata Spotify diambil dari halaman embed publik Spotify, lalu audionya dicari di YouTube (fallback SoundCloud). Spotify tidak menyediakan audio yang bisa diputar langsung oleh bot, dan Web API resmi sejak Februari 2026 membatasi isi playlist hanya untuk pemiliknya.
- Tanpa kredensial Spotify. `SPOTIFY_CLIENT_ID`/`SPOTIFY_CLIENT_SECRET` tidak dipakai.
- Maksimal 100 lagu per tautan/album/playlist.
- Butuh Lavalink v4.2.0+ (disarankan 4.2.2 dengan plugin YouTube) untuk dukungan voice DAVE/E2EE.

## Struktur

```
Hawking/
├── backend/              # module Go (jalankan semua perintah dari sini)
│   ├── cmd/bot/          # main
│   ├── internal/
│   │   ├── app/          # wiring + graceful shutdown
│   │   ├── config/       # baca env
│   │   ├── discord/      # client + router + event voice
│   │   └── music/        # Spotify resolver + service + slash command
│   ├── Dockerfile
│   └── railway.toml
├── lavalink/             # Dockerfile + konfigurasi Lavalink
└── docker-compose.yml    # lavalink + bot
```

## Menjalankan

Module Go ada di `backend/`, jadi perintah Go dijalankan dari sana.

Lokal (Lavalink lewat Docker, bot di host):

```bash
docker compose up -d lavalink
cd backend
go run ./cmd/bot
```

Pastikan `.env` berisi `LAVALINK_HOST=localhost` dan `LAVALINK_PORT=2333`.

Semua lewat Docker:

```bash
docker compose up -d --build
```

Compose mengatur `LAVALINK_HOST=lavalink` untuk bot. Jangan isi `LAVALINK_HOST=localhost` di service bot saat memakai compose.

## Konfigurasi

Salin `.env.example` ke `.env`.

| Variabel | Wajib | Keterangan |
|---|---|---|
| `DISCORD_TOKEN` | ya | Token bot. Bot berhenti kalau kosong. |
| `GUILD_ID` | tidak | Isi untuk mendaftarkan command ke satu server (langsung aktif). Kosong = command global, propagasi bisa sampai 1 jam. |
| `LAVALINK_HOST` | tidak | Host node Lavalink tanpa `http://`. Kosong = fitur musik dinonaktifkan. |
| `LAVALINK_PORT` | tidak | Default `2333`. |
| `LAVALINK_PASSWORD` | tidak | Default `youshallnotpass`, harus sama dengan password Lavalink. |
| `LAVALINK_SECURE` | tidak | `true` untuk HTTPS/WSS, default `false`. |

## Menambah command

Router memakai `ApplicationCommandBulkOverwrite`, jadi daftar command di Discord selalu sama persis dengan yang didaftarkan di kode. Command yang dihapus dari kode ikut hilang dari Discord.

Contoh, taruh sebelum `client.Connect()`:

```go
router.Register(&discordgo.ApplicationCommand{
	Name:        "hello",
	Description: "Balas dengan sapaan",
}, func(s *discordgo.Session, i *discordgo.InteractionCreate) {
	s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: "Halo!"},
	})
})
```

Handler pesan teks (`ping` → `pong!`) ada di `internal/discord/client.go`.
