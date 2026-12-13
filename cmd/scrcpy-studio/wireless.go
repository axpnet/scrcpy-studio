// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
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

	ledIdle := color.NRGBA{R: 100, G: 116, B: 139, A: 255}
	ledBusy := color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	ledConnected := color.NRGBA{R: 16, G: 185, B: 129, A: 255}

	led := canvas.NewCircle(ledIdle)
	ledWrap := container.NewGridWrap(fyne.NewSize(12, 12), led)

	wifiStatus := widget.NewLabel("Collega il telefono via USB e premi Passa a Wi-Fi, oppure inserisci IP:porta.")
	wifiStatus.Wrapping = fyne.TextWrapWord

	switchBtn := widget.NewButtonWithIcon("Passa a Wi-Fi", theme.RadioButtonIcon(), nil)
	switchBtn.Importance = widget.HighImportance
	connectBtn := widget.NewButtonWithIcon("Connetti", theme.ConfirmIcon(), nil)
	connectBtn.Importance = widget.HighImportance
	disconnectBtn := widget.NewButtonWithIcon("Disconnetti", theme.CancelIcon(), nil)
	disconnectBtn.Importance = widget.LowImportance

	connected := false
	applyState := func(busy bool) {
		if busy {
			led.FillColor = ledBusy
			led.Refresh()
			switchBtn.Disable()
			connectBtn.Disable()
			disconnectBtn.Disable()
			return
		}
		if connected {
			led.FillColor = ledConnected
			led.Refresh()
			switchBtn.SetText("Connesso via Wi-Fi")
			switchBtn.SetIcon(theme.ConfirmIcon())
			switchBtn.Importance = widget.SuccessImportance
			switchBtn.Disable()
			switchBtn.Refresh()
			connectBtn.Disable()
			disconnectBtn.Importance = widget.DangerImportance
			disconnectBtn.Enable()
			disconnectBtn.Refresh()
		} else {
			led.FillColor = ledIdle
			led.Refresh()
			switchBtn.SetText("Passa a Wi-Fi")
			switchBtn.SetIcon(theme.RadioButtonIcon())
			switchBtn.Importance = widget.HighImportance
			switchBtn.Enable()
			switchBtn.Refresh()
			connectBtn.Enable()
			disconnectBtn.Importance = widget.LowImportance
			disconnectBtn.Enable()
			disconnectBtn.Refresh()
		}
	}

	if client == nil {
		wifiStatus.SetText("adb non trovato: installa adb o usa il bundle integrato per usare la modalita' Wi-Fi.")
		applyState(true)
		led.FillColor = ledIdle
		led.Refresh()
	} else {
		switchBtn.OnTapped = func() {
			c := newClient()
			if c == nil {
				wifiStatus.SetText("adb non trovato.")
				return
			}
			applyState(true)
			wifiStatus.SetText("Attivazione Wi-Fi ADB in corso...")
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				addr, err := c.EnableWireless(ctx, 5555)
				state.post(func() {
					if err != nil {
						connected = false
						applyState(false)
						wifiStatus.SetText("Passa a Wi-Fi fallito: " + err.Error())
						logf("wireless enable failed: %v", err)
						return
					}
					connected = true
					applyState(false)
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
			applyState(true)
			wifiStatus.SetText("Connessione a " + addr + " in corso...")
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := client.Connect(ctx, addr)
				state.post(func() {
					if err != nil {
						connected = false
						applyState(false)
						wifiStatus.SetText("Connessione a " + addr + " fallita: " + err.Error())
						logf("connect %s failed: %v", addr, err)
						return
					}
					connected = true
					applyState(false)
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
			applyState(true)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				err := client.Disconnect(ctx, addr)
				state.post(func() {
					if err != nil {
						applyState(false)
						wifiStatus.SetText("Disconnessione da " + addr + " fallita: " + err.Error())
						logf("disconnect %s failed: %v", addr, err)
						return
					}
					connected = false
					applyState(false)
					wifiStatus.SetText("Disconnesso da " + addr)
					logf("disconnected from %s", addr)
				})
			}()
		}
	}

	addrRow := container.NewBorder(nil, nil, nil, container.NewHBox(connectBtn, disconnectBtn), addrEntry)
	actionsRow := container.NewHBox(switchBtn, layout.NewSpacer())
	statusRow := container.NewBorder(nil, nil, container.NewCenter(ledWrap), nil, wifiStatus)

	return widget.NewCard(
		"Wi-Fi ADB (Wireless)",
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			labeledField("Indirizzo dispositivo (IP:porta)", addrRow),
			actionsRow,
			statusRow,
		),
	)
}
