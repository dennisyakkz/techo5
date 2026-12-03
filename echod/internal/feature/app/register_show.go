//go:build !dot && !spot && !panel

package app

import "github.com/HuskerMinion/techo5/echod/internal/component"

// Here is whether this device runs an app: the Show.
const Here = true

func init() {
	component.Register(component.Device, Get(), component.Order(90))
}
