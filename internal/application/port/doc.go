// Package port declares every dependency the application layer needs from the
// outside world: persistence, cache, messaging, the OpenWiFi gateway and security
// primitives. Infrastructure packages implement these interfaces; the bootstrap
// package decides which implementation is used.
//
// Rule: application services depend on these interfaces only, never on a concrete
// adapter. Adding a new external dependency starts here.
package port
