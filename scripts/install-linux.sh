#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_SRC="$ROOT_DIR/bin/mrw-overlay-poe2"
BIN_DST="$HOME/.local/bin/mrw-overlay-poe2"
ICON_SRC="$ROOT_DIR/internal/assets/tray.png"
ICON_DST="$HOME/.local/share/icons/hicolor/256x256/apps/mrw-overlay-poe2.png"
DESKTOP_DST="$HOME/.local/share/applications/mrw-overlay-poe2.desktop"

if [[ ! -x "$BIN_SRC" ]]; then
  echo "Building mrw-overlay-poe2..."
  (cd "$ROOT_DIR/frontend" && npm ci && npm run build)
  (cd "$ROOT_DIR" && go build -o "$BIN_SRC" .)
fi

mkdir -p "$(dirname "$BIN_DST")" "$(dirname "$ICON_DST")" "$(dirname "$DESKTOP_DST")"
install -m 0755 "$BIN_SRC" "$BIN_DST"
install -m 0644 "$ICON_SRC" "$ICON_DST"

cat > "$DESKTOP_DST" <<EOF
[Desktop Entry]
Type=Application
Name=MrW Overlay for POE 2
Comment=Path of Exile 2 live loot filter, price check, and crafting overlay
Exec=$BIN_DST --show
Icon=mrw-overlay-poe2
Terminal=false
Categories=Game;Utility;
StartupWMClass=org.wails.mrw_overlay_for_poe_2
EOF

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$HOME/.local/share/applications" >/dev/null 2>&1 || true
fi

echo "Installed:"
echo "  Binary:  $BIN_DST"
echo "  Icon:    $ICON_DST"
echo "  Desktop: $DESKTOP_DST"
