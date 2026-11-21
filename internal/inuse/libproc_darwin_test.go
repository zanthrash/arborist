package inuse

import (
	"testing"
	"time"
	"unsafe"
)

// Layouts from sys/proc_info.h, checked against C sizeof/offsetof on macOS 27.
func TestStructSizes(t *testing.T) {
	var vi procVnodePathInfo
	var vf vnodeFDInfoWithPath
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"sizeof proc_vnodepathinfo", unsafe.Sizeof(vi), 2352},
		{"offsetof pvi_cdir.vip_path", unsafe.Offsetof(vi.Cdir) + unsafe.Offsetof(vi.Cdir.Path), 152},
		{"sizeof vnode_fdinfowithpath", unsafe.Sizeof(vf), 1200},
		{"offsetof pvip.vip_path", unsafe.Offsetof(vf.Pvip) + unsafe.Offsetof(vf.Pvip.Path), 176},
		{"sizeof proc_fdinfo", unsafe.Sizeof(procFDInfo{}), 8},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

// The spike: libproc via purego must agree with `lsof -d cwd`.
func TestLibprocAgreesWithLsof(t *testing.T) {
	lib, err := libprocCwds()
	if err != nil {
		t.Fatal(err)
	}
	ls, err := lsofCwds()
	if err != nil {
		t.Skip("lsof unavailable:", err)
	}
	same, both := 0, 0
	for pid, cwd := range ls {
		if c, ok := lib[pid]; ok {
			both++
			if c == cwd {
				same++
			}
		}
	}
	t.Logf("libproc %d pids, lsof %d pids, %d in both, %d same cwd", len(lib), len(ls), both, same)
	if both < 5 || same*10 < both*9 { // processes may cd between the two reads
		t.Fatalf("libproc and lsof disagree: %d of %d match", same, both)
	}
}

func TestSnapshotTiming(t *testing.T) {
	if _, err := Snapshot(); err != nil { // warm up dlopen
		t.Fatal(err)
	}
	var worst time.Duration
	for range 5 {
		t0 := time.Now()
		cwds, err := Snapshot()
		d := time.Since(t0)
		if err != nil || len(cwds) == 0 {
			t.Fatal(err, len(cwds))
		}
		worst = max(worst, d)
	}
	t.Logf("snapshot worst of 5: %v", worst)
	if worst > 10*time.Millisecond*raceSlowdown {
		t.Errorf("snapshot took %v (limit 10ms)", worst)
	}
}
