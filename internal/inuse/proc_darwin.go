package inuse

import (
	"time"

	"golang.org/x/sys/unix"
)

// procInfo reads one process's name, parent and start time via sysctl
// kern.proc.pid. ok is false if it has exited.
func procInfo(pid int32) (name string, ppid int32, start time.Time, ok bool) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", int(pid))
	if err != nil || kp.Proc.P_pid != pid {
		return "", 0, time.Time{}, false
	}
	tv := kp.Proc.P_starttime
	return cstr(kp.Proc.P_comm[:]), kp.Eproc.Ppid, time.Unix(tv.Sec, int64(tv.Usec)*1000), true
}
