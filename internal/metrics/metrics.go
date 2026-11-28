// Package metrics reads the usage of the server and keeps a short history.
package metrics

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"
)

type usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type serverStats struct {
	CPU   float64 `json:"cpu"` // percent, all cores
	Cores int     `json:"cores"`
	RAM   usage   `json:"ram"`  // bytes
	Disk  usage   `json:"disk"` // bytes: used on local filesystems, total of the physical disks
}

// parseCPU reads the aggregate "cpu" line of /proc/stat.
func parseCPU(stat string) (busy, total uint64, err error) {
	line, _, _ := strings.Cut(stat, "\n")
	f := strings.Fields(line)
	if len(f) < 9 || f[0] != "cpu" {
		return 0, 0, errors.New("unexpected /proc/stat format")
	}
	// user nice system idle iowait irq softirq steal; guest time is already part of user
	for i, s := range f[1:9] {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return 0, 0, err
		}
		total += v
		if i != 3 && i != 4 { // idle, iowait
			busy += v
		}
	}
	return busy, total, nil
}

// parseMounts reads /proc/mounts and returns one mount point per local block device.
// Pseudo and network filesystems have no /dev/ source; loop devices are images (snaps);
// bind mounts and btrfs subvolumes repeat the same device.
func parseMounts(mounts string) []string {
	// the kernel escapes these characters in paths
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	seen := map[string]bool{}
	var points []string
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !strings.HasPrefix(f[0], "/dev/") || strings.HasPrefix(f[0], "/dev/loop") || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		points = append(points, unescape.Replace(f[1]))
	}
	return points
}

// diskCapacity sums the size of the disks listed in /sys/block, in bytes.
// Only entries with a "device" link are hardware (or hypervisor) disks: this skips loop,
// ram, device mapper and RAID devices. Optical and floppy drives are skipped by name.
func diskCapacity(sys fs.FS) (uint64, error) {
	entries, err := fs.ReadDir(sys, ".")
	if err != nil {
		return 0, err
	}
	var total uint64
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "sr") || strings.HasPrefix(name, "fd") {
			continue
		}
		if _, err := fs.Stat(sys, name+"/device"); err != nil {
			continue
		}
		b, err := fs.ReadFile(sys, name+"/size")
		if err != nil {
			return 0, err
		}
		sectors, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		if err != nil {
			return 0, err
		}
		total += sectors * 512 // sysfs sizes are always in 512-byte sectors
	}
	if total == 0 {
		return 0, errors.New("no disk found in /sys/block")
	}
	return total, nil
}

// parseMem reads /proc/meminfo and returns bytes.
func parseMem(info string) (usage, error) {
	kb := map[string]uint64{}
	for _, line := range strings.Split(info, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if v, err := strconv.ParseUint(f[1], 10, 64); err == nil {
			kb[strings.TrimSuffix(f[0], ":")] = v
		}
	}
	total, avail := kb["MemTotal"], kb["MemAvailable"]
	if total == 0 || avail > total {
		return usage{}, errors.New("unexpected /proc/meminfo format")
	}
	return usage{Used: (total - avail) * 1024, Total: total * 1024}, nil
}
