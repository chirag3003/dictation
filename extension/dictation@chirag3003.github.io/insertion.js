// Insertion: placing a Dictation's final text into the focused app.
//
// 1. commit: the input-method commit, for clients with an input-method
//    focus (GTK, Qt and Firefox on Wayland).
// 2. paste: the clipboard plus a virtual Ctrl+V (Ctrl+Shift+V in
//    terminals), for clients the commit can't reach (XWayland, Chromium and
//    Electron without IME support). The previous clipboard is restored.
// 3. clipboard-only: nothing has focus; the text stays on the clipboard.

import Clutter from 'gi://Clutter';
import GLib from 'gi://GLib';
import GObject from 'gi://GObject';
import Gio from 'gi://Gio';
import Meta from 'gi://Meta';
import Shell from 'gi://Shell';
import St from 'gi://St';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';

// Wait this long for the target app to read the clipboard before restoring
// the previous contents.
const RESTORE_DELAY_MS = 600;
// A paste keystroke while Super or Alt is still down (the hotkey's modifier,
// in Hold-to-talk) would be a different shortcut, so wait for them to go up.
const MODIFIER_WAIT_MS = 500;
const MODIFIER_POLL_MS = 10;
const HELD_MODIFIERS = Clutter.ModifierType.MOD4_MASK | Clutter.ModifierType.SUPER_MASK |
    Clutter.ModifierType.MOD1_MASK | Clutter.ModifierType.CONTROL_MASK |
    Clutter.ModifierType.SHIFT_MASK;

/** The focused app: {appId, wmClass, isTerminal, window}. */
export function focusedApp(terminalIds) {
    const window = global.display.focus_window;
    if (!window)
        return {appId: '', wmClass: '', isTerminal: false, window: null};
    const app = Shell.WindowTracker.get_default().get_window_app(window);
    // Apps without a .desktop file get a made-up "window:N" id.
    const appId = app && !app.is_window_backed() ? app.get_id().replace(/\.desktop$/, '') : '';
    const wmClass = window.get_wm_class() ?? '';
    const known = new Set(terminalIds.map(id => id.toLowerCase()));
    const isTerminal = [appId, wmClass, window.get_wm_class_instance() ?? '']
        .some(id => id && known.has(id.toLowerCase()));
    return {appId, wmClass, isTerminal, window};
}

const PLAIN_MIMETYPES = ['text/plain;charset=utf-8', 'UTF8_STRING', 'text/plain', 'STRING', 'TEXT'];

/**
 * A clipboard source offering the same text as text/plain and text/html,
 * for a Formatted Dictation: rich editors take the HTML (a real list),
 * plain fields the dash lines.
 */
const RichSource = GObject.registerClass(
class RichSource extends Meta.SelectionSource {
    _init(text, html) {
        super._init();
        this._data = {'text/html': new TextEncoder().encode(html)};
        const plain = new TextEncoder().encode(text);
        for (const m of PLAIN_MIMETYPES)
            this._data[m] = plain;
    }

    vfunc_get_mimetypes() {
        return Object.keys(this._data);
    }

    vfunc_read_async(mimetype, cancellable, callback) {
        const task = Gio.Task.new(this, cancellable, callback);
        const bytes = this._data[mimetype];
        if (bytes)
            task.return_value(Gio.MemoryInputStream.new_from_bytes(new GLib.Bytes(bytes)));
        else
            task.return_error(new GLib.Error(Gio.IOErrorEnum, Gio.IOErrorEnum.NOT_SUPPORTED, `no ${mimetype}`));
    }

    vfunc_read_finish(result) {
        return result.propagate_value()[1];
    }
});

/** Puts text (and html, if given) on the clipboard. */
function setClipboard(text, html) {
    if (html) {
        try {
            global.display.get_selection().set_owner(Meta.SelectionType.SELECTION_CLIPBOARD,
                new RichSource(text, html));
            return;
        } catch (e) {
            console.warn(`Dictation: rich clipboard failed, pasting plain text: ${e.message}`);
        }
    }
    St.Clipboard.get_default().set_text(St.ClipboardType.CLIPBOARD, text);
}

function sleep(ms) {
    return new Promise(resolve => GLib.timeout_add(GLib.PRIORITY_DEFAULT, ms, () => {
        resolve();
        return GLib.SOURCE_REMOVE;
    }));
}

export class Inserter {
    constructor() {
        this._restoreId = 0;
        this._saved = null; // the clipboard text to restore
        this._queue = Promise.resolve();
        this._preedit = false; // provisional text is showing in the field
        this._keyboard = Clutter.get_default_backend().get_default_seat()
            .create_virtual_device(Clutter.InputDeviceType.KEYBOARD_DEVICE);
    }

