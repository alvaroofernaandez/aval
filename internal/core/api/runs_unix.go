//go:build unix

package api

import (
	"encoding/json"
	"slices"
	"time"

	corerun "github.com/alvaroofernaandez/aval/internal/core/run"
)

// runsEvery is how often the run store is looked at while a subscriber exists:
// the most run.changed events one change waits for. `aval run --task` is
// another process, so core cannot be told; it looks (hypothesis: polling; the
// alternative is that command calling core on each transition).
const runsEvery = time.Second

// runPoller is the goroutine that watches the run store. Guarded by Server.mu.
type runPoller struct{ stop chan struct{} }

// newRunInfo is r as clients see it, with the commit of its worktree. A
// worktree that is gone or not yet made has no commit.
func newRunInfo(r corerun.Run) RunInfo {
	return withCommit(r, nil)
}

// withCommit is newRunInfo, except that an ended run already in last keeps the
// commit seen then: its branch is finished, so git is not asked every look.
func withCommit(r corerun.Run, last map[string]RunInfo) RunInfo {
	info := RunInfo{ID: r.ID, File: r.File, Item: r.Item, Title: r.Title, Path: r.Path, Branch: r.Branch, Terminal: r.Terminal, State: string(r.State), Started: r.Started, Tests: RunTests(r.Tests)}
	if prev, ok := last[r.ID]; ok && !r.State.Active() && prev.State == info.State {
		info.Commit = prev.Commit
		return info
	}
	if r.Path != "" && r.Branch != "" {
		info.Commit, _ = corerun.Commit(r.Path, r.Branch)
	}
	return info
}

// runsLs lists the runs of the store, oldest first, as `aval run --list` does.
func (s *Server) runsLs(*conn, json.RawMessage) (any, *Error) {
	out := []RunInfo{}
	if s.o.RunsDir == "" {
		return out, nil
	}
	runs, err := corerun.Store{Dir: s.o.RunsDir}.List()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	for _, r := range runs {
		out = append(out, newRunInfo(r))
	}
	return out, nil
}

// runSnapshot is the runs by id as they are now; nil when they cannot be read,
// which makes the poller take its baseline at its first look.
func (s *Server) runSnapshot() map[string]RunInfo {
	if s.o.RunsDir == "" {
		return nil
	}
	runs, err := corerun.Store{Dir: s.o.RunsDir}.List()
	if err != nil {
		return nil
	}
	return indexRuns(runs, nil)
}

// indexRuns is runs by id as clients see them; it looks at each active
// worktree's commit, so a new commit is a change too.
func indexRuns(runs []corerun.Run, last map[string]RunInfo) map[string]RunInfo {
	m := make(map[string]RunInfo, len(runs))
	for _, r := range runs {
		m[r.ID] = withCommit(r, last)
	}
	return m
}

// syncRuns starts the poller when a subscriber exists and none runs, and stops
// it when the last subscriber is gone. base is the runs as they were when the
// subscriber asked. Hold s.mu.
func (s *Server) syncRuns(base map[string]RunInfo) {
	switch {
	case len(s.subs) > 0 && s.runs == nil && s.o.RunsDir != "" && !s.closed:
		s.runs = &runPoller{stop: make(chan struct{})}
		if s.o.runPollHook != nil {
			s.o.runPollHook(true)
		}
		go s.pollRuns(corerun.Store{Dir: s.o.RunsDir}, base, s.runs.stop)
	case len(s.subs) == 0 && s.runs != nil:
		close(s.runs.stop)
		s.runs = nil
		if s.o.runPollHook != nil {
			s.o.runPollHook(false)
		}
	}
}

// pollRuns looks at the store once per runsEvery until stop and publishes a
// run.changed for each run that appeared, changed or disappeared since the
// last look. last nil is a first look that only takes the baseline.
func (s *Server) pollRuns(store corerun.Store, last map[string]RunInfo, stop <-chan struct{}) {
	tick := time.NewTicker(runsEvery)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		runs, err := store.List()
		if err != nil { // a file being written or a store that is busy: look again next time
			continue
		}
		now := indexRuns(runs, last)
		var events []Event
		if last != nil {
			for _, r := range runs {
				if info := now[r.ID]; last[r.ID] != info {
					events = append(events, Event{Event: EvRun, Run: &info})
				}
			}
			ids := make([]string, 0, len(last))
			for id := range last {
				if _, ok := now[id]; !ok {
					ids = append(ids, id)
				}
			}
			slices.Sort(ids)
			for _, id := range ids {
				info := last[id]
				events = append(events, Event{Event: EvRun, Run: &info, Removed: true})
			}
		}
		last = now
		if len(events) == 0 {
			continue
		}
		s.mu.Lock()
		select {
		case <-stop: // the last subscriber left while the store was read
		default:
			for _, e := range events {
				s.publish(e)
			}
		}
		s.mu.Unlock()
	}
}
