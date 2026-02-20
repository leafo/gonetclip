package main

import "time"

// Entry is the in-memory representation of a shared clipboard item.
type Entry struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Text      string    `json:"text,omitempty"`
	ImageMIME string    `json:"image_mime,omitempty"`
	ImageData []byte    `json:"-"`
}

// EntryDTO is the API representation for entries.
type EntryDTO struct {
	ID          string    `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	Text        string    `json:"text,omitempty"`
	ImageMIME   string    `json:"image_mime,omitempty"`
	ImageBase64 string    `json:"image_base64,omitempty"`
}

type ImagePayload struct {
	MIME       string `json:"mime"`
	DataBase64 string `json:"data_base64"`
}

type CreateEntryRequest struct {
	Text  string        `json:"text,omitempty"`
	Image *ImagePayload `json:"image,omitempty"`
}

type WSMessage struct {
	Type    string     `json:"type"`
	Entry   *EntryDTO  `json:"entry,omitempty"`
	Entries []EntryDTO `json:"entries,omitempty"`
}
