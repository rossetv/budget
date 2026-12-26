//go:build !linux

package drop

import "syscall"

// fragmentSize is 0: only Linux tells it apart from the block size.
func fragmentSize(*syscall.Statfs_t) int64 { return 0 }
