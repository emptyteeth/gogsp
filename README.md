# gogsp

A standalone Global Shortcuts provider for [niri](https://github.com/niri-wm/niri), written in Go with [MyGo](https://github.com/egoist/mygo) native UI.

niri implements the Global Shortcuts portal through `xdg-desktop-portal-gnome`, but the portal still needs a provider that stores the shortcuts, resolves conflicts, and lets the user configure them. Upstream, that provider is `gnome-control-center` or Dux Modular Shell (DMS). `gogsp` implements the same D-Bus service as a small independent app, so neither needs to be installed.

## How it works

`gogsp` owns the D-Bus name `org.gnome.Settings.GlobalShortcutsProvider` and implements `org.gnome.Settings.GlobalShortcutsProvider` at `/org/gnome/Settings/GlobalShortcutsProvider`:

- `BindShortcuts(app_id, parent_window, shortcuts)` — when an app registers shortcuts through the portal, `gogsp` keeps previously configured keys for known shortcut IDs and accepts new ones silently using the app's preferred trigger. If a new accelerator is already used by another shortcut in the saved settings, `gogsp` opens a conflict window where the user can either **Replace** the existing binding with the new one or **Cancel** the request. Replacing clears the conflicting accelerator from the old shortcut and notifies its app through the portal's rebind service.
- `ConfigureShortcuts(app_id, parent_window)` — opens an editor for the app's saved shortcuts and returns the updated list.

When shortcuts are changed from `gogsp`'s own configuration window, it calls `org.gnome.GlobalShortcutsRebind.RebindShortcuts` on `org.freedesktop.impl.portal.desktop.gnome` at `/org/gnome/globalshortcuts`, which makes the portal re-bind the shortcuts of any running session. Deleting an app sends an empty shortcut list, unbinding them.

Shortcuts are stored as JSON at `$XDG_CONFIG_HOME/gogsp/shortcuts.json` (or `~/.config/gogsp/shortcuts.json`). Set `GOGSP_CONFIG` to override the path.

## Requirements

- niri with Global Shortcuts support (26.12 or later)
- `xdg-desktop-portal-gnome`
- Go 1.27.3 or later to build

## Build and test

```sh
go build -o gogsp .
go test ./...
```

The app is a single binary. It draws its own native UI (no webview, no Bun).

## Install

Install the binary and make it start with the session:

```sh
install -Dm755 gogsp ~/.local/bin/gogsp

mkdir -p ~/.config/systemd/user
sed "s|/usr/bin/gogsp|$HOME/.local/bin/gogsp|" \
  contrib/gogsp.service > ~/.config/systemd/user/gogsp.service
systemctl --user daemon-reload
systemctl --user enable --now gogsp.service
```

Alternatively, install the D-Bus activation file so the portal starts `gogsp` on demand:

```sh
mkdir -p ~/.local/share/dbus-1/services
sed "s|/usr/bin/gogsp|$HOME/.local/bin/gogsp|" \
  contrib/org.gnome.Settings.GlobalShortcutsProvider.service \
  > ~/.local/share/dbus-1/services/org.gnome.Settings.GlobalShortcutsProvider.service
```

Make sure no other Global Shortcuts provider (for example DMS) is running; `gogsp` exits with an error if the bus name is already owned.

Optional desktop entry:

```sh
mkdir -p ~/.local/share/applications
sed "s|Exec=gogsp|Exec=$HOME/.local/bin/gogsp|" \
  contrib/dev.gogsp.shortcuts.desktop \
  > ~/.local/share/applications/dev.gogsp.shortcuts.desktop
```

## Usage

```sh
gogsp                # start the service and open the configuration window
gogsp --background   # start the service without opening a window
gogsp --quit         # quit a running instance
```

The configuration window lists every app that has registered shortcuts. Record a new key by clicking a shortcut field, clear it with Backspace/Delete or the clear button, or remove an app entirely with **Remove**. A shortcut already used by another app or shortcut is refused while recording. Changes are saved and pushed to running apps immediately.

Closing the configuration window keeps the service running in the background; run `gogsp` again to reopen it. `gogsp --quit` stops the service.

## Shortcut formats

The portal and niri exchange GTK-style accelerators such as `<Control><Alt>m`. `gogsp` accepts both that form and portal triggers such as `CTRL+ALT+m` when apps suggest a `preferred_trigger`, and returns normalized `<Control><Alt>m`-style accelerators.

The UI edits one accelerator per shortcut. If an existing shortcut contains an accelerator the UI cannot represent (for example a media key), it is shown as **Current: …** and left untouched unless you record a new one or clear it.

## Conflicts and niri key bindings

`gogsp` detects conflicts only among the shortcuts it stores: a new binding whose accelerator is already used by another app's shortcut or by another shortcut of the same app triggers the conflict window, and the configuration window refuses such a key while recording. Replacing clears the conflicting accelerator from the old shortcut and notifies its app.

Conflicts with niri's own key bindings are not detected, because `gogsp` does not parse niri's configuration. niri does not reject a portal shortcut that duplicates a static bind either: `GrabAccelerators` still returns a valid action ID, so registration succeeds and the shortcut appears in `gogsp`. At key press time, however, niri gives precedence to its own bindings:

```text
hardcoded binds > screenshot UI > niri config binds > GlobalShortcuts portal binds > xx-hotkey
```

`find_bind` uses the first matching bind, so if an app registers a key that niri's config already binds, pressing it runs the niri bind and the app never receives `Activated`. Avoid reusing keys from niri's `binds` section when apps suggest shortcuts. If two portal shortcuts use the same key, niri keeps both and the first registered one wins; `gogsp`'s conflict detection prevents that among the shortcuts it manages.

## Layout

```
main.go                 flags, single instance, app lifecycle
app.go                  App glue: manager, config window, D-Bus service
config.go               configuration window view
prompt.go               confirmation/configuration dialog view
desktop.go              app_id -> desktop entry name lookup
internal/accel          GNOME / portal / MyGo accelerator conversion
internal/store          JSON persistence
internal/shortcuts      bind/configure logic and rebind notification
internal/provider       org.gnome.Settings.GlobalShortcutsProvider D-Bus service
contrib/                systemd unit, D-Bus activation file, desktop entry
```
