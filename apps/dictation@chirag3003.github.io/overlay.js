// The Overlay: a small rounded box at the bottom centre of the focused window's
// monitor, visible while a Dictation is in progress. It shows the state, a
// waveform driven by the service's Level signal and the last lines of Live
// text. It never takes keyboard focus or input, so the Insertion target
// stays focused.

import Clutter from 'gi://Clutter';
import GLib from 'gi://GLib';
import St from 'gi://St';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';

const BARS = 24;
const MARGIN_BOTTOM = 48;
// Keep only the tail of long Live text; the label's clip shows the last
// two lines of what remains.
const LIVE_TEXT_TAIL = 160;
// How long a message (an error, "Copied") stays after the Dictation ends.
export const MESSAGE_MS = 2500;

const STATE_LABELS = {
    listening: 'Listening',
    finishing: 'Finishing…',
    inserting: 'Finishing…',
};

/** The tail of text, cut at a word boundary, with an ellipsis if cut. */
export function liveTextTail(text, max = LIVE_TEXT_TAIL) {
    if (text.length <= max)
        return text;
    const tail = text.slice(-max);
    const space = tail.indexOf(' ');
    return `…${space >= 0 && space < max / 4 ? tail.slice(space + 1) : tail}`;
}

export class Overlay {
    constructor() {
        this._state = 'idle';
        this._messageId = 0;
        this._levels = new Array(BARS).fill(0);

        this.actor = new St.BoxLayout({
            name: 'dictation-overlay',
            style_class: 'dictation-overlay',
            orientation: Clutter.Orientation.VERTICAL,
            reactive: false,
            can_focus: false,
            track_hover: false,
            visible: false,
        });
        const row = new St.BoxLayout({style_class: 'dictation-overlay-row'});
        this._dot = new St.Widget({style_class: 'dictation-overlay-dot', y_align: Clutter.ActorAlign.CENTER});
        this._status = new St.Label({
            name: 'dictation-overlay-status',
            style_class: 'dictation-overlay-status',
            y_align: Clutter.ActorAlign.CENTER,
        });
        this._wave = new St.BoxLayout({
            style_class: 'dictation-overlay-wave',
            y_align: Clutter.ActorAlign.CENTER,
            x_expand: true,
            x_align: Clutter.ActorAlign.END,
        });
        this._bars = [];
        for (let i = 0; i < BARS; i++) {
            const bar = new St.Widget({style_class: 'dictation-overlay-bar', y_align: Clutter.ActorAlign.CENTER});
            this._bars.push(bar);
            this._wave.add_child(bar);
        }
        // The Style of the Dictation in progress, unless it is Default.
        this._style = new St.Label({
            style_class: 'dictation-overlay-style',
            y_align: Clutter.ActorAlign.CENTER,
            visible: false,
        });
        // Shown only while a stage of the Dictation goes to the Cloud.
        this._cloud = new St.Label({
            text: '\u2601 Cloud',
            style_class: 'dictation-overlay-style',
            y_align: Clutter.ActorAlign.CENTER,
            visible: false,
        });
        row.add_child(this._dot);
        row.add_child(this._status);
        row.add_child(this._cloud);
        row.add_child(this._style);
        row.add_child(this._wave);

        // A fixed-height clip with the label aligned to its bottom: overflow
        // leaves through the top, so the newest two lines stay in view.
        this._liveClip = new St.Bin({
            style_class: 'dictation-overlay-live-clip',
            clip_to_allocation: true,
            y_align: Clutter.ActorAlign.FILL,
            x_expand: true,
        });
        this._live = new St.Label({
            name: 'dictation-overlay-live',
            style_class: 'dictation-overlay-live',
            y_align: Clutter.ActorAlign.END,
            x_expand: true,
        });
        this._live.clutter_text.line_wrap = true;
        this._live.clutter_text.ellipsize = 0; // Pango.EllipsizeMode.NONE
        this._liveClip.set_child(this._live);

        this.actor.add_child(row);
        this.actor.add_child(this._liveClip);

        // Not chrome: chrome is part of the Shell's input region, which
        // would take clicks from the window under the Overlay.
        Main.layoutManager.uiGroup.add_child(this.actor);
        this.actor.connect('notify::width', () => this._place());
        this.actor.connect('notify::height', () => this._place());
    }

