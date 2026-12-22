package saturdaydisco

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	stdlibhtml "html"
	"io"
	"maps"
	"strings"
	"text/template"
	"time"

	"github.com/google/uuid"
	"github.com/onsi/disco/actor"
	"github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	"github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/weather"
	"github.com/onsi/say"
)

//go:embed templates
var templateFS embed.FS

var templates *template.Template

func init() {
	var err error
	templates, err = template.ParseFS(templateFS, "templates/*")
	if err != nil {
		panic(err)
	}
}

const QUORUM = 8

const day = 24 * time.Hour
const RETRY_DELAY = 5 * time.Minute
const ApprovalTime = 4 * time.Hour

const KEY = "saturday-disco"

type SaturdayDiscoState string

const (
	StateInvalid SaturdayDiscoState = `invalid`

	StatePending  SaturdayDiscoState = `pending`
	StatePlanSent SaturdayDiscoState = `plan_sent`

	//invitation
	StateInviteSent SaturdayDiscoState = `invite_sent`

	//waiting for Friday's quorum check
	StateAwaitingCall SaturdayDiscoState = `awaiting_call`

	//gameon/nogame
	StateRequestedGameOnApproval SaturdayDiscoState = `requested_game_on_approval`
	StateRequestedNoGameApproval SaturdayDiscoState = `requested_no_game_approval`

	//end states
	StateNoGameSent   SaturdayDiscoState = `no_game_sent`
	StateGameOnSent   SaturdayDiscoState = `game_on_sent`
	StateReminderSent SaturdayDiscoState = `reminder_sent`
	StateAbort        SaturdayDiscoState = `abort`
)

const (
	legacyStateRequestedInviteApproval SaturdayDiscoState = `requested_invite_approval`
	legacyStateNoInviteSent            SaturdayDiscoState = `no_invite_sent`
	legacyStateRequestedBadgerApproval SaturdayDiscoState = `requested_badger_approval`
	legacyStateBadgerSent              SaturdayDiscoState = `badger_sent`
	legacyStateBadgerNotSent           SaturdayDiscoState = `badger_not_sent`
)

type CommandType string

const (
	CommandPlayerSetCount CommandType = "player_set_count"
	CommandPlayerIgnore   CommandType = "player_ignore"
	CommandPlayerError    CommandType = "player_error"
)

type Command struct {
	CommandType CommandType
	Email       mail.Email

	EmailAddress mail.EmailAddress
	Count        int

	Error error
}

type ProcessedEmailIDs []string

func (p ProcessedEmailIDs) Contains(id string) bool {
	for _, processedID := range p {
		if processedID == id {
			return true
		}
	}
	return false
}

type SaturdayDiscoSnapshot struct {
	State             SaturdayDiscoState `json:"state"`
	Participants      Participants       `json:"participants"`
	NextEvent         time.Time          `json:"next_event"`
	T                 time.Time          `json:"reference_time"`
	ProcessedEmailIDs ProcessedEmailIDs  `json:"processed_email_ids"`
	BossGUID          string             `json:"boss_guid"`
	PlayerGUID        string             `json:"player_guid"`
	Poll              bool               `json:"poll"`
	LastBadgerAt      time.Time          `json:"last_badger_at"`
	Drafts            Drafts             `json:"drafts"`
}

func (s SaturdayDiscoSnapshot) dup() SaturdayDiscoSnapshot {
	return SaturdayDiscoSnapshot{
		State:        s.State,
		Participants: s.Participants.dup(),
		NextEvent:    s.NextEvent,
		T:            s.T,
		BossGUID:     s.BossGUID,
		PlayerGUID:   s.PlayerGUID,
		Poll:         s.Poll,
		LastBadgerAt: s.LastBadgerAt,
		Drafts:       maps.Clone(s.Drafts),

		ProcessedEmailIDs: append(ProcessedEmailIDs{}, s.ProcessedEmailIDs...),
	}
}

