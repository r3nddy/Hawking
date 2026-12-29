package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "")
	if _, err := Load(); err == nil {
		t.Fatal("token kosong harus error")
	}

	t.Setenv("DISCORD_TOKEN", "abc")
	t.Setenv("GUILD_ID", "12345")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DiscordToken != "abc" || cfg.GuildID != "12345" {
		t.Fatalf("konfigurasi dasar salah: %+v", cfg)
	}
}

func TestLoadLavalink(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "abc")
	for _, k := range []string{"LAVALINK_HOST", "LAVALINK_PORT", "LAVALINK_PASSWORD", "LAVALINK_SECURE"} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LavalinkHost != "" || cfg.LavalinkPort != "2333" || cfg.LavalinkPassword != "youshallnotpass" || cfg.LavalinkSecure {
		t.Fatalf("default Lavalink salah: %+v", cfg)
	}

	t.Setenv("LAVALINK_HOST", "127.0.0.1")
	t.Setenv("LAVALINK_PORT", "443")
	t.Setenv("LAVALINK_PASSWORD", "rahasia")
	t.Setenv("LAVALINK_SECURE", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LavalinkHost != "127.0.0.1" || cfg.LavalinkPort != "443" || cfg.LavalinkPassword != "rahasia" || !cfg.LavalinkSecure {
		t.Fatalf("nilai Lavalink salah: %+v", cfg)
	}

	for k, v := range map[string]string{
		"LAVALINK_PORT":   "70000",
		"LAVALINK_SECURE": "mungkin",
	} {
		t.Setenv("LAVALINK_PORT", "2333")
		t.Setenv("LAVALINK_SECURE", "")
		t.Setenv(k, v)
		if _, err := Load(); err == nil {
			t.Fatalf("%s=%q harus error", k, v)
		}
	}
}
