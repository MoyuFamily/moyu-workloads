package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

func TestMoyuLegacyKeyAuthentication(t *testing.T) {
	repo, err := Open("sqlite:///:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	ctx := context.Background()
	key := "synthetic-legacy-key"
	sum := sha256.Sum256([]byte(key))
	stored := LegacyKeyPrefix + hex.EncodeToString(sum[:])
	item := APIKey{ID: "legacy", Name: "Legacy", Role: "user", Key: stored, Plan: "free", Route: "web", Enabled: true, CreatedAt: time.Now()}
	if err := repo.SaveAPIKey(ctx, item); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.APIKeyByValue(ctx, key); err != nil || got.ID != item.ID {
		t.Fatalf("legacy credential lookup failed: %v", err)
	}
	if _, err := repo.APIKeyByValue(ctx, stored); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stored digest was accepted: %v", err)
	}
	if exists, err := repo.APIKeyExists(ctx, key, ""); err != nil || !exists {
		t.Fatalf("duplicate legacy credential was not detected: %v", err)
	}
	item.Enabled = false
	if err := repo.SaveAPIKey(ctx, item); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.APIKeyByValue(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("disabled credential was accepted: %v", err)
	}
}