type SaturdayDisco struct {
	SaturdayDiscoSnapshot
	w io.Writer

	alarmClock  clock.AlarmClockInt
	outbox      mail.OutboxInt
	interpreter InterpreterInt
	forecaster  weather.ForecasterInt
	db          s3db.S3DBInt
	commandC    chan Command
	dashboardC  chan actor.Request[DashboardCommand, error]
	signUpC     chan actor.Request[PlayerSignUp, signUpVerdict]
	snapshotC   chan chan<- SaturdayDiscoSnapshot
	templateC   chan chan<- TemplateData
	config      config.Config
	ctx         context.Context
	cancel      func()
}

type TemplateData struct {
	GameDate  string
	GameTime  string
	NextEvent string
	SaturdayDiscoSnapshot
	HasQuorum         bool
	GameOn            bool
	GameOff           bool
	Forecast          weather.Forecast
	DiscoEmailAddress string

	Message       string
	Error         error
	EmailDebugKey string
	Attachment    any
}

func (e TemplateData) WithNextEvent(t time.Time) TemplateData {
	e.NextEvent = formatEventTime(t)
	return e
}

func (e TemplateData) WithMessage(format string, args ...any) TemplateData {
	if len(args) == 0 {
		e.Message = format
	} else {
		e.Message = fmt.Sprintf(format, args...)
	}
	return e
}

func (e TemplateData) WithError(err error) TemplateData {
	e.Error = err
	return e
}

func (e TemplateData) WithAttachment(attachment any) TemplateData {
	e.Attachment = attachment
	return e
}

func (e TemplateData) WithEmailDebugKey(key string) TemplateData {
	e.EmailDebugKey = key
	return e
}

func formatEventTime(t time.Time) string {
	return t.In(clock.Timezone).Format("Monday 1/2 3:04pm")
}

func NewSaturdayDisco(config config.Config, w io.Writer, alarmClock clock.AlarmClockInt, outbox mail.OutboxInt, interpreter InterpreterInt, forecaster weather.ForecasterInt, db s3db.S3DBInt) (*SaturdayDisco, error) {
	saturdayDisco := &SaturdayDisco{
		alarmClock:  alarmClock,
		outbox:      outbox,
		interpreter: interpreter,
		forecaster:  forecaster,
		db:          db,
		commandC:    make(chan Command),
		dashboardC:  make(chan actor.Request[DashboardCommand, error]),
		signUpC:     make(chan actor.Request[PlayerSignUp, signUpVerdict]),
		snapshotC:   make(chan chan<- SaturdayDiscoSnapshot),
		templateC:   make(chan chan<- TemplateData),
		w:           w,

		config: config,
	}
	saturdayDisco.ctx, saturdayDisco.cancel = context.WithCancel(context.Background())

	startupMessage := ""
	lastBackup, err := db.FetchObject(KEY)
	if err == s3db.ErrObjectNotFound {
		startupMessage = "No backup found, starting from scratch..."
		saturdayDisco.logi(0, "{{yellow}}%s{{/}}", startupMessage)
		saturdayDisco.reset()
		err = nil
	} else if err != nil {
		startupMessage = fmt.Sprintf("FAILED TO LOAD BACKUP: %s", err.Error())
		saturdayDisco.logi(0, "{{red}}%s{{/}}", startupMessage)
	} else {
		saturdayDisco.logi(0, "{{green}}Loading from Backup...{{/}}")
		snapshot := SaturdayDiscoSnapshot{}
		err = json.Unmarshal(lastBackup, &snapshot)
		if err != nil {
			startupMessage = fmt.Sprintf("FAILED TO UNMARSHAL BACKUP: %s", err.Error())
			saturdayDisco.logi(0, "{{red}}%s{{/}}", startupMessage)
		} else {
			nextSaturday := clock.NextSaturdayAt10Or1030(alarmClock.Time())
			if nextSaturday.After(snapshot.T) {
				startupMessage = "Backup is from a previous week.  Resetting."
				saturdayDisco.logi(0, "{{red}}%s{{/}}", startupMessage)
				saturdayDisco.reset()
			} else {
				startupMessage = "Backup is good.  Spinning up..."
				saturdayDisco.logi(0, "{{green}}%s{{/}}", startupMessage)
				saturdayDisco.resume(snapshot)
			}
		}
	}

	if err != nil {
		outbox.SendEmail(saturdayDisco.emailForBoss("startup_error", TemplateData{
			Error: errors.New(startupMessage),
		}))
		return nil, err
	}

	saturdayDisco.backup() //the dashboard link in the startup email must be the one that persists
	outbox.SendEmail(saturdayDisco.emailForBoss("startup", saturdayDisco.emailData().WithMessage("%s", startupMessage)))

	go saturdayDisco.dance()
	return saturdayDisco, nil
}

