package mpris

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const testTrack = `{"id":42,"title":"Song","duration":10,"artist":{"name":"Artist"},"album":{"title":"Album","cover":"aa-bb"}}`

func TestSetStateEmitsPropertiesChanged(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no session bus")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := Start(ctx)
	if err != nil {
		t.Skipf("cannot start MPRIS server: %v", err)
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(busName),
		dbus.WithMatchInterface(propsIface),
		dbus.WithMatchMember("PropertiesChanged"),
	); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)

	next := func() map[string]dbus.Variant {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case sig := <-signals:
				if sig.Name != propsIface+".PropertiesChanged" {
					continue
				}
				if sig.Body[0] != playerIface {
					t.Fatalf("interface = %v", sig.Body[0])
				}
				return sig.Body[1].(map[string]dbus.Variant)
			case <-deadline:
				t.Fatal("no PropertiesChanged signal")
			}
		}
	}

	srv.SetState(PlayerState{CurrentTrackJSON: testTrack}, true)
	got := next()
	if s := got["PlaybackStatus"].Value(); s != "Playing" {
		t.Errorf("PlaybackStatus = %v", s)
	}
	meta, ok := got["Metadata"].Value().(map[string]dbus.Variant)
	if !ok || meta["xesam:title"].Value() != "Song" {
		t.Errorf("Metadata = %v", got["Metadata"])
	}

	if art := meta["mpris:artUrl"].Value(); art != "https://resources.tidal.com/images/aa/bb/640x640.jpg" {
		t.Errorf("mpris:artUrl = %v", art)
	}
	if _, ok := buildMetadata(`{"id":1}`)["mpris:artUrl"]; ok {
		t.Error("mpris:artUrl set for a track without a cover")
	}

	// A progress tick must stay silent, so the next signal is the pause.
	srv.SetState(PlayerState{CurrentTrackJSON: testTrack, Position: 5}, true)
	srv.SetState(PlayerState{CurrentTrackJSON: testTrack, Position: 5}, false)
	got = next()
	if s := got["PlaybackStatus"].Value(); s != "Paused" {
		t.Errorf("PlaybackStatus = %v", s)
	}
	if _, ok := got["Metadata"]; ok {
		t.Error("Metadata re-announced without a track change")
	}
}
