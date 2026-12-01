package metrics

import (
	"slices"
	"testing"
	"testing/fstest"
	"time"
	_ "time/tzdata"
)

func TestParseCPU(t *testing.T) {
	busy, total, err := parseCPU("cpu  10 1 5 80 4 0 0 0 7 0\ncpu0 1 1 1 1 1 1 1 1\n")
	if err != nil || busy != 16 || total != 100 {
		t.Fatalf("got busy=%d total=%d err=%v", busy, total, err)
	}
	if _, _, err := parseCPU("garbage"); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseMounts(t *testing.T) {
	got := parseMounts(`proc /proc proc rw 0 0
/dev/sda2 / ext4 rw 0 0
/dev/sda2 /var/lib/bind ext4 rw 0 0
/dev/loop0 /snap/core/1 squashfs ro 0 0
tmpfs /run tmpfs rw 0 0
server:/share /mnt/nfs nfs rw 0 0
/dev/sdb1 /mnt/my\040data xfs rw 0 0
`)
	want := []string{"/", "/mnt/my data"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDiskCapacity(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	got, err := diskCapacity(fstest.MapFS{
		"sda/device/model": file("disk"),
		"sda/size":         file("209715200\n"),
		"sr0/device/model": file("cdrom"),
		"sr0/size":         file("2097012\n"),
		"dm-0/size":        file("102752256\n"),
		"loop0/size":       file("3088\n"),
	})
	if err != nil || got != 107374182400 {
		t.Fatalf("got %d err=%v", got, err)
	}
	if _, err := diskCapacity(fstest.MapFS{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseMem(t *testing.T) {
	m, err := parseMem("MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 600 kB\n")
	if err != nil || m != (usage{Used: 400 * 1024, Total: 1000 * 1024}) {
		t.Fatalf("got %+v err=%v", m, err)
	}
	if _, err := parseMem(""); err == nil {
		t.Fatal("expected error")
	}
}

func TestServerZone(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, ok := namedZone("", now); ok {
		t.Fatal("no chosen zone must leave the one of the server")
	}
	if z := serverZone("../usr/share/zoneinfo/Europe/Rome", now); z != (zone{"Europe/Rome", 3600}) {
		t.Fatalf("got %+v", z)
	}
	if z := serverZone("", now); z != (zone{"UTC", 0}) {
		t.Fatalf("got %+v", z)
	}
}
