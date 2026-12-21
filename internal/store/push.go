package store

import (
	"context"
	"database/sql"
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
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_devices WHERE endpoint = ? AND person_id <> ?`,
			dev.Endpoint, dev.Person); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO push_devices (person_id, endpoint, p256dh, auth, kinds, server_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth,
				kinds = excluded.kinds, server_key = excluded.server_key`,
			dev.Person, dev.Endpoint, dev.P256dh, dev.Auth, dev.Kinds, dev.ServerKey, created)
		return err
	})
}

// RemovePushDevice removes the device only when the person holds it.
func (s *Store) RemovePushDevice(ctx context.Context, person int64, endpoint string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM push_devices WHERE person_id = ? AND endpoint = ?`, person, endpoint)
		return err
	})
}

func (s *Store) PushDeviceByEndpoint(ctx context.Context, endpoint string) (model.PushDevice, error) {
	return scanDevice(s.db.QueryRowContext(ctx, selectDevice+`WHERE endpoint = ?`, endpoint).Scan)
}

func (s *Store) DevicesWithKind(ctx context.Context, kind model.AlertKind) ([]model.PushDevice, error) {
	return s.devices(ctx, `WHERE kinds & ? <> 0`, kind.Bit())
}

// SetLastZone writes only when the zone differs from the one kept.
func (s *Store) SetLastZone(ctx context.Context, person int64, zone string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE people SET last_zone = ? WHERE id = ? AND COALESCE(last_zone, '') <> ?`,
			zone, person, zone)
		return err
	})
}
