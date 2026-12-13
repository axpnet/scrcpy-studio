// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// wirelessController abstracts the adb operations behind the Wi-Fi ADB
// card, so the UI can be built without a concrete adb client.
type wirelessController interface {
	EnableWireless(ctx context.Context, port int) (string, error)
	Connect(ctx context.Context, addr string) error
	Disconnect(ctx context.Context, addr string) error
}

// buildWirelessCard builds the Wi-Fi ADB (Wireless) card. newClient returns
// the adb-backed controller, or nil when adb is not available. logf writes
// to the shared log panel. Background work runs in goroutines and results
// are applied on the UI thread through state.post.
func buildWirelessCard(state *appState, newClient func() wirelessController, logf func(string, ...any)) fyne.CanvasObject {
	client := newClient()

	addrEntry := widget.NewEntry()
	addrEntry.SetPlaceHolder("192.168.1.50:5555")

	wifiStatus := widget.NewLabel("Collega il telefono via USB e premi Passa a Wi-Fi, oppure inserisci IP:porta.")
	wifiStatus.Wrapping = fyne.TextWrapWord

	switchBtn := widget.NewButtonWithIcon("Passa a Wi-Fi", theme.RadioButtonIcon(), nil)
	switchBtn.Importance = widget.HighImportance
	connectBtn := widget.NewButtonWithIcon("Connetti", theme.ConfirmIcon(), nil)
	connectBtn.Importance = widget.HighImportance
	disconnectBtn := widget.NewButtonWithIcon("Disconnetti", theme.CancelIcon(), nil)
	disconnectBtn.Importance = widget.LowImportance

	buttons := []*widget.Button{switchBtn, connectBtn, disconnectBtn}
	setBusy := func(busy bool) {
		for _, b := range buttons {
			if busy {
				b.Disable()
			} else {
				b.Enable()
			}
		}
	}

	if client == nil {
		wifiStatus.SetText("adb non trovato: installa adb o usa il bundle integrato per usare la modalita' Wi-Fi.")
		setBusy(true)
	} else {
		switchBtn.OnTapped = func() {
			setBusy(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				addr, err := client.EnableWireless(ctx, 5555)
				state.post(func() {
					setBusy(false)
					if err != nil {
						wifiStatus.SetText("Passa a Wi-Fi fallito: " + err.Error())
						logf("wireless enable failed: %v", err)
						return
					}
					addrEntry.SetText(addr)
					wifiStatus.SetText("Connesso via Wi-Fi: " + addr + " (ora puoi scollegare il cavo USB)")
					logf("wireless enabled on %s", addr)
				})
			}()
		}

		connectBtn.OnTapped = func() {
			addr := strings.TrimSpace(addrEntry.Text)
			if addr == "" {
				wifiStatus.SetText("Inserisci prima un indirizzo IP:porta.")
				return
			}
			setBusy(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := client.Connect(ctx, addr)
				state.post(func() {
					setBusy(false)
					if err != nil {
						wifiStatus.SetText("Connessione a " + addr + " fallita: " + err.Error())
						logf("connect %s failed: %v", addr, err)
						return
					}
					wifiStatus.SetText("Connesso a " + addr)
					logf("connected to %s", addr)
				})
			}()
		}

		disconnectBtn.OnTapped = func() {
			addr := strings.TrimSpace(addrEntry.Text)
			if addr == "" {
				wifiStatus.SetText("Inserisci prima un indirizzo IP:porta.")
				return
			}
			setBusy(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := client.Disconnect(ctx, addr)
				state.post(func() {
					setBusy(false)
					if err != nil {
						wifiStatus.SetText("Disconnessione da " + addr + " fallita: " + err.Error())
						logf("disconnect %s failed: %v", addr, err)
						return
					}
					wifiStatus.SetText("Disconnesso da " + addr)
					logf("disconnected from %s", addr)
				})
			}()
		}
	}

	addrRow := container.NewBorder(nil, nil, nil, container.NewHBox(connectBtn, disconnectBtn), addrEntry)
	actionsRow := container.NewHBox(switchBtn, layout.NewSpacer())

	return widget.NewCard(
		"Wi-Fi ADB (Wireless)",
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			labeledField("Indirizzo dispositivo (IP:porta)", addrRow),
			actionsRow,
			wifiStatus,
		),
	)
}
