package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestWebSocketReceivesNewEntries(t *testing.T) {
	srv := NewServer(0)
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer conn.Close()

	snapshot := readWSMessage(t, conn)
	if snapshot.Type != "snapshot" {
		t.Fatalf("expected snapshot message, got %q", snapshot.Type)
	}

	payload, err := json.Marshal(CreateEntryRequest{Text: "hello ws"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	res, err := http.Post(ts.URL+"/api/entries", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post entry: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, res.StatusCode)
	}

	msg := readWSMessage(t, conn)
	if msg.Type != "entry_created" {
		t.Fatalf("expected entry_created message, got %q", msg.Type)
	}
	if msg.Entry == nil || msg.Entry.Text != "hello ws" {
		t.Fatalf("unexpected entry payload: %#v", msg.Entry)
	}
}

func readWSMessage(t *testing.T, conn *websocket.Conn) WSMessage {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read websocket message: %v", err)
	}

	var msg WSMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatalf("decode websocket message: %v", err)
	}
	return msg
}
