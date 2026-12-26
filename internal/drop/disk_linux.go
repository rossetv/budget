package drop

import "syscall"

func fragmentSize(disk *syscall.Statfs_t) int64 {
	return int64(disk.Frsize) //nolint:unconvert // Frsize is narrower on some systems
}
