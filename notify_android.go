package main

import (
	"fmt"
	"strings"
)

// notifyUser hands the page to open, which can be empty, and the text to the Android app, which reads this program's output (ServerService.java).
func notifyUser(text, page string, _ func()) error {
	_, err := fmt.Println("NOTIFY " + page + " " + strings.Join(strings.Fields(text), " "))
	return err
}
