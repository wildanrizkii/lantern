//go:build !linux

package main

func readDiskStat(label, mount, device string) DiskInfo {
	return DiskInfo{Label: label, MountPoint: mount, Device: device}
}
