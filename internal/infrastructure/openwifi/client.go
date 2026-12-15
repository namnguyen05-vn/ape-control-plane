// Package openwifi implements port.DeviceGateway and port.FirmwareCatalog against
// the TIP OpenWiFi core REST APIs (owsec for the service token, owgw, owfms).
// OpenWiFi wire formats never leave this package.
package openwifi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ape-control-plane/internal/domain/device"
)

const (
	tokenRefreshMargin = time.Minute
	defaultTokenTTL    = 30 * time.Minute
	maxErrorBody       = 2048
)

// ErrNotConfigured is returned when the OpenWiFi endpoints are not configured.
var ErrNotConfigured = errors.New("openwifi integration is not configured")

// Config holds the OpenWiFi endpoints and the internal owsec service account.
type Config struct {
	SecURL          string
	GatewayURL      string
	FirmwareURL     string
	ServiceUser     string
	ServicePassword string
	Timeout         time.Duration
}

// Client talks to the OpenWiFi REST APIs with a cached owsec service token.
type Client struct {
	cfg  Config
	http *http.Client

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time
}

// NewClient creates a Client.
func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// GetStatus reads the live device status from owgw.
func (c *Client) GetStatus(ctx context.Context, serialNumber string) (device.Runtime, error) {
	if c.cfg.GatewayURL == "" {
		return device.Runtime{}, ErrNotConfigured
	}
	var resp struct {
		Connected bool   `json:"connected"`
		IPAddress string `json:"ipAddress"`
		Firmware  string `json:"firmware"`
		UUID      uint64 `json:"uuid"`
	}
	if err := c.call(ctx, http.MethodGet, c.gatewayURL(serialNumber, "status"), nil, &resp); err != nil {
		return device.Runtime{}, err
	}
	return device.Runtime{
		SerialNumber:   serialNumber,
		Connected:      resp.Connected,
		IPAddress:      resp.IPAddress,
		Firmware:       resp.Firmware,
		LastConfigUUID: resp.UUID,
		UpdatedAt:      time.Now().UTC(),
	}, nil
}

// PushConfiguration sends a configure command to owgw.
func (c *Client) PushConfiguration(ctx context.Context, cmd device.ConfigurationPush) (device.CommandAck, error) {
	return c.command(ctx, cmd.SerialNumber, "configure", map[string]any{
		"serialNumber":  cmd.SerialNumber,
		"UUID":          time.Now().Unix(),
		"configuration": json.RawMessage(cmd.Configuration),
	})
}

// Reboot sends a reboot command to owgw.
func (c *Client) Reboot(ctx context.Context, cmd device.RebootCommand) (device.CommandAck, error) {
	return c.command(ctx, cmd.SerialNumber, "reboot", map[string]any{
		"serialNumber": cmd.SerialNumber,
		"when":         cmd.DelaySeconds,
	})
}

// RunScript sends a script command to owgw.
func (c *Client) RunScript(ctx context.Context, cmd device.ScriptCommand) (device.CommandAck, error) {
	return c.command(ctx, cmd.SerialNumber, "script", map[string]any{
		"serialNumber": cmd.SerialNumber,
		"type":         cmd.Type,
		"script":       cmd.Body,
		"timeout":      cmd.TimeoutSeconds,
	})
}

// ListFirmwares lists firmware images from owfms.
func (c *Client) ListFirmwares(ctx context.Context, deviceType string) ([]device.Firmware, error) {
	if c.cfg.FirmwareURL == "" {
		return nil, ErrNotConfigured
	}
	endpoint := strings.TrimRight(c.cfg.FirmwareURL, "/") + "/api/v1/firmwares"
	if deviceType != "" {
		endpoint += "?deviceType=" + url.QueryEscape(deviceType)
	}
	var resp struct {
		Firmwares []struct {
			ID         string `json:"id"`
			DeviceType string `json:"deviceType"`
			Revision   string `json:"revision"`
			URI        string `json:"uri"`
			Size       uint64 `json:"size"`
		} `json:"firmwares"`
	}
	if err := c.call(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return nil, err
	}
	out := make([]device.Firmware, 0, len(resp.Firmwares))
	for _, f := range resp.Firmwares {
		out = append(out, device.Firmware{ID: f.ID, DeviceType: f.DeviceType, Revision: f.Revision, URI: f.URI, SizeBytes: f.Size})
	}
	return out, nil
}

func (c *Client) gatewayURL(serialNumber, action string) string {
	return fmt.Sprintf("%s/api/v1/device/%s/%s", strings.TrimRight(c.cfg.GatewayURL, "/"), url.PathEscape(serialNumber), action)
}

func (c *Client) command(ctx context.Context, serialNumber, action string, payload any) (device.CommandAck, error) {
	if c.cfg.GatewayURL == "" {
		return device.CommandAck{}, ErrNotConfigured
	}
	var resp struct {
		UUID      string `json:"UUID"`
		Status    string `json:"status"`
		ErrorText string `json:"errorText"`
	}
	if err := c.call(ctx, http.MethodPost, c.gatewayURL(serialNumber, action), payload, &resp); err != nil {
		return device.CommandAck{}, err
	}
	return device.CommandAck{SerialNumber: serialNumber, CommandID: resp.UUID, Status: resp.Status, Message: resp.ErrorText}, nil
}

func (c *Client) call(ctx context.Context, method, endpoint string, payload, out any) error {
	token, err := c.serviceToken(ctx)
	if err != nil {
		return err
	}
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("openwifi %s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken()
	}
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return fmt.Errorf("openwifi %s %s: status %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) serviceToken(ctx context.Context) (string, error) {
	if c.cfg.SecURL == "" {
		return "", nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.tokenExpiry.Add(-tokenRefreshMargin)) {
		return c.token, nil
	}
	b, err := json.Marshal(map[string]string{"userId": c.cfg.ServiceUser, "password": c.cfg.ServicePassword})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.cfg.SecURL, "/")+"/api/v1/oauth2", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("owsec login: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("owsec login: status %d", resp.StatusCode)
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("owsec login: decode: %w", err)
	}
	ttl := time.Duration(parsed.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	c.token, c.tokenExpiry = parsed.AccessToken, time.Now().Add(ttl)
	return c.token, nil
}

func (c *Client) invalidateToken() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}
