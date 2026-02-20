package main

import (
	"encoding/base64"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type Store struct {
	mu      sync.RWMutex
	entries []Entry
	counter atomic.Uint64
}

func NewStore() *Store {
	return &Store{}
}

func (s *Store) Create(text, imageMIME string, imageData []byte) Entry {
	entry := Entry{
		ID:        newEntryID(s.counter.Add(1)),
		CreatedAt: time.Now().UTC(),
		Text:      text,
		ImageMIME: imageMIME,
		ImageData: append([]byte(nil), imageData...),
	}

	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.mu.Unlock()

	return entry
}

// Entries returns a newest-first copy of all entries.
func (s *Store) Entries() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Entry, 0, len(s.entries))
	for i := len(s.entries) - 1; i >= 0; i-- {
		entry := s.entries[i]
		entry.ImageData = append([]byte(nil), entry.ImageData...)
		out = append(out, entry)
	}
	return out
}

func entryToDTO(entry Entry) EntryDTO {
	dto := EntryDTO{
		ID:        entry.ID,
		CreatedAt: entry.CreatedAt,
		Text:      entry.Text,
		ImageMIME: entry.ImageMIME,
	}
	if len(entry.ImageData) > 0 {
		dto.ImageBase64 = base64.StdEncoding.EncodeToString(entry.ImageData)
	}
	return dto
}

func entriesToDTO(entries []Entry) []EntryDTO {
	out := make([]EntryDTO, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entryToDTO(entry))
	}
	return out
}

func newEntryID(counter uint64) string {
	ts := strconv.FormatInt(time.Now().UTC().UnixNano(), 36)
	seq := strconv.FormatUint(counter, 36)
	return ts + "-" + seq
}
