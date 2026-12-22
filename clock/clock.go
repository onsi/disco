package clock

import (
	"context"
	"sync"
	"time"
	_ "time/tzdata"
)

var Timezone *time.Location

func init() {
	var err error
	Timezone, err = time.LoadLocation("America/Denver")
	if err != nil {
		panic(err)
	}
}

func NextSaturdayAt10(now time.Time) time.Time {
	now = now.In(Timezone)
	if now.Weekday() == time.Saturday && now.Hour() >= 10 {
		return time.Date(now.Year(), now.Month(), now.Day()+7, 10, 0, 0, 0, Timezone)
	}
	deltaDay := int(time.Saturday - now.Weekday())
	return time.Date(now.Year(), now.Month(), now.Day()+deltaDay, 10, 0, 0, 0, Timezone)
}

func NextSaturdayAt10Or1030(now time.Time) time.Time {
	now = now.In(Timezone)
	deltaDay := int(time.Saturday - now.Weekday())
	if now.Weekday() == time.Saturday {
		if now.IsDST() && now.Hour() < 10 {
			return time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, Timezone)
		} else if !now.IsDST() && (now.Hour() < 10 || (now.Hour() == 10 && now.Minute() < 30)) {
			return time.Date(now.Year(), now.Month(), now.Day(), 10, 30, 0, 0, Timezone)
		} else {
			deltaDay = 7
		}
	}
	target := time.Date(now.Year(), now.Month(), now.Day()+deltaDay, 10, 0, 0, 0, Timezone)
	if target.IsDST() {
		return target
	}
	return target.Add(time.Minute * 30)
}

// PreviousSaturdayStart is the start two Saturdays before; its wall-clock time differs on exactly the first two Saturdays after the clocks change.
func PreviousSaturdayStart(saturday time.Time) (previous time.Time, changed bool) {
	saturday = saturday.In(Timezone)
	previous = NextSaturdayAt10Or1030(time.Date(saturday.Year(), saturday.Month(), saturday.Day()-14, 0, 0, 0, 0, Timezone))
	changed = previous.Hour() != saturday.Hour() || previous.Minute() != saturday.Minute()
	return previous, changed
}

func DayOfAt6am(t time.Time) time.Time {
	t = t.In(Timezone)
	return time.Date(t.Year(), t.Month(), t.Day(), 6, 0, 0, 0, Timezone)
}

type AlarmClockInt interface {
	Time() time.Time
	C() <-chan time.Time
	SetAlarm(time.Time)
	Stop()
}

type AlarmClock struct {
	c      chan time.Time
	cancel func()
	lock   sync.Mutex
}

func NewAlarmClock() *AlarmClock {
	c := make(chan time.Time)
	return &AlarmClock{
		c: c,
	}
}

func (a *AlarmClock) Time() time.Time {
	return time.Now().In(Timezone)
}

func (a *AlarmClock) C() <-chan time.Time {
	return a.c
}

func (a *AlarmClock) SetAlarm(t time.Time) {
	a.lock.Lock()
	defer a.lock.Unlock()
	a.stop()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	go func() {
		timer := time.NewTimer(time.Until(t))
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return
		case t := <-timer.C:
			select {
			case a.c <- t:
			case <-ctx.Done():
			}
		}
	}()
}

func (a *AlarmClock) Stop() {
	a.lock.Lock()
	defer a.lock.Unlock()
	a.stop()
}

func (a *AlarmClock) stop() {
	if a.cancel != nil {
		a.cancel()
	}
}
