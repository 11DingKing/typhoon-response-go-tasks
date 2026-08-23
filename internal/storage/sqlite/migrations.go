package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type migration struct {
	version    int
	statements []string
}

var migrations = []migration{{version: 1, statements: []string{
	`CREATE TABLE IF NOT EXISTS schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS users(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, email TEXT NOT NULL, name TEXT NOT NULL, role TEXT NOT NULL, password_salt TEXT NOT NULL, password_hash TEXT NOT NULL, disabled INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, UNIQUE(tenant_id,email))`,
	`CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), tenant_id TEXT NOT NULL, role TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, expires_at TEXT NOT NULL, revoked_at TEXT, created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS sessions_active_idx ON sessions(tenant_id, token_hash, expires_at)`,
	`CREATE TABLE IF NOT EXISTS alerts(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL, priority INTEGER NOT NULL, region_code TEXT NOT NULL, owner_id TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '', labels_json TEXT NOT NULL DEFAULT '{}', started_at TEXT, deadline_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS alert_regions(alert_id TEXT NOT NULL REFERENCES alerts(id) ON DELETE CASCADE, region_code TEXT NOT NULL, confirmed_by TEXT, confirmed_at TEXT, PRIMARY KEY(alert_id,region_code))`,
	`CREATE TABLE IF NOT EXISTS responses(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL, priority INTEGER NOT NULL, region_code TEXT NOT NULL, owner_id TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '', labels_json TEXT NOT NULL DEFAULT '{}', started_at TEXT, deadline_at TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS shelters(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL, priority INTEGER NOT NULL, region_code TEXT NOT NULL, owner_id TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '', labels_json TEXT NOT NULL DEFAULT '{}', started_at TEXT, deadline_at TEXT, capacity INTEGER NOT NULL DEFAULT 0, reserved INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, CHECK(capacity >= 0), CHECK(reserved >= 0), CHECK(reserved <= capacity))`,
	`CREATE TABLE IF NOT EXISTS reservations(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, shelter_id TEXT NOT NULL REFERENCES shelters(id), response_id TEXT NOT NULL REFERENCES responses(id), group_name TEXT NOT NULL, people INTEGER NOT NULL, status TEXT NOT NULL, version INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(tenant_id,response_id,group_name))`,
	`CREATE TABLE IF NOT EXISTS incidents(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, response_id TEXT NOT NULL REFERENCES responses(id), shelter_id TEXT REFERENCES shelters(id), title TEXT NOT NULL, severity INTEGER NOT NULL, status TEXT NOT NULL, assignee_id TEXT, version INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS dispatches(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, response_id TEXT NOT NULL REFERENCES responses(id), incident_id TEXT REFERENCES incidents(id), resource_type TEXT NOT NULL, quantity INTEGER NOT NULL, status TEXT NOT NULL, destination TEXT NOT NULL, version INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	`CREATE TABLE IF NOT EXISTS outbox(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, topic TEXT NOT NULL, aggregate_id TEXT NOT NULL, payload_json TEXT NOT NULL, status TEXT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, available_at TEXT NOT NULL, lease_owner TEXT, lease_until TEXT, last_error TEXT, created_at TEXT NOT NULL, delivered_at TEXT)`,
	`CREATE INDEX IF NOT EXISTS outbox_ready_idx ON outbox(status,available_at,lease_until)`,
	`CREATE TABLE IF NOT EXISTS idempotency_keys(tenant_id TEXT NOT NULL, actor_id TEXT NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL, key TEXT NOT NULL, request_hash TEXT NOT NULL, response_json TEXT NOT NULL, expires_at TEXT NOT NULL, PRIMARY KEY(tenant_id,actor_id,method,path,key))`,
	`CREATE TABLE IF NOT EXISTS audit_events(id TEXT PRIMARY KEY, tenant_id TEXT NOT NULL, actor_id TEXT NOT NULL, object_type TEXT NOT NULL, object_id TEXT NOT NULL, action TEXT NOT NULL, result TEXT NOT NULL, request_id TEXT NOT NULL, details_json TEXT NOT NULL, created_at TEXT NOT NULL)`,
	`CREATE INDEX IF NOT EXISTS audit_lookup_idx ON audit_events(tenant_id,object_type,object_id,created_at)`,
	`CREATE TABLE IF NOT EXISTS worker_leases(name TEXT PRIMARY KEY, owner TEXT NOT NULL, lease_until TEXT NOT NULL, version INTEGER NOT NULL)`,
}}}

func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=ON`); err != nil {
		return fmt.Errorf("foreign keys: %w", err)
	}
	if _, err := db.ExecContext(ctx, migrations[0].statements[0]); err != nil {
		return fmt.Errorf("migration table: %w", err)
	}
	for _, item := range migrations {
		var existing int
		err := db.QueryRowContext(ctx, `SELECT version FROM schema_migrations WHERE version=?`, item.version).Scan(&existing)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read migration %d: %w", item.version, err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", item.version, err)
		}
		for _, statement := range item.statements[1:] {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("migration %d: %w", item.version, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(?,datetime('now'))`, item.version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", item.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", item.version, err)
		}
	}
	return nil
}
