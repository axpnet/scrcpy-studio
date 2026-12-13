# Accessibility

scrcpy-studio is built with PySide6/Qt, so it inherits Qt's accessibility bridges: AT-SPI on Linux, UI Automation on Windows and NSAccessibility on macOS where available.

## Current support

- Keyboard navigation: all controls are standard Qt widgets reachable with Tab/Shift+Tab, buttons activate with Enter/Space and combos with arrow keys.
- Shortcuts:
  - `Ctrl+R`: detect cameras
  - `Ctrl+D`: launch display mirroring
  - `Ctrl+F`: launch camera source
- Accessible names are set for the camera combo, resolution, FPS and log view.
- The UI follows the OS palette/font settings; no custom high-contrast theme is shipped yet.
- The interface labels are currently in Italian.

## Known limitations

- Camera detection runs synchronously and can briefly block the UI while scrcpy lists devices/cameras.
- There is no custom audio feedback or alert sound.
- Recording paths are chosen through the native file dialog, which is accessible on supported platforms but depends on the OS/desktop environment.

## Roadmap

- Move camera detection to a background thread to avoid UI blocking.
- Add English locale and make UI strings translatable.
- Add a high-contrast style option and keyboard shortcut reference in the app.
