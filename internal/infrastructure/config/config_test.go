package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Fatalf("got error %v", err)
	}

	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db")
	if _, err := Load(); err != nil {
		t.Fatalf("got error %v", err)
	}
}
