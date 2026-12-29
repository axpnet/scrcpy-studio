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

	"github.com/axpnet/scrcpy-studio/internal/i18n"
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
func buildWirelessCard(state *appState, tr *i18n.Bundle, newClient func() wirelessController, logf func(string, ...any)) fyne.CanvasObject {
	addrEntry := widget.NewEntry()
	addrEntry.SetPlaceHolder("192.168.1.50:5555")

	ledIdle := color.NRGBA{R: 100, G: 116, B: 139, A: 255}
	ledBusy := color.NRGBA{R: 245, G: 158, B: 11, A: 255}
	ledConnected := color.NRGBA{R: 16, G: 185, B: 129, A: 255}

	led := canvas.NewCircle(ledIdle)
	ledWrap := container.NewGridWrap(fyne.NewSize(12, 12), led)

	wifiStatus := widget.NewLabel(tr.T("wireless.hint"))
	wifiStatus.Wrapping = fyne.TextWrapWord

	switchBtn := widget.NewButtonWithIcon(tr.T("btn.switch_wifi"), theme.RadioButtonIcon(), nil)
	switchBtn.Importance = widget.HighImportance
	connectBtn := widget.NewButtonWithIcon(tr.T("btn.connect"), theme.ConfirmIcon(), nil)
	connectBtn.Importance = widget.HighImportance
	disconnectBtn := widget.NewButtonWithIcon(tr.T("btn.disconnect"), theme.CancelIcon(), nil)
	disconnectBtn.Importance = widget.LowImportance

	connected := false
	applyState := func(busy bool) {
		if busy {
			addrEntry.Disable()
			led.FillColor = ledBusy
			led.Refresh()
			switchBtn.Disable()
			connectBtn.Disable()
			disconnectBtn.Disable()
			return
		}
		if connected {
			addrEntry.Disable()
			led.FillColor = ledConnected
			led.Refresh()
			switchBtn.SetText(tr.T("btn.connected_wifi"))
			switchBtn.SetIcon(theme.ConfirmIcon())
			switchBtn.Importance = widget.SuccessImportance
			switchBtn.Disable()
			switchBtn.Refresh()
			connectBtn.Disable()
			disconnectBtn.Importance = widget.DangerImportance
			disconnectBtn.Enable()
			disconnectBtn.Refresh()
		} else {
			addrEntry.Enable()
			led.FillColor = ledIdle
			led.Refresh()
			switchBtn.SetText(tr.T("btn.switch_wifi"))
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

	if newClient() == nil {
		wifiStatus.SetText(tr.T("wireless.no_adb"))
	}

	switchBtn.OnTapped = func() {
		c := newClient()
		if c == nil {
			wifiStatus.SetText(tr.T("wireless.no_adb"))
			return
		}
		if state.usbSerial == "" {
			wifiStatus.SetText("USB: " + tr.T("label.no_device"))
			return
		}
		applyState(true)
		wifiStatus.SetText(tr.T("wireless.enabling"))
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			addr, err := c.EnableWireless(ctx, 5555)
			state.post(func() {
				if err != nil {
					connected = false
					applyState(false)
					wifiStatus.SetText(tr.T("wireless.enable_failed") + ": " + err.Error())
					logf("wireless enable failed: %v", err)
					return
				}
				connected = true
				applyState(false)
				addrEntry.SetText(addr)
				wifiStatus.SetText(tr.T("wireless.connected") + ": " + addr)
				logf("wireless enabled on %s", addr)
			})
		}()
	}

	connectBtn.OnTapped = func() {
		addr := strings.TrimSpace(addrEntry.Text)
		if addr == "" {
			wifiStatus.SetText(tr.T("wireless.enter_addr"))
			return
		}
		c := newClient()
		if c == nil {
			wifiStatus.SetText(tr.T("wireless.no_adb"))
			return
		}
		applyState(true)
		wifiStatus.SetText(tr.T("wireless.connecting"))
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := c.Connect(ctx, addr)
			state.post(func() {
				if err != nil {
					connected = false
					applyState(false)
					wifiStatus.SetText(tr.T("wireless.connect_failed") + ": " + err.Error())
					logf("connect %s failed: %v", addr, err)
					return
				}
				connected = true
				applyState(false)
				wifiStatus.SetText(tr.T("wireless.connected") + ": " + addr)
				logf("connected to %s", addr)
			})
		}()
	}

	disconnectBtn.OnTapped = func() {
		addr := strings.TrimSpace(addrEntry.Text)
		if addr == "" {
			wifiStatus.SetText(tr.T("wireless.enter_addr"))
			return
		}
		c := newClient()
		if c == nil {
			wifiStatus.SetText(tr.T("wireless.no_adb"))
			return
		}
		applyState(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := c.Disconnect(ctx, addr)
			state.post(func() {
				if err != nil {
					applyState(false)
					wifiStatus.SetText(tr.T("wireless.disconnect_failed") + ": " + err.Error())
					logf("disconnect %s failed: %v", addr, err)
					return
				}
				connected = false
				applyState(false)
				wifiStatus.SetText(tr.T("wireless.disconnected") + ": " + addr)
				logf("disconnected from %s", addr)
			})
		}()
	}

	addrRow := container.NewBorder(nil, nil, nil, container.NewHBox(connectBtn, disconnectBtn), addrEntry)
	actionsRow := container.NewHBox(switchBtn, layout.NewSpacer())
	statusRow := container.NewBorder(nil, nil, container.NewCenter(ledWrap), nil, wifiStatus)

	return widget.NewCard(
		tr.T("card.wireless"),
		"",
		container.New(
			layout.NewCustomPaddedVBoxLayout(10),
			labeledField(tr.T("field.device_addr"), addrRow),
			actionsRow,
			statusRow,
		),
	)
}
