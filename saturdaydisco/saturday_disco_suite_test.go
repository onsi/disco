package saturdaydisco_test

import (
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/onsi/biloba"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/saturdaydisco"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/format"
	"github.com/onsi/gomega/gleak"
)

func TestSaturdaydisco(t *testing.T) {
	os.Setenv("ENV", "TEST")
	format.TruncatedDiff = false
	RegisterFailHandler(Fail)
	RunSpecs(t, "Saturdaydisco Suite")
}

var b *biloba.Biloba

var app atomic.Pointer[echo.Echo]
var appURL string

var _ = SynchronizedBeforeSuite(func() {
	biloba.SpinUpChrome(GinkgoT())
}, func() {
	gleak.IgnoreGinkgoParallelClient()
	b = biloba.ConnectToChrome(GinkgoT())

	// Held for the whole run so the origin stays stable and its OS-assigned port can't be taken by a concurrent run; each spec swaps in its own app.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	Ω(err).ShouldNot(HaveOccurred())
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := app.Load(); e != nil {
			e.ServeHTTP(w, r)
			return
		}
		http.Error(w, "no spec is running", http.StatusServiceUnavailable)
	})}
	go srv.Serve(l)
	DeferCleanup(srv.Close)
	appURL = "http://" + l.Addr().String()
})

func BeFrom(sender mail.EmailAddress) OmegaMatcher {
	return WithTransform(func(e mail.Email) string {
		return e.From.Address()
	}, Equal(sender.Address()))
}

func BeSentTo(recipients ...mail.EmailAddress) OmegaMatcher {
	expected := make([]string, len(recipients))
	for i, r := range recipients {
		expected[i] = r.Address()
	}
	return WithTransform(func(e mail.Email) []string {
		actual := []string{}
		for _, recipient := range e.Recipients() {
			actual = append(actual, recipient.Address())
		}
		return actual
	}, ConsistOf(expected))
}

func HaveSubject(subject any) OmegaMatcher {
	return HaveField("Subject", subject)
}

func HaveText(text any) OmegaMatcher {
	return HaveField("Text", text)
}

func HaveHTML(html any) OmegaMatcher {
	return HaveField("HTML", html)
}

func HaveState(state saturdaydisco.SaturdayDiscoState) OmegaMatcher {
	return HaveField("State", state)
}

func HaveCount(count int) OmegaMatcher {
	return WithTransform(func(snapshot saturdaydisco.SaturdayDiscoSnapshot) int {
		return snapshot.Participants.Count()
	}, Equal(count))
}

func HaveParticipantWithCount(address mail.EmailAddress, count int) OmegaMatcher {
	return WithTransform(func(snapshot saturdaydisco.SaturdayDiscoSnapshot) int {
		for _, p := range snapshot.Participants {
			if p.Address.Equals(address) {
				return p.Count
			}
		}
		return 0
	}, Equal(count))
}

func BeOn(day time.Weekday, hour int, optionalMinute ...int) OmegaMatcher {
	minute := 0
	if len(optionalMinute) > 0 {
		minute = optionalMinute[0]
	}

	type onTime struct {
		Day    time.Weekday
		Hour   int
		Minute int
	}

	expected := onTime{
		Day:    day,
		Hour:   hour,
		Minute: minute,
	}

	return WithTransform(func(t time.Time) onTime {
		return onTime{
			Day:    t.Weekday(),
			Hour:   t.Hour(),
			Minute: t.Minute(),
		}
	}, Equal(expected))
}

func HavePoll(poll bool) OmegaMatcher {
	return HaveField("Poll", poll)
}

var countMarkers = []string{"We have quorum", "Players", "Total", "signed up so far", "missed your reply"}

func HaveNoCounts() OmegaMatcher {
	matchers := []OmegaMatcher{}
	for _, marker := range countMarkers {
		matchers = append(matchers, Not(ContainSubstring(marker)))
	}
	return HaveText(And(matchers...))
}
