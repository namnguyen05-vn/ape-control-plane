// Package device holds the data exchanged with access points through OpenWiFi.
package device

import "time"

// RuntimeSource tells where a runtime snapshot was read from.
type RuntimeSource string

const (
	SourceCache RuntimeSource = "cache"
	SourceLive  RuntimeSource = "gateway"
)

// Runtime is the live state of an AP as reported by the OpenWiFi gateway.
type Runtime struct {
	SerialNumber     string
	Connected        bool
	IPAddress        string
	Firmware         string
	LastConfigUUID   uint64
	ConnectedClients int
	Source           RuntimeSource
	UpdatedAt        time.Time
}
