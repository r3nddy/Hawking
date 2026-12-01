package discord

import (
	"github.com/bwmarrin/discordgo"
)

type Client struct {
	Session *discordgo.Session
	Router  *Router
}

func NewClient(token string, router *Router) (*Client, error) {
	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}

	dg.Identify.Intents = discordgo.IntentsGuilds | discordgo.IntentsGuildMessages

	client := &Client{Session: dg, Router: router}

	client.Session.AddHandler(client.handleMessage)
	client.Session.AddHandler(client.handleSlashCommand)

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