// A snapshot with no boss GUID predates the poll option: once its invitation went out, it was a poll week.
func (s *SaturdayDisco) resume(snapshot SaturdayDiscoSnapshot) {
	s.SaturdayDiscoSnapshot = snapshot
	if s.BossGUID == "" {
		s.BossGUID = uuid.New().String()
		switch snapshot.State {
		case StateInvalid, StatePending, legacyStateRequestedInviteApproval, legacyStateNoInviteSent:
		default:
			s.Poll = true
		}
	}
	if s.PlayerGUID == "" {
		s.PlayerGUID = uuid.New().String()
	}

	switch snapshot.State {
	case legacyStateRequestedInviteApproval:
		s.transitionTo(StatePending)
	case legacyStateNoInviteSent:
		s.transitionTo(StateNoGameSent)
	case legacyStateRequestedBadgerApproval, legacyStateBadgerSent, legacyStateBadgerNotSent:
		s.transitionTo(StateAwaitingCall)
	default:
		s.alarmClock.SetAlarm(s.NextEvent)
	}
}

func (s *SaturdayDisco) Stop() {
	s.cancel()
	s.alarmClock.Stop()
}

// called asynchronously by the server
func (s *SaturdayDisco) HandleIncomingEmail(email mail.Email) {
	go func() {
		s.processEmail(email)
	}()
}

func (s *SaturdayDisco) GetSnapshot() SaturdayDiscoSnapshot {
	c := make(chan SaturdayDiscoSnapshot)
	s.snapshotC <- c
	return <-c
}

func (s *SaturdayDisco) TemplateData() TemplateData {
	c := make(chan TemplateData)
	s.templateC <- c
	return <-c
}

func (s *SaturdayDisco) hasQuorum() bool {
	return s.Participants.Count() >= QUORUM
}

func (s *SaturdayDisco) log(format string, args ...any) {
	s.logi(0, format, args...)
}

func (s *SaturdayDisco) logi(i uint, format string, args ...any) {
	out := say.F("{{gray}}[%s]{{/}} SaturdayDisco: ", s.alarmClock.Time().Format("1/2 3:04:05pm"))
	out += say.Fi(i, format, args...) + "\n"
	s.w.Write([]byte(out))
}

func (s *SaturdayDisco) emailData() TemplateData {
	forecast, err := s.forecaster.ForecastFor(s.T)
	if err != nil {
		s.logi(0, "{{red}}failed to fetch forecast: %s{{/}}", err.Error())
		forecast = weather.Forecast{}
	}
	return TemplateData{
		GameDate:              s.T.Format("1/2"),
		GameTime:              s.T.Format("3:04pm"),
		SaturdayDiscoSnapshot: s.SaturdayDiscoSnapshot.dup(),
		DiscoEmailAddress:     s.config.SaturdayDiscoEmail.String(),
		HasQuorum:             s.hasQuorum(),
		GameOn:                s.State == StateGameOnSent || s.State == StateReminderSent,
		GameOff:               s.State == StateNoGameSent,
		Forecast:              forecast,
	}.WithNextEvent(s.NextEvent)
}

func renderSubject(name string, data TemplateData) string {
	b := &strings.Builder{}
	templates.ExecuteTemplate(b, name+"_subject", data)
	return b.String()
}

func renderBody(name string, data TemplateData) string {
	b := &strings.Builder{}
	templates.ExecuteTemplate(b, name+"_body", data)
	return b.String()
}

