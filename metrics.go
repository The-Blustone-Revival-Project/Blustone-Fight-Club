// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Only fixed aggregate counters leave the process. Never log request bodies,
// player identifiers, queue keys or ranking generations.
type clubWindow struct {
	Schema        string `json:"schema"`
	Entries       int64
	Ready         int64
	Reads         int64
	Writes        int64
	Conflicts     int64
	Rejected      int64
	Snapshots     int64
	MaxRequestMS  int64
	MaxSnapshotMS int64
	PeakActive    int64
	Active        int64
}
type clubCounters struct {
	sync.Mutex
	window clubWindow
}

func (m *clubCounters) take() clubWindow {
	m.Lock()
	v := m.window
	m.window = clubWindow{}
	m.Unlock()
	v.Schema = "blustone_club.v1"
	return v
}

func (s *service) report() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	enc := json.NewEncoder(os.Stdout)
	for range ticker.C {
		v := s.metrics.take()
		s.mu.RLock()
		if s.b != nil {
			v.Ready = 1
			v.Entries = int64(len(s.b.players))
		}
		s.mu.RUnlock()
		v.Active = s.active.Load()
		v.PeakActive = max(v.PeakActive, v.Active)
		_ = enc.Encode(v)
	}
}

func (s *service) observe(start time.Time, active int64, snapshot bool, result string) {
	s.active.Add(-1)
	m := &s.metrics
	m.Lock()
	defer m.Unlock()
	w := &m.window
	w.PeakActive = max(w.PeakActive, active)
	ms := time.Since(start).Milliseconds()
	if snapshot {
		w.MaxSnapshotMS = max(w.MaxSnapshotMS, ms)
	} else {
		w.MaxRequestMS = max(w.MaxRequestMS, ms)
	}
	switch result {
	case "read":
		w.Reads++
	case "write":
		w.Writes++
	case "conflict":
		w.Conflicts++
	case "snapshot":
		w.Snapshots++
	default:
		w.Rejected++
	}
}
