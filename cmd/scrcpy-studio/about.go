// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"net/url"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

const repoURLString = "https://github.com/axpnet/scrcpy-studio"

func infoRow(label, value string) fyne.CanvasObject {
	k := widget.NewLabelWithStyle(label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	v := widget.NewLabel(value)
	v.Wrapping = fyne.TextWrapWord
	return container.NewBorder(nil, nil, k, nil, v)
}

func buildAboutTab(state *appState) fyne.CanvasObject {
	repoURL, _ := url.Parse(repoURLString)
	repoLink := widget.NewHyperlink(repoURLString, repoURL)

	desc := widget.NewLabel("Launcher desktop, gestione Wi-Fi ADB e server MCP per controllare dispositivi Android con scrcpy.")
	desc.Wrapping = fyne.TextWrapWord

	appCard := widget.NewCard(
		"scrcpy-studio",
		"Versione "+version,
		container.New(
			layout.NewCustomPaddedVBoxLayout(8),
			desc,
			infoRow("Sviluppatore:", "axpnet"),
			infoRow("Licenza:", "GPL-3.0-or-later"),
			container.NewBorder(
				nil, nil,
				widget.NewLabelWithStyle("Repository:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
				nil,
				repoLink,
			),
		),
	)

	scrcpyInfo := dash(state.scrcpyPath)
	if state.source != "" {
		scrcpyInfo = fmt.Sprintf("%s [%s]", scrcpyInfo, state.source)
	}

	techCard := widget.NewCard(
		"Dettagli tecnici",
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(6),
			infoRow("Go runtime:", runtime.Version()),
			infoRow("Piattaforma:", fmt.Sprintf("%s / %s", runtime.GOOS, runtime.GOARCH)),
			infoRow("UI toolkit:", "Fyne v2"),
			infoRow("scrcpy:", scrcpyInfo),
			infoRow("adb:", dash(state.adbPath)),
			infoRow("MCP server:", "scrcpy-studio mcp (JSON-RPC 2.0 stdio, 12 tool)"),
		),
	)

	return paddedTab(appCard, techCard)
}
