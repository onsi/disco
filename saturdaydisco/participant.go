package saturdaydisco

import (
	"strings"

	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/scoreboard"
	"github.com/onsi/say"
)

type Participant struct {
	Address        mail.EmailAddress
	Count          int
	RelevantEmails []mail.Email
}

func (p Participant) dup() Participant {
	emails := []mail.Email{}
	return Participant{
		Address:        p.Address,
		Count:          p.Count,
		RelevantEmails: append(emails, p.RelevantEmails...),
	}
}

func (p Participant) IndentedRelevantEmails() string {
	out := &strings.Builder{}
	for idx, email := range p.RelevantEmails {
		say.Fpiw(out, 2, 100, "%s\n", email.String())
		if idx < len(p.RelevantEmails)-1 {
			say.Fpi(out, 2, "---\n")
		}
	}
	return out.String()
}

type Participants []Participant

func (p Participants) UpdateCount(address mail.EmailAddress, count int, relevantEmail mail.Email) Participants {
	relevantEmails := []mail.Email{}
	if !relevantEmail.IsZero() {
		relevantEmails = append(relevantEmails, relevantEmail)
	}
	for i := range p {
		if p[i].Address.Equals(address) {
			if address.HasExplicitName() {
				p[i].Address = address
			}
			p[i].Count = count
			p[i].RelevantEmails = append(p[i].RelevantEmails, relevantEmails...)
			return p
		}
	}
	return append(p, Participant{
		Address:        address,
		Count:          count,
		RelevantEmails: relevantEmails,
	})
}

func (p Participants) CountFor(address mail.EmailAddress) int {
	for _, participant := range p {
		if participant.Address.Equals(address) {
			return participant.Count
		}
	}
	return 0
}

func (p Participants) Count() int {
	total := 0
	for _, participant := range p {
		total += participant.Count
	}
	return total
}

// Public is all that anyone but the boss may see of who's coming.
func (p Participants) Public() []scoreboard.Player {
	players := []scoreboard.Player{}
	for _, participant := range p {
		if participant.Count > 0 {
			players = append(players, scoreboard.Player{Name: publicName(participant.Address), Count: participant.Count})
		}
	}
	return players
}

// A display name is sometimes the address itself, which other players mustn't see.
func publicName(address mail.EmailAddress) string {
	if name := withoutAddress(address.Name()); name != "" {
		return name
	}
	return withoutAddress(address.Address())
}

func withoutAddress(name string) string {
	const wrapping = `"'“”‘’<>()[] `
	name, _, _ = strings.Cut(strings.Trim(name, wrapping), "@")
	name, _, _ = strings.Cut(name, "<")
	return strings.Trim(name, wrapping)
}

func (p Participants) dup() Participants {
	participants := make(Participants, len(p))
	for i, participant := range p {
		participants[i] = participant.dup()
	}
	return participants
}
