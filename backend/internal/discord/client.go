package discord

import (
	"github.com/bwmarrin/discordgo"
)

// VoiceEvents menerima event voice milik bot agar bisa diteruskan ke Lavalink.
// Interface dipakai supaya paket discord tidak perlu mengimpor paket music.
type VoiceEvents interface {
	VoiceStateUpdate(guildID, channelID, sessionID string)
	VoiceServerUpdate(guildID, token, endpoint string)
}

type Client struct {
	Session     *discordgo.Session
	Router      *Router
	voiceEvents VoiceEvents
}

func (c *Client) SetVoiceEvents(events VoiceEvents) {
	c.voiceEvents = events
}

func NewClient(token string, router *Router) (*Client, error) {
	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}

	dg.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages | discordgo.IntentsGuildVoiceStates

	client := &Client{Session: dg, Router: router}

	client.Session.AddHandler(client.handleMessage)
	client.Session.AddHandler(client.handleSlashCommand)
	client.Session.AddHandler(client.handleVoiceStateUpdate)
	client.Session.AddHandler(client.handleVoiceServerUpdate)

	return client, nil
}

func (c *Client) Connect() error {
	if err := c.Session.Open(); err != nil {
		return err
	}
	return c.Router.RegisterCommands(c.Session)
}

func (c *Client) Close() {
	if c.Session != nil {
		c.Session.Close()
	}
}

func (c *Client) handleMessage(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.ID == s.State.User.ID {
		return
	}

	if m.Content == "ping" {
		s.ChannelMessageSend(m.ChannelID, "pong!")
	}
}

func (c *Client) handleSlashCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	c.Router.HandleInteraction(s, i)
}

func (c *Client) handleVoiceStateUpdate(s *discordgo.Session, e *discordgo.VoiceStateUpdate) {
	if c.voiceEvents == nil || e.VoiceState == nil {
		return
	}
	// Hanya event milik bot sendiri yang relevan untuk koneksi voice Lavalink.
	if s.State.User == nil || e.UserID != s.State.User.ID {
		return
	}
	c.voiceEvents.VoiceStateUpdate(e.GuildID, e.ChannelID, e.SessionID)
}

func (c *Client) handleVoiceServerUpdate(s *discordgo.Session, e *discordgo.VoiceServerUpdate) {
	if c.voiceEvents == nil {
		return
	}
	c.voiceEvents.VoiceServerUpdate(e.GuildID, e.Token, e.Endpoint)
}
