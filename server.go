package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"
)

type Server struct {
	store           *Store
	hub             *Hub
	upgrader        websocket.Upgrader
	maxRequestBytes int64
}

func NewServer(maxRequestBytes int64) *Server {
	return &Server{
		store: NewStore(),
		hub:   NewHub(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(_ *http.Request) bool {
				return true
			},
		},
		maxRequestBytes: maxRequestBytes,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/assets/app.js", s.handleAppJS)
	mux.HandleFunc("/assets/styles.css", s.handleStylesCSS)
	mux.HandleFunc("/api/entries", s.handleEntries)
	mux.HandleFunc("/ws", s.handleWS)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexHTML)
}

func (s *Server) handleAppJS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	_, _ = w.Write(appJS)
}

func (s *Server) handleStylesCSS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(stylesCSS)
}

func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleListEntries(w, r)
	case http.MethodPost:
		s.handleCreateEntry(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleListEntries(w http.ResponseWriter, _ *http.Request) {
	entries := entriesToDTO(s.store.Entries())
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) handleCreateEntry(w http.ResponseWriter, r *http.Request) {
	reader := io.Reader(r.Body)
	if s.maxRequestBytes > 0 {
		reader = http.MaxBytesReader(w, r.Body, s.maxRequestBytes)
	}

	dec := json.NewDecoder(reader)
	dec.DisallowUnknownFields()
	var req CreateEntryRequest
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}

	text := req.Text
	imageMIME, imageData, err := parseImagePayload(req.Image)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if text == "" && len(imageData) == 0 {
		http.Error(w, "entry must include text or image", http.StatusBadRequest)
		return
	}

	entry := s.store.Create(text, imageMIME, imageData)
	dto := entryToDTO(entry)
	writeJSON(w, http.StatusCreated, dto)

	s.hub.Broadcast(WSMessage{Type: "entry_created", Entry: &dto})
}

func parseImagePayload(payload *ImagePayload) (string, []byte, error) {
	if payload == nil {
		return "", nil, nil
	}
	if payload.MIME == "" {
		return "", nil, errors.New("image mime is required")
	}
	if !strings.HasPrefix(strings.ToLower(payload.MIME), "image/") {
		return "", nil, errors.New("unsupported image mime type")
	}
	if payload.DataBase64 == "" {
		return "", nil, errors.New("image data is required")
	}

	data := payload.DataBase64
	if idx := strings.Index(data, ","); idx != -1 {
		data = data[idx+1:]
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", nil, errors.New("invalid base64 image data")
	}
	return payload.MIME, decoded, nil
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := s.hub.Add(conn)
	entries := entriesToDTO(s.store.Entries())
	if err := client.writeJSON(WSMessage{Type: "snapshot", Entries: entries}); err != nil {
		s.hub.Remove(client)
		return
	}

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
	s.hub.Remove(client)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		http.Error(w, fmt.Sprintf("failed to encode response: %v", err), http.StatusInternalServerError)
	}
}
