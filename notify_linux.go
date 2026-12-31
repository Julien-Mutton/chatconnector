//go:build !android

package main

import (
	"html"
	"time"

	"github.com/godbus/dbus/v5"
)

// notifyUser shows a desktop notification. A click on it calls open.
func notifyUser(text, _ string, open func()) error {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	const name = "org.freedesktop.Notifications"
	events := make(chan *dbus.Signal, 10)
	bus.Signal(events)
	if err := bus.AddMatchSignal(dbus.WithMatchInterface(name)); err != nil {
		bus.Close()
		return err
	}
	var id uint32
	const important = byte(2) // stays on the screen until the owner has seen it
	err = bus.Object(name, "/org/freedesktop/Notifications").Call(name+".Notify", 0, "ChatConnector", uint32(0), "chatconnector", "ChatConnector",
		html.EscapeString(text), []string{"default", "Open ChatConnector"}, map[string]dbus.Variant{"urgency": dbus.MakeVariant(important)}, int32(-1)).Store(&id)
	if err != nil {
		bus.Close()
		return err
	}
	go func() {
		defer bus.Close()
		giveUp := time.After(24 * time.Hour)
		for {
			select {
			case e, ok := <-events:
				if !ok {
					return
				}
				if len(e.Body) == 0 || e.Body[0] != id {
					continue
				}
				if e.Name == name+".ActionInvoked" {
					open()
				}
				return
			case <-giveUp:
				return
			}
		}
	}()
	return nil
}
