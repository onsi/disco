package saturdaydisco

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/onsi/disco/clock"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/scoreboard"
)

type EmailName string

const (
	EmailInvitation EmailName = "invitation"
	EmailBadger     EmailName = "badger"
	EmailGameOn     EmailName = "game_on"
	EmailNoGame     EmailName = "no_game"
	EmailReminder   EmailName = "reminder"
)

// Drafts holds only the emails the boss customized.
type Drafts map[EmailName]scoreboard.Draft

type editableEmail struct {
	name   EmailName
	label  string
	render func(TemplateData) listEmail
}

var editableEmails = []editableEmail{
	{EmailInvitation, "Invitation", TemplateData.invitationEmail},
	{EmailBadger, "Badger", TemplateData.badgerEmail},
	{EmailGameOn, "Game on", TemplateData.gameOnEmail},
	{EmailNoGame, "No game", TemplateData.noGameEmail},
	{EmailReminder, "Reminder", TemplateData.reminderEmail},
}

func editableEmailNamed(name EmailName) (editableEmail, error) {
	for _, email := range editableEmails {
		if email.name == name {
			return email, nil
		}
	}
	return editableEmail{}, fmt.Errorf("unknown email: %q", name)
}

type listEmail struct {
	name    string
	subject string
	design  scoreboard.Email
}

func (l listEmail) preview() Preview {
	return Preview{Subject: l.subject, HTML: l.design.HTML()}
}

func (e TemplateData) invitationEmail() listEmail {
	design := e.gameDesign(scoreboard.Asking, "🥏", "Who’s in?")
	design.SignUp = e.signUp()
	return listEmail{name: "Invitation Email", subject: e.invitationSubject(), design: design.WithDraft(e.Drafts[EmailInvitation])}
}

func (e TemplateData) badgerEmail() listEmail {
	design := e.gameDesign(scoreboard.Asking, "📣", "Last call!")
	design.Tagline = e.playersNeeded()
	design.SignUp = e.signUp()
	design.Players = e.publicPlayers()
	design.Postscript = missedReply
	return listEmail{name: "Badger Email", subject: e.withNewTime("Last Call! " + e.GameDate), design: design.WithDraft(e.Drafts[EmailBadger])}
}

func (e TemplateData) gameOnEmail() listEmail {
	design := e.gameDesign(scoreboard.GameOn, "🎉", "GAME ON!")
	design.Players = e.publicPlayers()
	return listEmail{name: "Game On Email", subject: e.withNewTime("GAME ON THIS SATURDAY! " + e.GameDate), design: design.WithDraft(e.Drafts[EmailGameOn])}
}

func (e TemplateData) reminderEmail() listEmail {
	design := e.gameDesign(scoreboard.GameOn, "🥏", "Game on TODAY!")
	design.Players = e.publicPlayers()
	return listEmail{name: "Reminder Email", subject: e.withNewTime("Reminder: GAME ON TODAY! " + e.GameDate), design: design.WithDraft(e.Drafts[EmailReminder])}
}

func (e TemplateData) noGameEmail() listEmail {
	design := e.design(scoreboard.NoGame, "😕", "No game")
	design.Lede = "We’ll try again next week!"
	if e.Poll {
		design.Players = e.publicPlayers()
		design.Players.Celebrate = false
		design.Postscript = missedReply
	}
	return listEmail{name: "No Game Email", subject: "No Saturday Game This Week " + e.GameDate, design: design.WithDraft(e.Drafts[EmailNoGame])}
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
	design.Where = &scoreboard.Link{Label: "James Bible Park", URL: "https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9"}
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
