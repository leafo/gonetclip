package main

import (
	"strconv"
	"sync"
	"testing"
)

func TestStoreEntriesNewestFirst(t *testing.T) {
	store := NewStore()
	store.Create("first", "", "", nil)
	store.Create("second", "", "", nil)

	entries := store.Entries()
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Text != "second" {
		t.Fatalf("expected newest entry first, got %q", entries[0].Text)
	}
	if entries[1].Text != "first" {
		t.Fatalf("expected oldest entry last, got %q", entries[1].Text)
	}
}

func TestStoreConcurrentCreate(t *testing.T) {
	store := NewStore()

	const n = 200
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			defer wg.Done()
			store.Create(strconv.Itoa(i), "", "", nil)
		}()
	}
	wg.Wait()

	entries := store.Entries()
	if len(entries) != n {
		t.Fatalf("expected %d entries, got %d", n, len(entries))
	}
}
