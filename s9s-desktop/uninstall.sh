#!/bin/bash
# Uninstall s9s-desktop from Linux

set -e

echo "Uninstalling s9s-desktop..."

# Remove binary
if [ -f /usr/local/bin/s9s-desktop ]; then
    sudo rm /usr/local/bin/s9s-desktop
    echo "✓ Removed binary"
fi

# Remove icon
if [ -f /usr/share/icons/hicolor/256x256/apps/s9s.png ]; then
    sudo rm /usr/share/icons/hicolor/256x256/apps/s9s.png
    echo "✓ Removed icon"
fi

# Remove desktop file
if [ -f /usr/share/applications/s9s.desktop ]; then
    sudo rm /usr/share/applications/s9s.desktop
    echo "✓ Removed desktop file"
fi

# Update desktop database
if command -v update-desktop-database &> /dev/null; then
    sudo update-desktop-database /usr/share/applications/ 2>/dev/null || true
fi

echo ""
echo "Uninstallation complete!"
echo "Note: Your config file at ~/.config/s9s/hosts.toml was NOT removed."
echo "Remove it manually if you want to clean up completely."