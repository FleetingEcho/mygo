//go:build (darwin && !ios) || (linux && !android)

package pty

import (
	"slices"
	"syscall"

	"golang.org/x/sys/unix"
)

// member is a process of a terminal's session.
type member struct {
	pid, group int
	// holds is set for one that ignores the hangup though it writes to the
	// terminal. nohup sends its program's output elsewhere, and a disowned
	// job does not ignore the hangup but is not sent it.
	holds bool
}

// terminalJobs returns the process groups of a session that are to end with
// its terminal: the one in the foreground, unless that is the leader's own,
// which is hung up anyway, and those that hold on to it. It is asked before the terminal closes, as
// nothing tells afterwards.
func terminalJobs(session, foreground int) []int {
	var jobs []int
	if foreground > 0 && foreground != session {
		jobs = append(jobs, foreground)
	}
	for _, m := range members(session) {
		if m.holds && !slices.Contains(jobs, m.group) {
			jobs = append(jobs, m.group)
		}
	}
	return jobs
}

func (p *PTY) jobsLeft() bool {
	return slices.ContainsFunc(p.jobs, func(group int) bool { return syscall.Kill(-group, 0) == nil })
}

// killJobs kills what is left of the jobs, going by the session as well: the
// number of a group that ended may be another's by now.
func (p *PTY) killJobs() {
	if !p.jobsLeft() {
		return
	}
	for _, m := range members(p.Pid()) {
		if slices.Contains(p.jobs, m.group) {
			syscall.Kill(m.pid, syscall.SIGKILL)
		}
	}
}

func inSession(pid, session int) bool {
	id, err := unix.Getsid(pid)
	return err == nil && id == session
}
