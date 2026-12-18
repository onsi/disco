package saturdaydisco

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/onsi/disco/clock"
	"github.com/onsi/disco/mail"
)

type DashboardCommandType string

const (
	DashboardRunPoll  DashboardCommandType = "run_poll"
	DashboardApprove  DashboardCommandType = "approve"
	DashboardDeny     DashboardCommandType = "deny"
	DashboardDelay    DashboardCommandType = "delay"
	DashboardGameOn   DashboardCommandType = "game_on"
	DashboardNoGame   DashboardCommandType = "no_game"
	DashboardPause    DashboardCommandType = "pause"
	DashboardReset    DashboardCommandType = "reset"
	DashboardSetCount DashboardCommandType = "set_count"
	DashboardBadger   DashboardCommandType = "badger"
)

type DashboardCommand struct {
	CommandType DashboardCommandType `json:"commandType"`
	// State is the state the page was showing when the boss answered an ask.
	State        SaturdayDiscoState `json:"state"`
	Message      string             `json:"message"`
	Hours        int                `json:"hours"`
	EmailAddress mail.EmailAddress  `json:"emailAddress"`
	Count        int                `json:"count"`
}

type dashboardRequest struct {
	command DashboardCommand
	reply   chan error
}

// HandleDashboardCommand runs the command on the actor and returns its verdict: a refused command changes nothing.
func (s *SaturdayDisco) HandleDashboardCommand(command DashboardCommand) error {
	reply := make(chan error, 1)
	select {
	case s.dashboardC <- dashboardRequest{command: command, reply: reply}:
	case <-s.ctx.Done():
		return errors.New("Disco is shutting down")
	}
	select {
	case err := <-reply:
		return err
	case <-s.ctx.Done():
		return errors.New("Disco is shutting down")
	}
}

func isAsk(state SaturdayDiscoState) bool {
	return state == StateRequestedGameOnApproval || state == StateRequestedNoGameApproval
}

func (s SaturdayDiscoSnapshot) badgerAllowed() bool {
	switch s.State {
	case StateGameOnSent, StateReminderSent, StateNoGameSent:
		return false
	}
	return s.Poll
}

func (s *SaturdayDisco) handleDashboardCommand(command DashboardCommand) error {
	message := strings.TrimSpace(command.Message)
	switch command.CommandType {
	case DashboardRunPoll:
		return s.runPoll(message)
	case DashboardApprove, DashboardDeny:
		if err := s.checkAsk(command.State); err != nil {
			return err
		}
		return s.answerAsk(command.CommandType == DashboardApprove, message)
	case DashboardDelay:
		if err := s.checkAsk(command.State); err != nil {
			return err
		}
		if command.Hours <= 0 {
			return fmt.Errorf("a delay must be for more than 0 hours, not %d", command.Hours)
		}
		s.logi(1, "{{green}}boss says to delay the next event by %d hours{{/}}", command.Hours)
		s.NextEvent = s.NextEvent.Add(time.Duration(command.Hours) * time.Hour)
		s.alarmClock.SetAlarm(s.NextEvent)
		return nil
	case DashboardGameOn:
		s.logi(1, "{{green}}boss has asked me to send game-on{{/}}")
		return s.sendEmail(s.emailForList("game_on", s.emailData().WithMessage("%s", message)), StateGameOnSent, nil)
	case DashboardNoGame:
		s.logi(1, "{{red}}boss has asked me to send no-game{{/}}")
		return s.sendEmail(s.emailForList("no_game", s.emailData().WithMessage("%s", message)), StateNoGameSent, nil)
	case DashboardBadger:
		if !s.Poll {
			return errors.New("there is no poll this week, so there is no one to badger")
		}
		if !s.badgerAllowed() {
			return fmt.Errorf("it's too late to badger the list (state: %s)", s.State)
		}
		s.logi(1, "{{green}}boss has asked me to send a badger{{/}}")
		if err := s.sendEmailWithNoTransition(s.emailForList("badger", s.emailData().WithMessage("%s", message))); err != nil {
			return err
		}
		s.LastBadgerAt = s.alarmClock.Time()
		return nil
	case DashboardPause:
		if s.State == StateAbort {
			return errors.New("Disco is already paused")
		}
		s.logi(1, "{{red}}boss has asked me to pause{{/}}")
		s.transitionTo(StateAbort)
		return nil
	case DashboardReset:
		s.logi(1, "{{red}}BOSS IS RESETTING THE SYSTEM.  HOLD ON TO YOUR BUTTS.{{/}}")
		guid := s.BossGUID
		s.reset()
		s.BossGUID = guid
		return nil
	case DashboardSetCount:
		if !s.Poll {
			return errors.New("there is no poll this week, so there are no counts to set")
		}
		if command.Count < 0 {
			return fmt.Errorf("a count can't be negative: %d", command.Count)
		}
		if strings.TrimSpace(command.EmailAddress.Address()) == "" {
			return errors.New("an e-mail address is required")
		}
		s.logi(1, "{{green}}boss has asked me to adjust a participant count{{/}}")
		s.logi(2, "{{gray}}Setting %s to %d{{/}}", command.EmailAddress, command.Count)
		s.Participants = s.Participants.UpdateCount(command.EmailAddress, command.Count, mail.Email{})
		return nil
	}
	return fmt.Errorf("unknown command: %q", command.CommandType)
}