func (s *SaturdayDisco) emailForBoss(name string, data TemplateData, previews ...scoreboard.ListEmail) mail.Email {
	email := mail.E().
		WithFrom(s.config.SaturdayDiscoEmail).
		WithTo(s.config.BossEmail).
		WithSubject(renderSubject(name, data)).
		WithBody(mail.Markdown(renderBody(name, data)))
	for _, preview := range previews {
		heading := strings.Title(preview.Label) + " Email - Subject: " + preview.Subject
		// The subject is the boss's own words, which markdown would rewrite.
		email = email.
			AndBody(mail.Rendered{Text: "---\n\n" + heading, HTML: "<hr>\n\n<p><strong>" + stdlibhtml.EscapeString(heading) + "</strong></p>\n"}).
			AndBody(preview.Design.Body())
	}
	return email
}

func (s *SaturdayDisco) emailForList(email scoreboard.ListEmail) mail.Email {
	return mail.E().
		WithFrom(s.config.SaturdayDiscoEmail).
		WithTo(s.config.SaturdayDiscoList).
		WithSubject(email.Subject).
		WithBody(email.Design.Body())
}

func (s *SaturdayDisco) dance() {
	s.log("{{green}}on the dance floor{{/}}")
	for {
		select {
		case <-s.ctx.Done():
			s.log("{{green}}leaving the dance floor{{/}}")
			return
		case <-s.alarmClock.C():
			s.log("{{yellow}}alarm clock triggered{{/}}")
			s.performNextEvent()
			s.backup()
		case command := <-s.commandC:
			s.log("{{yellow}}received a command{{/}}")
			s.handleCommand(command)
			s.backup()
		case request := <-s.dashboardC:
			s.log("{{yellow}}received a dashboard command{{/}}")
			err := s.handleDashboardCommand(request.Command)
			s.backup()
			request.Reply <- err
		case request := <-s.signUpC:
			s.log("{{yellow}}received a sign-up{{/}}")
			changed, err := s.handlePlayerSignUp(request.Command)
			if err == nil {
				s.backup()
			}
			data := s.emailData()
			request.Reply <- signUpVerdict{data: data, err: err}
			if changed {
				// Sent off the actor so that no page load or sign-up ever queues behind the mail API.
				go s.sendEmailWithNoTransition(s.emailForBoss("player_signup", data.WithAttachment(request.Command)))
			}
		case c := <-s.templateC:
			c <- s.emailData()
		case c := <-s.snapshotC:
			c <- s.SaturdayDiscoSnapshot.dup()
		}
	}
}

func (s *SaturdayDisco) backup() {
	s.log("{{yellow}}backing up...{{/}}")
	data, err := json.Marshal(s.SaturdayDiscoSnapshot)
	if err != nil {
		s.log("{{red}}failed to marshal backup: %s{{/}}", err.Error())
		return
	}
	err = s.db.PutObject(KEY, data)
	if err != nil {
		s.log("{{red}}failed to backup: %s{{/}}", err.Error())
		return
	}
	s.log("{{green}}backed up{{/}}")
}

func (s *SaturdayDisco) processEmail(email mail.Email) {
	s.logi(0, "{{yellow}}Processing Email:{{/}}")
	s.logi(1, "Email: %s", email.String())
	if email.From.Equals(s.config.SaturdayDiscoEmail) || email.From.Equals(s.config.BossEmail) {
		return
	}

	snapshot := s.GetSnapshot()
	if !snapshot.Poll {
		s.logi(1, "{{yellow}}no poll this week, ignoring this e-mail{{/}}")
		return
	}

	c, err := s.interpreter.InterpretEmail(email, snapshot.Participants.CountFor(email.From))
	if err != nil {
		c = Command{Email: email, CommandType: CommandPlayerError, Error: err}
		s.logi(1, "{{red}}unable to extract command from email: %s - %s{{/}}", c.CommandType, c.Error.Error())
	}

	s.commandC <- c
}

func (s *SaturdayDisco) thursdayCall() time.Time {
	return s.T.Add(-2*day + 4*time.Hour) //Thursday, 2pm
}

func (s *SaturdayDisco) fridayCall() time.Time {
	return s.T.Add(-day - 4*time.Hour) //Friday, 6am
}

