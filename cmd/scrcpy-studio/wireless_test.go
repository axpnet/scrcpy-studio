// Copyright (c) 2026 axpnet
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/axpnet/scrcpy-studio/internal/i18n"
)

type fakeWirelessClient struct {
	mu           sync.Mutex
	connectAddrs []string
	connectCh    chan string
}

func (f *fakeWirelessClient) EnableWireless(context.Context, int) (string, error) {
	return "", nil
}

func (f *fakeWirelessClient) Connect(_ context.Context, addr string) error {
	f.mu.Lock()
	f.connectAddrs = append(f.connectAddrs, addr)
	f.mu.Unlock()
	if f.connectCh != nil {
		f.connectCh <- addr
	}
	return nil
}

func (f *fakeWirelessClient) Disconnect(context.Context, string) error { return nil }

func collectButtonsAndEntry(obj fyne.CanvasObject, buttons map[string]*widget.Button, entries *[]*widget.Entry) {
	switch v := obj.(type) {
	case *fyne.Container:
		for _, child := range v.Objects {
			collectButtonsAndEntry(child, buttons, entries)
		}
	case *widget.Card:
		if v.Content != nil {
			collectButtonsAndEntry(v.Content, buttons, entries)
		}
	case *widget.Button:
		buttons[v.Text] = v
	case *widget.Entry:
		*entries = append(*entries, v)
	}
}

func TestWirelessCardUsesFreshClient(t *testing.T) {
	test.NewApp()
	tr := i18n.New("en")

	for _, tc := range []struct {
		name    string
		initial wirelessController
	}{
		{name: "client changed after build", initial: &fakeWirelessClient{}},
		{name: "adb configured after build", initial: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := tc.initial
			newClient := func() wirelessController { return current }
			state := &appState{}
			state.closed.Store(true)

			card := buildWirelessCard(state, tr, newClient, func(string, ...any) {})
			buttons := map[string]*widget.Button{}
			var entries []*widget.Entry
			collectButtonsAndEntry(card, buttons, &entries)
			connectBtn := buttons[tr.T("btn.connect")]
			if connectBtn == nil {
				t.Fatal("connect button not found")
			}
			if len(entries) == 0 {
				t.Fatal("address entry not found")
			}
			if connectBtn.Disabled() {
				t.Fatal("connect button is disabled before trying to connect")
			}

			fresh := &fakeWirelessClient{connectCh: make(chan string, 1)}
			current = fresh
			entries[0].SetText("192.168.1.50:5555")
			connectBtn.OnTapped()

			select {
			case got := <-fresh.connectCh:
				if got != "192.168.1.50:5555" {
					t.Fatalf("Connect addr = %q, want 192.168.1.50:5555", got)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Connect was not called on the fresh client")
			}
		})
	}
}