    destroy() {
        this.clearProvisional();
        if (this._restoreId) {
            GLib.source_remove(this._restoreId);
            this._restoreId = 0;
            this._restore();
        }
        this._keyboard.run_dispose();
        this._keyboard = null;
    }

    /**
     * Inserts text and resolves to the method: commit, paste or
     * clipboard-only. Insertions run one at a time, so a paste never saves
     * the previous paste's text as the clipboard to restore.
     */
    insert(text, app, html = null) {
        const run = this._queue.then(() => this._insert(text, app, html));
        this._queue = run.catch(() => {});
        return run;
    }

    /**
     * Shows Live text as provisional text (the input-method preedit, which
     * apps draw greyed out or underlined) in the focused field. Only for
     * clients the commit reaches; elsewhere nothing is shown. Experimental.
     */
    showProvisional(text, app) {
        if (!this._canCommit(app.window)) {
            this.clearProvisional();
            return;
        }
        if (!text && !this._preedit)
            return;
        Main.inputMethod.set_preedit_text(text || null, [...text].length, [...text].length,
            Clutter.PreeditResetMode.CLEAR);
        this._preedit = Boolean(text);
    }

    /** Removes provisional text, as on cancel. */
    clearProvisional() {
        if (!this._preedit)
            return;
        this._preedit = false;
        try {
            Main.inputMethod.set_preedit_text(null, 0, 0, Clutter.PreeditResetMode.CLEAR);
        } catch (e) {
            console.warn(`Dictation: clearing provisional text: ${e.message}`);
        }
    }

    _canCommit(window) {
        return Boolean(window && Main.inputMethod.currentFocus &&
            window.get_client_type() === Meta.WindowClientType.WAYLAND);
    }

    async _insert(text, app, html) {
        if (!this._keyboard)
            throw new Error('extension disabled');
        // The final text replaces the provisional text.
        this.clearProvisional();
        const {window} = app;
        if (!window) {
            this._cancelRestore();
            setClipboard(text, html);
            return 'clipboard-only';
        }
        // A Formatted Dictation is always pasted, so that rich editors
        // receive the text/html; commit carries plain text only.
        if (!html && this._canCommit(window)) {
            Main.inputMethod.commit(text);
            return 'commit';
        }
        await this._paste(text, app.isTerminal, html);
        return 'paste';
    }

    async _paste(text, terminal, html) {
        const clipboard = St.Clipboard.get_default();
        // A paste still waiting to restore keeps the original contents: the
        // clipboard holds our previous text now.
        if (this._restoreId) {
            GLib.source_remove(this._restoreId);
            this._restoreId = 0;
        } else {
            this._saved = await this._save(clipboard);
        }
        setClipboard(text, html);

        await this._modifiersReleased();
        if (!this._keyboard)
            return; // disabled meanwhile
        const keys = terminal
            ? [Clutter.KEY_Control_L, Clutter.KEY_Shift_L, Clutter.KEY_v]
            : [Clutter.KEY_Control_L, Clutter.KEY_v];
        this._tap(keys);

        this._restoreId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, RESTORE_DELAY_MS, () => {
            this._restoreId = 0;
            // Only if the clipboard is still ours: the user may have copied
            // something since.
            clipboard.get_text(St.ClipboardType.CLIPBOARD, (_c, current) => {
                if (current === text)
                    this._restore();
                else
                    this._saved = null;
            });
            return GLib.SOURCE_REMOVE;
        });
    }

    _cancelRestore() {
        if (this._restoreId) {
            GLib.source_remove(this._restoreId);
            this._restoreId = 0;
        }
        this._saved = null;
    }

    // Only text is saved and restored. Raw contents through
    // St.Clipboard.get_content/set_content hung GNOME Shell 50 and filled
    // shared memory in testing, so images and other non-text contents are
    // not kept.
    _save(clipboard) {
        return new Promise(resolve => {
            clipboard.get_text(St.ClipboardType.CLIPBOARD, (_c, text) => resolve(text ?? ''));
        });
    }

    _restore() {
        const saved = this._saved;
        this._saved = null;
        if (saved !== null)
            St.Clipboard.get_default().set_text(St.ClipboardType.CLIPBOARD, saved);
    }

    async _modifiersReleased() {
        for (let waited = 0; waited < MODIFIER_WAIT_MS; waited += MODIFIER_POLL_MS) {
            const [, , mods] = global.get_pointer();
            if ((mods & HELD_MODIFIERS) === 0)
                return;
            await sleep(MODIFIER_POLL_MS);
        }
    }

    // Presses keys in order, then releases them in reverse.
    _tap(keys) {
        const t = GLib.get_monotonic_time();
        keys.forEach((k, i) => this._keyboard.notify_keyval(t + i, k, Clutter.KeyState.PRESSED));
        [...keys].reverse().forEach((k, i) =>
            this._keyboard.notify_keyval(t + keys.length + i, k, Clutter.KeyState.RELEASED));
    }
}