func (s *SaturdayDisco) transitionTo(state SaturdayDiscoState) {
	switch state {
	case StatePending:
		s.NextEvent = s.T.Add(-4*day - 4*time.Hour) //Tuesday, 6am
	case StateInviteSent:
		s.NextEvent = s.thursdayCall()
	case StatePlanSent, StateAwaitingCall:
		s.NextEvent = s.fridayCall()
	case StateRequestedGameOnApproval, StateRequestedNoGameApproval:
		s.NextEvent = s.alarmClock.Time().Add(ApprovalTime) //you get 4 hours to reply, Boss
	case StateGameOnSent:
		s.NextEvent = s.T.Add(-4 * time.Hour) //Saturday, 6am
	case StateNoGameSent, StateReminderSent, StateAbort:
		s.NextEvent = s.T.Add(2 * time.Hour) //Saturday, 12pm is when we reset
	}
	s.State = state
	if !s.NextEvent.IsZero() {
		s.alarmClock.SetAlarm(s.NextEvent)
	}
}

func (s *SaturdayDisco) performNextEvent() {
	data := s.emailData()
	switch s.State {
	case StatePending:
		s.logi(1, "{{coral}}sending the plan to the boss{{/}}")
		s.sendEmail(s.emailForBoss("plan", data), StatePlanSent, s.retryNextEventErrorHandler)
	case StatePlanSent:
		s.logi(1, "{{green}}no poll, sending game-on{{/}}")
		s.sendEmail(s.emailForList(data.gameOnEmail()),
			StateGameOnSent, s.retryNextEventErrorHandler)
	case StateInviteSent:
		if s.hasQuorum() {
			s.logi(1, "{{green}}we have quorum, waiting for the Friday call{{/}}")
			s.transitionTo(StateAwaitingCall)
		} else {
			s.logi(1, "{{coral}}we're short, nudging the boss about a badger{{/}}")
			s.sendEmail(s.emailForBoss("badger_nudge", data.WithNextEvent(s.fridayCall()), data.badgerEmail()),
				StateAwaitingCall, s.retryNextEventErrorHandler)
		}
	case StateAwaitingCall:
		if s.hasQuorum() {
			s.logi(1, "{{coral}}we have quorum!  asking for permission to send game-on{{/}}")
			s.askBossForGameOn(data, s.retryNextEventErrorHandler)
		} else {
			s.logi(1, "{{coral}}we still don't have quorum.  asking for permission to send no-game{{/}}")
			s.askBossForNoGame(data, s.retryNextEventErrorHandler)
		}
	case StateRequestedGameOnApproval:
		if s.hasQuorum() {
			s.logi(1, "{{green}}we have quorum and time's up! sending game-on{{/}}")
			s.sendEmail(s.emailForList(data.gameOnEmail()),
				StateGameOnSent, s.retryNextEventErrorHandler)
		} else {
			s.logi(1, "{{coral}}we lost quorum.  asking for permission to send no-game{{/}}")
			s.askBossForNoGame(data, s.retryNextEventErrorHandler)
		}
	case StateRequestedNoGameApproval:
		if s.hasQuorum() {
			s.logi(1, "{{coral}}we have quorum!  asking for permission to send game-on{{/}}")
			s.askBossForGameOn(data, s.retryNextEventErrorHandler)
		} else {
			s.logi(1, "{{green}}time's up, sending no-game e-mail{{/}}")
			s.sendEmail(s.emailForList(data.noGameEmail()),
				StateNoGameSent, s.retryNextEventErrorHandler)
		}
	case StateGameOnSent:
		s.sendEmail(s.emailForList(data.reminderEmail()), StateReminderSent, s.retryNextEventErrorHandler)
	case StateNoGameSent, StateReminderSent, StateAbort:
		s.reset()
	}
}

func (s *SaturdayDisco) askBossForGameOn(data TemplateData, onFailure func(mail.Email, error)) error {
	return s.sendEmail(s.emailForBoss("request_game_on_approval", data.WithNextEvent(s.alarmClock.Time().Add(ApprovalTime)), data.gameOnEmail(), data.noGameEmail()),
		StateRequestedGameOnApproval, onFailure)
}

