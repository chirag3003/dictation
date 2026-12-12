// A minimal GTK 4 text field that mirrors its contents to a file.
imports.gi.versions.Gtk = '4.0';
const {Gtk, GLib} = imports.gi;
const out = ARGV[0];
const app = new Gtk.Application({application_id: 'io.github.test.InsertionTarget'});
app.connect('activate', () => {
    const win = new Gtk.ApplicationWindow({application: app, title: 'insertion-target', default_width: 600, default_height: 400});
    const tv = new Gtk.TextView();
    tv.buffer.connect('changed', b => GLib.file_set_contents(out, b.text));
    win.set_child(tv);
    win.present();
    tv.grab_focus();
});
app.run([]);
