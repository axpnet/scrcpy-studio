// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// forcedVariantTheme wraps a base theme and forces a fixed color variant,
// while fonts, icons and sizes are delegated to the base theme.
type forcedVariantTheme struct {
	base    fyne.Theme
	variant fyne.ThemeVariant
}

func (t *forcedVariantTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.base.Color(name, t.variant)
}

func (t *forcedVariantTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *forcedVariantTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *forcedVariantTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}

// applyTheme applies the requested theme mode at runtime on Fyne v2:
//   - "dark": wraps the default theme forcing theme.VariantDark
//   - "light": wraps the default theme forcing theme.VariantLight
//   - "auto" or any other value: applies theme.DefaultTheme(), which
//     follows the system appearance automatically
func applyTheme(a fyne.App, mode string) {
	base := theme.DefaultTheme()
	switch mode {
	case "dark":
		a.Settings().SetTheme(&forcedVariantTheme{base: base, variant: theme.VariantDark})
	case "light":
		a.Settings().SetTheme(&forcedVariantTheme{base: base, variant: theme.VariantLight})
	default:
		a.Settings().SetTheme(base)
	}
}
