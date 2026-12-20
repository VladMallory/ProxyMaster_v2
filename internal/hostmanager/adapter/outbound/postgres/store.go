// Package postgres хранит в Postgres хосты, выключенные hostManager.
package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/VladMallory/ProxyMaster_v2/internal/hostmanager"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) List(ctx context.Context) ([]hostmanager.DisabledHost, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT host_uuid, profile_uuid FROM host_manager_disabled_hosts ORDER BY host_uuid`,
	)
	if err != nil {
		return nil, fmt.Errorf("запрос выключенных хостов: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var result []hostmanager.DisabledHost
	for rows.Next() {
		var record hostmanager.DisabledHost
		if err := rows.Scan(&record.HostUUID, &record.ProfileUUID); err != nil {
			return nil, fmt.Errorf("чтение выключенного хоста: %w", err)
		}
		result = append(result, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("обход выключенных хостов: %w", err)
	}

	return result, nil
}

func (s *Store) Add(ctx context.Context, profileUUID string, hostUUIDs []string) error {
	return s.execInTx(ctx, func(tx *sql.Tx) error {
		for _, hostUUID := range hostUUIDs {
			if _, err := tx.ExecContext(
				ctx,
				`INSERT INTO host_manager_disabled_hosts (host_uuid, profile_uuid)
				 VALUES ($1, $2)
				 ON CONFLICT (host_uuid) DO UPDATE
				 SET profile_uuid = EXCLUDED.profile_uuid, disabled_at = now()`,
				hostUUID,
				profileUUID,
			); err != nil {
				return fmt.Errorf("сохранение выключенного хоста %s: %w", hostUUID, err)
			}
		}

		return nil
	})
}

func (s *Store) Remove(ctx context.Context, hostUUIDs []string) error {
	if len(hostUUIDs) == 0 {
		return nil
	}

	return s.execInTx(ctx, func(tx *sql.Tx) error {
		for _, hostUUID := range hostUUIDs {
			if _, err := tx.ExecContext(
				ctx,
				`DELETE FROM host_manager_disabled_hosts WHERE host_uuid = $1`,
				hostUUID,
			); err != nil {
				return fmt.Errorf("удаление выключенного хоста %s: %w", hostUUID, err)
			}
		}

		return nil
	})
}

func (s *Store) execInTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало транзакции: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("фиксация транзакции: %w", err)
	}

	return nil
}