    destroy() {
        this._clearMessage();
        this.actor.destroy();
        this.actor = null;
    }

    /** Follows the service's StateChanged signal. */
    setState(state) {
        const prev = this._state;
        this._state = state;
        if (state === 'idle') {
            this.setStyle('');
            this.setCloud('', '');
            if (!this._messageId)
                this._hide();
            return;
        }
        this._clearMessage();
        if (state === 'listening' && prev !== 'listening') {
            this._levels.fill(0);
            this._drawLevels();
            this.setLiveText('');
            this.setStyle('');
        }
        this._setStatus(STATE_LABELS[state] ?? state, state);
        this._show();
    }

    /** Follows the service's Level signal (RMS, 0..1). */
    pushLevel(rms) {
        if (this._state !== 'listening')
            return;
        this._levels.shift();
        // RMS of speech sits around 0.01–0.2; the square root spreads it.
        this._levels.push(Math.min(1, Math.sqrt(rms) * 2.2));
        this._drawLevels();
    }

    /** Follows the service's StyleChosen signal; '' hides the label. */
    setStyle(name) {
        if (this._state === 'idle')
            name = ''; // a late signal for a Dictation already done
        this._style.text = name;
        this._style.visible = name !== '';
    }

    /**
     * Follows the service's CloudChosen signal: speech and cleanup name the
     * Cloud stages of the Dictation in progress ('' for Local).
     */
    setCloud(speech, cleanup) {
        // Arrives just before the state turns to listening, so no state check.
        const on = speech !== '' || cleanup !== '';
        this._cloud.visible = on;
        this._cloud.accessible_name = [speech, cleanup].filter(s => s).join(', ');
    }

    /** Follows the service's LiveText signal. */
    setLiveText(text) {
        this._live.text = liveTextTail(text);
        this._liveClip.visible = text !== '';
    }

    /**
     * Shows a message that outlives the Dictation, e.g. an error or
     * "Copied: press Ctrl+V". kind is 'error' or 'info'.
     */
    flash(text, kind) {
        this._clearMessage();
        this._setStatus(text, kind);
        this._liveClip.visible = false;
        this._levels.fill(0);
        this._drawLevels();
        this._show();
        this._messageId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, MESSAGE_MS, () => {
            this._messageId = 0;
            if (this._state === 'idle')
                this._hide();
            return GLib.SOURCE_REMOVE;
        });
    }

    _clearMessage() {
        if (this._messageId) {
            GLib.source_remove(this._messageId);
            this._messageId = 0;
        }
    }

    _setStatus(text, kind) {
        this._status.text = text;
        for (const k of ['listening', 'finishing', 'inserting', 'error', 'info'])
            this.actor.remove_style_class_name(`dictation-overlay-${k}`);
        this.actor.add_style_class_name(`dictation-overlay-${kind}`);
    }

    _drawLevels() {
        this._levels.forEach((l, i) => this._bars[i].set_height(Math.max(2, Math.round(2 + l * 22))));
    }

    _show() {
        if (!this.actor.visible) {
            this.actor.show();
            Main.layoutManager.uiGroup.set_child_above_sibling(this.actor, null);
        }
        this._place();
    }

    _hide() {
        this.actor.hide();
        this.setLiveText('');
    }

    // The monitor of the focused window; the primary one when nothing has
    // focus.
    _place() {
        if (!this.actor?.visible)
            return;
        const win = global.display.focus_window;
        const index = win ? win.get_monitor() : Main.layoutManager.primaryIndex;
        const m = Main.layoutManager.monitors[index] ?? Main.layoutManager.primaryMonitor;
        if (!m)
            return;
        const [w, h] = this.actor.get_size();
        this.actor.set_position(
            Math.round(m.x + (m.width - w) / 2),
            Math.round(m.y + m.height - h - MARGIN_BOTTOM));
    }
}
