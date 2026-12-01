package metrics

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"
)

func readCPU() (busy, total uint64, err error) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	return parseCPU(string(b))
}

func readSystem() (uptime float64, load [3]float64, err error) {
	u, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, load, err
	}
	if uptime, err = parseUptime(string(u)); err != nil {
		return 0, load, err
	}
	l, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, load, err
	}
	load, err = parseLoad(string(l))
	return uptime, load, err
}

func readStats() (serverStats, error) {
	s := serverStats{Cores: runtime.NumCPU()}
	// not a link: empty, and serverZone falls back
	localtime, _ := os.Readlink("/etc/localtime")
	s.Zone = serverZone(localtime, time.Now())

	// CPU usage is a rate: it needs two samples
	busy1, total1, err := readCPU()
	if err != nil {
		return s, err
	}
	time.Sleep(200 * time.Millisecond)
	busy2, total2, err := readCPU()
	if err != nil {
		return s, err
	}
	if total2 > total1 && busy2 >= busy1 {
		s.CPU = 100 * float64(busy2-busy1) / float64(total2-total1)
	}

	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return s, err
	}
	if s.RAM, err = parseMem(string(mem)); err != nil {
		return s, err
	}

	s.Disk, err = readDisk()
	return s, err
}

// readDisk reports the space used on mounted local filesystems against the physical capacity,
// so unallocated space (e.g. free in an LVM volume group) is part of the total.
func readDisk() (usage, error) {
	var d usage
	mounts, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return d, err
	}
	for _, point := range parseMounts(string(mounts)) {
		var fs syscall.Statfs_t
		// a partial sum would look valid, so any failure is reported
		if err := syscall.Statfs(point, &fs); err != nil {
			return d, fmt.Errorf("statfs %s: %w", point, err)
		}
		d.Used += (fs.Blocks - fs.Bfree) * uint64(fs.Bsize)
	}
	d.Total, err = diskCapacity(os.DirFS("/sys/block"))
	return d, err
}
