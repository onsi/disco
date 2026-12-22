package saturdaydisco_test

import (
	"time"

	"github.com/labstack/echo/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/giphy"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	"github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/server"
	"github.com/onsi/disco/weather"
)

// saturdayWeb is a freshly booted disco, on the Sunday before a 9/30 game, served to the browser
type saturdayWeb struct {
	conf        config.Config
	outbox      *mail.FakeOutbox
	clock       *clockpkg.FakeAlarmClock
	interpreter *saturdaydisco.FakeInterpreter
	forecaster  *weather.FakeForecaster
	disco       *saturdaydisco.SaturdayDisco
	gifs        *giphy.FakeClient
	db          *s3db.FakeS3DB
	echo        *echo.Echo
}

func serveSaturdayDisco() *saturdayWeb {
	GinkgoHelper()
	b.Prepare()

	web := &saturdayWeb{
		conf: config.Config{
			BossEmail:                  mail.EmailAddress("Boss <boss@example.com>"),
			SaturdayDiscoEmail:         mail.EmailAddress("Disco <saturday-disco@sedenverultimate.net>"),
			SaturdayDiscoList:          mail.EmailAddress("Saturday-List <saturday-se-denver-ultimate@googlegroups.com>"),
			IncomingSaturdayEmailGUID:  "incoming-saturday",
			IncomingLunchtimeEmailGUID: "incoming-lunchtime",
		},
		outbox:      mail.NewFakeOutbox(),
		clock:       clockpkg.NewFakeAlarmClock(),
		interpreter: saturdaydisco.NewFakeInterpreter(),
		forecaster:  weather.NewFakeForecaster(),
		gifs:        giphy.NewFakeClient(),
		db:          s3db.NewFakeS3DB(),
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

	var err error
	web.disco, err = saturdaydisco.NewSaturdayDisco(web.conf, GinkgoWriter, web.clock, web.outbox, web.interpreter, web.forecaster, web.db)
	Ω(err).ShouldNot(HaveOccurred())
	DeferCleanup(web.disco.Stop)
	Ω(web.disco.GetSnapshot()).Should(HaveState(saturdaydisco.StatePending))
	web.outbox.Clear() //clear out the welcome email

	web.serve(web.gifs)
	DeferCleanup(func() { app.Store(nil) })
	return web
}

func (web *saturdayWeb) serve(gifs giphy.ClientInt) {
	web.echo = echo.New()
	server.NewServer(web.echo, GinkgoWriter, "../", web.conf, web.outbox, web.db, gifs, web.disco, nil).Configure()
	app.Store(web.echo)
}

func (web *saturdayWeb) dash(command saturdaydisco.DashboardCommand) {
	GinkgoHelper()
	Ω(web.disco.HandleDashboardCommand(command)).Should(Succeed())
}

func (web *saturdayWeb) saveDraft(email saturdaydisco.EmailName, draft scoreboard.Draft) {
	GinkgoHelper()
	web.dash(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardSaveDraft, Email: email, Draft: draft})
}

func (web *saturdayWeb) startPoll() {
	GinkgoHelper()
	web.dash(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardRunPoll})
}

func (web *saturdayWeb) setCount(address mail.EmailAddress, count int) {
	GinkgoHelper()
	web.dash(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardSetCount, EmailAddress: address, Count: count})
}

func (web *saturdayWeb) fire(expected saturdaydisco.SaturdayDiscoState) {
	GinkgoHelper()
	web.clock.Fire()
	Eventually(web.disco.GetSnapshot).Should(HaveState(expected))
}
