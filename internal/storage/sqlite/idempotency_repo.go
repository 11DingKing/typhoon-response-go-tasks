package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/typhoon-response-go/internal/domain/common"
)

type IdempotencyRecord struct {
	TenantID, ActorID, Method, Path, Key, RequestHash, ResponseJSON string
	ExpiresAt                                                       time.Time
}

func (t *Tx) SaveIdempotency(ctx context.Context, value IdempotencyRecord) error {
	_, err := t.tx.ExecContext(ctx, `INSERT INTO idempotency_keys(tenant_id,actor_id,method,path,key,request_hash,response_json,expires_at) VALUES(?,?,?,?,?,?,?,?)`, value.TenantID, value.ActorID, value.Method, value.Path, value.Key, value.RequestHash, value.ResponseJSON, formatTime(value.ExpiresAt))
	if err != nil {
		return fmt.Errorf("save idempotency: %w", err)
	}
	return nil
}

func (s *Store) Idempotency(ctx context.Context, tenantID, actorID, method, path, key string, now time.Time) (IdempotencyRecord, error) {
	var value IdempotencyRecord
	var expires string
	err := s.db.QueryRowContext(ctx, `SELECT tenant_id,actor_id,method,path,key,request_hash,response_json,expires_at FROM idempotency_keys WHERE tenant_id=? AND actor_id=? AND method=? AND path=? AND key=?`, tenantID, actorID, method, path, key).Scan(&value.TenantID, &value.ActorID, &value.Method, &value.Path, &value.Key, &value.RequestHash, &value.ResponseJSON, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return IdempotencyRecord{}, common.ErrNotFound
	}
	if err != nil {
		return IdempotencyRecord{}, err
	}
	value.ExpiresAt, err = parseTime(expires)
	if err != nil {
		return IdempotencyRecord{}, err
	}
	if !now.Before(value.ExpiresAt) {
		return IdempotencyRecord{}, common.ErrExpired
	}
	return value, nil
}

func (s *Store) IdempotencyByKey(ctx context.Context, tenantID, key string, now time.Time) (IdempotencyRecord, error) {
	var value IdempotencyRecord
	var expires string
	err := s.db.QueryRowContext(ctx, `SELECT tenant_id,actor_id,method,path,key,request_hash,response_json,expires_at FROM idempotency_keys WHERE tenant_id=? AND key=? ORDER BY expires_at DESC LIMIT 1`, tenantID, key).Scan(&value.TenantID, &value.ActorID, &value.Method, &value.Path, &value.Key, &value.RequestHash, &value.ResponseJSON, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return IdempotencyRecord{}, common.ErrNotFound
	}
	if err != nil {
		return IdempotencyRecord{}, fmt.Errorf("idempotency by key: %w", err)
	}
	value.ExpiresAt, err = parseTime(expires)
	if err != nil {
		return IdempotencyRecord{}, err
	}
	if !now.Before(value.ExpiresAt) {
		return IdempotencyRecord{}, common.ErrExpired
	}
	return value, nil
}
