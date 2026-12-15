package port

import (
	"context"

	"ape-control-plane/internal/domain/device"
)

// DeviceGateway is the OpenWiFi gateway (owgw): live status and device commands.
type DeviceGateway interface {
	GetStatus(ctx context.Context, serialNumber string) (device.Runtime, error)
	PushConfiguration(ctx context.Context, cmd device.ConfigurationPush) (device.CommandAck, error)
	Reboot(ctx context.Context, cmd device.RebootCommand) (device.CommandAck, error)
	RunScript(ctx context.Context, cmd device.ScriptCommand) (device.CommandAck, error)
}

// FirmwareCatalog is the OpenWiFi firmware service (owfms).
type FirmwareCatalog interface {
	ListFirmwares(ctx context.Context, deviceType string) ([]device.Firmware, error)
}
