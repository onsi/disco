package saturdaydisco

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"github.com/onsi/disco/mail"
)

const MaxSignUpCount = 20

const maxPlayerNameLength = 100
const maxPlayerEmailLength = 254

// Far narrower than what mail allows, so an address can't carry markdown, HTML or a second address.
var playerEmailPattern = regexp.MustCompile(`^[A-Za-z0-9._%+'-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

type Player struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// NewPlayer cleans up what a player typed: the name ends up in markdown e-mails to the whole list.
func NewPlayer(name string, email string) (Player, error) {
	player := Player{Name: cleanPlayerName(name), Email: strings.TrimSpace(email)}
	if !strings.ContainsFunc(player.Name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return Player{}, errors.New("Please tell us your name")
	}
	if len(player.Email) > maxPlayerEmailLength || !playerEmailPattern.MatchString(player.Email) {
		return Player{}, errors.New("That doesn't look like an e-mail address")
	}
	return player, nil
}

func (p Player) Address() mail.EmailAddress {
	return mail.EmailAddress(p.Name + " <" + p.Email + ">")
}

func cleanPlayerName(name string) string {
	kept := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsLetter(r), unicode.IsMark(r), unicode.IsDigit(r), strings.ContainsRune("'’-.", r):
			return r
		}
		return -1
	}, name)
	cleaned := []rune(strings.Join(strings.Fields(kept), " "))
	if len(cleaned) > maxPlayerNameLength {
		cleaned = cleaned[:maxPlayerNameLength]
	}
	return strings.TrimSpace(string(cleaned))
}

type PlayerSignUp struct {
	Player
	Count int
}

type signUpVerdict struct {
	data TemplateData
	err  error
}

func (s *SaturdayDisco) HandlePlayerSignUp(name string, email string, count int) (Player, TemplateData, error) {
	player, err := NewPlayer(name, email)
	if err != nil {
		return Player{}, TemplateData{}, err
	}
	verdict, err := askActor(s.ctx, s.signUpC, PlayerSignUp{Player: player, Count: count})
	if err != nil {
		return Player{}, TemplateData{}, err
	}
	return player, verdict.data, verdict.err
}

func (s *SaturdayDisco) handlePlayerSignUp(signUp PlayerSignUp) (changed bool, err error) {
	switch {
	case s.State == StateNoGameSent:
		return false, errors.New("This week's game has been called off")
	case !s.Poll:
		return false, errors.New("There's no sign-up this week")
	case signUp.Count < 0 || signUp.Count > MaxSignUpCount:
		return false, errors.New("Please pick a number from 0 to 20")
	}
	s.logi(1, "{{green}}player signed up on the web.{{/}}")
	s.logi(2, "{{gray}}Setting %s to %d{{/}}", signUp.Address(), signUp.Count)
	changed = s.Participants.CountFor(signUp.Address()) != signUp.Count
	s.Participants = s.Participants.UpdateCount(signUp.Address(), signUp.Count, mail.Email{})
	return changed, nil
}

func (e TemplateData) PlayerURL() string {
	return "https://www.sedenverultimate.net/saturday/" + e.PlayerGUID
}

func (e TemplateData) playerStatus() string {
	switch {
	case e.State == StateNoGameSent:
		return "no_game"
	case !e.Poll:
		return "no_poll"
	case e.GameOn:
		return "game_on"
	}
	return "open"
}

// A display name is sometimes the address itself, which other players mustn't see.
func publicName(address mail.EmailAddress) string {
	name, _, _ := strings.Cut(address.Name(), "@")
	return strings.Trim(name, `"<> `)
}

// JSONForPlayer goes to anyone on the list, so everyone but the remembered player appears by first name and count alone.
func (e TemplateData) JSONForPlayer(you *Player) string {
	players := []map[string]any{}
	for _, participant := range e.Participants {
		if participant.Count > 0 {
			players = append(players, map[string]any{"name": publicName(participant.Address), "count": participant.Count})
		}
	}

	var remembered map[string]any
	if you != nil {
		remembered = map[string]any{"name": you.Name, "email": you.Email, "count": nil}
		for _, participant := range e.Participants {
			if participant.Address.Equals(you.Address()) {
				remembered["count"] = participant.Count
			}
		}
	}

	out, _ := json.Marshal(map[string]any{
		"guid":     e.PlayerGUID,
		"gameDate": e.GameDate,
		"gameTime": e.GameTime,
		"forecast": e.Forecast,
		"status":   e.playerStatus(),
		"total":    e.Participants.Count(),
		"players":  players,
		"you":      remembered,
	})
	return string(out)
}
