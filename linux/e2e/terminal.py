#!/usr/bin/env python3
"""A minimal terminal for gnome.py: GNOME Terminal's widget, name and paste keys.

Installed terminals want a systemd user session, which the test does not have.
"""
import sys
import gi
gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
gi.require_version("Vte", "2.91")
from gi.repository import Gdk, GLib, Gtk, Vte

GLib.set_prgname("gnome-terminal-server")
GLib.set_application_name("gnome-terminal-server")
terminal = Vte.Terminal()


def key(_, event):
    both = Gdk.ModifierType.CONTROL_MASK | Gdk.ModifierType.SHIFT_MASK
    if event.state & both == both and event.keyval in (Gdk.KEY_V, Gdk.KEY_v):
        terminal.paste_clipboard()
        return True


terminal.connect("key-press-event", key)
terminal.connect("child-exited", Gtk.main_quit)
terminal.spawn_async(Vte.PtyFlags.DEFAULT, None, sys.argv[1:], None, GLib.SpawnFlags.SEARCH_PATH, None, None, -1, None, None)
window = Gtk.Window(title="Terminal", default_width=700, default_height=400)
window.add(terminal)
window.show_all()
Gtk.main()
