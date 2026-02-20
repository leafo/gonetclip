package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateAndListEntries(t *testing.T) {
	srv := NewServer(0)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	created := mustCreateEntry(t, ts.URL, CreateEntryRequest{Text: "hello from test"})
	if created.Text != "hello from test" {
		t.Fatalf("unexpected text: %q", created.Text)
	}

	res, err := http.Get(ts.URL + "/api/entries")
	if err != nil {
		t.Fatalf("get entries: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, res.StatusCode)
	}

	var entries []EntryDTO
	if err := json.NewDecoder(res.Body).Decode(&entries); err != nil {
		t.Fatalf("decode entries: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].ID != created.ID {
		t.Fatalf("expected entry id %q, got %q", created.ID, entries[0].ID)
	}
}

func TestCreateRejectsEmptyEntry(t *testing.T) {
	srv := NewServer(0)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	payload, err := json.Marshal(CreateEntryRequest{})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	res, err := http.Post(ts.URL+"/api/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post empty entry: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected %d, got %d", http.StatusBadRequest, res.StatusCode)
	}
}

func TestCreateImageEntry(t *testing.T) {
	srv := NewServer(0)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	imgData := []byte("fake-image-bytes")
	created := mustCreateEntry(t, ts.URL, CreateEntryRequest{
		Image: &ImagePayload{
			MIME:       "image/png",
			DataBase64: base64.StdEncoding.EncodeToString(imgData),
		},
	})

	if created.ImageMIME != "image/png" {
		t.Fatalf("expected image mime image/png, got %q", created.ImageMIME)
	}
	if created.ImageBase64 == "" {
		t.Fatalf("expected image data in response")
	}
}

func TestMaxRequestBytes(t *testing.T) {
	srv := NewServer(10)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	payload, err := json.Marshal(CreateEntryRequest{Text: "this payload is larger than 10 bytes"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	res, err := http.Post(ts.URL+"/api/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post entry: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected %d, got %d", http.StatusRequestEntityTooLarge, res.StatusCode)
	}
}

func mustCreateEntry(t *testing.T, baseURL string, req CreateEntryRequest) EntryDTO {
	t.Helper()

	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	res, err := http.Post(baseURL+"/api/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post entry: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected %d, got %d", http.StatusCreated, res.StatusCode)
	}

	var created EntryDTO
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		t.Fatalf("decode created entry: %v", err)
	}
	return created
}
