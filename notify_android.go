package main

import (
	"fmt"
	"strings"
)

// notifyUser hands the text to the Android app, which reads this program's output (ServerService.java).
func notifyUser(text string, _ func()) error {
	_, err := fmt.Println("NOTIFY " + strings.Join(strings.Fields(text), " "))
	return err
}
