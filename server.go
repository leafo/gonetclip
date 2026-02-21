package main

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"
)

type Server struct {
	store           *Store
	hub             *Hub
	upgrader        websocket.Upgrader
	maxRequestBytes int64
	password        string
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

func (s *Server) SetPassword(password string) {
	s.password = password
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/favicon.svg", s.handleFaviconSVG)
	mux.HandleFunc("/assets/app.js", s.handleAppJS)
	mux.HandleFunc("/assets/styles.css", s.handleStylesCSS)
	mux.HandleFunc("/api/entries", s.handleEntries)
	mux.HandleFunc("/api/files/", s.handleFileDownload)
	mux.HandleFunc("/ws", s.handleWS)

	var handler http.Handler = mux
	if s.password != "" {
		handler = s.basicAuthMiddleware(handler)
	}
	return handler
}

func (s *Server) basicAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.password == "" {
			next.ServeHTTP(w, r)
			return
		}

		_, password, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(password), []byte(s.password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="gonetclip", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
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

func (s *Server) handleFaviconSVG(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = w.Write(faviconSVG)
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
	fileName, fileMIME, fileData, err := parseFilePayload(req.File)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if text == "" && len(fileData) == 0 {
		http.Error(w, "entry must include text or file", http.StatusBadRequest)
		return
	}

	entry := s.store.Create(text, fileName, fileMIME, fileData)
	dto := entryToDTO(entry)
	writeJSON(w, http.StatusCreated, dto)

	s.hub.Broadcast(WSMessage{Type: "entry_created", Entry: &dto})
}

func parseFilePayload(payload *FilePayload) (string, string, []byte, error) {
	if payload == nil {
		return "", "", nil, nil
	}
	if payload.DataBase64 == "" {
		return "", "", nil, errors.New("file data is required")
	}

	data := payload.DataBase64
	if idx := strings.Index(data, ","); idx != -1 {
		data = data[idx+1:]
	}
	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return "", "", nil, errors.New("invalid base64 file data")
	}

	fileMIME := strings.TrimSpace(payload.MIME)
	if fileMIME == "" {
		fileMIME = "application/octet-stream"
	}
	fileName := sanitizeFileName(payload.Name)
	if fileName == "" {
		fileName = defaultFileName(fileMIME)
	}

	return fileName, fileMIME, decoded, nil
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/api/files/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}

	entry, ok := s.store.EntryByID(id)
	if !ok || len(entry.FileData) == 0 {
		http.NotFound(w, r)
		return
	}

	fileMIME := entry.FileMIME
	if fileMIME == "" {
		fileMIME = "application/octet-stream"
	}
	fileName := sanitizeFileName(entry.FileName)
	if fileName == "" {
		fileName = defaultFileName(fileMIME)
	}

	w.Header().Set("Content-Type", fileMIME)
	w.Header().Set("Content-Length", strconv.Itoa(len(entry.FileData)))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fileName))
	_, _ = w.Write(entry.FileData)
}

func sanitizeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "." || name == "/" {
		return ""
	}
	return name
}

func defaultFileName(fileMIME string) string {
	exts, err := mime.ExtensionsByType(fileMIME)
	if err == nil && len(exts) > 0 {
		return "clipboard" + exts[0]
	}
	return "clipboard.bin"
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
