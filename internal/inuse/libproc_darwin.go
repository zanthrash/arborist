package inuse

import (
	"bytes"
	"errors"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Flavors and struct layouts from the macOS SDK's sys/proc_info.h. Sizes
// were checked against a C build on macOS 27 (arm64): proc_vnodepathinfo
// 2352 bytes with the cwd path at offset 152; vnode_fdinfowithpath 1200
// bytes with the path at offset 176; proc_fdinfo 8 bytes. TestStructSizes
// pins them.
const (
	procPidListFDs          = 1 // PROC_PIDLISTFDS
	procPidVnodePathInfo    = 9 // PROC_PIDVNODEPATHINFO
	procPidFDVnodePathInfo  = 2 // PROC_PIDFDVNODEPATHINFO
	proxFDTypeVnode         = 1 // PROX_FDTYPE_VNODE
	maxPathLen              = 1024
	sizeofVnodeInfo         = 152 // struct vnode_info
	sizeofProcFileInfo      = 24  // struct proc_fileinfo
	sizeofProcVnodePathInfo = 2 * (sizeofVnodeInfo + maxPathLen)
)

type vnodeInfoPath struct {
	_    [sizeofVnodeInfo]byte
	Path [maxPathLen]byte
}

type procVnodePathInfo struct{ Cdir, Rdir vnodeInfoPath }

type procFDInfo struct {
	FD     int32
	FDType uint32
}

type vnodeFDInfoWithPath struct {
	_    [sizeofProcFileInfo]byte
	Pvip vnodeInfoPath
}

var (
	libOnce     sync.Once
	libErr      error
	listAllPids func(buf unsafe.Pointer, size int32) int32
	pidInfo     func(pid, flavor int32, arg uint64, buf unsafe.Pointer, size int32) int32
	pidFDInfo   func(pid, fd, flavor int32, buf unsafe.Pointer, size int32) int32
)

func loadLib() error {
	libOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			libErr = err
			return
		}
		purego.RegisterLibFunc(&listAllPids, lib, "proc_listallpids")
		purego.RegisterLibFunc(&pidInfo, lib, "proc_pidinfo")
		purego.RegisterLibFunc(&pidFDInfo, lib, "proc_pidfdinfo")
	})
	return libErr
}

func allPids() ([]int32, error) {
	if err := loadLib(); err != nil {
		return nil, err
	}
	n := listAllPids(nil, 0)
	if n <= 0 {
		return nil, errors.New("proc_listallpids failed")
	}
	pids := make([]int32, n+64) // room for processes started since
	n = listAllPids(unsafe.Pointer(&pids[0]), int32(len(pids)*4))
	if n <= 0 {
		return nil, errors.New("proc_listallpids failed")
	}
	return pids[:min(int(n), len(pids))], nil
}

// libprocCwds is one pass over every pid: about 2 ms for ~1,200 processes.
// Other users' processes fail with EPERM and are skipped.
func libprocCwds() (map[int32]string, error) {
	pids, err := allPids()
	if err != nil {
		return nil, err
	}
	out := make(map[int32]string, len(pids))
	var vi procVnodePathInfo
	for _, p := range pids {
		if p <= 0 || pidInfo(p, procPidVnodePathInfo, 0, unsafe.Pointer(&vi), int32(unsafe.Sizeof(vi))) <= 0 {
			continue
		}
		if s := cstr(vi.Cdir.Path[:]); s != "" { // "" = cwd was deleted
			out[p] = s
		}
	}
	return out, nil
}

// libprocOpenFiles calls fn for every vnode fd path of every readable pid
// (~45 ms warm for the whole machine).
func libprocOpenFiles(fn func(pid int32, path string)) error {
	pids, err := allPids()
	if err != nil {
		return err
	}
	var fds []procFDInfo
	var vf vnodeFDInfoWithPath
	for _, p := range pids {
		if p <= 0 {
			continue
		}
		size := pidInfo(p, procPidListFDs, 0, nil, 0)
		if size <= 0 {
			continue
		}
		n := int(size)/8 + 16
		if cap(fds) < n {
			fds = make([]procFDInfo, n)
		}
		fds = fds[:n]
		got := pidInfo(p, procPidListFDs, 0, unsafe.Pointer(&fds[0]), int32(n*8))
		if got <= 0 {
			continue
		}
		for _, fd := range fds[:int(got)/8] {
			if fd.FDType != proxFDTypeVnode {
				continue
			}
			if pidFDInfo(p, fd.FD, procPidFDVnodePathInfo, unsafe.Pointer(&vf), int32(unsafe.Sizeof(vf))) <= 0 {
				continue
			}
			if s := cstr(vf.Pvip.Path[:]); s != "" {
				fn(p, s)
			}
		}
	}
	return nil
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
