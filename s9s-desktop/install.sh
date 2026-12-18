#!/bin/bash
# Install s9s-desktop on Linux

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BINARY="$SCRIPT_DIR/s9s-desktop"
ICON="$SCRIPT_DIR/s9s-icon.png"
DESKTOP_FILE="$SCRIPT_DIR/s9s.desktop"

if [ ! -f "$BINARY" ]; then
    echo "Error: s9s-desktop binary not found. Run 'go build' first."
    exit 1
fi

if [ ! -f "$ICON" ]; then
    echo "Error: s9s-icon.png not found."
    exit 1
fi

echo "Installing s9s-desktop..."

# Install binary
sudo cp "$BINARY" /usr/local/bin/s9s-desktop
sudo chmod +x /usr/local/bin/s9s-desktop
echo "✓ Installed binary to /usr/local/bin/s9s-desktop"

# Install icon
sudo mkdir -p /usr/share/icons/hicolor/256x256/apps/
sudo cp "$ICON" /usr/share/icons/hicolor/256x256/apps/s9s.png
echo "✓ Installed icon to /usr/share/icons/hicolor/256x256/apps/s9s.png"

# Install desktop file
sudo cp "$DESKTOP_FILE" /usr/share/applications/s9s.desktop
sudo chmod 644 /usr/share/applications/s9s.desktop
echo "✓ Installed desktop file to /usr/share/applications/s9s.desktop"

# Update desktop database
if command -v update-desktop-database &> /dev/null; then
    sudo update-desktop-database /usr/share/applications/ 2>/dev/null || true
    echo "✓ Updated desktop database"
fi

# Create default config directory and file if it doesn't exist
CONFIG_DIR="$HOME/.config/s9s"
CONFIG_FILE="$CONFIG_DIR/hosts.toml"

if [ ! -f "$CONFIG_FILE" ]; then
    mkdir -p "$CONFIG_DIR"
    cat > "$CONFIG_FILE" <<EOF
controller_private_key = ""

[[hosts]]
name = "example-host"
address = "192.168.1.100:5999"
EOF
    echo "✓ Created default config at $CONFIG_FILE"
    echo "  Please edit it with your controller key and host configuration"
fi

echo ""
echo "Installation complete!"
echo "You can now launch s9s-desktop from your application menu or by running:"
echo "  s9s-desktop"
echo ""
echo "Don't forget to edit ~/.config/s9s/hosts.toml with your configuration"