// Package portaltest is a fake portal on a separate D-Bus bus: tests do not
// touch the real desktop.
package portaltest

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"

	"tinyasr-desktop/internal/portal"
)

const (
	name = "org.freedesktop.portal.Desktop"
	path = dbus.ObjectPath("/org/freedesktop/portal/desktop")
)

type options = portal.Options

// Key is a press (State 1) or a release (State 0).
type Key struct {
	Sym   int32
	State uint32
}

// Shortcut is a shortcut as it is passed to the portal.
type Shortcut struct {
	ID    string
	Props options
}

// Portal records what it was asked for. The fields are changed through Set.
type Portal struct {
	mu   sync.Mutex
	bus  *dbus.Conn
	t    *testing.T
	next int

	Deny    bool   // the user declines requests
	Trigger string // which keys the user has "assigned"

	AppID    string
	Keys     []Key
	Tokens   []string // the tokens that input was opened with
	Bound    []Shortcut
	Sessions []dbus.ObjectPath
	Closed   []dbus.ObjectPath
	issued   int
}

// New starts a bus with a portal on it and points this process to it.
func New(t *testing.T) *Portal {
	t.Helper()
	bin, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is required")
	}
	// Not t.TempDir: the bus address does not allow non-ASCII letters from a test name.
	dir, err := os.MkdirTemp("", "portal")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	daemon := exec.Command(bin, "--session", "--nofork", "--print-address", "--address=unix:tmpdir="+dir)
	out, err := daemon.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = daemon.Process.Kill(); _ = daemon.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
	p := &Portal{t: t, Trigger: "Press <Control><Alt>space"}
	p.Serve()
	t.Cleanup(func() { p.Stop() })
	return p
}

// Serve brings the portal up, also again after Stop.
func (p *Portal) Serve() {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		p.t.Fatal(err)
	}
	p.mu.Lock()
	p.bus = bus
	p.mu.Unlock()
	version := map[string]*prop.Prop{"version": {Value: uint32(1)}}
	if _, err := prop.Export(bus, path, prop.Map{portal.GlobalShortcuts: version, portal.RemoteDesktop: version}); err != nil {
		p.t.Fatal(err)
	}
	for iface, methods := range map[string]map[string]any{
		"org.freedesktop.host.portal.Registry": {"Register": p.register},
		portal.GlobalShortcuts:                 {"CreateSession": p.createSession, "BindShortcuts": p.bindShortcuts},
		portal.RemoteDesktop: {"CreateSession": p.createSession, "SelectDevices": p.selectDevices,
			"Start": p.start, "NotifyKeyboardKeysym": p.key, "NotifyKeyboardKeycode": p.key},
	} {
		if err := bus.ExportMethodTable(methods, path, iface); err != nil {
			p.t.Fatal(err)
		}
	}
	if _, err := bus.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		p.t.Fatal(err)
	}
}

// Stop takes the portal down, as when it restarts.
func (p *Portal) Stop() { _ = p.bus.Close() }

// Do reads and changes the fields under the lock.
func (p *Portal) Do(f func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f()
}

// Emit sends a GlobalShortcuts signal about the shortcut id in the last session.
func (p *Portal) Emit(signal, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.bus.Emit(path, portal.GlobalShortcuts+"."+signal, p.Sessions[len(p.Sessions)-1], id, uint64(0), options{})
}

// Rebind changes the keys as the user would do in the settings.
func (p *Portal) Rebind(trigger string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.bus.Emit(path, portal.GlobalShortcuts+".ShortcutsChanged", p.Sessions[len(p.Sessions)-1],
		[]Shortcut{{p.Bound[0].ID, options{"trigger_description": dbus.MakeVariant(trigger)}}})
}

func (p *Portal) register(id string, _ options) *dbus.Error {
	p.Do(func() { p.AppID = id })
	return nil
}

// respond answers with a signal, like the real portal. Called under the lock.
func (p *Portal) respond(sender dbus.Sender, opts options, results options) (dbus.ObjectPath, *dbus.Error) {
	token, _ := opts["handle_token"].Value().(string)
	who := strings.ReplaceAll(strings.TrimPrefix(string(sender), ":"), ".", "_")
	req := dbus.ObjectPath(fmt.Sprintf("%s/request/%s/%s", path, who, token))
	code := uint32(0)
	if p.Deny && results != nil {
		code, results = 1, nil
	}
	if results == nil {
		results = options{}
	}
	_ = p.bus.Emit(req, "org.freedesktop.portal.Request.Response", code, results)
	return req, nil
}

func (p *Portal) createSession(sender dbus.Sender, opts options) (dbus.ObjectPath, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next++
	session := dbus.ObjectPath(fmt.Sprintf("%s/session/test/s%d", path, p.next))
	p.Sessions = append(p.Sessions, session)
	closeSession := func() *dbus.Error {
		p.Do(func() { p.Closed = append(p.Closed, session) })
		return nil
	}
	_ = p.bus.ExportMethodTable(map[string]any{"Close": closeSession}, session, "org.freedesktop.portal.Session")
	deny := p.Deny
	p.Deny = false // declining is possible only in a dialog with a question
	defer func() { p.Deny = deny }()
	return p.respond(sender, opts, options{"session_handle": dbus.MakeVariant(string(session))})
}

func (p *Portal) bindShortcuts(sender dbus.Sender, _ dbus.ObjectPath, list []Shortcut, _ string, opts options) (dbus.ObjectPath, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Bound = list
	bound := []Shortcut{{list[0].ID, options{"trigger_description": dbus.MakeVariant(p.Trigger)}}}
	return p.respond(sender, opts, options{"shortcuts": dbus.MakeVariant(bound)})
}

func (p *Portal) selectDevices(sender dbus.Sender, _ dbus.ObjectPath, opts options) (dbus.ObjectPath, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	token, _ := opts["restore_token"].Value().(string)
	p.Tokens = append(p.Tokens, token)
	return p.respond(sender, opts, nil)
}

func (p *Portal) start(sender dbus.Sender, _ dbus.ObjectPath, _ string, opts options) (dbus.ObjectPath, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.issued++
	return p.respond(sender, opts, options{
		"devices":       dbus.MakeVariant(uint32(1)),
		"restore_token": dbus.MakeVariant(fmt.Sprintf("token-%d", p.issued)),
	})
}

func (p *Portal) key(_ dbus.ObjectPath, _ options, sym int32, state uint32) *dbus.Error {
	p.Do(func() { p.Keys = append(p.Keys, Key{sym, state}) })
	return nil
}
