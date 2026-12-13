# Accessibility

scrcpy-studio is built with Go and Fyne. Fyne provides keyboard navigation for standard widgets and works with platform accessibility APIs where available.

## Current support

- Keyboard navigation: standard Fyne widgets are reachable with Tab, buttons activate with Enter/Space and selects open with keyboard input.
- The interface labels are currently in Italian.
- The app follows the system theme/fonts provided by Fyne.

## Known limitations

- No custom keyboard shortcuts are wired yet in the Go/Fyne UI.
- Camera detection runs synchronously and can briefly block the UI while scrcpy lists devices/cameras.
- There is no custom audio feedback or alert sound.
- Recording paths are plain text fields; a native file dialog is planned.

## Roadmap

- Add explicit shortcuts for detect/launch/stop.
- Move camera detection to a background goroutine to avoid UI blocking.
- Add English locale and make UI strings translatable.
- Add a high-contrast style option and a shortcuts reference in the app.
