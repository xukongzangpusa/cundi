//go:build !linux

package main

// registerDesktopEntry is Wayland's missing window-icon path; other platforms
// paint the window icon themselves (SetIcon), so there is nothing to register.
func registerDesktopEntry() (string, bool, error) {
	return "", false, nil
}
