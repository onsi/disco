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
	"github.com/onsi/disco/giphy"
	"github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	. "github.com/onsi/disco/server"
	"github.com/onsi/disco/weather"
)

var _ = Describe("The lunchtime routes", func() {
	var e *echo.Echo
	var disco *lunchtimedisco.LunchtimeDisco
	var outbox *mail.FakeOutbox
	var gifs *giphy.FakeClient
	var bossPath, playerPath string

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
			LunchtimeDiscoEmail:        "Disco <lunchtime-disco@sedenverultimate.net>",
			LunchtimeDiscoList:         "lunchtime@googlegroups.com",
			IncomingSaturdayEmailGUID:  "incoming-saturday",
			IncomingLunchtimeEmailGUID: "incoming-lunchtime",
		}
		alarmClock := clock.NewFakeAlarmClock()
		alarmClock.SetTime(time.Date(2023, time.September, 24, 0, 0, 0, 0, clock.Timezone))
		outbox = mail.NewFakeOutbox()
		gifs = giphy.NewFakeClient()
		db := s3db.NewFakeS3DB()
		var err error
		disco, err = lunchtimedisco.NewLunchtimeDisco(conf, GinkgoWriter, alarmClock, outbox, weather.NewFakeForecaster(), db)
		Ω(err).ShouldNot(HaveOccurred())
		DeferCleanup(disco.Stop)
		outbox.Clear()
		bossPath = "/lunchtime/" + disco.GetSnapshot().BossGUID
		playerPath = "/lunchtime/" + disco.GetSnapshot().GUID

		e = echo.New()
		NewServer(e, GinkgoWriter, "../", conf, outbox, db, gifs, nil, disco).Configure()
	})

	It("serves each guid its own page", func() {
		Ω(do(http.MethodGet, bossPath, "").Body.String()).Should(MatchRegexp(`HAS_GIF_SEARCH = +true\b`))
		player := do(http.MethodGet, playerPath, "")
		Ω(player.Code).Should(Equal(http.StatusOK))
		Ω(player.Body.String()).ShouldNot(ContainSubstring(disco.GetSnapshot().BossGUID))
		Ω(do(http.MethodGet, "/lunchtime/not-the-guid", "").Code).Should(Equal(http.StatusNotFound))
	})

	Describe("the boss's commands", func() {
		It("answer with the page's fresh data, once they're done", func() {
			Ω(do(http.MethodPost, bossPath, `{"commandType": "save_draft", "email": "invitation", "draft": {"message": "Come **play**"}}`).Code).Should(Equal(http.StatusOK))
			rec := do(http.MethodPost, bossPath, `{"commandType": "admin_invite"}`)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			var data map[string]any
			Ω(json.Unmarshal(rec.Body.Bytes(), &data)).Should(Succeed())
			Ω(data).Should(HaveKeyWithValue("state", "invite_sent"))
			Ω(data).Should(HaveKeyWithValue("drafts", HaveKey("invitation")))
			Ω(outbox.Emails()).Should(HaveLen(1))
			Ω(outbox.LastEmail().HTML).Should(ContainSubstring("Come <strong>play</strong>"))
		})

		It("read the game and the time", func() {
			Ω(do(http.MethodPost, bossPath, `{"commandType": "admin_game_on", "gameOnGameKey": "F", "gameOnAdjustedTime": "11:30am"}`).Code).Should(Equal(http.StatusOK))
			Ω(outbox.LastEmail().Subject).Should(Equal("GAME ON! Wednesday 9/27 at 11:30am"))
		})

		DescribeTable("answer with the reason when they're refused",
			func(body string, status int, reason string) {
				rec := do(http.MethodPost, bossPath, body)
				Ω(rec.Code).Should(Equal(status))
				Ω(rec.Body.String()).Should(ContainSubstring(reason))
				Ω(outbox.Emails()).Should(BeEmpty())
			},
			Entry(nil, `{"commandType": "admin_game_on"}`, http.StatusConflict, "choose a game"),
			Entry(nil, `{"commandType": "admin_game_on", "gameOnGameKey": "Z"}`, http.StatusConflict, `unknown game: "Z"`),
			Entry(nil, `{"commandType": "floop"}`, http.StatusConflict, "unknown command"),
			Entry(nil, `{"commandType": `, http.StatusBadRequest, ""),
		)

		It("can't be given on the players' link", func() {
			for _, command := range []string{"admin_invite", "admin_game_on", "save_draft"} {
				do(http.MethodPost, playerPath, `{"commandType": "`+command+`", "gameOnGameKey": "F", "email": "badger", "draft": {"message": "hi"}}`)
			}
			Consistently(disco.GetSnapshot).Should(And(
				HaveField("State", lunchtimedisco.StatePending),
				HaveField("Drafts", BeEmpty()),
			))
		})
	})

	Describe("POST /lunchtime/:guid/preview", func() {
		It("renders the draft for the chosen game without saving or sending it", func() {
			rec := do(http.MethodPost, bossPath+"/preview", `{"email": "game_on", "draft": {"headline": "<Turkey>"}, "gameOnGameKey": "F", "gameOnAdjustedTime": "11:30am"}`)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			var preview map[string]string
			Ω(json.Unmarshal(rec.Body.Bytes(), &preview)).Should(Succeed())
			Ω(preview["subject"]).Should(Equal("GAME ON! Wednesday 9/27 at 11:30am"))
			Ω(preview["html"]).Should(And(ContainSubstring("&lt;Turkey&gt;"), ContainSubstring(">11:30am<")))
			Ω(preview).ShouldNot(HaveKey("note"))
			Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
			Ω(disco.GetSnapshot().GameOnGameKey).Should(BeEmpty())
			Ω(outbox.Emails()).Should(BeEmpty())
		})

		DescribeTable("refusing what can't be previewed",
			func(body string, reason string) {
				rec := do(http.MethodPost, bossPath+"/preview", body)
				Ω(rec.Code).Should(Equal(http.StatusBadRequest))
				Ω(rec.Body.String()).Should(ContainSubstring(reason))
			},
			Entry("an unknown email", `{"email": "floop"}`, `unknown email: "floop"`),
			Entry("an unknown game", `{"email": "game_on", "gameOnGameKey": "Z"}`, `unknown game: "Z"`),
			Entry("a bad draft", `{"email": "badger", "draft": {"gif": {"url": "nope"}}}`, "https://"),
			Entry("a truncated body", `{"email": `, ""),
		)

		It("is refused on the players' link, and on any other", func() {
			for _, other := range []string{playerPath, "/lunchtime/not-the-guid"} {
				rec := do(http.MethodPost, other+"/preview", `{"email": "badger"}`)
				Ω(rec.Code).Should(Equal(http.StatusNotFound))
				Ω(rec.Body.String()).Should(Equal("not found - check your inbox for the latest game link"))
			}
		})
	})

	Describe("GET /lunchtime/:guid/gifs", func() {
		It("searches for the boss", func() {
			gifs.SetGIFs(giphy.GIF{Alt: "a turkey"})
			rec := do(http.MethodGet, bossPath+"/gifs?q=turkey", "")
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Body.String()).Should(ContainSubstring("a turkey"))
			Ω(gifs.Queries()).Should(Equal([]string{"turkey"}))
		})

		It("is refused on the players' link, and on any other, without searching", func() {
			for _, other := range []string{playerPath, "/lunchtime/not-the-guid"} {
				Ω(do(http.MethodGet, other+"/gifs?q=turkey", "").Code).Should(Equal(http.StatusNotFound))
			}
			Ω(gifs.Queries()).Should(BeEmpty())
		})
	})
})
