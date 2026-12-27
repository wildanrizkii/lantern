//go:build linux

package main

import "syscall"

func readDiskStat(label, mount, device string) DiskInfo {
	var st syscall.Statfs_t
	if err := syscall.Statfs(mount, &st); err != nil {
		return DiskInfo{Label: label, MountPoint: mount, Device: device}
	}
	total := st.Blocks * uint64(st.Bsize)
	free := st.Bavail * uint64(st.Bsize)
	used := uint64(0)
	if total > st.Bfree*uint64(st.Bsize) {
		used = total - st.Bfree*uint64(st.Bsize)
	}
	pct := 0.0
	if total > 0 {
		pct = round1(float64(used) / float64(total) * 100)
	}
	return DiskInfo{
		Label:      label,
		MountPoint: mount,
		Device:     device,
		TotalB:     total,
		UsedB:      used,
		FreeB:      free,
		Percent:    pct,
	}
}