func (s *SaturdayDisco) checkAsk(pageState SaturdayDiscoState) error {
	if pageState != s.State {
		return fmt.Errorf("this page is out of date: Disco is now in state %s, not %s.  Reload the page", s.State, pageState)
	}
	if !isAsk(s.State) {
		return fmt.Errorf("Disco isn't waiting on you right now (state: %s)", s.State)
	}
	return nil
}

func (s *SaturdayDisco) runPoll(message string) error {
	if s.State != StatePending && s.State != StatePlanSent {
		return fmt.Errorf("it's too late to run a poll (state: %s)", s.State)
	}
	state := StateInviteSent
	if !s.alarmClock.Time().Before(s.thursdayCall()) {
		state = StateAwaitingCall
	}
	s.logi(1, "{{green}}boss is running a poll, sending invitation e-mail{{/}}")
	err := s.sendEmail(s.emailForList("invitation", s.emailData().WithMessage("%s", message)), state, nil)
	if err != nil {
		return err
	}
	s.Poll = true
	return nil
}

func (s *SaturdayDisco) answerAsk(approved bool, message string) error {
	data := s.emailData().WithMessage("%s", message)
	switch s.State {
	case StateRequestedGameOnApproval:
		if !approved {
			s.logi(1, "{{green}}boss says it's not ok to send game on, sending no-game e-mail{{/}}")
			return s.sendEmail(s.emailForList("no_game", data), StateNoGameSent, nil)
		}
		if s.hasQuorum() {
			s.logi(1, "{{green}}boss says it's ok to send game on, sending game-on e-mail{{/}}")
			return s.sendEmail(s.emailForList("game_on", data), StateGameOnSent, nil)
		}
		s.logi(1, "{{red}}boss says it's ok to send game on, but we don't have quorum, asking about no-game instead{{/}}")
		return s.askBossForNoGame(data, nil)
	case StateRequestedNoGameApproval:
		if s.hasQuorum() {
			s.logi(1, "{{red}}boss answered the no-game ask, but we have quorum now, asking about game-on instead{{/}}")
			return s.askBossForGameOn(data, nil)
		}
		if approved {
			s.logi(1, "{{green}}boss says it's ok to send no game, sending no-game e-mail{{/}}")
			return s.sendEmail(s.emailForList("no_game", data), StateNoGameSent, nil)
		}
		s.logi(1, "{{green}}boss says not to send the no-game email so i'm pausing{{/}}")
		s.transitionTo(StateAbort)
	}
	return nil
}

func (e TemplateData) BossURL() string {
	return "https://www.sedenverultimate.net/saturday/" + e.BossGUID
}

func (e TemplateData) Recommendation() Recommendation {
	return Recommend(e.Forecast)
}

func (e TemplateData) StateName() string {
	return strings.ReplaceAll(string(e.State), "_", " ")
}

func (e TemplateData) FridayCall() string {
	return formatEventTime(e.T.Add(-day - 4*time.Hour))
}

func (e TemplateData) Quorum() int {
	return QUORUM
}

func (e TemplateData) LastBadger() string {
	if e.LastBadgerAt.IsZero() {
		return ""
	}
	return formatEventTime(e.LastBadgerAt)
}