func (s *SaturdayDisco) askBossForNoGame(data TemplateData, onFailure func(mail.Email, error)) error {
	return s.sendEmail(s.emailForBoss("request_no_game_approval", data.WithNextEvent(s.alarmClock.Time().Add(ApprovalTime)), data.noGameEmail()),
		StateRequestedNoGameApproval, onFailure)
}

func (s *SaturdayDisco) handleCommand(command Command) {
	if command.Email.MessageID != "" {
		if s.ProcessedEmailIDs.Contains(command.Email.MessageID) {
			s.logi(1, "{{coral}}I've already processed this email (id: %s).  Ignoring.{{/}}", command.Email.MessageID)
			return
		}
		defer func() {
			s.ProcessedEmailIDs = append(s.ProcessedEmailIDs, command.Email.MessageID)
		}()
	}
	switch command.CommandType {
	case CommandPlayerSetCount:
		if !s.Poll {
			s.logi(1, "{{yellow}}no poll this week, ignoring this count{{/}}")
			return
		}
		s.logi(1, "{{green}}player sent a message signing up.{{/}}")
		s.logi(2, "{{gray}}Setting %s to %d{{/}}", command.EmailAddress, command.Count)
		s.Participants = s.Participants.UpdateCount(command.EmailAddress, command.Count, command.Email)
		s.sendEmailWithNoTransition(command.Email.Forward(s.config.SaturdayDiscoEmail, s.config.BossEmail,
			mail.Markdown(renderBody("forward_player_count", s.emailData().WithMessage("%d", command.Count).WithAttachment(command.EmailAddress).WithEmailDebugKey(command.Email.DebugKey)))))
	case CommandPlayerIgnore:
		s.logi(1, "{{yellow}}ignoring this e-mail{{/}}")
	case CommandPlayerError:
		s.logi(1, "{{red}}encountered an error while processing a player command: %s{{/}}", command.Error.Error())
		s.sendEmailWithNoTransition(command.Email.Forward(s.config.SaturdayDiscoEmail, s.config.BossEmail,
			renderBody("error_player_command", s.emailData().WithError(command.Error))))
	}
}

func (s *SaturdayDisco) retryNextEventErrorHandler(email mail.Email, err error) {
	s.outbox.SendEmail(mail.Email{
		From:    s.config.SaturdayDiscoEmail,
		To:      []mail.EmailAddress{s.config.BossEmail},
		Subject: "Help!",
		Text:    fmt.Sprintf("Saturday Disco failed to send an e-mail during an event transition.\n\n%s\n\nTrying to send:\n\n%s\n\nPlease help!", err.Error(), email.String()),
	})
	s.alarmClock.SetAlarm(s.alarmClock.Time().Add(RETRY_DELAY))
}

// A nil onFailure leaves reporting the error to the caller.
func (s *SaturdayDisco) sendEmail(email mail.Email, successState SaturdayDiscoState, onFailure func(mail.Email, error)) error {
	err := s.outbox.SendEmail(email)
	if err != nil {
		s.logi(1, "{{red}}failed to send e-mail: %s{{/}}", err.Error())
		s.logi(2, "current state: %s", s.State)
		s.logi(2, "target state: %s", successState)
		s.logi(2, "email: %s", email)

		if onFailure != nil {
			onFailure(email, err)
		}
		return err
	}
	s.transitionTo(successState)
	return nil
}

func (s *SaturdayDisco) sendEmailWithNoTransition(email mail.Email) error {
	err := s.outbox.SendEmail(email)
	if err != nil {
		s.logi(1, "{{red}}failed to send e-mail: %s{{/}}", err.Error())
		s.logi(2, "email: %s", email)
	}
	return err
}

func (s *SaturdayDisco) reset() {
	s.alarmClock.Stop()
	s.State = StateInvalid
	s.Participants = Participants{}
	s.T = clock.NextSaturdayAt10Or1030(s.alarmClock.Time())
	s.NextEvent = time.Time{}
	s.ProcessedEmailIDs = ProcessedEmailIDs{}
	s.BossGUID = uuid.New().String()
	s.PlayerGUID = uuid.New().String()
	s.Poll = false
	s.LastBadgerAt = time.Time{}
	s.Drafts = nil
	s.transitionTo(StatePending)
}
