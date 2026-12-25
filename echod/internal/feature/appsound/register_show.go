//go:build !dot && !spot && !panel

package appsound

import "github.com/HuskerMinion/techo5/echod/internal/component"

// The Show plays its app's announcements; nothing else runs an app (feature/app).
func init() {
	component.Register(component.Device, Get(), component.Order(91))
}
