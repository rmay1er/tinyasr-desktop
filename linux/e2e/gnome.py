#!/usr/bin/env python3
"""End-to-end test of the Linux app in a throwaway headless GNOME session.

Starts its own GNOME Shell, message bus, home folder and virtual microphone, so
the desktop you are using is not touched. Holds the record keys, plays a speech
sample into the microphone and checks that the text lands in a text editor.

    ./engine/build.sh && mygo build -platform linux/amd64
    python3 linux/e2e/gnome.py [--keep DIR] [--extension | --words | --hold]

DIR gets the logs and screenshots. --extension does the same with the GNOME
extension installed and then tests its top bar button, --words the "by word" mode with
taps, --hold the same mode with a single key held down.

Needs gnome-shell, xdg-desktop-portal-gnome, gnome-text-editor,
pipewire, wireplumber, python3-gi and gir1.2-vte-2.91. Uses about 1 GB of memory.
"""
import json, os, platform, shutil, signal, subprocess, sys, tempfile, time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
ARCH = {"x86_64": "amd64", "aarch64": "arm64"}[platform.machine()]
APP = os.path.join(ROOT, "build", "linux-" + ARCH, "tinyasr-desktop")
SPEECH = os.path.join(ROOT, "testdata", "jfk.wav")
EXPECTED = "ask not what your country can do for you"


