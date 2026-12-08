// Dictation: the GNOME Shell side of the app (ADR 0004).
//
// It holds no logic of its own. It forwards hotkey press and release to the
// dictationd service over D-Bus and performs Insertion when the service
// asks, through the Shell1 interface it exports.

import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Meta from 'gi://Meta';
import Shell from 'gi://Shell';
import St from 'gi://St';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';

const SERVICE_NAME = 'io.github.chirag3003.Dictation';
const SERVICE_PATH = '/io/github/chirag3003/Dictation';
const SERVICE_IFACE = 'io.github.chirag3003.Dictation1';

const SHELL_NAME = 'io.github.chirag3003.Dictation.Shell';
const SHELL_PATH = '/io/github/chirag3003/Dictation/Shell';
const SHELL_IFACE_XML = `
<node>
  <interface name="io.github.chirag3003.Dictation.Shell1">
    <method name="Insert">
      <arg name="text" type="s" direction="in"/>
      <arg name="method" type="s" direction="out"/>
    </method>
  </interface>
</node>`;

const HOTKEY_KEY = 'hotkey';
const CALL_TIMEOUT_MS = 2000;

// Release detection. Measured on GNOME Shell 50 (Mutter 18): a keybinding
// with TRIGGER_RELEASE delivers the release only when the key (Z) goes up
// before the modifier (Super). When Super goes up first no release arrives,
// so we also poll the modifier state while the hotkey is held.
const RELEASE_POLL_MS = 16;

const MODIFIER_MASKS = {
    super: Clutter.ModifierType.MOD4_MASK,
    control: Clutter.ModifierType.CONTROL_MASK,
    primary: Clutter.ModifierType.CONTROL_MASK,
    ctrl: Clutter.ModifierType.CONTROL_MASK,
    shift: Clutter.ModifierType.SHIFT_MASK,
    alt: Clutter.ModifierType.MOD1_MASK,
};

/** The Clutter modifier mask an accelerator like "<Super>z" needs held. */
function modifierMask(accel) {
    let mask = 0;
    for (const [, name] of accel.matchAll(/<(\w+)>/g))
        mask |= MODIFIER_MASKS[name.toLowerCase()] ?? 0;
    return mask;
}

export default class DictationExtension extends Extension {
    enable() {
        this._settings = this.getSettings();
        this._held = false;
        this._pollId = 0;
        this._serviceWarned = false;
        this._queue = Promise.resolve();

        Main.wm.addKeybinding(HOTKEY_KEY, this._settings,
            Meta.KeyBindingFlags.IGNORE_AUTOREPEAT | Meta.KeyBindingFlags.TRIGGER_RELEASE,
            Shell.ActionMode.NORMAL | Shell.ActionMode.OVERVIEW,
            this._onHotkey.bind(this));

        this._shellObject = Gio.DBusExportedObject.wrapJSObject(SHELL_IFACE_XML, this);
        this._shellObject.export(Gio.DBus.session, SHELL_PATH);
        this._shellNameId = Gio.bus_own_name_on_connection(Gio.DBus.session,
            SHELL_NAME, Gio.BusNameOwnerFlags.REPLACE, null, null);
    }

    disable() {
        Main.wm.removeKeybinding(HOTKEY_KEY);
        this._stopPolling();
        if (this._held)
            this._callService('Cancel');
        this._held = false;

        Gio.bus_unown_name(this._shellNameId);
        this._shellObject.unexport();
        this._shellObject = null;
        this._settings = null;
    }

    _onHotkey(_display, _window, event) {
        const type = event?.type();
        if (type === Clutter.EventType.KEY_RELEASE)
            this._release('key-release');
        else
            this._press();
    }

    _press() {
        if (this._held)
            return;
        this._held = true;
        this._callService('HotkeyDown');

        const accel = this._settings.get_strv(HOTKEY_KEY)[0] ?? '';
        const mask = modifierMask(accel);
        if (mask === 0)
            return; // no modifier to poll; rely on the key release alone
        this._pollId = GLib.timeout_add(GLib.PRIORITY_HIGH, RELEASE_POLL_MS, () => {
            const [, , mods] = global.get_pointer();
            if ((mods & mask) !== mask) {
                this._pollId = 0;
                this._release('modifier-poll');
                return GLib.SOURCE_REMOVE;
            }
            return GLib.SOURCE_CONTINUE;
        });
    }

    _release(how) {
        if (!this._held)
            return;
        this._held = false;
        this._stopPolling();
        this._releaseHow = how;
        this._releasedAt = GLib.get_monotonic_time();
        this._callService('HotkeyUp');
    }

    _stopPolling() {
        if (this._pollId) {
            GLib.source_remove(this._pollId);
            this._pollId = 0;
        }
    }

    // Calls go out one at a time: D-Bus does not keep the order of calls
    // the service handles concurrently, and a release must never overtake
    // its press.
    _callService(method) {
        this._queue = (this._queue ?? Promise.resolve()).then(() => new Promise(resolve => {
            Gio.DBus.session.call(SERVICE_NAME, SERVICE_PATH, SERVICE_IFACE, method,
                null, null, Gio.DBusCallFlags.NONE, CALL_TIMEOUT_MS, null,
                (conn, res) => {
                    try {
                        conn.call_finish(res);
                        this._serviceWarned = false;
                    } catch (e) {
                        // The service is down or still loading: nothing to
                        // show yet (the Overlay will report it), so log once.
                        if (!this._serviceWarned)
                            console.warn(`Dictation: ${method} failed: ${e.message}`);
                        this._serviceWarned = true;
                    }
                    resolve();
                });
        }));
    }

    // Shell1.Insert, called by the service with the final text.
    Insert(text) {
        let method;
        if (Main.inputMethod.currentFocus) {
            Main.inputMethod.commit(text);
            method = 'commit';
        } else {
            // No text field has input-method focus. The paste fallback comes
            // later; for now leave the text on the clipboard.
            St.Clipboard.get_default().set_text(St.ClipboardType.CLIPBOARD, text);
            method = 'clipboard-only';
        }
        if (this._releasedAt) {
            const ms = (GLib.get_monotonic_time() - this._releasedAt) / 1000;
            console.log(`Dictation: inserted ${text.length} chars via ${method}, ` +
                `${ms.toFixed(0)} ms after release (detected by ${this._releaseHow})`);
            this._releasedAt = 0;
        }
        return method;
    }
}
