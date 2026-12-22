package scoreboard

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/onsi/disco/mail"
)

const (
	MaxSubjectLength  = 150
	MaxEmojiLength    = 16
	MaxHeadlineLength = 60
	MaxMessageLength  = 5000
)

// Draft is what the boss changes about an email: an empty field keeps the standard one.
type Draft struct {
	Subject  string `json:"subject"`
	Emoji    string `json:"emoji"`
	Headline string `json:"headline"`
	Message  string `json:"message"`
	GIF      GIF    `json:"gif"`
}

// GIF is left out of an email when it has no URL.
type GIF struct {
	URL    string `json:"url"`
	Alt    string `json:"alt"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func (d Draft) IsEmpty() bool {
	return d == Draft{}
}

// Tidy trims the draft, and refuses one that can't be sent.
func (d Draft) Tidy() (Draft, error) {
	// A line break in a subject would let it add headers of its own.
	d.Subject = strings.Join(strings.Fields(d.Subject), " ")
	d.Emoji = strings.TrimSpace(d.Emoji)
	d.Headline = strings.TrimSpace(d.Headline)
	d.Message = strings.TrimSpace(d.Message)
	d.GIF.URL = strings.TrimSpace(d.GIF.URL)
	d.GIF.Alt = strings.Join(strings.Fields(d.GIF.Alt), " ")
	if d.GIF.URL == "" {
		d.GIF = GIF{}
	}
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{"subject", d.Subject, MaxSubjectLength},
		{"emoji", d.Emoji, MaxEmojiLength},
		{"headline", d.Headline, MaxHeadlineLength},
		{"message", d.Message, MaxMessageLength},
	} {
		if length := utf8.RuneCountInString(field.value); length > field.max {
			return Draft{}, fmt.Errorf("the %s is too long: %d characters, and the most is %d", field.name, length, field.max)
		}
	}
	if d.GIF.URL != "" {
		if address, err := url.Parse(d.GIF.URL); err != nil || address.Scheme != "https" || address.Host == "" {
			return Draft{}, errors.New("the GIF's address must be a full link that starts with https://")
		}
	}
	return d, nil
}

func (e Email) WithDraft(draft Draft) Email {
	if draft.Emoji != "" {
		e.Emoji = draft.Emoji
	}
	if draft.Headline != "" {
		e.Headline = draft.Headline
	}
	if draft.Message != "" {
		e.Message = mail.Markdown(draft.Message)
	}
	if draft.GIF.URL != "" {
		e.GIF = draft.GIF
	}
	return e
}

func (g GIF) Description() string {
	if g.Alt == "" {
		return "Animated GIF"
	}
	return g.Alt
}

func (g GIF) text() string {
	if g.URL == "" {
		return ""
	}
	return "[" + g.Description() + "]"
}
