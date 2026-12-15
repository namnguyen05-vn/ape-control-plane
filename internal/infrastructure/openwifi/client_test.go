package openwifi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ape-control-plane/internal/domain/device"
)

func TestClientCallsOpenWiFi(t *testing.T) {
	logins := 0
	requests := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/api/v1/oauth2" {
			logins++
			_, _ = w.Write([]byte(`{"access_token":"service-token","expires_in":3600}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer service-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		requests[r.Method+" "+r.URL.Path] = string(body)
		switch r.URL.Path {
		case "/api/v1/firmwares":
			_, _ = w.Write([]byte(`{"firmwares":[{"id":"fw-1","deviceType":"ap","revision":"v3"}]}`))
		default:
			_, _ = w.Write([]byte(`{"UUID":"cmd-1","status":"queued"}`))
		}
	}))
	defer server.Close()

	client := NewClient(Config{SecURL: server.URL, GatewayURL: server.URL, FirmwareURL: server.URL, Timeout: 5 * time.Second})
	ctx := context.Background()

	ack, err := client.Reboot(ctx, device.RebootCommand{SerialNumber: "24f5a2010001"})
	if err != nil || ack.CommandID != "cmd-1" {
		t.Fatalf("reboot: ack %+v, error %v", ack, err)
	}
	firmwares, err := client.ListFirmwares(ctx, "")
	if err != nil || len(firmwares) != 1 || firmwares[0].ID != "fw-1" {
		t.Fatalf("firmwares: %+v, error %v", firmwares, err)
	}
	if _, ok := requests["POST /api/v1/device/24f5a2010001/reboot"]; !ok {
		t.Errorf("reboot was not sent: %v", requests)
	}
	if logins != 1 {
		t.Errorf("service token was not reused: %d logins", logins)
	}
}

func TestClientNotConfigured(t *testing.T) {
	_, err := NewClient(Config{}).GetStatus(context.Background(), "24f5a2010001")
	if !errors.Is(err, ErrNotConfigured) {
		t.Errorf("got error %v", err)
	}
}
