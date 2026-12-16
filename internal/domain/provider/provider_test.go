package provider

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewProviderNormalizesCodeAndValidates(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	p, err := NewProvider(CreateInput{
		Name:       "Alpha Network Services",
		Code:       "alpha01",
		OwnerEmail: "admin@alpha.com",
		Contact: Contact{
			Name:  "Nguyen Van Minh",
			Email: "minh@alpha.com",
			Phone: "+84976431104",
		},
		Address:     "120 Tran Phu",
		Description: "Managed Wi-Fi",
	}, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.ID == "" {
		t.Fatal("expected generated UUID")
	}
	if p.Code != "ALPHA01" {
		t.Fatalf("expected uppercase code ALPHA01, got %q", p.Code)
	}
	if p.Status != StatusActive || p.IsInternal {
		t.Fatalf("unexpected initial state: status=%s internal=%v", p.Status, p.IsInternal)
	}

	cases := []struct {
		name string
		in   CreateInput
		want error
	}{
		{"missing name", CreateInput{Code: "A1", OwnerEmail: "a@b.com"}, ErrNameRequired},
		{"missing code", CreateInput{Name: "P1", OwnerEmail: "a@b.com"}, ErrCodeRequired},
		{"invalid code hyphen", CreateInput{Name: "P1", Code: "A-1", OwnerEmail: "a@b.com"}, ErrCodeInvalid},
		{"too long code", CreateInput{Name: "P1", Code: strings.Repeat("A", 65), OwnerEmail: "a@b.com"}, ErrCodeInvalid},
		{"missing owner email", CreateInput{Name: "P1", Code: "A1"}, ErrOwnerEmailRequired},
	}
	for _, tc := range cases {
		if _, err := NewProvider(tc.in, now); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestProviderUpdatePreservesImmutableFields(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	p, err := NewProvider(CreateInput{Name: "Alpha", Code: "ALPHA01", OwnerEmail: "admin@alpha.com"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Update(UpdateInput{Name: "Alpha Updated", Address: "HCMC"}, now.Add(time.Minute)); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if p.Name != "Alpha Updated" || p.Address != "HCMC" {
		t.Fatalf("fields not updated: %+v", p)
	}
	if p.Code != "ALPHA01" || p.OwnerEmail != "admin@alpha.com" {
		t.Fatalf("immutable fields changed: %+v", p)
	}
}

func TestProviderLockUnlockAndInternalProtection(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	internal := Provider{ID: InternalProviderID, Code: "INTERNAL", Name: "Operator Internal", Status: StatusActive, IsInternal: true}
	if err := internal.Lock("actor-1", "Operator Internal", now); !errors.Is(err, ErrInternalProtected) {
		t.Fatalf("internal lock got %v, want ErrInternalProtected", err)
	}
	if err := internal.MarkDeleted("actor-1", now); !errors.Is(err, ErrInternalProtected) {
		t.Fatalf("internal delete got %v, want ErrInternalProtected", err)
	}

	p, _ := NewProvider(CreateInput{Name: "Alpha Network", Code: "ALPHA01", OwnerEmail: "admin@alpha.com"}, now)
	if err := p.Lock("actor-1", "alpha network", now); !errors.Is(err, ErrConfirmNameMismatch) {
		t.Fatalf("case mismatch must fail, got %v", err)
	}
	if err := p.Lock("actor-1", "Alpha Network", now); err != nil {
		t.Fatalf("lock failed: %v", err)
	}
	if p.Status != StatusLocked || p.LockedAt == nil || p.LockedBy != "actor-1" {
		t.Fatalf("invalid locked state: %+v", p)
	}
	if err := p.Lock("actor-1", "Alpha Network", now); !errors.Is(err, ErrAlreadyLocked) {
		t.Fatalf("double lock got %v, want ErrAlreadyLocked", err)
	}
	if err := p.Unlock(now.Add(time.Hour)); err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	if p.Status != StatusActive || p.LockedAt != nil || p.LockedBy != "" {
		t.Fatalf("invalid unlocked state: %+v", p)
	}
	if err := p.Unlock(now); !errors.Is(err, ErrNotLocked) {
		t.Fatalf("unlock active got %v, want ErrNotLocked", err)
	}
}

func TestProviderMarkDeleted(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	p, _ := NewProvider(CreateInput{Name: "Alpha", Code: "ALPHA01", OwnerEmail: "admin@alpha.com"}, now)
	if err := p.MarkDeleted("actor-1", now); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if p.DeletedAt == nil || p.DeletedBy != "actor-1" {
		t.Fatalf("expected DeletedAt and DeletedBy, got %+v", p)
	}
	if err := p.MarkDeleted("actor-1", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete got %v, want ErrNotFound", err)
	}
}
