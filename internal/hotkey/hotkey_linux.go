package hotkey

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/portal"
)

const (
	shortcutID = "record"
	// DefaultTrigger is suggested to the system, the user makes the final choice of keys.
	DefaultTrigger = "LOGO+ALT+space"

	// No repeats for this long means that the keys were released.
	silence = 400 * time.Millisecond
	// A new press after this long is not auto-repeat but an attempt to stop the recording.
	pressAgain = 1500 * time.Millisecond
	// A shorter press is a tap, not a hold.
	tap = 450 * time.Millisecond
)

// Listener uses the GlobalShortcuts portal to report presses to the Events channel.
// The system itself assigns and stores the keys, so there are no codes here.
type Listener struct {
	Events chan Event
	// OnTrigger gets the shortcut as the system calls it. An empty string means that no
	// keys are assigned. It is called from another goroutine.
	OnTrigger func(string)

	mu      sync.Mutex
	conn    *portal.Conn
	single  bool // a single key without modifiers
	session dbus.ObjectPath
	retry   time.Duration // the pause before the first attempt to reconnect
	quit    chan struct{} // only in tests: closed when watching is no longer needed

	// The fields below are only for the watch goroutine.
	held     bool
	since    time.Time   // when it was pressed
	last     time.Time   // the last press or repeat
	released *time.Timer // fires if the repeats stop

	delay, interval time.Duration // auto-repeat
	repeats         bool
}

// New: key codes exist only on macOS.
func New([]uint16) *Listener {
	return &Listener{Events: make(chan Event, 16), OnTrigger: func(string) {}, retry: time.Second}
}

// Start asks the system to assign a shortcut and watches it. The first time the system
// asks the user, so the call may take long.
func (l *Listener) Start() error {
	signals, err := l.bind()
	if err != nil {
		return err
	}
	l.delay, l.interval, l.repeats = keyRepeat()
	go l.watch(signals)
	return nil
}

func (l *Listener) bind() (<-chan *dbus.Signal, error) {
	c, err := portal.Open()
	if err != nil {
		return nil, err
	}
	if c.Version(portal.GlobalShortcuts) == 0 {
		c.Close()
		return nil, fmt.Errorf("%s", i18n.T(
			"рабочий стол не поддерживает глобальные клавиши (нужен GNOME 48+ или KDE Plasma 6)",
			"this desktop has no global shortcuts (GNOME 48+ or KDE Plasma 6 is needed)"))
	}
	signals, err := c.Signals(portal.GlobalShortcuts)
	if err != nil {
		c.Close()
		return nil, err
	}
	ctx := context.Background()
	session, err := c.Session(ctx, portal.GlobalShortcuts)
	if err != nil {
		c.Close()
		return nil, err
	}
	type shortcut struct {
		ID    string
		Props portal.Options
	}
	res, err := c.Request(ctx, portal.GlobalShortcuts+".BindShortcuts", nil, session, []shortcut{{shortcutID, portal.Options{
		"description":       dbus.MakeVariant(i18n.T("Держать во время диктовки", "Hold to dictate")),
		"preferred_trigger": dbus.MakeVariant(DefaultTrigger),
	}}}, "")
	if err != nil {
		c.Close()
		return nil, err
	}
	l.mu.Lock()
	l.conn, l.session = c, session
	l.mu.Unlock()
	trigger, _ := triggerOf(res["shortcuts"])
	l.setTrigger(trigger)
	return signals, nil
}

// triggerOf takes the name of our shortcut from a(sa{sv}).
func triggerOf(list dbus.Variant) (trigger string, ok bool) {
	var shortcuts []struct {
		ID    string
		Props portal.Options
	}
	if list.Value() == nil || dbus.Store([]any{list.Value()}, &shortcuts) != nil {
		return "", false
	}
	for _, s := range shortcuts {
		if s.ID == shortcutID {
			trigger, _ = s.Props["trigger_description"].Value().(string)
			return trigger, true
		}
	}
	return "", false
}

func (l *Listener) watch(signals <-chan *dbus.Signal) {
	for {
		l.follow(signals)
		// There will be no release any more: the recording must not go on forever.
		if l.held {
			l.held = false
			l.send(Event{Kind: Cancel})
		}
		l.conn.Close()
		for retry := l.retry; ; retry = min(2*retry, time.Minute) {
			select {
			case <-l.quit:
				return
			case <-time.After(retry):
			}
			next, err := l.bind()
			if err == nil {
				signals = next
				break
			}
			log.Print("global shortcuts: ", err)
		}
	}
}

