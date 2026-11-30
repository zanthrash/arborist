package tui

import (
	"fmt"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/zanthrash/arborist/internal/disk"
	"github.com/zanthrash/arborist/internal/row"
)

// sizeWorkers is kept small so folder walks don't compete with git reads.
// ponytail: no OS-level priority (nice); a small pool is the only throttle.
const sizeWorkers = 2

type sizeJob struct{ repo, path string }

type sizeMsg struct {
	path string
	n    int64
	err  error
}

type spinMsg struct{}

// sizer measures worktree folders off the UI loop: an unbounded queue (so
// Update never blocks), a few workers, results streamed as sizeMsg.
type sizer struct {
	mu     sync.Mutex
	cond   *sync.Cond
	queue  []sizeJob
	queued map[string]bool // queued or in flight
	out    chan sizeMsg
	once   sync.Once
	sink   func(repo, path string, n int64) // e.g. cache.Store.SetSize; called off the UI loop
	size   func(string) (int64, error)
}

func newSizer() *sizer {
	s := &sizer{queued: map[string]bool{}, out: make(chan sizeMsg, 64), size: disk.Size}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (s *sizer) add(j sizeJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.queued[j.path] {
		return
	}
	s.queued[j.path] = true
	s.queue = append(s.queue, j)
	s.cond.Signal()
}

// wait starts the workers on first use, then returns the next result.
func (s *sizer) wait() tea.Cmd {
	return func() tea.Msg {
		s.once.Do(func() {
			for range sizeWorkers {
				go s.work()
			}
		})
		return <-s.out
	}
}

func (s *sizer) work() {
	for {
		s.mu.Lock()
		for len(s.queue) == 0 {
			s.cond.Wait()
		}
		j := s.queue[0]
		s.queue = s.queue[1:]
		s.mu.Unlock()

		n, err := s.size(j.path)
		if err == nil && s.sink != nil {
			s.sink(j.repo, j.path, n)
		}
		s.mu.Lock()
		delete(s.queued, j.path)
		s.mu.Unlock()
		s.out <- sizeMsg{j.path, n, err}
	}
}

// WithSizeSink makes every measured size also go to fn (from a worker
// goroutine), so the cache can keep it. Call before the program starts.
func (m Model) WithSizeSink(fn func(repoPath, worktree string, n int64)) Model {
	if m.sizer != nil {
		m.sizer.sink = fn
	}
	return m
}

// sized reports whether a row gets a measured size: live linked worktrees
// only. ponytail: main worktrees are skipped (Protected, never reclaimed,
// and walking whole repos is slow).
func sized(r row.Row) bool { return r.WorktreePath != "" && !r.Prunable && !r.MainWorktree }

// queueSizes marks rows of repo ("" = all) with an unknown size as
// computing and queues them. Returns the spinner tick if it must start.
func (m *Model) queueSizes(repo string) tea.Cmd {
	if m.sizer == nil {
		return nil
	}
	n := 0
	for i, r := range m.rows {
		if (repo == "" || r.RepoPath == repo) && sized(r) && r.SizeBytes <= 0 {
			m.rows[i].SizeBytes = -1
			m.sizer.add(sizeJob{r.RepoPath, r.WorktreePath})
			n++
		}
	}
	if n == 0 || m.ticking {
		return nil
	}
	m.ticking = true
	return spin()
}

func spin() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

// afterRepo runs after a scan result replaced repo's rows: re-measure its
// worktrees and drop marks whose row went away.
func (m *Model) afterRepo(repo string) tea.Cmd {
	m.pruneMarks()
	return m.queueSizes(repo)
}

// triageUpdate handles sort/group/mark keys and size messages. ok=false
// passes msg on to Update (m may still have changed, e.g. toast cleared).
func (m Model) triageUpdate(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sizeMsg:
		n := msg.n
		if msg.err != nil {
			n = 0 // shown as "?"
		}
		for i, r := range m.rows {
			if r.WorktreePath == msg.path && sized(r) {
				m.rows[i].SizeBytes = n
			}
		}
		return m, m.sizer.wait(), true
	case spinMsg:
		m.spin++
		for _, r := range m.rows {
			if r.SizeBytes == -1 && sized(r) {
				return m, spin(), true
			}
		}
		m.ticking = false
		return m, nil, true
	case tea.KeyMsg:
		m.toast = ""
		switch msg.String() {
		case "s":
			m.keepRow(func() { m.sortBy = (m.sortBy + 1) % len(sortNames) })
		case "g":
			m.keepRow(func() { m.groupBy = (m.groupBy + 1) % len(groupNames) })
		case " ":
			if m.focus == paneGroups {
				m.markGroup(m.groups())
			} else {
				m.toggleRow(m.groups())
			}
		case "a":
			m.markAll()
		case "u":
			m.marks = nil
		default:
			return m, nil, false
		}
		return m, nil, true
	}
	return m, nil, false
}

// triageInit is the sizer's part of Init: listen for sizes, spin if needed.
func (m Model) triageInit() tea.Cmd {
	if m.sizer == nil {
		return nil
	}
	cmds := []tea.Cmd{m.sizer.wait()}
	if m.ticking {
		cmds = append(cmds, spin())
	}
	return tea.Batch(cmds...)
}

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// sizeCell is the items-pane size column.
func (m Model) sizeCell(r row.Row) string {
	switch {
	case !sized(r):
		return dim.Render("—")
	case r.SizeBytes < 0:
		return dim.Render(spinFrames[m.spin%len(spinFrames)])
	case r.SizeBytes == 0:
		return dim.Render("?")
	}
	return human(r.SizeBytes)
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%dM", n>>20)
	}
	return fmt.Sprintf("%dK", (n+1023)>>10)
}

// triageStatus is the header's sizes + marks part.
func (m Model) triageStatus() string {
	var reclaim, marked int64
	var pendR, pendM bool // some sizes still computing: total is a lower bound
	nMarked := 0
	for _, r := range m.rows {
		mk := len(m.marks) > 0 && m.marks[markKey(r)]
		if mk {
			nMarked++
		}
		if !sized(r) {
			continue
		}
		cl := r.Bucket == row.Cleanable
		if r.SizeBytes < 0 {
			pendR, pendM = pendR || cl, pendM || mk
			continue
		}
		if cl {
			reclaim += r.SizeBytes
		}
		if mk {
			marked += r.SizeBytes
		}
	}
	plus := func(b bool) string {
		if b {
			return "+"
		}
		return ""
	}
	s := dim.Render(fmt.Sprintf(" · %s%s reclaimable", human(reclaim), plus(pendR)))
	if nMarked > 0 {
		s += lipgloss.NewStyle().Foreground(cAccent).Render(fmt.Sprintf(" · %d marked (%s%s)", nMarked, human(marked), plus(pendM)))
	}
	return s
}

func (m Model) sortGroupLabel() string {
	return dim.Render(" · by " + groupNames[m.groupBy] + " · sort " + sortNames[m.sortBy])
}

func (m Model) footerLine() string {
	if m.toast != "" {
		return lipgloss.NewStyle().Foreground(cAccent).Render(m.toast)
	}
	return dim.Render("tab/h/l pane  j/k move  space mark  a mark ready  u unmark  x clean  U undo  s sort  g group  r rescan  q quit")
}
