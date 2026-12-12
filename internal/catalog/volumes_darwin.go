package catalog

import "golang.org/x/sys/unix"

// MNT_NOWAIT asks for cached mount data so a sleeping NAS does not stall the UI.
func volumes() []volume {
	const noWait = unix.MNT_NOWAIT
	count, err := unix.Getfsstat(nil, noWait)
	if err != nil || count < 0 {
		return nil
	}
	stats := make([]unix.Statfs_t, count+8)
	count, err = unix.Getfsstat(stats, noWait)
	if err != nil || count < 0 {
		return nil
	}
	result := make([]volume, 0, len(stats))
	for _, stat := range stats[:min(count, len(stats))] {
		path := unix.ByteSliceToString(stat.Mntonname[:])
		if path == "" || path == "/" {
			continue
		}
		var share string
		if unix.ByteSliceToString(stat.Fstypename[:]) == "smbfs" {
			share = shareFromMount(unix.ByteSliceToString(stat.Mntfromname[:]))
		}
		result = append(result, volume{path, share})
	}
	return result
}