func (e TemplateData) WhatsNext() string {
	switch e.State {
	case StatePending:
		return fmt.Sprintf("The plan comes to you %s.  With no poll, game on goes to the list %s", e.NextEvent, e.FridayCall())
	case StatePlanSent:
		return fmt.Sprintf("Game on goes to the list %s", e.NextEvent)
	case StateInviteSent:
		return fmt.Sprintf("The poll is running.  I'll check for quorum %s, and only nudge you about a badger if we're short", e.NextEvent)
	case StateRequestedGameOnApproval:
		return fmt.Sprintf("Waiting on you: call game on?  It sends on its own %s", e.NextEvent)
	case StateRequestedNoGameApproval:
		return fmt.Sprintf("Waiting on you: call no game?  It sends on its own %s", e.NextEvent)
	case StateAwaitingCall:
		return fmt.Sprintf("I'll check for quorum %s, then ask you to call game on or no game", e.NextEvent)
	case StateGameOnSent:
		return fmt.Sprintf("Game on is out.  The reminder goes to the list %s", e.NextEvent)
	case StateReminderSent:
		return fmt.Sprintf("The reminder is out.  Disco resets %s", e.NextEvent)
	case StateNoGameSent:
		return fmt.Sprintf("No game is out.  Disco resets %s", e.NextEvent)
	case StateAbort:
		return "Paused.  Nothing more goes out automatically this week"
	}
	return "Starting up"
}

type Allowed struct {
	RunPoll  bool `json:"runPoll"`
	Approve  bool `json:"approve"`
	Deny     bool `json:"deny"`
	Delay    bool `json:"delay"`
	GameOn   bool `json:"gameOn"`
	NoGame   bool `json:"noGame"`
	Pause    bool `json:"pause"`
	Reset    bool `json:"reset"`
	SetCount bool `json:"setCount"`
	Badger   bool `json:"badger"`
}

func (e TemplateData) Allowed() Allowed {
	ask := isAsk(e.State)
	return Allowed{
		RunPoll:  e.State == StatePending || e.State == StatePlanSent,
		Approve:  ask,
		Deny:     ask,
		Delay:    ask,
		GameOn:   true,
		NoGame:   true,
		Pause:    e.State != StateAbort,
		Reset:    true,
		SetCount: e.Poll,
		Badger:   e.badgerAllowed(),
	}
}

type Preview struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

func (e TemplateData) preview(name string) Preview {
	e.Message = ""
	return Preview{
		Subject: renderSubject(name, e),
		HTML:    mail.E().WithBody(mail.Markdown(renderBody(name, e))).HTML,
	}
}

func (e TemplateData) Previews() map[string]Preview {
	previews := map[string]Preview{
		"gameOn": e.preview("game_on"),
		"noGame": e.preview("no_game"),
	}
	if e.Allowed().RunPoll {
		previews["invitation"] = e.preview("invitation")
	}
	if e.Allowed().Badger {
		previews["badger"] = e.preview("badger")
	}
	return previews
}

func (e TemplateData) JSONForBoss() string {
	participants := []map[string]any{}
	for _, participant := range e.Participants {
		emails := []map[string]any{}
		for _, email := range participant.RelevantEmails {
			emails = append(emails, map[string]any{
				"from":    email.From,
				"subject": email.Subject,
				"date":    email.Date,
				"text":    email.Text,
			})
		}
		participants = append(participants, map[string]any{
			"address": participant.Address,
			"name":    participant.Address.Name(),
			"count":   participant.Count,
			"emails":  emails,
		})
	}

	ask := ""
	switch e.State {
	case StateRequestedGameOnApproval:
		ask = "game_on"
	case StateRequestedNoGameApproval:
		ask = "no_game"
	}

	out, _ := json.Marshal(map[string]any{
		"state":          e.State,
		"poll":           e.Poll,
		"ask":            ask,
		"bossGuid":       e.BossGUID,
		"bossUrl":        e.BossURL(),
		"gameDate":       e.GameDate,
		"gameTime":       e.GameTime,
		"forecast":       e.Forecast,
		"recommendation": e.Recommendation(),
		"whatsNext":      e.WhatsNext(),
		"nextEvent":      e.NextEvent,
		"lastBadgerAt":   e.LastBadger(),
		"nextEventAt":    e.SaturdayDiscoSnapshot.NextEvent.In(clock.Timezone).Format(time.RFC3339),
		"allowed":        e.Allowed(),
		"participants":   participants,
		"total":          e.Participants.Count(),
		"hasQuorum":      e.HasQuorum,
		"quorum":         e.Quorum(),
		"previews":       e.Previews(),
	})
	return string(out)
}
