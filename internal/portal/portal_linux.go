// Package portal talks to XDG Desktop Portal: it gives apps on Wayland
// global shortcuts and input into other windows.
package portal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
)

const (
	busName = "org.freedesktop.portal.Desktop"
	objPath = dbus.ObjectPath("/org/freedesktop/portal/desktop")

	GlobalShortcuts = "org.freedesktop.portal.GlobalShortcuts"
	RemoteDesktop   = "org.freedesktop.portal.RemoteDesktop"

	requestIface = "org.freedesktop.portal.Request"
	sessionIface = "org.freedesktop.portal.Session"
)

// AppID is the name of the desktop file under which the portal remembers permissions.
const AppID = "tinyasr-desktop"

// ErrDenied means that the user closed or declined the system dialog.
var ErrDenied = errors.New("the request was declined")

var tokens atomic.Uint64

// Options are the parameters of a portal call.
type Options = map[string]dbus.Variant

// Conn is a separate connection to the bus: the portal ties permissions to it.
type Conn struct{ bus *dbus.Conn }

// Open connects to the portal and registers the app with it.
func Open() (*Conn, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	c := &Conn{bus}
	// Registering is possible only before the first call. Old portals do not know this
	// interface and identify the app by themselves, so this is not an error.
	bus.Object(busName, objPath).Call("org.freedesktop.host.portal.Registry.Register", 0, AppID, Options{})
	return c, nil
}

func (c *Conn) Close() { _ = c.bus.Close() }

// Version returns the version of the portal interface, 0 if it is missing.
func (c *Conn) Version(iface string) uint32 {
	v, err := c.bus.Object(busName, objPath).GetProperty(iface + ".version")
	if err != nil {
		return 0
	}
	n, _ := v.Value().(uint32)
	return n
}

// Call calls a method that answers at once.
func (c *Conn) Call(ctx context.Context, method string, args ...any) error {
	return c.bus.Object(busName, objPath).CallWithContext(ctx, method, 0, args...).Err
}

func token() string { return fmt.Sprintf("tinyasr%d", tokens.Add(1)) }

// Request calls a method that answers with a signal: it may wait for a decision
// of the user. opts becomes the last argument.
func (c *Conn) Request(ctx context.Context, method string, opts Options, args ...any) (Options, error) {
	tok := token()
	if opts == nil {
		opts = Options{}
	}
	opts["handle_token"] = dbus.MakeVariant(tok)
	// The path of the answer is known in advance: subscribe before the call, so as not to miss it.
	sender := strings.ReplaceAll(strings.TrimPrefix(c.bus.Names()[0], ":"), ".", "_")
	path := dbus.ObjectPath(fmt.Sprintf("%s/request/%s/%s", objPath, sender, tok))
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(requestIface), dbus.WithMatchMember("Response")}
	if err := c.bus.AddMatchSignal(match...); err != nil {
		return nil, err
	}
	defer func() { _ = c.bus.RemoveMatchSignal(match...) }()
	signals := make(chan *dbus.Signal, 32)
	c.bus.Signal(signals)
	defer c.bus.RemoveSignal(signals)

	if err := c.Call(ctx, method, append(args, opts)...); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			c.bus.Object(busName, path).Go(requestIface+".Close", dbus.FlagNoReplyExpected, nil)
			return nil, ctx.Err()
		case s, ok := <-signals:
			if !ok {
				return nil, dbus.ErrClosed
			}
			if s.Path != path || s.Name != requestIface+".Response" {
				continue
			}
			var code uint32
			var results Options
			if err := dbus.Store(s.Body, &code, &results); err != nil {
				return nil, err
			}
			switch code {
			case 0:
				return results, nil
			case 1:
				return nil, fmt.Errorf("%s: %w", method, ErrDenied)
			}
			return nil, fmt.Errorf("%s: the desktop portal failed", method)
		}
	}
}

// Session creates a session of the interface iface.
func (c *Conn) Session(ctx context.Context, iface string) (dbus.ObjectPath, error) {
	res, err := c.Request(ctx, iface+".CreateSession", Options{"session_handle_token": dbus.MakeVariant(token())})
	if err != nil {
		return "", err
	}
	// By the specification this is a path, but portals return a string.
	switch h := res["session_handle"].Value().(type) {
	case string:
		return dbus.ObjectPath(h), nil
	case dbus.ObjectPath:
		return h, nil
	}
	return "", errors.New("the desktop portal returned no session")
}

// CloseSession ends the session.
func (c *Conn) CloseSession(session dbus.ObjectPath) {
	_ = c.bus.Object(busName, session).Call(sessionIface+".Close", 0).Err
}

// Signals subscribes to the signals of the interface and to the closing of sessions.
// The channel closes together with the connection.
func (c *Conn) Signals(iface string) (<-chan *dbus.Signal, error) {
	for _, i := range []string{iface, sessionIface} {
		if err := c.bus.AddMatchSignal(dbus.WithMatchInterface(i)); err != nil {
			return nil, err
		}
	}
	// The portal may have restarted: sessions then disappear without a signal.
	if err := c.bus.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, busName)); err != nil {
		return nil, err
	}
	ch := make(chan *dbus.Signal, 64)
	c.bus.Signal(ch)
	return ch, nil
}

// Gone reports whether the session no longer exists.
func Gone(s *dbus.Signal, session dbus.ObjectPath) bool {
	switch s.Name {
	case sessionIface + ".Closed":
		return s.Path == session
	case "org.freedesktop.DBus.NameOwnerChanged":
		return len(s.Body) > 0 && s.Body[0] == busName
	}
	return false
}
