// The top-bar indicator: an icon showing the service state (idle,
// listening, paused, error, service down) and a menu to pause or resume
// Dictation and to open the Hub.

import GLib from 'gi://GLib';
import Shell from 'gi://Shell';
import St from 'gi://St';

import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

// The Hub's desktop file, once the Hub is installed.
const HUB_APP_ID = 'io.github.chirag3003.Dictation.desktop';
// How long the icon shows an error before returning to the state.
const ERROR_MS = 4000;

const ICONS = {
    idle: 'audio-input-microphone-symbolic',
    listening: 'media-record-symbolic',
    finishing: 'media-record-symbolic',
    inserting: 'media-record-symbolic',
    paused: 'microphone-disabled-symbolic',
    error: 'dialog-warning-symbolic',
    down: 'microphone-sensitivity-muted-symbolic',
};

const LABELS = {
    idle: 'Ready',
    listening: 'Listening',
    finishing: 'Finishing…',
    inserting: 'Finishing…',
    paused: 'Paused',
    error: 'Error',
    down: 'Service not running',
};

export class Indicator {
    /** onPause(bool) is called when the user toggles pause. */
    constructor(onPause) {
        this._state = 'down';
        this._errorId = 0;
        this._button = new PanelMenu.Button(0.0, 'Dictation', false);
        this._icon = new St.Icon({style_class: 'system-status-icon'});
        this._button.add_child(this._icon);

        const menu = this._button.menu;
        this._status = new PopupMenu.PopupMenuItem('', {reactive: false});
        menu.addMenuItem(this._status);
        menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());
        this._pause = new PopupMenu.PopupSwitchMenuItem('Pause Dictation', false);
        this._pause.connect('toggled', (_item, on) => onPause(on));
        menu.addMenuItem(this._pause);
        menu.addAction('Open Hub', () => openHub());

        Main.panel.addToStatusArea('dictation', this._button);
        this._draw();
    }

    /** Sets the service state, or 'down' when the service is not on the bus. */
    setState(state) {
        this._state = state;
        this._draw();
    }

    /** Shows an error on the icon for a few seconds. */
    showError(message) {
        this._clearError();
        this._error = message;
        this._errorId = GLib.timeout_add(GLib.PRIORITY_DEFAULT, ERROR_MS, () => {
            this._errorId = 0;
            this._error = null;
            this._draw();
            return GLib.SOURCE_REMOVE;
        });
        this._draw();
    }

    _clearError() {
        if (this._errorId) {
            GLib.source_remove(this._errorId);
            this._errorId = 0;
        }
        this._error = null;
    }

    _draw() {
        const shown = this._error ? 'error' : this._state;
        this._icon.icon_name = ICONS[shown] ?? ICONS.idle;
        this._status.label.text = this._error
            ? `Error: ${this._error}`
            : LABELS[this._state] ?? this._state;
        this._pause.setToggleState(this._state === 'paused');
        this._pause.setSensitive(this._state !== 'down');
    }

    destroy() {
        this._clearError();
        this._button.destroy();
        this._button = null;
    }
}

function openHub() {
    const app = Shell.AppSystem.get_default().lookup_app(HUB_APP_ID);
    if (app) {
        app.activate();
        return;
    }
    Main.notify('Dictation', 'The Hub is not installed yet.');
}

