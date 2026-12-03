//go:build !dot && (spot || panel)

package dashboard

// hasApp is false on the Spot, whose round screen no app is drawn for, and on a panel, which is an app
// already.
const hasApp = false
