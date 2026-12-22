package lunchtimedisco

import (
	"fmt"
	"strings"

	"github.com/onsi/disco/scoreboard"
)

type EmailName = scoreboard.EmailName

const (
	EmailInvitation   EmailName = "invitation"
	EmailNoInvitation EmailName = "no_invitation"
	EmailBadger       EmailName = "badger"
	EmailGameOn       EmailName = "game_on"
	EmailNoGame       EmailName = "no_game"
	EmailReminder     EmailName = "reminder"
)

func (e TemplateData) listEmails() scoreboard.ListEmails {
	return scoreboard.ListEmails{
		e.invitationEmail(),
		e.noInvitationEmail(),
		e.badgerEmail(),
		e.gameOnEmail(),
		e.noGameEmail(),
		e.reminderEmail(),
	}
}

func (e TemplateData) standardEmails() scoreboard.ListEmails {
	e.Drafts = nil
	return e.listEmails()
}

// PreviewDraft shows the game the boss is choosing, then the one already called, then an example.
func (e TemplateData) PreviewDraft(name EmailName, draft scoreboard.Draft, choice GameChoice) (scoreboard.Preview, error) {
	if err := choice.check(); err != nil {
		return scoreboard.Preview{}, err
	}
	choice = choice.tidy()
	if choice.GameOnGameKey != "" {
		e.GameOnGame = e.Games.Game(choice.GameOnGameKey)
		e.GameOnAdjustedTime = choice.GameOnAdjustedTime
	}
	standard, err := e.standardEmails().Named(name)
	if err != nil {
		return scoreboard.Preview{}, err
	}
	note := ""
	if e.GameOnGame.IsZero() && (name == EmailGameOn || name == EmailReminder) {
		e.GameOnGame = e.Games.MostPlayers()
		e.GameOnAdjustedTime = choice.GameOnAdjustedTime
		note = "This is an example: no game is chosen yet, so it shows the time most players can make so far."
	}
	preview, err := e.standardEmails().PreviewDraft(name, draft)
	preview.Note = note
	preview.StandardSubject = standard.Subject
	return preview, err
}

func (c GameChoice) check() error {
	if c.GameOnGameKey != "" && !ValidGameKeys[c.GameOnGameKey] {
		return fmt.Errorf("unknown game: %q", c.GameOnGameKey)
	}
	return nil
}

// The time goes into the subject line, which can't hold a line break.
func (c GameChoice) tidy() GameChoice {
	c.GameOnAdjustedTime = strings.Join(strings.Fields(c.GameOnAdjustedTime), " ")
	return c
}

func (e TemplateData) listEmail(name EmailName, label string, subject string, design scoreboard.Email) scoreboard.ListEmail {
	if e.ThreadEmail.MessageID != "" {
		subject = "Re: " + strings.TrimPrefix(e.ThreadEmail.Subject, "Re: ")
	}
	return scoreboard.ListEmail{Name: name, Label: label, Subject: subject, Design: design}.Customized(e.Drafts)
}

// A game on or reminder only goes out with a game, so only the editor's placeholder shows the stand-in.
func (e TemplateData) subjectGameTime() string {
	if e.GameOnGame.IsZero() {
		return "(the game’s day and time)"
	}
	return e.GameOnGameFullStartTime()
}

func (e TemplateData) invitationEmail() scoreboard.ListEmail {
	return e.listEmail(EmailInvitation, "Invitation", "Lunchtime Bible Park Frisbee - Week of "+e.WeekOf,
		e.askingDesign("🥗", "Lunch frisbee?"))
}

func (e TemplateData) noInvitationEmail() scoreboard.ListEmail {
	return e.listEmail(EmailNoInvitation, "No invitation", "No Lunchtime Bible Park Frisbee This Week", e.noGameDesign())
}

func (e TemplateData) badgerEmail() scoreboard.ListEmail {
	design := e.askingDesign("📣", "We need players!")
	design.Message = "**We're still looking for players**.  Can anyone else join?"
	return e.listEmail(EmailBadger, "Badger", "Need more players for Lunchtime game - week of "+e.WeekOf, design)
}

func (e TemplateData) gameOnEmail() scoreboard.ListEmail {
	return e.listEmail(EmailGameOn, "Game on", "GAME ON! "+e.subjectGameTime(), e.gameOnDesign("🎉", "GAME ON!"))
}

func (e TemplateData) noGameEmail() scoreboard.ListEmail {
	return e.listEmail(EmailNoGame, "No game", "No Lunchtime Game This Week", e.noGameDesign())
}

func (e TemplateData) reminderEmail() scoreboard.ListEmail {
	return e.listEmail(EmailReminder, "Reminder", "Reminder: GAME ON TODAY! "+e.subjectGameTime(), e.gameOnDesign("🥏", "Game on TODAY!"))
}

func (e TemplateData) design(tone scoreboard.Tone, emoji string, headline string) scoreboard.Email {
	return scoreboard.Email{
		Tone:     tone,
		Emoji:    emoji,
		Headline: headline,
		Date:     "Week of " + e.WeekOf,
		Footer:   "We also play on Saturday mornings.",
	}
}

func (e TemplateData) noGameDesign() scoreboard.Email {
	design := e.design(scoreboard.NoGame, "😕", "No lunch game")
	design.Lede = "We’ll try again next week!"
	return design
}

func (e TemplateData) playingDesign(tone scoreboard.Tone, emoji string, headline string) scoreboard.Email {
	design := e.design(tone, emoji, headline)
	design.Where = &scoreboard.JamesBiblePark
	design.Bring = []scoreboard.Shirt{scoreboard.RedShirt, scoreboard.BlueShirt}
	return design
}

func (e TemplateData) askingDesign(emoji string, headline string) scoreboard.Email {
	design := e.playingDesign(scoreboard.Asking, emoji, headline)
	design.SignUp = &scoreboard.SignUp{Primary: scoreboard.Link{Label: "🙋 Pick my times", URL: e.PickerURL()}}
	calendar := e.calendar()
	design.Calendar = &calendar
	return design
}

func (e TemplateData) gameOnDesign(emoji string, headline string) scoreboard.Email {
	design := e.playingDesign(scoreboard.GameOn, emoji, headline)
	design.Date = e.GameOnGame.GameDate()
	design.Time = e.GameOnGame.StartTime.Format("3:04pm")
	if e.GameOnAdjustedTime != "" {
		design.Time = e.GameOnAdjustedTime
	}
	design.Forecast = &e.GameOnGame.Forecast
	players := &scoreboard.Players{Celebrate: true}
	for _, name := range e.GameOnGame.PublicPlayers() {
		players.SignedUp = append(players.SignedUp, scoreboard.Player{Name: name, Count: 1})
	}
	design.Players = players
	design.Join = &scoreboard.Link{Label: "🙋 Join us", URL: e.PickerURL()}
	return design
}

func (e TemplateData) calendar() scoreboard.Calendar {
	calendar := scoreboard.Calendar{Caption: "Who can make it so far", URL: e.PickerURL()}
	for _, game := range e.Games {
		if last := len(calendar.Days) - 1; last < 0 || calendar.Days[last].Label != game.GameDate() {
			calendar.Days = append(calendar.Days, scoreboard.Day{Label: game.GameDate()})
		}
		day := &calendar.Days[len(calendar.Days)-1]
		day.Slots = append(day.Slots, scoreboard.Slot{Time: game.GameTime(), Players: game.PublicPlayers(), Forecast: game.Forecast})
	}
	return calendar
}
