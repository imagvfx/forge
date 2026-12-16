package main

import (
	"fmt"
	"strconv"
)

// maxAppState limits app_state, as it is kept in the login cookie.
const maxAppState = 256

// appLoginAction returns the loopback address the login page posts the app
// session to.
// It accepts only a port from 1024 to 65535 and a state that fits the cookie,
// so the address is always on the user's own machine.
func appLoginAction(port, state string) (string, error) {
	n, err := strconv.Atoi(port)
	if err != nil {
		return "", fmt.Errorf("invalid app_port: %q", port)
	}
	if n < 1024 || n > 65535 {
		return "", fmt.Errorf("app_port out of range: %d", n)
	}
	if state == "" {
		return "", fmt.Errorf("app_state not specified")
	}
	if len(state) > maxAppState {
		return "", fmt.Errorf("app_state too long")
	}
	return "http://127.0.0.1:" + strconv.Itoa(n) + "/login", nil
}
