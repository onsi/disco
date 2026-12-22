package saturdaydisco

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/onsi/disco/clock"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/scoreboard"
)

type EmailName = scoreboard.EmailName

const (
	EmailInvitation EmailName = "invitation"
	EmailBadger     EmailName = "badger"
	EmailGameOn     EmailName = "game_on"
	EmailNoGame     EmailName = "no_game"
	EmailReminder   EmailName = "reminder"
)

type Drafts = scoreboard.Drafts

func (e TemplateData) listEmails() scoreboard.ListEmails {
	return scoreboard.ListEmails{
		e.invitationEmail(),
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

func (e TemplateData) invitationEmail() scoreboard.ListEmail {
	design := e.gameDesign(scoreboard.Asking, "🥏", "Who’s in?")
	design.SignUp = e.signUp()
	return scoreboard.ListEmail{Name: EmailInvitation, Label: "Invitation", Subject: e.invitationSubject(), Design: design}.Customized(e.Drafts)
}

func (e TemplateData) badgerEmail() scoreboard.ListEmail {
	design := e.gameDesign(scoreboard.Asking, "📣", "Last call!")
	design.Tagline = e.playersNeeded()
	design.SignUp = e.signUp()
	design.Players = e.publicPlayers()
	design.Postscript = missedReply
	return scoreboard.ListEmail{Name: EmailBadger, Label: "Badger", Subject: e.withNewTime("Last Call! " + e.GameDate), Design: design}.Customized(e.Drafts)
}

func (e TemplateData) gameOnEmail() scoreboard.ListEmail {
	design := e.gameDesign(scoreboard.GameOn, "🎉", "GAME ON!")
	design.Players = e.publicPlayers()
	return scoreboard.ListEmail{Name: EmailGameOn, Label: "Game on", Subject: e.withNewTime("GAME ON THIS SATURDAY! " + e.GameDate), Design: design}.Customized(e.Drafts)
}

func (e TemplateData) reminderEmail() scoreboard.ListEmail {
	design := e.gameDesign(scoreboard.GameOn, "🥏", "Game on TODAY!")
	design.Players = e.publicPlayers()
	return scoreboard.ListEmail{Name: EmailReminder, Label: "Reminder", Subject: e.withNewTime("Reminder: GAME ON TODAY! " + e.GameDate), Design: design}.Customized(e.Drafts)
}

func (e TemplateData) noGameEmail() scoreboard.ListEmail {
	design := e.design(scoreboard.NoGame, "😕", "No game")
	design.Lede = "We’ll try again next week!"
	if e.Poll {
		design.Players = e.publicPlayers()
		design.Players.Celebrate = false
		design.Postscript = missedReply
	}
	return scoreboard.ListEmail{Name: EmailNoGame, Label: "No game", Subject: "No Saturday Game This Week " + e.GameDate, Design: design}.Customized(e.Drafts)
}

const missedReply = "If we missed your reply, please let us know ASAP!"

func (e TemplateData) design(tone scoreboard.Tone, emoji string, headline string) scoreboard.Email {
	return scoreboard.Email{
		Tone:     tone,
		Emoji:    emoji,
		Headline: headline,
		Date:     "Saturday " + e.GameDate,
		Footer:   "We also play at lunch during the week.",
	}
}

func (e TemplateData) gameDesign(tone scoreboard.Tone, emoji string, headline string) scoreboard.Email {
	design := e.design(tone, emoji, headline)
	design.Time = e.GameTime
	design.TimeChange = e.timeChange()
	design.Forecast = &e.Forecast
	design.Where = &scoreboard.JamesBiblePark
	design.Bring = []scoreboard.Shirt{scoreboard.RedShirt, scoreboard.BlueShirt, scoreboard.WhiteShirt}
	return design
}

func (e TemplateData) publicPlayers() *scoreboard.Players {
	if !e.Poll {
		return nil
	}
	return &scoreboard.Players{SignedUp: e.Participants.Public(), Celebrate: e.HasQuorum}
}

func (e TemplateData) playersNeeded() string {
	switch needed := QUORUM - e.Participants.Count(); {
	case needed <= 0:
		return ""
	case needed == 1:
		return "We need 1 more player"
	default:
		return fmt.Sprintf("We need %d more players", needed)
	}
}

func (e TemplateData) timeChange() string {
	previous, changed := clock.PreviousSaturdayStart(e.T)
	if !changed {
		return ""
	}
	until := "spring"
	if e.T.In(clock.Timezone).IsDST() {
		until = "fall"
	}
	return fmt.Sprintf("We play at %s until %s, not %s", e.GameTime, until, previous.Format("3:04pm"))
}

func (e TemplateData) withNewTime(subject string) string {
	if e.timeChange() == "" {
		return subject
	}
	return subject + " - NEW TIME " + e.GameTime
}

func (e TemplateData) invitationSubject() string {
	return e.withNewTime("Saturday Bible Park Frisbee " + e.GameDate)
}

func (e TemplateData) signUp() *scoreboard.SignUp {
	return &scoreboard.SignUp{
		Primary: scoreboard.Link{Label: "🙋 I’m in!", URL: e.PlayerURL() + "?in=1"},
		More: []scoreboard.Link{
			{Label: "Me +1", URL: e.PlayerURL() + "?in=2"},
			{Label: "Me +2", URL: e.PlayerURL() + "?in=3"},
			{Label: "More…", URL: e.PlayerURL()},
		},
		ReplyURL: "mailto:" + mail.EmailAddress(e.DiscoEmailAddress).Address() +
			"?subject=" + mailtoEscape("Re: "+e.invitationSubject()) + "&body=in",
	}
}

// Mail clients show a "+" in a mailto link as a plus, not a space.
func mailtoEscape(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}
