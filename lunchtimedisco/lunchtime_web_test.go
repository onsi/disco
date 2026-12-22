package lunchtimedisco_test

import (
	"time"

	"github.com/labstack/echo/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/giphy"
	"github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	"github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/server"
	"github.com/onsi/disco/weather"
)

// lunchtimeWeb is a freshly booted disco, on the Sunday before the week of 9/25, served to the browser
type lunchtimeWeb struct {
	conf       config.Config
	outbox     *mail.FakeOutbox
	clock      *clockpkg.FakeAlarmClock
	forecaster *weather.FakeForecaster
	disco      *lunchtimedisco.LunchtimeDisco
	gifs       *giphy.FakeClient
	db         *s3db.FakeS3DB
	bossURL    string
}

func serveLunchtimeDisco() *lunchtimeWeb {
	GinkgoHelper()
	web := &lunchtimeWeb{
		conf: config.Config{
			BossEmail:                  "Boss <boss@example.com>",
			LunchtimeDiscoEmail:        "Disco <lunchtime-disco@sedenverultimate.net>",
			LunchtimeDiscoList:         "southeast-denver-lunchtime-ultimate@googlegroups.com",
			IncomingSaturdayEmailGUID:  "incoming-saturday",
			IncomingLunchtimeEmailGUID: "incoming-lunchtime",
		},
		outbox:     mail.NewFakeOutbox(),
		clock:      clockpkg.NewFakeAlarmClock(),
		forecaster: weather.NewFakeForecaster(),
		gifs:       giphy.NewFakeClient(),
		db:         s3db.NewFakeS3DB(),
	}
	web.forecaster.SetForecast(weather.Forecast{
		Temperature:                72,
		TemperatureUnit:            "F",
		WindSpeed:                  "8 mph",
		ProbabilityOfPrecipitation: 10,
		ShortForecast:              "Partly Cloud",
		ShortForecastEmoji:         "🌤️",
	})
	web.clock.SetTime(time.Date(2023, time.September, 24, 0, 0, 0, 0, clockpkg.Timezone))
	web.boot()
	web.outbox.Clear() //clear out the welcome email
	return web
}

// boot starts a disco from whatever is in the db
func (web *lunchtimeWeb) boot() {
	GinkgoHelper()
	var err error
	web.disco, err = lunchtimedisco.NewLunchtimeDisco(web.conf, GinkgoWriter, web.clock, web.outbox, web.forecaster, web.db)
	Ω(err).ShouldNot(HaveOccurred())
	DeferCleanup(web.disco.Stop)
	web.bossURL = appURL + "/lunchtime/" + web.disco.GetSnapshot().BossGUID

	e := echo.New()
	server.NewServer(e, GinkgoWriter, "../", web.conf, web.outbox, web.db, web.gifs, nil, web.disco).Configure()
	app.Store(e)
	DeferCleanup(func() { app.Store(nil) })
}

func (web *lunchtimeWeb) command(command lunchtimedisco.BossCommand) {
	GinkgoHelper()
	Ω(web.disco.HandleBossCommand(command)).Should(Succeed())
}

func (web *lunchtimeWeb) saveDraft(email lunchtimedisco.EmailName, draft scoreboard.Draft) {
	GinkgoHelper()
	web.command(lunchtimedisco.BossCommand{CommandType: lunchtimedisco.CommandSaveDraft, Email: email, Draft: draft})
}

func (web *lunchtimeWeb) callGame(key string, adjustedTime string) {
	GinkgoHelper()
	web.command(lunchtimedisco.BossCommand{CommandType: lunchtimedisco.CommandAdminGameOn, GameChoice: lunchtimedisco.GameChoice{GameOnGameKey: key, GameOnAdjustedTime: adjustedTime}})
}

func (web *lunchtimeWeb) signUp(address mail.EmailAddress, gameKeys ...string) {
	GinkgoHelper()
	web.command(lunchtimedisco.BossCommand{CommandType: lunchtimedisco.CommandSetGames, Participant: lunchtimedisco.LunchtimeParticipant{Address: address, GameKeys: gameKeys}})
}