// follow handles the signals while the session is alive.
func (l *Listener) follow(signals <-chan *dbus.Signal) {
	for {
		var released <-chan time.Time
		if l.held && l.released != nil {
			released = l.released.C
		}
		select {
		case s, ok := <-signals:
			if !ok || portal.Gone(s, l.session) {
				return
			}
			l.handle(s)
		case <-released:
			l.release()
		}
	}
}

// Single: a single key without modifiers is assigned.
func (l *Listener) Single() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.single
}

func (l *Listener) setTrigger(trigger string) {
	l.mu.Lock()
	l.single = trigger != "" && !strings.ContainsAny(trigger, "<+")
	l.mu.Unlock()
	l.OnTrigger(trigger)
}

func (l *Listener) release() {
	if l.released != nil {
		l.released.Stop()
		l.released = nil
	}
	if l.held {
		l.held = false
		// A tap may also be reported late: there was not a single repeat.
		l.send(Event{Kind: Up, Tap: l.last.Equal(l.since) && (l.repeats || time.Since(l.since) < tap)})
	}
}

// pressed handles a press and its auto-repeats. GNOME reports the release only if the
// main key was lifted first, not a modifier. But while the whole shortcut is held, it
// repeats the press: no more repeats means that it was released.
func (l *Listener) pressed() {
	now := time.Now()
	since := now.Sub(l.last)
	l.last = now
	if l.held && since > pressAgain {
		l.release()
		return
	}
	delay, interval, ok := l.delay, l.interval, l.repeats
	wait := max(silence, 4*interval)
	if !l.held {
		l.held, l.since = true, now
		l.send(Event{Kind: Down})
		wait = delay + silence
	}
	// GNOME always reports the release of a single key, while typing text during the recording
	// breaks off the repeats: going by them, the recording would stop at the very first words.
	l.mu.Lock()
	single := l.single
	l.mu.Unlock()
	if !ok || single {
		return
	}
	if l.released == nil {
		l.released = time.NewTimer(wait)
	} else {
		l.released.Reset(wait)
	}
}

// keyRepeat returns the auto-repeat settings of GNOME. ok=false if repeats cannot be
// relied on. Replaced in tests.
var keyRepeat = gnomeKeyRepeat

func gnomeKeyRepeat() (delay, interval time.Duration, ok bool) {
	if !strings.Contains(os.Getenv("XDG_CURRENT_DESKTOP"), "GNOME") {
		return 0, 0, false
	}
	get := func(key string) string {
		out, _ := exec.Command("gsettings", "get", "org.gnome.desktop.peripherals.keyboard", key).Output()
		return strings.TrimPrefix(strings.TrimSpace(string(out)), "uint32 ")
	}
	d, err1 := strconv.Atoi(get("delay"))
	i, err2 := strconv.Atoi(get("repeat-interval"))
	return time.Duration(d) * time.Millisecond, time.Duration(i) * time.Millisecond,
		get("repeat") == "true" && err1 == nil && err2 == nil
}

func (l *Listener) handle(s *dbus.Signal) {
	if len(s.Body) < 2 || s.Body[0] != l.session {
		return
	}
	switch s.Name {
	case portal.GlobalShortcuts + ".Activated":
		if s.Body[1] == shortcutID {
			l.pressed()
		}
	case portal.GlobalShortcuts + ".Deactivated":
		if s.Body[1] == shortcutID {
			l.release()
		}
	case portal.GlobalShortcuts + ".ShortcutsChanged":
		if trigger, ok := triggerOf(dbus.MakeVariant(s.Body[1])); ok {
			l.setTrigger(trigger)
		}
	}
}

// send waits for room in the channel: a lost release would leave the recording on.
func (l *Listener) send(e Event) { l.Events <- e }

// Configure opens the system settings where the shortcut can be changed.
func (l *Listener) Configure() error {
	l.mu.Lock()
	c, session := l.conn, l.session
	l.mu.Unlock()
	if c != nil && c.Version(portal.GlobalShortcuts) >= 2 {
		if err := c.Call(context.Background(), portal.GlobalShortcuts+".ConfigureShortcuts", session, "", portal.Options{}); err == nil {
			return nil
		}
	}
	for _, args := range [][]string{
		{"gnome-control-center", "applications", portal.AppID},
		{"systemsettings", "kcm_keys"},
	} {
		if path, err := exec.LookPath(args[0]); err == nil {
			cmd := exec.Command(path, args[1:]...)
			if err := cmd.Start(); err != nil {
				return err
			}
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	return fmt.Errorf("%s", i18n.T("открой настройки клавиатуры системы", "open the keyboard settings of your system"))
}
