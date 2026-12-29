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

	"github.com/axpnet/scrcpy-studio/internal/i18n"
)

const repoURLString = "https://github.com/axpnet/scrcpy-studio"

func infoRow(label, value string) fyne.CanvasObject {
	v := widget.NewLabel(value)
	v.Wrapping = fyne.TextWrapWord
	return infoLabel(label, v)
}

func infoLabel(label string, v *widget.Label) fyne.CanvasObject {
	k := widget.NewLabelWithStyle(label, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	return container.NewBorder(nil, nil, k, nil, v)
}

func buildAboutTab(state *appState, tr *i18n.Bundle) fyne.CanvasObject {
	repoURL, _ := url.Parse(repoURLString)
	repoLink := widget.NewHyperlink(repoURLString, repoURL)

	desc := widget.NewLabel(tr.T("about.desc"))
	desc.Wrapping = fyne.TextWrapWord

	appCard := widget.NewCard(
		"scrcpy-studio",
		tr.T("about.version")+" "+version,
		container.New(
			layout.NewCustomPaddedVBoxLayout(8),
			desc,
			infoRow(tr.T("about.developer")+":", "axpnet"),
			infoRow(tr.T("about.license")+":", "GPL-3.0-or-later"),
			container.NewBorder(
				nil, nil,
				widget.NewLabelWithStyle(tr.T("about.repository")+":", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
				nil,
				repoLink,
			),
		),
	)

	scrcpyInfo, adbInfo := widget.NewLabel(""), widget.NewLabel("")
	scrcpyInfo.Wrapping, adbInfo.Wrapping = fyne.TextWrapWord, fyne.TextWrapWord
	state.refreshAbout = func() {
		path := dash(state.scrcpyPath)
		if state.source != "" {
			path = fmt.Sprintf("%s [%s]", path, state.source)
		}
		scrcpyInfo.SetText(path)
		adbInfo.SetText(dash(state.adbPath))
	}
	state.refreshAbout()

	techCard := widget.NewCard(
		tr.T("card.tech_details"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(6),
			infoRow(tr.T("about.go_runtime")+":", runtime.Version()),
			infoRow(tr.T("about.platform")+":", fmt.Sprintf("%s / %s", runtime.GOOS, runtime.GOARCH)),
			infoRow(tr.T("about.ui_toolkit")+":", "Fyne v2"),
			infoLabel("scrcpy:", scrcpyInfo),
			infoLabel("adb:", adbInfo),
			infoRow(tr.T("about.mcp_server")+":", "scrcpy-studio mcp (JSON-RPC 2.0 stdio, 12 tools)"),
		),
	)

	return paddedTab(appCard, techCard)
}
