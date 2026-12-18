package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	"github.com/onsi/disco/saturdaydisco"
	. "github.com/onsi/disco/server"
	"github.com/onsi/disco/weather"
)

var _ = Describe("The Saturday boss dashboard routes", func() {
	var e *echo.Echo
	var disco *saturdaydisco.SaturdayDisco
	var outbox *mail.FakeOutbox
	var guid string

	do := func(method, path, body string) *httptest.ResponseRecorder {
		GinkgoHelper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	BeforeEach(func() {
		conf := config.Config{
			Env:                        "TEST",
			BossEmail:                  "Boss <boss@example.com>",
			SaturdayDiscoEmail:         "Disco <saturday-disco@sedenverultimate.net>",
			SaturdayDiscoList:          "Saturday-List <saturday-se-denver-ultimate@googlegroups.com>",
			IncomingSaturdayEmailGUID:  "incoming-saturday",
			IncomingLunchtimeEmailGUID: "incoming-lunchtime",
		}
		alarmClock := clock.NewFakeAlarmClock()
		alarmClock.SetTime(time.Date(2023, time.September, 24, 0, 0, 0, 0, clock.Timezone))
		outbox = mail.NewFakeOutbox()
		db := s3db.NewFakeS3DB()
		var err error
		disco, err = saturdaydisco.NewSaturdayDisco(conf, GinkgoWriter, alarmClock, outbox, saturdaydisco.NewFakeInterpreter(), weather.NewFakeForecaster(), db)
		Ω(err).ShouldNot(HaveOccurred())
		DeferCleanup(disco.Stop)
		guid = disco.GetSnapshot().BossGUID
		outbox.Clear()

		e = echo.New()
		NewServer(e, GinkgoWriter, "../", conf, outbox, db, disco, nil).Configure()
	})

	Describe("GET /saturday/:guid", func() {
		It("renders the dashboard, with the data embedded, for the current boss guid", func() {
			rec := do(http.MethodGet, "/saturday/"+guid, "")
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Body.String()).Should(ContainSubstring("window.DATA = JSON.parse("))
			Ω(rec.Body.String()).Should(ContainSubstring(guid))
		})

		It("returns 404 for any other guid", func() {
			rec := do(http.MethodGet, "/saturday/not-the-guid", "")
			Ω(rec.Code).Should(Equal(http.StatusNotFound))
			Ω(rec.Body.String()).Should(Equal("not found - check your inbox for the latest link"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring(guid))
		})
	})

	Describe("POST /saturday/:guid", func() {
		It("returns 404 for any other guid, and does nothing", func() {
			rec := do(http.MethodPost, "/saturday/not-the-guid", `{"commandType": "run_poll"}`)
			Ω(rec.Code).Should(Equal(http.StatusNotFound))
			Ω(disco.GetSnapshot().Poll).Should(BeFalse())
			Ω(outbox.Emails()).Should(BeEmpty())
		})

		It("returns 400 when the command can't be bound", func() {
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": `)
			Ω(rec.Code).Should(Equal(http.StatusBadRequest))
			Ω(outbox.Emails()).Should(BeEmpty())
		})

		It("returns 200 with the fresh dashboard data when the command succeeds", func() {
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": "run_poll", "message": "Come **play**"}`)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Header().Get("Content-Type")).Should(HavePrefix("application/json"))

			var data map[string]any
			Ω(json.Unmarshal(rec.Body.Bytes(), &data)).Should(Succeed())
			Ω(data).Should(HaveKeyWithValue("state", "invite_sent"))
			Ω(data).Should(HaveKeyWithValue("poll", true))
			Ω(data).Should(HaveKeyWithValue("bossGuid", guid))

			Ω(outbox.Emails()).Should(HaveLen(1))
			Ω(outbox.LastEmail().HTML).Should(ContainSubstring("Come <strong>play</strong>"))
		})

		It("returns 409 with the reason when the command is refused, and changes nothing", func() {
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": "approve", "state": "requested_game_on_approval"}`)
			Ω(rec.Code).Should(Equal(http.StatusConflict))
			Ω(rec.Body.String()).Should(ContainSubstring("out of date"))
			Ω(disco.GetSnapshot().State).Should(Equal(saturdaydisco.StatePending))
			Ω(outbox.Emails()).Should(BeEmpty())
		})

		It("returns 409 for a command it doesn't know", func() {
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": "floop"}`)
			Ω(rec.Code).Should(Equal(http.StatusConflict))
			Ω(rec.Body.String()).Should(ContainSubstring("unknown command"))
		})

		It("keeps the same link after a reset", func() {
			do(http.MethodPost, "/saturday/"+guid, `{"commandType": "run_poll"}`)
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": "reset"}`)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Body.String()).Should(ContainSubstring(guid))
			Ω(do(http.MethodGet, "/saturday/"+guid, "").Code).Should(Equal(http.StatusOK))
		})
	})

	Describe("GET /", func() {
		It("shows the Saturday call without a player count", func() {
			Ω(disco.HandleDashboardCommand(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardRunPoll})).Should(Succeed())
			Ω(disco.HandleDashboardCommand(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardSetCount, EmailAddress: "player@example.com", Count: 3})).Should(Succeed())
			rec := do(http.MethodGet, "/", "")
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Body.String()).Should(ContainSubstring("Game hasn't been called yet"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring(`class="count"`))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("Players"))
		})
	})
})
