// The app draws the panel and does all the work. This add-on gives it what
// GNOME keeps from apps: a click on the top bar, a place under it, and blur.
import Clutter from 'gi://Clutter';
import Cogl from 'gi://Cogl';
import Gio from 'gi://Gio';
import GObject from 'gi://GObject';
import Shell from 'gi://Shell';
import St from 'gi://St';

import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';

const NAME = 'io.github.rmay1er.TinyASRDesktop';
const PATH = '/io/github/rmay1er/TinyASRDesktop';
const WM_CLASS = 'tinyasr-desktop';
const TITLE = 'TinyASR Desktop';

const GAP = 6;
const RADIUS = 16; // of the app's panel
const BLUR = 40;
const PAD = 2 * BLUR; // keeps the blur's own edges out of sight

// Cuts the corners of what the actor draws.
const CORNERS = [Cogl.SnippetHook.FRAGMENT,
    'uniform vec2 size; uniform float radius;',
    `vec2 at = abs((cogl_tex_coord_in[0].xy - 0.5) * size) - size * 0.5 + radius;
     float edge = length(max(at, 0.0)) - radius;
     cogl_color_out *= clamp(0.5 - edge, 0.0, 1.0);`];

// GNOME 51 replaced Shell.GLSLEffect with snippets in Clutter.ShaderEffect.
const OldCorners = Shell.GLSLEffect && GObject.registerClass(
class TinyASRRoundedCorners extends Shell.GLSLEffect {
    vfunc_build_pipeline() {
        this.add_glsl_snippet(...CORNERS, false);
    }
});

function newCorners() {
    return OldCorners ? new OldCorners() : Clutter.ShaderEffect.new_with_snippet(Cogl.Snippet.new(...CORNERS));
}

function setCorners(effect, width, height) {
    // The old effect takes the location of a uniform, the new one its name.
    const uniform = name => OldCorners ? effect.get_uniform_location(name) : name;
    effect.set_uniform_float(uniform('size'), 2, [width, height]);
    effect.set_uniform_float(uniform('radius'), 1, [RADIUS]);
}

// What is behind a window, blurred: live clones of the wallpaper and of the
// windows under it.
class Glass {
    constructor(actor) {
        this._actor = actor;
        this._corners = newCorners();
        this._widget = new Clutter.Actor({clip_to_allocation: true});
        this._widget.add_effect(this._corners);
        this._blurred = new Clutter.Actor({clip_to_allocation: true});
        this._blurred.add_effect(new Shell.BlurEffect({mode: Shell.BlurMode.ACTOR, radius: BLUR, brightness: 0.8}));
        this._widget.add_child(this._blurred);

        const windows = global.get_window_actors();
        const below = windows.slice(0, windows.indexOf(actor)).filter(a => a.visible);
        this._clones = [Main.layoutManager._backgroundGroup, ...below].map(source => {
            const clone = new Clutter.Clone({source});
            this._blurred.add_child(clone);
            return clone;
        });
        actor.insert_child_at_index(this._widget, 0);
        this.update();
    }

    update() {
        const frame = this._actor.meta_window.get_frame_rect();
        // Not from the actor's position: it follows the window's a moment later.
        const buffer = this._actor.meta_window.get_buffer_rect();
        this._widget.set_position(frame.x - buffer.x, frame.y - buffer.y);
        this._widget.set_size(frame.width, frame.height);
        setCorners(this._corners, frame.width, frame.height);
        this._blurred.set_position(-PAD, -PAD);
        this._blurred.set_size(frame.width + 2 * PAD, frame.height + 2 * PAD);
        for (const clone of this._clones)
            clone.set_position(clone.source.x - frame.x + PAD, clone.source.y - frame.y + PAD);
    }

    destroy() {
        this._widget.destroy();
    }
}

const Indicator = GObject.registerClass(
class TinyASRIndicator extends PanelMenu.Button {
    _init(gicon, onClick) {
        super._init(0.5, TITLE, true);
        this._icon = new St.Icon({gicon, style_class: 'system-status-icon'});
        this.add_child(this._icon);
        this._onClick = onClick;
    }

    vfunc_event(event) {
        const type = event.type();
        if (type === Clutter.EventType.BUTTON_PRESS || type === Clutter.EventType.TOUCH_BEGIN) {
            this._onClick();
            return Clutter.EVENT_STOP;
        }
        return Clutter.EVENT_PROPAGATE;
    }

    setState(state) {
        for (const s of ['recording', 'warning']) {
            if (s === state)
                this._icon.add_style_class_name(`tinyasr-${s}`);
            else
                this._icon.remove_style_class_name(`tinyasr-${s}`);
        }
    }
});

export default class TinyASRExtension extends Extension {
    enable() {
        this._watch = Gio.bus_watch_name(Gio.BusType.SESSION, NAME, Gio.BusNameWatcherFlags.NONE,
            () => this._appeared(), () => this._vanished());
        this._mapped = global.window_manager.connect_after('map', (_wm, actor) => this._onMap(actor));
    }

    disable() {
        Gio.bus_unwatch_name(this._watch);
        global.window_manager.disconnect(this._mapped);
        if (this._indicator)
            this._call('Detach');
        this._vanished();
    }

    _call(method) {
        Gio.DBus.session.call(NAME, PATH, NAME, method, null, null,
            Gio.DBusCallFlags.NO_AUTO_START, -1, null, (bus, result) => {
                try {
                    const reply = bus.call_finish(result);
                    if (method === 'Attach')
                        this._indicator?.setState(reply.deepUnpack()[0]);
                } catch (e) {
                    console.warn(`TinyASR Desktop: ${method}: ${e.message}`);
                }
            });
    }

    _appeared() {
        const gicon = Gio.icon_new_for_string(`${this.path}/wave-symbolic.svg`);
        this._indicator = new Indicator(gicon, () => this._call('Toggle'));
        Main.panel.addToStatusArea(this.uuid, this._indicator);
        this._state = Gio.DBus.session.signal_subscribe(NAME, NAME, 'StateChanged', PATH, null,
            Gio.DBusSignalFlags.NONE, (_bus, _sender, _path, _iface, _signal, params) =>
                this._indicator.setState(params.deepUnpack()[0]));
        this._call('Attach');
    }

    _vanished() {
        this._release();
        if (this._state)
            Gio.DBus.session.signal_unsubscribe(this._state);
        this._indicator?.destroy();
        this._state = this._indicator = null;
    }

    _onMap(actor) {
        const window = actor.meta_window;
        if (!this._indicator || window.get_wm_class() !== WM_CLASS || window.get_title() !== TITLE)
            return;
        this._release();
        this._window = window;
        this._glass = new Glass(actor);
        this._signals = [
            window.connect('size-changed', () => this._place()),
            window.connect('position-changed', () => this._glass.update()),
            window.connect('unmanaging', () => this._release()),
        ];
        this._place();
        window.activate(global.get_current_time());
    }

    // Puts the panel under its icon, within the screen.
    _place() {
        const [x, y] = this._indicator.get_transformed_position();
        const area = Main.layoutManager.primaryMonitor;
        const {width} = this._window.get_frame_rect();
        const left = x + this._indicator.width / 2 - width / 2;
        this._window.move_frame(true,
            Math.round(Math.max(area.x + GAP, Math.min(left, area.x + area.width - width - GAP))),
            Math.round(y + this._indicator.height + GAP));
        this._glass.update();
    }

    _release() {
        if (!this._window)
            return;
        for (const id of this._signals)
            this._window.disconnect(id);
        this._glass.destroy();
        this._window = this._glass = this._signals = null;
    }
}
