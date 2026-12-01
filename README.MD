# Hawking Discord Bot

Discord bot in Go. Fresh start — currently a skeleton: Discord client, slash-command router, config, and Postgres connection.

## Struktur

```
Hawking/
├── backend/          # Bot Discord (Go)
│   ├── cmd/bot/      # entrypoint
│   ├── internal/
│   │   ├── app/      # wiring + graceful shutdown
│   │   ├── config/   # env loading
│   │   └── discord/  # client + router
│   ├── Dockerfile
│   └── go.mod
└── docker-compose.yml
```

## Menjalankan

Backend harus dijalankan dari folder `backend/` (module root Go ada di sana):

```bash
cd backend
go run ./cmd/bot
```

Docker:

```bash
docker compose up -d --build
```

## Konfigurasi

Salin `.env.example` ke `.env` dan isi:

| Variabel | Wajib | Keterangan |
|---|---|---|
| `DISCORD_TOKEN` | ya | Token bot Discord |
| `DATABASE_URL` / `SUPABASE_DB_URL` | ya | Koneksi Postgres |
| `GUILD_ID` | tidak | Kosong = slash command didaftarkan global |

## Menambah command

Daftarkan di handler dengan `router.Register(cmd, handler)` lalu panggil handler tersebut dari `app.Run()`. Router memakai `ApplicationCommandBulkOverwrite` sehingga daftar command di Discord selalu sama dengan kode.
