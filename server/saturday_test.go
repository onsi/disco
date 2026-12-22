package server_test

import (
	"encoding/json"
	"errors"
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
	var conf config.Config
	var db *s3db.FakeS3DB
	var gifs *giphy.FakeClient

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
		conf = config.Config{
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
		db = s3db.NewFakeS3DB()
		gifs = giphy.NewFakeClient()
		var err error
		disco, err = saturdaydisco.NewSaturdayDisco(conf, GinkgoWriter, alarmClock, outbox, saturdaydisco.NewFakeInterpreter(), weather.NewFakeForecaster(), db)
		Ω(err).ShouldNot(HaveOccurred())
		DeferCleanup(disco.Stop)
		guid = disco.GetSnapshot().BossGUID
		outbox.Clear()

		e = echo.New()
		NewServer(e, GinkgoWriter, "../", conf, outbox, db, gifs, disco, nil).Configure()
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
			Ω(do(http.MethodPost, "/saturday/"+guid, `{"commandType": "save_draft", "email": "invitation", "draft": {"message": "Come **play**"}}`).Code).Should(Equal(http.StatusOK))
			rec := do(http.MethodPost, "/saturday/"+guid, `{"commandType": "run_poll"}`)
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

	Describe("POST /saturday/:guid/preview", func() {
		It("renders the draft without saving or sending it", func() {
			before, err := db.FetchObject(saturdaydisco.KEY)
			Ω(err).ShouldNot(HaveOccurred())
			rec := do(http.MethodPost, "/saturday/"+guid+"/preview", `{"email": "reminder", "draft": {"emoji": "🦃", "headline": "<Turkey>", "message": "Come **play**"}}`)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			var preview map[string]string
			Ω(json.Unmarshal(rec.Body.Bytes(), &preview)).Should(Succeed())
			Ω(preview["subject"]).Should(Equal("Reminder: GAME ON TODAY! 9/30"))
			Ω(preview["html"]).Should(And(ContainSubstring("🦃"), ContainSubstring("&lt;Turkey&gt;"), ContainSubstring("Come <strong>play</strong>")))

			Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
			Ω(db.FetchObject(saturdaydisco.KEY)).Should(Equal(before))
			Ω(outbox.Emails()).Should(BeEmpty())
		})

		DescribeTable("refusing what can't be previewed",
			func(body string, reason string) {
				rec := do(http.MethodPost, "/saturday/"+guid+"/preview", body)
				Ω(rec.Code).Should(Equal(http.StatusBadRequest))
				Ω(rec.Body.String()).Should(ContainSubstring(reason))
			},
			Entry("an unknown email", `{"email": "floop", "draft": {}}`, `unknown email: "floop"`),
			Entry("a bad draft", `{"email": "badger", "draft": {"gif": {"url": "nope"}}}`, "https://"),
			Entry("a truncated body", `{"email": `, ""),
		)

		It("is refused on the players' link, and on any other", func() {
			for _, other := range []string{disco.GetSnapshot().PlayerGUID, "not-the-guid"} {
				rec := do(http.MethodPost, "/saturday/"+other+"/preview", `{"email": "badger", "draft": {}}`)
				Ω(rec.Code).Should(Equal(http.StatusNotFound))
				Ω(rec.Body.String()).Should(Equal("not found - check your inbox for the latest link"))
			}
		})
	})

	Describe("GET /saturday/:guid/gifs", func() {
		turkey := giphy.GIF{
			Alt:       "a turkey dancing",
			Thumbnail: giphy.Image{URL: "https://media.example.com/small.gif", Width: 100, Height: 56},
			Image:     giphy.Image{URL: "https://media.example.com/turkey.gif", Width: 480, Height: 270},
		}

		It("proxies the search", func() {
			gifs.SetGIFs(turkey)
			rec := do(http.MethodGet, "/saturday/"+guid+"/gifs?q=turkey+%26+pie", "")
			Ω(rec.Code).Should(Equal(http.StatusOK))
			var found []giphy.GIF
			Ω(json.Unmarshal(rec.Body.Bytes(), &found)).Should(Succeed())
			Ω(found).Should(Equal([]giphy.GIF{turkey}))
			Ω(gifs.Queries()).Should(Equal([]string{"turkey & pie"}))
		})

		It("answers with an empty list when nothing is found", func() {
			Ω(do(http.MethodGet, "/saturday/"+guid+"/gifs?q=zzz", "").Body.String()).Should(MatchJSON(`[]`))
		})

		It("explains the hourly limit and a failure, without passing on the details", func() {
			gifs.SetError(giphy.ErrRateLimited)
			rec := do(http.MethodGet, "/saturday/"+guid+"/gifs?q=turkey", "")
			Ω(rec.Code).Should(Equal(http.StatusTooManyRequests))
			Ω(rec.Body.String()).Should(ContainSubstring("Try again in an hour"))

			gifs.SetError(errors.New("boom"))
			rec = do(http.MethodGet, "/saturday/"+guid+"/gifs?q=turkey", "")
			Ω(rec.Code).Should(Equal(http.StatusBadGateway))
			Ω(rec.Body.String()).Should(ContainSubstring("isn't working right now"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("boom"))
		})

		It("doesn't spend a search on nothing", func() {
			Ω(do(http.MethodGet, "/saturday/"+guid+"/gifs?q=+", "").Code).Should(Equal(http.StatusBadRequest))
			Ω(gifs.Queries()).Should(BeEmpty())
		})

		It("is refused on the players' link, and on any other, without searching", func() {
			for _, other := range []string{disco.GetSnapshot().PlayerGUID, "not-the-guid"} {
				Ω(do(http.MethodGet, "/saturday/"+other+"/gifs?q=turkey", "").Code).Should(Equal(http.StatusNotFound))
			}
			Ω(gifs.Queries()).Should(BeEmpty())
		})

		It("is off when there is no client", func() {
			conf.GiphyKey = "the-secret-key"
			e = echo.New()
			NewServer(e, GinkgoWriter, "../", conf, outbox, db, nil, disco, nil).Configure()
			Ω(do(http.MethodGet, "/saturday/"+guid+"/gifs?q=turkey", "").Code).Should(Equal(http.StatusNotFound))
			Ω(do(http.MethodGet, "/saturday/"+guid, "").Body.String()).Should(MatchRegexp(`HAS_GIF_SEARCH = +false\b`))
		})

		It("never sends the key to the page", func() {
			conf.GiphyKey = "the-secret-key"
			e = echo.New()
			NewServer(e, GinkgoWriter, "../", conf, outbox, db, gifs, disco, nil).Configure()
			body := do(http.MethodGet, "/saturday/"+guid, "").Body.String()
			Ω(body).Should(MatchRegexp(`HAS_GIF_SEARCH = +true\b`))
			Ω(body).ShouldNot(ContainSubstring("the-secret-key"))
		})
	})

	Describe("the players' link", func() {
		var playerGUID string

		signUp := func(body string) *httptest.ResponseRecorder {
			GinkgoHelper()
			return do(http.MethodPost, "/saturday/"+playerGUID, body)
		}
		get := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			if cookie != nil {
				req.AddCookie(cookie)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			return rec
		}
		cookieFor := func(value string) *http.Cookie {
			return &http.Cookie{Name: "saturday_player", Value: value}
		}
		parse := func(rec *httptest.ResponseRecorder) map[string]any {
			GinkgoHelper()
			var data map[string]any
			Ω(json.Unmarshal(rec.Body.Bytes(), &data)).Should(Succeed())
			return data
		}
		const janeJSON = `{"name": "Jane Player", "email": "jane@example.com", "count": 2}`

		BeforeEach(func() {
			playerGUID = disco.GetSnapshot().PlayerGUID
			Ω(disco.HandleDashboardCommand(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardRunPoll})).Should(Succeed())
			Ω(disco.HandleDashboardCommand(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardSetCount, EmailAddress: "Onsi Fakhouri <onsijoe@gmail.com>", Count: 1})).Should(Succeed())
			Ω(disco.HandleDashboardCommand(saturdaydisco.DashboardCommand{CommandType: saturdaydisco.DashboardSetCount, EmailAddress: "weird@example.com <weird@example.com>", Count: 1})).Should(Succeed())
			outbox.Clear()
		})

		It("serves the sign-up page, uncached, with no boss link or other addresses in it", func() {
			rec := get("/saturday/"+playerGUID, nil)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Header().Get("Cache-Control")).Should(Equal("no-store"))
			Ω(rec.Body.String()).Should(ContainSubstring(`<main id="player-page">`))
			Ω(rec.Body.String()).Should(ContainSubstring("window.DATA = JSON.parse("))
			Ω(rec.Body.String()).Should(ContainSubstring("Onsi"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("onsijoe"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("weird@"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring(guid))
		})

		It("changes nothing on a GET, even from a remembered player following a link with a count", func() {
			cookie := signUp(janeJSON).Result().Cookies()[0]
			before := disco.GetSnapshot()
			Ω(get("/saturday/"+playerGUID+"?in=5", cookie).Code).Should(Equal(http.StatusOK))
			Ω(disco.GetSnapshot().Participants).Should(Equal(before.Participants))
		})

		It("seeds the page with the remembered player, and ignores a garbage cookie", func() {
			cookie := signUp(janeJSON).Result().Cookies()[0]
			Ω(get("/saturday/"+playerGUID, cookie).Body.String()).Should(ContainSubstring("jane@example.com"))

			for _, garbage := range []string{"!!!", "bm90IGpzb24", "eyJuYW1lIjoiIiwiZW1haWwiOiJ4In0"} {
				rec := get("/saturday/"+playerGUID, cookieFor(garbage))
				Ω(rec.Code).Should(Equal(http.StatusOK))
				Ω(rec.Body.String()).Should(ContainSubstring(`\"you\":null`))
			}
		})

		It("signs a player up, answering with the page's data and a cookie that remembers them", func() {
			rec := signUp(janeJSON)
			Ω(rec.Code).Should(Equal(http.StatusOK))
			Ω(rec.Header().Get("Content-Type")).Should(HavePrefix("application/json"))
			Ω(rec.Header().Get("Cache-Control")).Should(Equal("no-store"))

			data := parse(rec)
			Ω(data).Should(HaveKeyWithValue("guid", playerGUID))
			Ω(data).Should(HaveKeyWithValue("status", "open"))
			Ω(data).Should(HaveKeyWithValue("gameDate", "9/30"))
			Ω(data).Should(HaveKeyWithValue("gameTime", "10:00am"))
			Ω(data).Should(HaveKey("forecast"))
			Ω(data).Should(HaveKeyWithValue("total", BeNumerically("==", 4)))
			Ω(data).Should(HaveKeyWithValue("players", HaveExactElements(
				And(HaveKeyWithValue("name", "Onsi"), HaveKeyWithValue("count", BeNumerically("==", 1))),
				And(HaveKeyWithValue("name", "Weird"), HaveKeyWithValue("count", BeNumerically("==", 1))),
				And(HaveKeyWithValue("name", "Jane"), HaveKeyWithValue("count", BeNumerically("==", 2))),
			)))
			Ω(data).Should(HaveKeyWithValue("you", Equal(map[string]any{"name": "Jane Player", "email": "jane@example.com", "count": 2.0})))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("onsijoe"))
			Ω(rec.Body.String()).ShouldNot(ContainSubstring("weird@"))

			cookies := rec.Result().Cookies()
			Ω(cookies).Should(HaveLen(1))
			Ω(cookies[0].Name).Should(Equal("saturday_player"))
			Ω(cookies[0].HttpOnly).Should(BeTrue())
			Ω(cookies[0].SameSite).Should(Equal(http.SameSiteLaxMode))
			Ω(cookies[0].Secure).Should(BeFalse())
			Ω(cookies[0].Path).Should(Equal("/saturday"))
			Ω(cookies[0].MaxAge).Should(Equal(400 * 24 * 60 * 60))
			Ω(cookies[0].Value).Should(MatchRegexp(`^[A-Za-z0-9_-]+$`))
		})

		It("marks the cookie Secure in production", func() {
			conf.Env = "PROD"
			e = echo.New()
			NewServer(e, GinkgoWriter, "../", conf, outbox, s3db.NewFakeS3DB(), gifs, disco, nil).Configure()
			Ω(signUp(janeJSON).Result().Cookies()[0].Secure).Should(BeTrue())
		})

		DescribeTable("refusing a malformed body",
			func(body string) {
				rec := signUp(body)
				Ω(rec.Code).Should(Equal(http.StatusBadRequest))
				Ω(rec.Result().Cookies()).Should(BeEmpty())
				Ω(disco.GetSnapshot().Participants).Should(HaveLen(2))
			},
			Entry("truncated", `{"name": `),
			Entry("a count that isn't a number", `{"name": "Jane", "email": "jane@example.com", "count": "2"}`),
			Entry("no count", `{"name": "Jane", "email": "jane@example.com"}`),
			Entry("nothing", ``),
		)

		It("returns 409 with the reason when the sign-up is refused, and sets no cookie", func() {
			rec := signUp(`{"name": "Jane", "email": "nope", "count": 2}`)
			Ω(rec.Code).Should(Equal(http.StatusConflict))
			Ω(rec.Body.String()).Should(Equal("That doesn't look like an e-mail address"))
			Ω(rec.Result().Cookies()).Should(BeEmpty())
		})

		It("can't be used to give the boss' commands", func() {
			before := disco.GetSnapshot()
			for _, command := range []string{"reset", "game_on", "no_game", "pause", "badger", "run_poll", "save_draft"} {
				Ω(signUp(`{"commandType": "` + command + `"}`).Code).Should(Equal(http.StatusBadRequest))
			}
			Ω(signUp(`{"commandType": "set_count", "emailAddress": "onsijoe@gmail.com", "count": 9}`).Code).Should(Equal(http.StatusConflict))
			Ω(signUp(`{"commandType": "game_on", "name": "Jane", "email": "jane@example.com", "count": 1}`).Code).Should(Equal(http.StatusOK))

			after := disco.GetSnapshot()
			Ω(after.State).Should(Equal(before.State))
			Ω(after.Participants.CountFor("onsijoe@gmail.com")).Should(Equal(1))
			Eventually(outbox.Emails).Should(HaveLen(1))
			Consistently(outbox.Emails).Should(HaveLen(1))
			Ω(outbox.LastEmail().To).Should(ConsistOf(mail.EmailAddress("Boss <boss@example.com>")))
		})

		It("is a 404 once the week has moved on", func() {
			Ω(get("/saturday/not-the-guid", nil).Code).Should(Equal(http.StatusNotFound))
			Ω(do(http.MethodPost, "/saturday/not-the-guid", janeJSON).Code).Should(Equal(http.StatusNotFound))
			Ω(get("/saturday/", nil).Code).Should(Equal(http.StatusNotFound))
			Ω(do(http.MethodPost, "/saturday/", janeJSON).Code).Should(Equal(http.StatusNotFound))
			Ω(disco.GetSnapshot().Participants).Should(HaveLen(2))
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
