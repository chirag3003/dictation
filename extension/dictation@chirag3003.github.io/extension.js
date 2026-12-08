// Dictation: the GNOME Shell side of the app (ADR 0004).
//
// It holds no logic of its own. It forwards hotkey press and release to the
// dictationd service over D-Bus (the service decides between Hands-free and
// Hold-to-talk), binds Esc to cancel while a Dictation is listening, shows
// the Overlay from the service's signals, and performs Insertion and
// reports the focused app when the service asks, through the Shell1
// interface it exports.

import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Meta from 'gi://Meta';
import Shell from 'gi://Shell';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';

import {Overlay} from './overlay.js';
import {Inserter, focusedApp} from './insertion.js';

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
    <method name="GetFocusedApp">
      <arg name="appId" type="s" direction="out"/>
      <arg name="wmClass" type="s" direction="out"/>
      <arg name="isTerminal" type="b" direction="out"/>
    </method>
  </interface>
</node>`;

const HOTKEY_KEY = 'hotkey';
const TERMINALS_KEY = 'terminal-apps';
const CANCEL_KEY = 'Escape';
// Mutter's own binding on <Super>Escape; while listening we take it over
// so that Esc cancels while Super is held for Hold-to-talk.
const RESTORE_SHORTCUTS = 'restore-shortcuts';
const MUTTER_WAYLAND_KEYS = 'org.gnome.mutter.wayland.keybindings';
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
        this._cancelActions = [];
        this._tookRestoreShortcuts = false;
        this._overlay = new Overlay();
        this._inserter = new Inserter();

        Main.wm.addKeybinding(HOTKEY_KEY, this._settings,
            Meta.KeyBindingFlags.IGNORE_AUTOREPEAT | Meta.KeyBindingFlags.TRIGGER_RELEASE,
            Shell.ActionMode.NORMAL | Shell.ActionMode.OVERVIEW,
            this._onHotkey.bind(this));
        this._acceleratorId = global.display.connect('accelerator-activated',
            (_display, action) => {
                if (this._cancelActions.includes(action))
                    this._callService('Cancel');
            });
        this._signalId = Gio.DBus.session.signal_subscribe(SERVICE_NAME, SERVICE_IFACE,
            null, SERVICE_PATH, null, Gio.DBusSignalFlags.NONE,
            (_conn, _sender, _path, _iface, signal, params) => this._onSignal(signal, params));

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
        this._bindCancel(false);
        global.display.disconnect(this._acceleratorId);
        Gio.DBus.session.signal_unsubscribe(this._signalId);
        this._overlay.destroy();
        this._overlay = null;
        this._inserter.destroy();
        this._inserter = null;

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
        this._hotkeyAt = GLib.get_monotonic_time();
        this._hotkeyHow = 'press';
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
        this._hotkeyHow = how;
        this._hotkeyAt = GLib.get_monotonic_time();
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
                        // The service is down or still loading. Say so on a
                        // press, and log once.
                        if (method === 'HotkeyDown')
                            this._overlay?.flash(serviceProblem(e), 'error');
                        if (!this._serviceWarned)
                            console.warn(`Dictation: ${method} failed: ${e.message}`);
                        this._serviceWarned = true;
                    }
                    resolve();
                });
        }));
    }

    _onSignal(signal, params) {
        const args = params.deepUnpack();
        switch (signal) {
        case 'StateChanged':
            this._bindCancel(args[0] === 'listening');
            this._overlay.setState(args[0]);
            break;
        case 'Level':
            this._overlay.pushLevel(args[0]);
            break;
        case 'LiveText':
            this._overlay.setLiveText(args[0]);
            break;
        case 'Error':
            this._overlay.flash(`Error: ${args[1]}`, 'error');
            break;
        }
    }

    // Esc cancels, but is only grabbed while a Dictation is listening so
    // that it reaches apps the rest of the time. It is also grabbed with the
    // hotkey's modifiers, which are still down during Hold-to-talk.
    _bindCancel(on) {
        if (on && this._cancelActions.length === 0) {
            const hotkey = this._settings.get_strv(HOTKEY_KEY)[0] ?? '';
            const mods = hotkey.match(/^(<\w+>)*/)[0];
            for (const accel of new Set([CANCEL_KEY, `${mods}${CANCEL_KEY}`])) {
                const action = global.display.grab_accelerator(accel, Meta.KeyBindingFlags.NONE);
                if (action === Meta.KeyBindingAction.NONE) {
                    if (!this._takeOverBinding(accel))
                        console.warn(`Dictation: could not bind ${accel}`);
                    continue;
                }
                this._cancelActions.push(action);
                Main.wm.allowKeybinding(Meta.external_binding_name_for_action(action),
                    Shell.ActionMode.NORMAL | Shell.ActionMode.OVERVIEW);
            }
        } else if (!on) {
            for (const action of this._cancelActions) {
                global.display.ungrab_accelerator(action);
                Main.wm.allowKeybinding(Meta.external_binding_name_for_action(action),
                    Shell.ActionMode.NONE);
            }
            this._cancelActions = [];
            if (this._tookRestoreShortcuts) {
                Meta.keybindings_set_custom_handler(RESTORE_SHORTCUTS, null);
                this._tookRestoreShortcuts = false;
            }
        }
    }

    // A grab fails when Mutter already binds the accelerator, as it does
    // <Super>Escape. Handle that binding ourselves until _bindCancel(false).
    _takeOverBinding(accel) {
        const bound = new Gio.Settings({schema_id: MUTTER_WAYLAND_KEYS}).get_strv(RESTORE_SHORTCUTS);
        if (!bound.some(a => a.toLowerCase() === accel.toLowerCase()))
            return false;
        Meta.keybindings_set_custom_handler(RESTORE_SHORTCUTS, () => this._callService('Cancel'));
        this._tookRestoreShortcuts = true;
        return true;
    }

    _focusedApp() {
        return focusedApp(this._settings.get_strv(TERMINALS_KEY));
    }

    // Shell1.GetFocusedApp
    GetFocusedApp() {
        const {appId, wmClass, isTerminal} = this._focusedApp();
        return [appId, wmClass, isTerminal];
    }

    // Shell1.Insert, called by the service with the final text. Resolves to
    // the method used: commit, paste or clipboard-only.
    async Insert(text) {
        const app = this._focusedApp();
        const method = await this._inserter.insert(text, app);
        if (method === 'clipboard-only')
            this._overlay?.flash('Copied: press Ctrl+V', 'info');
        const target = app.appId || app.wmClass || 'nothing focused';
        let since = '';
        if (this._hotkeyAt) {
            // The last hotkey event: the release in Hold-to-talk, the
            // second tap in Hands-free.
            const ms = (GLib.get_monotonic_time() - this._hotkeyAt) / 1000;
            since = `, ${ms.toFixed(0)} ms after the hotkey (${this._hotkeyHow})`;
            this._hotkeyAt = 0;
        }
        console.log(`Dictation: inserted ${text.length} chars via ${method} into ${target}${since}`);
        return method;
    }
}

function serviceProblem(e) {
    if (e.message.includes('NotReady'))
        return 'Dictation is still loading';
    return 'Dictation service is not running';
}
