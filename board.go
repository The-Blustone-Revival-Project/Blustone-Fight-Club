// SPDX-License-Identifier: GPL-3.0-only
package main

import "math/rand/v2"

// The priority controls tree shape only. Ties are ordered by first arrival,
// then stable player ID. Each subtree caches its population for rank/select.
type Entry struct {
	ID     uint32
	Points int
	At     int64
}

func (a Entry) before(b Entry) bool {
	if a.Points != b.Points {
		return a.Points > b.Points
	}
	if a.At != b.At {
		return a.At < b.At
	}
	return a.ID < b.ID
}

type node struct {
	Entry
	priority    uint64
	size        int
	left, right *node
}

func (n *node) count() int {
	if n == nil {
		return 0
	}
	return n.size
}
func (n *node) fix() *node { n.size = 1 + n.left.count() + n.right.count(); return n }
func split(n *node, e Entry) (*node, *node) {
	if n == nil {
		return nil, nil
	}
	if n.before(e) {
		a, b := split(n.right, e)
		n.right = a
		return n.fix(), b
	}
	a, b := split(n.left, e)
	n.left = b
	return a, n.fix()
}
func merge(a, b *node) *node {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.priority > b.priority {
		a.right = merge(a.right, b)
		return a.fix()
	}
	b.left = merge(a, b.left)
	return b.fix()
}
func remove(n *node, e Entry) *node {
	if n.Entry == e {
		return merge(n.left, n.right)
	}
	if n.before(e) {
		n.right = remove(n.right, e)
	} else {
		n.left = remove(n.left, e)
	}
	return n.fix()
}

type board struct {
	root    *node
	players map[uint32]Entry
}

func newBoard() *board { return &board{players: make(map[uint32]Entry)} }
func (b *board) put(e Entry) {
	if old, ok := b.players[e.ID]; ok {
		b.root = remove(b.root, old)
	}
	a, c := split(b.root, e)
	b.root = merge(merge(a, &node{Entry: e, priority: rand.Uint64(), size: 1}), c)
	b.players[e.ID] = e
}
func (b *board) rank(id uint32) int {
	e, ok := b.players[id]
	if !ok {
		return 0
	}
	rank := 1
	for n := b.root; n != nil; {
		if n.Entry == e {
			return rank + n.left.count()
		}
		if n.before(e) {
			rank += 1 + n.left.count()
			n = n.right
		} else {
			n = n.left
		}
	}
	return 0
}
func (n *node) page(start, end int, rows *[]uint32) {
	if n == nil || end <= 0 || start >= n.size {
		return
	}
	k := n.left.count()
	if start < k {
		n.left.page(start, end, rows)
	}
	if start <= k && k < end {
		*rows = append(*rows, n.ID)
	}
	if end > k+1 {
		n.right.page(start-k-1, end-k-1, rows)
	}
}
