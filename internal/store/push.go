package store

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) PushDevices(_ context.Context, _ int64) ([]model.PushDevice, error) {
	return nil, model.ErrNotBuilt
}

func (s *Store) SavePushDevice(_ context.Context, _ model.PushDevice) error {
	return model.ErrNotBuilt
}

func (s *Store) RemovePushDevice(_ context.Context, _ int64, _ string) error {
	return model.ErrNotBuilt
}

func (s *Store) PushDeviceByEndpoint(_ context.Context, _ string) (model.PushDevice, error) {
	return model.PushDevice{}, model.ErrNotBuilt
}

func (s *Store) DevicesWithKind(_ context.Context, _ model.AlertKind) ([]model.PushDevice, error) {
	return nil, model.ErrNotBuilt
}

func (s *Store) SetLastZone(_ context.Context, _ int64, _ string) error {
	return model.ErrNotBuilt
}
