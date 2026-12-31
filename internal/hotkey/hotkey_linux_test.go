package hotkey

import (
	"errors"
	"testing"
	"time"

	"tinyasr-desktop/internal/portal"
	"tinyasr-desktop/internal/portal/portaltest"
)

// listener does not outlive its test, otherwise it would connect to the portal of the next one.
func listener(t *testing.T) *Listener {
	l := New(nil)
	l.quit = make(chan struct{})
	t.Cleanup(func() { close(l.quit) })
	return l
}

func started(t *testing.T) (*portaltest.Portal, *Listener, chan string) {
	t.Helper()
	p := portaltest.New(t)
	keyRepeat = func() (time.Duration, time.Duration, bool) {
		return 300 * time.Millisecond, 30 * time.Millisecond, true
	}
	t.Cleanup(func() { keyRepeat = gnomeKeyRepeat })
	l := listener(t)
	triggers := make(chan string, 8)
	l.OnTrigger = func(s string) { triggers <- s }
	l.retry = 20 * time.Millisecond
	if err := l.Start(); err != nil {
		t.Fatal(err)
	}
	return p, l, triggers
}

func expect[T comparable](t *testing.T, ch <-chan T, want T) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %v", want)
	}
}

func kinds(l *Listener) <-chan Kind {
	ch := make(chan Kind, 16)
	go func() {
		for e := range l.Events {
			ch <- e.Kind
		}
	}()
	return ch
}

func TestHoldAndRelease(t *testing.T) {
	p, l, triggers := started(t)
	expect(t, triggers, "Press <Control><Alt>space")
	p.Do(func() {
		if p.AppID != portal.AppID || len(p.Bound) != 1 || p.Bound[0].Props["preferred_trigger"].Value() != DefaultTrigger {
			t.Errorf("the portal got %q, %v", p.AppID, p.Bound)
		}
	})
	events := kinds(l)
	p.Emit("Activated", "other") // a foreign shortcut
	p.Emit("Activated", shortcutID)
	p.Emit("Activated", shortcutID) // auto-repeat
	p.Emit("Deactivated", shortcutID)
	p.Emit("Deactivated", shortcutID)
	p.Emit("Activated", shortcutID)
	for _, want := range []Kind{Down, Up, Down} {
		expect(t, events, want)
	}
}

// GNOME does not report the release if a modifier was lifted first: only the repeats stop.
func TestReleaseWithoutSignal(t *testing.T) {
	p, l, _ := started(t)
	events := kinds(l)
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
	time.Sleep(300 * time.Millisecond)
	for range 30 { // longer than silence: the recording goes on while it is held
		p.Emit("Activated", shortcutID)
		time.Sleep(30 * time.Millisecond)
	}
	select {
	case k := <-events:
		t.Fatalf("the recording stopped while the keys were held: %v", k)
	default:
	}
	expect(t, events, Up)
	// A short press: the repeats had no time to start.
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
	expect(t, events, Up)
}

// A tap differs from a hold even if the release was not reported.
func TestTap(t *testing.T) {
	p, l, _ := started(t)
	next := func(want Event) {
		t.Helper()
		select {
		case e := <-l.Events:
			if e.Kind != want.Kind || e.Tap != want.Tap {
				t.Fatalf("got %+v, want %+v", e, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %+v", want)
		}
	}
	for _, reported := range []bool{true, false} {
		p.Emit("Activated", shortcutID)
		next(Event{Kind: Down})
		if reported {
			p.Emit("Deactivated", shortcutID)
		}
		next(Event{Kind: Up, Tap: true})
	}
	p.Emit("Activated", shortcutID)
	next(Event{Kind: Down})
	time.Sleep(300 * time.Millisecond)
	p.Emit("Activated", shortcutID)
	p.Emit("Deactivated", shortcutID)
	next(Event{Kind: Up})
}

// A single key is held until its release is reported: typing text breaks off the repeats.
func TestSingleKeyNeedsNoRepeats(t *testing.T) {
	p, l, triggers := started(t)
	expect(t, triggers, "Press <Control><Alt>space")
	p.Rebind("Press F9")
	expect(t, triggers, "Press F9")
	events := kinds(l)
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
	select {
	case k := <-events:
		t.Fatalf("the recording stopped while the key was held: %v", k)
	case <-time.After(300*time.Millisecond + 2*silence):
	}
	p.Emit("Deactivated", shortcutID)
	expect(t, events, Up)
}

// Without auto-repeat a second press makes up for a lost release.
func TestPressAgainStops(t *testing.T) {
	p := portaltest.New(t)
	keyRepeat = func() (time.Duration, time.Duration, bool) { return 0, 0, false }
	t.Cleanup(func() { keyRepeat = gnomeKeyRepeat })
	l := listener(t)
	if err := l.Start(); err != nil {
		t.Fatal(err)
	}
	events := kinds(l)
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
	time.Sleep(pressAgain + 100*time.Millisecond)
	p.Emit("Activated", shortcutID)
	expect(t, events, Up)
	p.Emit("Deactivated", shortcutID)
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
}

func TestTriggerChanged(t *testing.T) {
	p, _, triggers := started(t)
	expect(t, triggers, "Press <Control><Alt>space")
	p.Rebind("Press F9")
	expect(t, triggers, "Press F9")
}

// The portal restarted during a recording: drop the recording and get the keys back.
func TestPortalRestart(t *testing.T) {
	p, l, triggers := started(t)
	expect(t, triggers, "Press <Control><Alt>space")
	events := kinds(l)
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
	p.Stop()
	expect(t, events, Cancel)
	p.Serve()
	expect(t, triggers, "Press <Control><Alt>space")
	p.Emit("Activated", shortcutID)
	expect(t, events, Down)
}

func TestDenied(t *testing.T) {
	p := portaltest.New(t)
	p.Do(func() { p.Deny = true })
	if err := New(nil).Start(); !errors.Is(err, portal.ErrDenied) {
		t.Fatalf("got %v", err)
	}
}

func TestNoPortal(t *testing.T) {
	p := portaltest.New(t)
	p.Stop()
	if err := New(nil).Start(); err == nil {
		t.Fatal("want an error without the portal")
	}
}
