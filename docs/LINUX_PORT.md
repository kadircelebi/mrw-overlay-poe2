# Linux Support

`mrw-overlay-poe2` runs natively on Linux (X11 and Wayland via XWayland) and integrates with Path of Exile 2 running under Steam/Proton, Flatpak Steam, Lutris, Heroic, Bottles, or standalone Wine.

## Dependencies

### Arch / CachyOS / SteamOS
```bash
sudo pacman -S --needed go nodejs npm gtk3 webkit2gtk-4.1 gtk4 webkitgtk-6.0 \
  pipewire xdg-utils tesseract tesseract-data-eng luajit
```
*(Optional on Wayland: `spectacle` on KDE or `grim` on wlroots/Hyprland/Sway as screenshot fallback.)*

### Ubuntu / Debian
```bash
sudo apt install golang nodejs npm libgtk-3-dev libwebkit2gtk-4.1-dev \
  libgtk-4-dev libwebkitgtk-6.0-dev pipewire-audio-client-libraries xdg-utils \
  tesseract-ocr tesseract-ocr-eng libluajit-5.1-2
```

### Fedora
```bash
sudo dnf install golang nodejs npm gtk3-devel webkit2gtk4.1-devel \
  gtk4-devel webkitgtk6.0-devel pipewire-utils xdg-utils \
  tesseract tesseract-langpack-eng luajit
```

## Building and Running

```bash
# 1. Build the Svelte frontend (embedded into the Go binary)
cd frontend
npm ci
npm run build
cd ..

# 2. Build the native Linux binary
go build -o bin/mrw-overlay-poe2 .

# 3. Run and open the panel
./bin/mrw-overlay-poe2 --show
```

### Desktop Menu Installation (Recommended)

To install the binary, icon, and `.desktop` launcher into `~/.local/` (so you can launch it from your desktop menu, and the GlobalShortcuts portal, if you use it, shows **MrW Overlay for POE 2** instead of your terminal):

```bash
./scripts/install-linux.sh
```

### Custom Proton / Wine Prefix & Game Path

By default, `mrw-overlay-poe2` automatically searches Steam library folders (`~/.local/share/Steam`, `~/.steam/steam`, Flatpak Steam, and `libraryfolders.vdf`) for Path of Exile 2 (`compatdata/2694490`), and inspects the running game process (`/proc/<pid>/cmdline` and `/proc/<pid>/cwd`) to locate `logs/Client.txt` across Steam, Flatpak, Lutris, Heroic, Bottles, and standalone Wine.

Optional environment overrides:
- `POE2_DOCUMENTS_DIR`: custom `Documents` directory inside a Wine/Proton prefix.
- `POE2_GAME_DIR`: custom game installation directory containing `logs/Client.txt`.
- `POE2_CLIENT_LOG`: explicit path to `Client.txt`.
- `POE2_POB_DIR`: explicit path to a local Path of Building (PoE2) directory (optional; when `pob.zip` is not embedded, Linux also auto-detects Flatpak/native `RustyPathOfBuilding2`).
- `GDK_BACKEND`: defaults to `x11` when `DISPLAY` is available so overlay windows support always-on-top, positioning, and `XFixes` click-through over XWayland/X11.
- `MRW_WAYLAND_PORTAL_HOTKEYS=1`: on Wayland, bind the hotkeys through the XDG GlobalShortcuts portal instead of X11/XWayland. The default avoids the portal's confirmation dialog at every start.

### Keyboard & Pointer Synthesis (`XTest` + Optional `/dev/uinput`)

`Alt+E` item copy, `/reloaditemfilter` chat automation, and XP-bar cursor positioning work out of the box via `XTest` / `WarpPointer` on X11 and XWayland when `/dev/uinput` is not writable.

If your Wayland compositor blocks `XTest` / `WarpPointer` or your Wine/Proton setup needs kernel-level scan codes, the app can **optionally** use `/dev/uinput` whenever it is already writable by your user. Enabling `/dev/uinput` is completely optional and is **not** configured automatically by `install-linux.sh`.

> **Security note:** Granting session access to `/dev/uinput` with a `uaccess` udev rule allows **every program running in your user session**—not only `mrw-overlay-poe2`—to create virtual input devices and send arbitrary keyboard and mouse events. Only enable this if `XTest` does not work on your setup and you are comfortable with that trade-off.

If you choose to enable it:

```bash
echo 'KERNEL=="uinput", TAG+="uaccess"' | sudo tee /etc/udev/rules.d/99-mrw-uinput.rules
sudo udevadm control --reload-rules && sudo udevadm trigger
```

To remove the rule later:

```bash
sudo rm -f /etc/udev/rules.d/99-mrw-uinput.rules
sudo udevadm control --reload-rules && sudo udevadm trigger
```

## Stored session

The pathofexile.com session is encrypted on disk. Its key is kept in the system keyring (GNOME Keyring, KWallet or another Secret Service). On a system without a keyring it is a file only your user can read, `~/.local/state/PoE2Filtre/keys/session.key` (or under `$XDG_STATE_HOME`), and it moves into the keyring when there is one.

If the keyring is locked and you close its password prompt, the app runs without the session until the next start. Nothing is lost: unlock the keyring and start the app again.

## Supported Features

- **Native Go/Wails v3 UI & Storage:** Native Linux binary, encrypted local session storage (AES-256-GCM, see [Stored session](#stored-session)), `pw-play`/`paplay`/`ffplay` sound playback, Linux browser detection, and `xdg-open` integration.
- **Overlays & Hotkeys:** Global hotkeys (`XGrabKey` over X11/XWayland, or the XDG GlobalShortcuts portal with `MRW_WAYLAND_PORTAL_HOTKEYS=1`), always-on-top & click-through overlay windows (`XWayland`/`X11` + `XFixes`), game window & `Client.txt` detection, clipboard item copy (`Alt+E` price check with `XFixes` clipboard tracking), and `/reloaditemfilter` / chat command automation (`XTest` with optional `/dev/uinput`).
- **Screen Capture & OCR:** Fast in-memory `XGetImage` capture directly from the PoE 2 window (with `grim`/`spectacle`/`gnome-screenshot`/`scrot`/Portal fallback using private, auto-cleaned temporary files), Tesseract OCR (`tesseract --psm 11 tsv`) for Expedition remnants, Ritual favours, Well of Souls, and Inventory/Stash scans (`Alt+Q`), cursor positioning (`WarpPointer` / optional `/dev/uinput` absolute pointer for XP bar reading), and XDG autostart (`~/.config/autostart/mrw-overlay-poe2.desktop`).
- **Path of Building:** Native Linux LuaJIT integration (`dlopen` on `libluajit-5.1.so.2`) for headless Path of Building (`Alt+B`) build comparison.
