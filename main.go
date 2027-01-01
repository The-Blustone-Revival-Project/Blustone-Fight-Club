// SPDX-License-Identifier: GPL-3.0-only
// One private Unix socket and one disposable leaderboard per game world.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type service struct {
	metrics clubCounters
	active  atomic.Int64
	mu      sync.RWMutex
	version string
	b       *board
}
type query struct {
	Version, Next string
	Change        *Entry
	ID            uint32
	Offset, Limit int
}
type answer struct {
	Rank int
	IDs  []uint32
}

func valid(e Entry) bool { return e.ID > 0 && e.Points >= 0 && e.At >= 0 }
func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" && r.URL.Path == "/healthz" {
		w.WriteHeader(204)
		return
	}
	if r.Method != "POST" {
		http.NotFound(w, r)
		return
	}
	start, active := time.Now(), s.active.Add(1)
	resultKind := "rejected"
	defer func() { s.observe(start, active, r.URL.Path == "/snapshot", resultKind) }()
	if r.URL.Path == "/snapshot" {
		v := r.Header.Get("X-Version")
		if v == "" {
			w.WriteHeader(400)
			return
		}
		b := newBoard()
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<20))
		for {
			var e Entry
			err := dec.Decode(&e)
			if err == io.EOF {
				break
			}
			if err != nil || !valid(e) || b.players[e.ID].ID != 0 {
				w.WriteHeader(400)
				return
			}
			b.put(e)
		}
		// Refuse a partial transfer even if it ended at a JSON boundary.
		if r.Header.Get("X-Count") != strconv.Itoa(len(b.players)) {
			w.WriteHeader(400)
			return
		}
		s.mu.Lock()
		s.version = v
		s.b = b
		resultKind = "snapshot"
		s.mu.Unlock()
		w.WriteHeader(204)
		return
	}
	if r.URL.Path != "/rank" {
		http.NotFound(w, r)
		return
	}
	var q query
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.Version == "" || q.Offset < 0 || q.Offset > 1<<40 || q.Limit < 0 || q.Limit > 100 {
		w.WriteHeader(400)
		return
	}
	var lock sync.Locker = s.mu.RLocker()
	if q.Change != nil {
		if !valid(*q.Change) || q.Next == "" || q.Next == q.Version {
			w.WriteHeader(400)
			return
		}
		lock = &s.mu
	}
	lock.Lock()
	if s.version != q.Version {
		lock.Unlock()
		resultKind = "conflict"
		w.WriteHeader(409)
		return
	}
	if q.Change != nil {
		s.b.put(*q.Change)
		s.version = q.Next
	}
	result := answer{Rank: s.b.rank(q.ID), IDs: []uint32{}}
	if q.Limit > 0 {
		s.b.root.page(q.Offset, q.Offset+q.Limit, &result.IDs)
	}
	lock.Unlock()
	resultKind = "read"
	if q.Change != nil {
		resultKind = "write"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
func main() {
	path := os.Getenv("FIGHT_SOCKET")
	if path == "" {
		path = "/run/club/rank.sock"
	}
	if len(os.Args) > 1 && os.Args[1] == "health" {
		c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", path)
		}}}
		r, err := c.Get("http://club/healthz")
		if err != nil || r.StatusCode != 204 {
			os.Exit(1)
		}
		r.Body.Close()
		return
	}
	if f, err := os.Lstat(path); err == nil {
		if f.Mode()&os.ModeSocket == 0 {
			log.Fatal("socket path occupied")
		}
		if c, e := net.DialTimeout("unix", path, time.Second); e == nil {
			c.Close()
			log.Fatal("already running")
		} else if !errors.Is(e, syscall.ECONNREFUSED) {
			log.Fatal(e)
		}
		if err = os.Remove(path); err != nil {
			log.Fatal(err)
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
	if err = os.Chmod(path, 0600); err != nil {
		log.Fatal(err)
	}
	app := &service{}
	go app.report()
	srv := http.Server{Handler: app, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute, MaxHeaderBytes: 4096}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() { <-ctx.Done(); srv.Close() }()
	if err = srv.Serve(l); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
