package tenant

import (
	"errors"
	"testing"
	"time"
)

func TestNewTenantNormalizesCodeAndValidatesPlan(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	ten, err := NewTenant("prov-1", CreateInput{
		Name:       "Ngan hang Sao Mai",
		Code:       "saomai01",
		PlanCode:   PlanSelfService,
		OwnerEmail: "owner@saomai.vn",
	}, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ten.Code != "SAOMAI01" || ten.ProviderID != "prov-1" || ten.Status != StatusActive {
		t.Fatalf("unexpected tenant: %+v", ten)
	}

	cases := []struct {
		name string
		in   CreateInput
		want error
	}{
		{"invalid plan", CreateInput{Name: "T1", Code: "T1", PlanCode: PlanCode("free"), OwnerEmail: "a@b.com"}, ErrPlanInvalid},
		{"invalid code", CreateInput{Name: "T1", Code: "T_1", PlanCode: PlanCoManaged, OwnerEmail: "a@b.com"}, ErrCodeInvalid},
		{"missing name", CreateInput{Code: "T1", PlanCode: PlanFullyManaged, OwnerEmail: "a@b.com"}, ErrNameRequired},
		{"missing owner", CreateInput{Name: "T1", Code: "T1", PlanCode: PlanFullyManaged}, ErrOwnerEmailRequired},
	}
	for _, tc := range cases {
		if _, err := NewTenant("prov-1", tc.in, now); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestTenantUpdateLockUnlockDelete(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	ten, _ := NewTenant("prov-1", CreateInput{
		Name:       "Sao Mai",
		Code:       "SAOMAI01",
		PlanCode:   PlanFullyManaged,
		OwnerEmail: "owner@saomai.vn",
	}, now)

	if err := ten.Update(UpdateInput{Name: "Sao Mai Bank", PlanCode: PlanCoManaged}, now.Add(time.Minute)); err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if ten.PlanCode != PlanCoManaged || ten.Code != "SAOMAI01" || ten.OwnerEmail != "owner@saomai.vn" {
		t.Fatalf("unexpected tenant after update: %+v", ten)
	}

	if err := ten.Lock("actor-1", "wrong", now); !errors.Is(err, ErrConfirmNameMismatch) {
		t.Fatalf("expected ErrConfirmNameMismatch, got %v", err)
	}
	if err := ten.Lock("actor-1", "Sao Mai Bank", now); err != nil {
		t.Fatalf("lock failed: %v", err)
	}
	if err := ten.Unlock(now.Add(time.Hour)); err != nil {
		t.Fatalf("unlock failed: %v", err)
	}
	if err := ten.MarkDeleted("actor-1", now.Add(2*time.Hour)); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if err := ten.MarkDeleted("actor-1", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete got %v, want ErrNotFound", err)
	}
}
