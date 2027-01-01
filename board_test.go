// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
)

func TestClubMetrics(t *testing.T) {
	s := &service{}
	for _, path := range []string{"/healthz", "/rank", "/snapshot"} {
		method := "POST"
		if path == "/healthz" {
			method = "GET"
		}
		s.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, path, bytes.NewBufferString(`{"Version":"test"}`)))
	}
	v := s.metrics.take()
	if v.Conflicts != 1 || v.Rejected != 1 || v.PeakActive != 1 || s.active.Load() != 0 || s.metrics.take().Conflicts != 0 {
		t.Fatal(v)
	}
}

func TestOrder(t *testing.T) {
	b := newBoard()
	rng := rand.New(rand.NewPCG(7, 42))
	for i := range 5000 {
		b.put(Entry{1 + rng.Uint32N(500), rng.IntN(100), int64(rng.IntN(10))})
		if i%50 != 0 {
			continue
		}
		var expected []Entry
		for _, e := range b.players {
			expected = append(expected, e)
		}
		sort.Slice(expected, func(i, j int) bool { return expected[i].before(expected[j]) })
		if b.root.count() != len(expected) {
			t.Fatal(i)
		}
		for j, e := range expected {
			if b.rank(e.ID) != j+1 {
				t.Fatal(i, j)
			}
		}
		var page []uint32
		b.root.page(3, 23, &page)
		if len(page) != min(20, max(0, len(expected)-3)) {
			t.Fatal(page)
		}
		for j, id := range page {
			if id != expected[j+3].ID {
				t.Fatal(i, j)
			}
		}
	}
}
func TestVersion(t *testing.T) {
	s := &service{}
	call := func(path, body string, code int) answer {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", path, bytes.NewBufferString(body))
		r.Header.Set("X-Version", "a")
		r.Header.Set("X-Count", "2")
		s.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("%s got %d", body, w.Code)
		}
		var a answer
		if code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
				t.Error(err)
			}
		}
		return a
	}
	call("/rank", `{"Version":"a"}`, 409)
	call("/snapshot", `{"ID":1}`, 400)
	call("/snapshot", `{"ID":1}{"ID":2}`, 204)
	q := `{"Version":"a","Next":"b","Change":{"ID":2,"Points":15},"ID":2}`
	if call("/rank", q, 200).Rank != 1 {
		t.Fatal("update")
	}
	call("/rank", q, 409)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			a := call("/rank", `{"Version":"b","ID":1,"Limit":2}`, 200)
			if a.Rank != 2 || len(a.IDs) != 2 || a.IDs[0] != 2 {
				t.Error(a)
			}
		})
	}
	wg.Wait()
}
func BenchmarkThreeMillion(b *testing.B) {
	board := newBoard()
	for i := range 3000000 {
		board.put(Entry{uint32(i + 1), i % 10000, int64(i)})
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			i = (i + 7919) % 3000000
			board.rank(uint32(i + 1))
			var ids []uint32
			board.root.page(i, i+50, &ids)
		}
	})
}
