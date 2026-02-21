package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
		File: &FilePayload{
			Name:       "image.png",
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
	if created.FileDownloadURL == "" {
		t.Fatalf("expected download URL for image file")
	}
}

func TestCreateGenericFileEntryAndDownload(t *testing.T) {
	srv := NewServer(0)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	fileData := []byte("raw-binary-data")
	created := mustCreateEntry(t, ts.URL, CreateEntryRequest{
		File: &FilePayload{
			Name:       "notes.pdf",
			MIME:       "application/pdf",
			DataBase64: base64.StdEncoding.EncodeToString(fileData),
		},
	})

	if created.FileName != "notes.pdf" {
		t.Fatalf("expected file name notes.pdf, got %q", created.FileName)
	}
	if created.FileMIME != "application/pdf" {
		t.Fatalf("expected file mime application/pdf, got %q", created.FileMIME)
	}
	if created.FileDownloadURL == "" {
		t.Fatalf("expected file download URL")
	}
	if created.ImageBase64 != "" {
		t.Fatalf("expected non-image entry to omit image preview data")
	}

	res, err := http.Get(ts.URL + created.FileDownloadURL)
	if err != nil {
		t.Fatalf("download file: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, res.StatusCode)
	}
	if got := res.Header.Get("Content-Type"); got != "application/pdf" {
		t.Fatalf("expected content-type application/pdf, got %q", got)
	}

	gotData, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read download body: %v", err)
	}
	if !bytes.Equal(gotData, fileData) {
		t.Fatalf("downloaded file data mismatch")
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

func TestBasicAuthProtection(t *testing.T) {
	srv := NewServer(0)
	srv.SetPassword("secret123")
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	res, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("get index without auth: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected %d, got %d", http.StatusUnauthorized, res.StatusCode)
	}
	if got := res.Header.Get("WWW-Authenticate"); !strings.Contains(got, "Basic") {
		t.Fatalf("expected WWW-Authenticate Basic header, got %q", got)
	}

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/entries", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.SetBasicAuth("any-user", "secret123")

	res2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get entries with auth: %v", err)
	}
	defer res2.Body.Close()

	if res2.StatusCode != http.StatusOK {
		t.Fatalf("expected %d, got %d", http.StatusOK, res2.StatusCode)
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
