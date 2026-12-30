package postgres

import (
	"testing"
)

func TestMigrationsAreEmbedded(t *testing.T) {
	for _, file := range []string{
		"migrations/000001_inventory_items.up.sql",
		"migrations/000001_inventory_items.down.sql",
		"migrations/000002_idempotency_requests.up.sql",
		"migrations/000002_idempotency_requests.down.sql",
		"migrations/000003_inventory_item_images.up.sql",
		"migrations/000003_inventory_item_images.down.sql",
		"migrations/000004_decrement_idempotency_outcomes.up.sql",
		"migrations/000004_decrement_idempotency_outcomes.down.sql",
	} {
		if _, err := migrations.ReadFile(file); err != nil {
			t.Errorf("read embedded migration %q: %v", file, err)
		}
	}
}
