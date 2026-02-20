package main

import (
	"encoding/base64"
	"strconv"
	"strings"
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

func (s *Store) Create(text, fileName, fileMIME string, fileData []byte) Entry {
	entry := Entry{
		ID:        newEntryID(s.counter.Add(1)),
		CreatedAt: time.Now().UTC(),
		Text:      text,
		FileName:  fileName,
		FileMIME:  fileMIME,
		FileData:  append([]byte(nil), fileData...),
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
		entry.FileData = append([]byte(nil), entry.FileData...)
		out = append(out, entry)
	}
	return out
}

func (s *Store) EntryByID(id string) (Entry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, entry := range s.entries {
		if entry.ID == id {
			entry.FileData = append([]byte(nil), entry.FileData...)
			return entry, true
		}
	}
	return Entry{}, false
}

func entryToDTO(entry Entry) EntryDTO {
	dto := EntryDTO{
		ID:        entry.ID,
		CreatedAt: entry.CreatedAt,
		Text:      entry.Text,
		FileName:  entry.FileName,
		FileMIME:  entry.FileMIME,
	}

	if len(entry.FileData) > 0 {
		dto.FileSize = len(entry.FileData)
		dto.FileDownloadURL = "/api/files/" + entry.ID
	}
	if len(entry.FileData) > 0 && strings.HasPrefix(strings.ToLower(entry.FileMIME), "image/") {
		dto.ImageMIME = entry.FileMIME
		dto.ImageBase64 = base64.StdEncoding.EncodeToString(entry.FileData)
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
