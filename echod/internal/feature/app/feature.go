package app

import (
	"context"
	"sync"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
)

// Feature is the device's app, kept running by a Supervisor.
type Feature struct {
	sup *Supervisor
}

var (
	once     sync.Once
	instance *Feature
)

// Get returns the feature.
func Get() *Feature {
	once.Do(func() {
		instance = &Feature{sup: &Supervisor{Files: Device, OSVersion: layout.Version}}
	})
	return instance
}

func (f *Feature) Name() string { return "app" }

// Run keeps the app running while the daemon does.
func (f *Feature) Run(ctx context.Context) error { return f.sup.Run(ctx) }

// State says where the app is.
func (f *Feature) State() State { return f.sup.State() }

// Socket is where the app listens.
func (f *Feature) Socket() string { return f.sup.Files.Socket }

// Starts changes with each run of the app.
func (f *Feature) Starts() uint64 { return f.sup.Starts() }

// Glance is where the app's glance file is.
func (f *Feature) Glance() string { return f.sup.Files.Glance() }
