package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const selectDevice = `SELECT id, person_id, endpoint, p256dh, auth, kinds, server_key, created_at FROM push_devices `

func scanDevice(scan func(...any) error) (d model.PushDevice, err error) {
	err = scan(&d.ID, &d.Person, &d.Endpoint, &d.P256dh, &d.Auth, &d.Kinds, &d.ServerKey, &d.Created)
	return d, missing(err)
}

func (s *Store) devices(ctx context.Context, where string, args ...any) ([]model.PushDevice, error) {
	rows, err := s.db.QueryContext(ctx, selectDevice+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var devices []model.PushDevice
	for rows.Next() {
		d, err := scanDevice(rows.Scan)
		if err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

func (s *Store) PushDevices(ctx context.Context, person int64) ([]model.PushDevice, error) {
	return s.devices(ctx, `WHERE person_id = ?`, person)
}

// SavePushDevice adds the device, or updates it when the person already has its endpoint. An endpoint held
// by another person is taken over as a new device with the kinds given, never the old person's.
func (s *Store) SavePushDevice(ctx context.Context, dev model.PushDevice) error {
	created := dev.Created
	if created == 0 {
		created = time.Now().Unix()
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var before sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT person_id FROM push_devices WHERE endpoint = ? AND person_id <> ?`,
			dev.Endpoint, dev.Person).Scan(&before)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_devices WHERE endpoint = ? AND person_id <> ?`,
			dev.Endpoint, dev.Person); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO push_devices (person_id, endpoint, p256dh, auth, kinds, server_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth,
				kinds = excluded.kinds, server_key = excluded.server_key`,
			dev.Person, dev.Endpoint, dev.P256dh, dev.Auth, dev.Kinds, dev.ServerKey, created); err != nil {
			return err
		}
		if before.Valid {
			if err := forgetSeeded(ctx, tx, before.Int64); err != nil {
				return err
			}
		}
		return forgetSeeded(ctx, tx, dev.Person)
	})
}

// RemovePushDevice removes the device only when the person holds it.
func (s *Store) RemovePushDevice(ctx context.Context, person int64, endpoint string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_devices WHERE person_id = ? AND endpoint = ?`, person, endpoint); err != nil {
			return err
		}
		return forgetSeeded(ctx, tx, person)
	})
}

// forgetSeeded clears, for each kind that none of the person's devices takes any more, the mark that what already
// stood was recorded, so that turning the kind on again records afresh instead of sending all that still stands.
func forgetSeeded(ctx context.Context, tx *sql.Tx, person int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM sent_alerts WHERE person_id = ? AND subject = 'seeded' AND day = '' AND NOT EXISTS (
		SELECT 1 FROM push_devices WHERE person_id = ? AND kinds & (1 << (sent_alerts.kind - 1)) <> 0)`, person, person)
	return err
}

func (s *Store) PushDeviceByEndpoint(ctx context.Context, endpoint string) (model.PushDevice, error) {
	return scanDevice(s.db.QueryRowContext(ctx, selectDevice+`WHERE endpoint = ?`, endpoint).Scan)
}

func (s *Store) DevicesWithKind(ctx context.Context, kind model.AlertKind) ([]model.PushDevice, error) {
	return s.devices(ctx, `WHERE kinds & ? <> 0`, kind.Bit())
}

// SetLastZone writes only when the zone differs from the one kept. Goals go by the admin's while they have
// chosen none, so a change of that one settles them.
func (s *Store) SetLastZone(ctx context.Context, person int64, zone string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var goalsGoByIt bool
		err := tx.QueryRowContext(ctx, `SELECT admin = 1 AND COALESCE(time_zone, '') = '' FROM people
			WHERE id = ? AND COALESCE(last_zone, '') <> ?`, person, zone).Scan(&goalsGoByIt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if goalsGoByIt {
			if err := s.settle(ctx, tx, true); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE people SET last_zone = ? WHERE id = ?`, zone, person); err != nil {
			return err
		}
		if goalsGoByIt {
			return s.settle(ctx, tx, true)
		}
		return nil
	})
}
