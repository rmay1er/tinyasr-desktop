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
	// DefaultTrigger предлагается системе, окончательно клавиши выбирает пользователь.
	DefaultTrigger = "LOGO+ALT+space"

	// Столько без повторов значит, что клавиши отпустили.
	silence = 400 * time.Millisecond
	// Новое нажатие спустя столько — не автоповтор, а попытка остановить запись.
	pressAgain = 1500 * time.Millisecond
	// Нажатие короче — касание, а не удержание.
	tap = 450 * time.Millisecond
)

// Listener через портал GlobalShortcuts сообщает о нажатиях в канал Events.
// Клавиши назначает и хранит сама система, поэтому кодов здесь нет.
type Listener struct {
	Events chan Event
	// OnTrigger получает сочетание так, как его называет система. Пустая
	// строка — клавиши не назначены. Вызывается из другой горутины.
	OnTrigger func(string)

	mu      sync.Mutex
	conn    *portal.Conn
	single  bool // одна клавиша без модификаторов
	session dbus.ObjectPath
	retry   time.Duration // пауза перед первой попыткой переподключиться
	quit    chan struct{} // только в тестах: закрыт, когда следить больше не надо

	// Ниже — только для горутины watch.
	held     bool
	since    time.Time   // когда нажали
	last     time.Time   // последнее нажатие или повтор
	released *time.Timer // сработает, если повторы прекратятся

	delay, interval time.Duration // автоповтор
	repeats         bool
}

// New: коды клавиш бывают только на macOS.
func New([]uint16) *Listener {
	return &Listener{Events: make(chan Event, 16), OnTrigger: func(string) {}, retry: time.Second}
}

// Start просит систему назначить сочетание и следит за ним. Первый раз система
// спрашивает пользователя, поэтому вызов может длиться долго.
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

// triggerOf достаёт из a(sa{sv}) название нашего сочетания.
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
		// Отпускания уже не будет: запись не должна идти вечно.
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
			log.Print("глобальные клавиши: ", err)
		}
	}
}

// follow разбирает сигналы, пока жив сеанс.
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

// Single: назначена одна клавиша без модификаторов.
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
		// О касании узнаём и с опозданием: повторов не было ни одного.
		l.send(Event{Kind: Up, Tap: l.last.Equal(l.since) && (l.repeats || time.Since(l.since) < tap)})
	}
}

// pressed обрабатывает нажатие и его автоповторы. GNOME сообщает об отпускании,
// только если первой подняли основную клавишу, а не модификатор. Зато, пока
// держат всё сочетание, он повторяет нажатие: повторы кончились — отпустили.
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
	// Об отпускании одной клавиши GNOME сообщает всегда, а повторы обрывает набор
	// текста во время записи: по ним запись остановилась бы на первых же словах.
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

// keyRepeat — настройки автоповтора GNOME. ok=false, если на повторы нельзя
// полагаться. Подменяется в тестах.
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

// send ждёт место в канале: потерянное отпускание оставило бы запись включённой.
func (l *Listener) send(e Event) { l.Events <- e }

// Configure открывает системные настройки, где меняется сочетание.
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
