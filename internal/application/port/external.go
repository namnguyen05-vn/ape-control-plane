package port

import (
	"context"
	"time"

	"ape-control-plane/internal/domain/device"
	"ape-control-plane/internal/domain/identity"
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

// OwnerInvitationEmail carries the payload needed to send a first-owner invite.
type OwnerInvitationEmail struct {
	To        string
	OrgName   string
	ScopeType identity.ScopeType
	Token     string
	ExpiresAt time.Time
}

// InvitationMailer dispatches invitation emails outside the database transaction.
type InvitationMailer interface {
	SendOwnerInvitation(ctx context.Context, msg OwnerInvitationEmail) error
}
