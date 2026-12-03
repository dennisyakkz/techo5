// Package app runs the app the device shows beside the daemon: one program of somebody's own, kept in
// its own directory on the data partition, which draws the Dashboard page when the dashboard's mode is
// App (config.DashboardApp). The daemon starts it, starts it again when it stops, lets it replace
// itself with a newer version, and goes back to the version before when the newer one will not run.
//
// The app is reached over a unix socket the app listens on, with the dashcast protocol and a kind of
// picture of its own (feature/dashboard stream.go). What the app may count on is in
// docs/app-screen-protocol.md, which is the contract with the app's own repository: change it there
// first, with a new protocol version, and never here alone.
//
// Only the Show runs an app: the Spot's round screen has no page for one, a panel is an app itself,
// and the Dot has no screen.
package app
