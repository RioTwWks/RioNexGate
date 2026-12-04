package db

import (
	"testing"
)

func TestMigrateLegacyEmailColumn(t *testing.T) {
	d, err := Open(t.TempDir() + "/migrate.db")
	if err != nil {
		t.Fatal(err)
	}

	// Simulate the pre-refactor schema: users.email exists, telegram_username does not.
	if err := d.Exec(`CREATE TABLE users (
		id integer PRIMARY KEY AUTOINCREMENT,
		uuid text,
		email text,
		subscription_token text,
		traffic_gb integer,
		used_bytes integer,
		expires_at datetime,
		active numeric,
		entry_node_id integer,
		exit_node_id integer,
		last_active_at datetime,
		created_at datetime
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Exec(`CREATE TABLE user_exits (
		id integer PRIMARY KEY AUTOINCREMENT,
		user_id integer,
		node_id integer,
		uuid text,
		email text,
		priority integer,
		active numeric,
		created_at datetime
	)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Exec(`INSERT INTO users (uuid, email, traffic_gb, expires_at, active, created_at)
		VALUES ('u1', 'some_username', 5, datetime('now'), 1, datetime('now'))`).Error; err != nil {
		t.Fatal(err)
	}

	if err := d.migrateLegacyEmailColumns(); err != nil {
		t.Fatal(err)
	}

	var username string
	if err := d.Raw("SELECT telegram_username FROM users WHERE id = 1").Scan(&username).Error; err != nil {
		t.Fatal(err)
	}
	if username != "some_username" {
		t.Fatalf("expected email value migrated to telegram_username, got %q", username)
	}

	if d.Migrator().HasColumn(&struct{ Email string }{}, "email") {
		t.Fatal("users.email column must be dropped after migration")
	}
}