def outside():
    """Re-runs this script inside a private bus, with nothing of the real session."""
    keep = sys.argv[sys.argv.index("--keep") + 1] if "--keep" in sys.argv else None
    tmp = tempfile.mkdtemp(prefix="tasr-e2e-")
    out = os.path.abspath(keep) if keep else os.path.join(tmp, "out")
    home, run = os.path.join(tmp, "home"), os.path.join(tmp, "run")
    apps = os.path.join(home, ".local/share/applications")
    for d in (out, apps, os.path.join(home, ".config")):
        os.makedirs(d, exist_ok=True)
    os.mkdir(run, 0o700)
    # The portals only grant permissions to an installed app.
    with open(os.path.join(apps, "tinyasr-desktop.desktop"), "w") as f:
        f.write(f"[Desktop Entry]\nType=Application\nName=TinyASR Desktop\nExec={APP}\nStartupWMClass=tinyasr-desktop\n")
    env = {k: os.environ[k] for k in ("PATH", "USER", "LOGNAME") if k in os.environ}
    env.update(HOME=home, XDG_RUNTIME_DIR=run, XDG_CURRENT_DESKTOP="GNOME", XDG_SESSION_TYPE="wayland",
               WAYLAND_DISPLAY="tasr-e2e", LANG="C.UTF-8", LIBGL_ALWAYS_SOFTWARE="1", GSK_RENDERER="cairo",
               GSETTINGS_BACKEND="keyfile", NO_AT_BRIDGE="0", E2E_OUT=out)
    # An empty system bus: the real one leads to the login manager.
    system = os.path.join(tmp, "system-bus")
    with open(os.path.join(tmp, "system.conf"), "w") as f:
        f.write(f"""<busconfig><type>session</type><listen>unix:path={system}</listen><policy context="default">
            <allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy></busconfig>""")
    env["DBUS_SYSTEM_BUS_ADDRESS"] = "unix:path=" + system
    system_bus = subprocess.Popen(["dbus-daemon", "--nofork", "--config-file=" + os.path.join(tmp, "system.conf")])
    log = open(os.path.join(out, "session.log"), "w")
    p = subprocess.Popen(["dbus-run-session", "--", sys.executable, os.path.abspath(__file__), "--inside",
                          *(a for a in sys.argv if a in ("--extension", "--words", "--hold"))],
                         env=env, start_new_session=True, stderr=log)
    try:
        code = p.wait(timeout=240)
    except subprocess.TimeoutExpired:
        code = "timeout"
    finally:
        # Only the processes of this test: they share its process group.
        try:
            os.killpg(p.pid, signal.SIGTERM)
            time.sleep(1)
            os.killpg(p.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        system_bus.terminate()
        system_bus.wait()
        shutil.rmtree(tmp, ignore_errors=True)
    sys.exit(code)


def inside():
    import gi
    gi.require_version("Atspi", "2.0")
    from gi.repository import Atspi, Gio, GLib

    out = os.environ["E2E_OUT"]
    bus = Gio.bus_get_sync(Gio.BusType.SESSION)
    procs = []

    def spawn(name, *args, **env):
        log = open(os.path.join(out, name + ".log"), "w")
        p = subprocess.Popen(args, stdout=log, stderr=log, env={**os.environ, **env})
        procs.append(p)
        return p

    def call(name, path, iface, method, sig="()", args=(), timeout=15000):
        r = bus.call_sync(name, path, iface, method, GLib.Variant(sig, args), None, 0, timeout, None)
        return r.unpack()

    def fail(why):
        print("FAIL:", why)
        raise SystemExit(1)

    def wait(what, check, timeout=20):
        end = time.time() + timeout
        while time.time() < end:
            try:
                got = check()
                if got:
                    return got
            except GLib.Error:
                pass
            time.sleep(0.2)
        shot("failed")
        desktop = Atspi.get_desktop(0)
        for i in range(desktop.get_child_count()):
            a = desktop.get_child_at_index(i)
            print("  app", a and a.get_name())
            if a and ("portal" in a.get_name() or "control" in a.get_name()):
                for n in walk(a):
                    print("    ", n.get_role_name(), repr(n.get_name()))
        fail(f"timed out waiting for {what}")

    def shell(js):
        ok, res = call("org.gnome.Shell", "/org/gnome/Shell", "org.gnome.Shell", "Eval", "(s)", (js,))
        return res if ok else None

    def shot(name):
        try:
            call("org.gnome.Shell.Screenshot", "/org/gnome/Shell/Screenshot", "org.gnome.Shell.Screenshot",
                 "Screenshot", "(bbs)", (False, False, os.path.join(out, name + ".png")))
        except GLib.Error as e:
            print("no screenshot:", e.message)

    def step(text):
        print(f"[{time.time() - began:5.1f}s] {text}", flush=True)

    began = time.time()
    # A microphone of our own. The policy profile leaves real sound cards alone.
    spawn("pipewire", "pipewire")
    wait("pipewire", lambda: os.path.exists(os.environ["XDG_RUNTIME_DIR"] + "/pipewire-0"))
    spawn("wireplumber", "wireplumber", "-p", "policy")
    spawn("pipewire-pulse", "pipewire-pulse")
    wait("sound", lambda: subprocess.run(["pactl", "info"], capture_output=True).returncode == 0)
    subprocess.run(["pactl", "load-module", "module-null-sink", "sink_name=speaker"],
                   check=True, capture_output=True)
    # The app hears what is played. It refuses the monitor itself: that is no microphone.
    subprocess.run(["pactl", "load-module", "module-remap-source", "master=speaker.monitor", "source_name=mic"],
                   check=True, capture_output=True)
    subprocess.run(["pactl", "set-default-source", "mic"], check=True)

    extension = "--extension" in sys.argv
    if extension:
        subprocess.run([APP, "gnome-extension", "install"], check=True)
        picture = "file://" + os.path.join(ROOT, "docs/hero.jpg")
        subprocess.run(["gsettings", "set", "org.gnome.desktop.background", "picture-uri", picture], check=True)
    if "--hold" in sys.argv:
        # F9, as if chosen in the settings before.
        base = "org.gnome.settings-daemon.global-shortcuts"
        subprocess.run(["gsettings", "set", base, "applications", "['tinyasr-desktop']"], check=True)
        subprocess.run(["gsettings", "set", f"{base}.application:/org/gnome/settings-daemon/global-shortcuts/tinyasr-desktop/",
                        "shortcuts", "[('record', {'shortcuts': <['F9']>, 'description': <'Hold to dictate'>})]"], check=True)
    spawn("shell", "gnome-shell", "--headless", "--unsafe-mode", "--wayland-display", "tasr-e2e",
          "--virtual-monitor", "1280x800")
    wait("GNOME Shell", lambda: shell("Main.layoutManager._startingUp") == "false", 60)
    display = wait("XWayland", lambda: shell("imports.gi.GLib.getenv('DISPLAY')")).strip('"')
    os.environ["DISPLAY"] = display
    os.environ["XAUTHORITY"] = shell("imports.gi.GLib.getenv('XAUTHORITY')").strip('"')
    call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "UpdateActivationEnvironment",
         "(a{ss})", ({k: os.environ[k] for k in ("DISPLAY", "XAUTHORITY")},))
    shell("Main.overview.hide()")
    step("GNOME Shell is up")

    # A keyboard, as if someone typed on it.
    mutter = "org.gnome.Mutter.RemoteDesktop"
    (seat,) = call(mutter, "/org/gnome/Mutter/RemoteDesktop", mutter, "CreateSession")
    call(mutter, seat, mutter + ".Session", "Start")

    def key(code, down):
        call(mutter, seat, mutter + ".Session", "NotifyKeyboardKeycode", "(ub)", (code, down))

    def tap(*codes):
        for c in codes:
            key(c, True)
        for c in reversed(codes):
            key(c, False)
        time.sleep(0.05)

    CTRL, ALT, SPACE, ENTER, TAB, ESC, META = 29, 56, 57, 28, 15, 1, 125

    def focused():
        return shell("global.display.focus_window ? global.display.focus_window.get_wm_class() + '|' + "
                     "global.display.focus_window.get_title() : ''").strip('"')

    def walk(node, depth=0):
        yield node
        if depth < 25:
            for i in range(node.get_child_count()):
                child = node.get_child_at_index(i)
                if child:
                    yield from walk(child, depth + 1)

    Atspi.init()

    def app_node(name):
        desktop = Atspi.get_desktop(0)
        for i in range(desktop.get_child_count()):
            a = desktop.get_child_at_index(i)
            if a and name in (a.get_name() or ""):
                return a

    # Live mode: it runs the streaming and the final recognition.
    config = os.path.join(os.environ["HOME"], ".config/tinyasr-desktop")
    os.makedirs(config)
    with open(config + "/config.json", "w") as f:
        f.write('{"lang": "en", "mode": "%s"}' % ("words" if {"--words", "--hold"} & set(sys.argv) else "preview"))
    spawn("app", APP)
    def panel_shown():
        return shell("global.get_window_actors().filter(a => a.visible && a.meta_window.get_title() === "
                     "'TinyASR Desktop').length") != "0"

    def mouse(x, y):
        """Clicks at a point of the screen."""
        # By way of the bottom left corner: the top one opens the overview.
        for dx, dy in ((0, 5000), (-5000, 0), (x, y - 799)):
            call(mutter, seat, mutter + ".Session", "NotifyPointerMotionRelative", "(dd)", (dx, dy))
            time.sleep(0.1)
        for down in (True, False):
            call(mutter, seat, mutter + ".Session", "NotifyPointerButton", "(ib)", (272, down))
            time.sleep(0.05)

    def top_bar():
        button = "Main.panel.statusArea['tinyasr-desktop@rmay1er.github.io']"
        frame = ("(w => { const r = w.meta_window.get_frame_rect(); return [r.x, r.y, r.width, r.height]; })"
                 "(global.get_window_actors().find(a => a.meta_window.get_title() === 'TinyASR Desktop'))")
        wait("the button in the top bar", lambda: shell(f"!!{button}") == "true", 10)
        x, y = json.loads(shell(f"(() => {{ const [x, y] = {button}.get_transformed_position(); "
                                f"return [x + {button}.width / 2, y + {button}.height / 2]; }})()"))
        mouse(x, y)
        wait("the panel", panel_shown, 5)
        time.sleep(1)
        shot("glass")
        left, top, width, height = json.loads(shell(frame))
        print("      button at", (x, y), "panel at", (left, top, width, height))
        if not (left <= x <= left + width and 0 < top - 32 < 20):
            fail("the panel is not under its button")
        step("one click opens the panel under the button")
        def setting(name):
            return json.load(open(config + "/config.json")).get(name)
        mouse(left + 265, top + 127)  # the language
        time.sleep(1)
        shot("languages")
        mouse(left + 50, top + 163)  # Ukrainian, the last one installed
        wait("the language to change", lambda: setting("lang") == "uk", 5)
        if json.loads(shell(frame))[3] != height:
            fail("the panel changed its height")
        mouse(left + 274, top + 30)  # Done
        time.sleep(1)
        step("the language screen works")
        mouse(left + 250, top + 211)  # Paste with
        time.sleep(1)
        shot("menu")
        if not panel_shown():
            fail("the panel closed as its menu opened")
        mouse(left + 310, top + 292)  # Ctrl+Shift+V
        wait("the paste keys to change", lambda: setting("paste") == "ctrl-shift-v", 5)
        time.sleep(0.5)
        if not panel_shown():
            fail("the panel closed after a choice in its menu")
        step("the menu works")
        mouse(x, y)
        wait("the panel to close", lambda: not panel_shown(), 5)
        mouse(x, y)
        wait("the panel to open again", panel_shown, 5)
        time.sleep(0.5)
        mouse(300, 400)
        wait("a click elsewhere to close the panel", lambda: not panel_shown(), 5)
        step("clicks on the button and elsewhere close it")

    # The questions a user answers on the first run.
    PORTAL, SHORTCUTS = "xdg-desktop-portal-gnome", "gnome-control-center-global-shortcuts-provider"

    def find(app, role, *names):
        node = app_node(app)
        for n in walk(node) if node else ():
            if n.get_role() == role and (not names or n.get_name() in names) \
                    and n.get_state_set().contains(Atspi.StateType.SHOWING):
                return n

    def click(node):
        """Tabs to a control and presses Space: GTK gives its switches no accessible action."""
        for _ in range(20):
            node.clear_cache_single()
            if node.get_state_set().contains(Atspi.StateType.FOCUSED):
                return tap(SPACE)
            tap(TAB)
            time.sleep(0.15)
        fail(f"cannot reach {node.get_role_name()} {node.get_name()!r} with the keyboard")

    toggle = wait("the paste permission dialog", lambda: find(PORTAL, Atspi.Role.SWITCH), 30)
    time.sleep(1)
    shot("dialog-paste")
    click(toggle)
    time.sleep(0.5)
    click(wait("Share", lambda: find(PORTAL, Atspi.Role.BUTTON, "Share")))
    step("allowed pasting")
    if "--hold" not in sys.argv:
        add = wait("the shortcut dialog", lambda: find(SHORTCUTS, Atspi.Role.BUTTON, "Add"), 30)
        time.sleep(1)
        shot("dialog-shortcut")
        click(add)
    wait("the panel", lambda: "tinyasr" in focused().lower())
    time.sleep(1)
    shot("panel")
    step("permissions granted, the panel is open")
    tap(ESC)
    wait("the panel to close on Esc", lambda: "tinyasr" not in focused().lower(), 5)

    spawn("editor", "gnome-text-editor", "--new-window")
    wait("the editor", lambda: "text" in focused().lower().split("|")[0])
    time.sleep(1)

    def editor_text():
        node = app_node("text-editor") or app_node("TextEditor")
        for n in walk(node) if node else ():
            if n.get_role() == Atspi.Role.TEXT and n.get_state_set().contains(Atspi.StateType.MULTI_LINE):
                return Atspi.Text.get_text(n, 0, Atspi.Text.get_character_count(n))
        return ""

    def dictate(name, landed, release, tapped=False):
        window = focused()
        for c in (META, ALT, SPACE):
            key(c, True)
        if tapped:
            time.sleep(0.12)
            for c in release:
                key(c, False)
                time.sleep(0.03)
        time.sleep(0.5)
        play = subprocess.Popen(["paplay", "--device=speaker", SPEECH])
        time.sleep(6)
        shot(name)
        if focused() != window:
            fail(f"the overlay took the focus from {window}: {focused()}")
        # At the bottom center of the 1280x800 screen.
        left, top, width, height = json.loads(shell(
            "(r => [r.x, r.y, r.width, r.height])(global.get_window_actors().find(a => a.visible && "
            "/tinyasr/i.test(a.meta_window.get_wm_class())).meta_window.get_frame_rect())"))
        if abs(left + width / 2 - 640) > 2 or top < 650:
            fail(f"the overlay is not at the bottom center: {(left, top, width, height)}")
        play.wait()
        time.sleep(0.4)
        if tapped:
            for c in (META, ALT, SPACE):
                key(c, True)
            time.sleep(0.12)
        for c in release:
            key(c, False)
            time.sleep(0.05)
        released = time.time()
        wait("the text", landed, 20)
        step(f"{name}: pasted {time.time() - released:.1f}s after release")

    # Use the isolated Shell's clipboard so the test also works without wl-clipboard.
    def clipboard():
        result = shell("""new Promise(resolve => {
            const St = imports.gi.St;
            St.Clipboard.get_default().get_text(St.ClipboardType.CLIPBOARD,
                (_clipboard, text) => resolve(text));
        })""")
        if result is None:
            fail("cannot read the GNOME clipboard")
        return json.loads(result)

    shell("""(() => {
        const St = imports.gi.St;
        St.Clipboard.get_default().set_text(St.ClipboardType.CLIPBOARD, "было в буфере");
    })()""")
    wait("the initial clipboard text", lambda: clipboard() == "было в буфере", 5)

    def chord(release):
        for c in (META, ALT, SPACE):
            key(c, True)
        time.sleep(0.12)
        for c in release:
            key(c, False)
            time.sleep(0.03)

    by_word = {"--words", "--hold"} & set(sys.argv)
    if by_word:
        F9, hold = 67, "--hold" in sys.argv
        # A tap starts, the text grows while the speech plays, a tap stops.
        wait("the editor to have the focus again", lambda: "text" in focused().lower().split("|")[0])
        if hold:
            key(F9, True)
        else:
            chord((META, ALT, SPACE))
        time.sleep(1.5)
        play = subprocess.Popen(["paplay", "--device=speaker", SPEECH])
        drafts = []
        while play.poll() is None:
            now = editor_text()
            if now and (not drafts or drafts[-1] != now):
                drafts.append(now)
            time.sleep(0.1)
        shot("words")
        for d in drafts:
            print("     ", repr(d))
        if len(drafts) < 3:
            fail("the text did not grow during the speech")
        time.sleep(0.5)
        if hold:
            key(F9, False)
        else:
            chord((SPACE, ALT, META))
        wait("the whole text", lambda: "ask what you can do for your country" in editor_text().lower())
        time.sleep(1.5)
        final = editor_text()
        step(f"by word: {final!r}")
        if EXPECTED not in final.lower() or final.lower().count("fellow") != 1:
            fail("the text is garbled")
        if clipboard() != "было в буфере":
            fail(f"the clipboard was not restored: {clipboard()!r}")

        # Stopping while words are being typed, at different moments.
        def recording():
            return shell("global.get_window_actors().filter(a => a.visible && /tinyasr/i.test("
                         "a.meta_window.get_wm_class())).length") != "0"
        stuck = 0
        for n in range(8):
            play = subprocess.Popen(["paplay", "--device=speaker", SPEECH])
            time.sleep(0.2)
            if hold:
                key(F9, True)
            else:
                chord(((META, ALT, SPACE), (SPACE, ALT, META))[n % 2])
            time.sleep(1.5)
            if not recording():
                print("      round", n, "did not start")
                stuck += 1
            time.sleep(2.5 + n * 0.17)
            if not recording():
                print("      round", n, "stopped by itself")
                stuck += 1
            if hold:
                key(F9, False)
            else:
                chord(((SPACE, ALT, META), (META, ALT, SPACE))[n % 2])
            time.sleep(2.5)
            if recording():
                print("      round", n, "did not stop")
                shot(f"stuck-{n}")
                stuck += 1
                (tap(F9) if hold else chord((SPACE, ALT, META)))
                time.sleep(2.5)
            play.terminate()
            play.wait()
        if stuck:
            fail(f"{stuck} problems starting and stopping")
        step("PASS")
        return

    dictate("dictation", lambda: EXPECTED in editor_text().lower(), (SPACE, ALT, META))
    print("     ", repr(editor_text()))
    time.sleep(1)
    if clipboard() != "было в буфере":
        fail(f"the clipboard was not restored: {clipboard()!r}")
    step("the clipboard is restored")

    # Pasting works with text the keyboard layout cannot type.
    wait("the editor to have the focus again", lambda: "text" in focused().lower().split("|")[0])
    tap(CTRL, 47)
    wait("Cyrillic text", lambda: "было в буфере" in editor_text(), 5)

    # A terminal pastes on other keys. cat writes what it gets into a file.
    got = os.path.join(out, "terminal.txt")
    spawn("terminal", sys.executable, os.path.join(ROOT, "linux", "e2e", "terminal.py"), "sh", "-c", f"cat >> {got}")
    wait("the terminal", lambda: "gnome-terminal" in focused().lower())
    time.sleep(1.5)

    def in_terminal():
        tap(ENTER)
        return EXPECTED in open(got).read().lower()

    # GNOME does not report the release when a modifier goes up first.
    dictate("terminal", in_terminal, (META, ALT, SPACE))
    # A tap starts the recording, the next one stops it.
    open(got, "r+").truncate(0)
    time.sleep(1)
    dictate("tapped", in_terminal, (SPACE, ALT, META), tapped=True)
    # A layout without the letter V.
    layouts = ["gsettings", "set", "org.gnome.desktop.input-sources", "sources"]
    subprocess.run([*layouts, "[('xkb', 'ara'), ('xkb', 'us')]"], check=True)
    open(got, "r+").truncate(0)
    time.sleep(1.5)
    dictate("arabic", in_terminal, (SPACE, ALT, META))
    subprocess.run([*layouts, "[('xkb', 'us')]"], check=True)
    # Starting the app again opens the panel; it closes as another window takes the focus.
    spawn("again", APP)
    wait("the panel to open again", lambda: "tinyasr" in focused().lower(), 10)
    time.sleep(0.7)
    shot("panel-again")
    shell("global.get_window_actors().map(a => a.meta_window).find(w => /gnome-terminal/i.test(w.get_wm_class())).activate(0)")
    wait("the panel to close", lambda: shell("global.get_window_actors().filter(a => a.visible && /tinyasr/i.test("
         "a.meta_window.get_wm_class()) && a.meta_window.get_frame_rect().height > 100).length") == "0", 5)
    if extension:
        top_bar()
    step("PASS")
    for p in reversed(procs):
        p.terminate()


inside() if "--inside" in sys.argv else outside()
