package main

import "time"

// Entry is the in-memory representation of a shared clipboard item.
type Entry struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Text      string    `json:"text,omitempty"`
	FileName  string    `json:"file_name,omitempty"`
	FileMIME  string    `json:"file_mime,omitempty"`
	FileData  []byte    `json:"-"`
}

// EntryDTO is the API representation for entries.
type EntryDTO struct {
	ID              string    `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	Text            string    `json:"text,omitempty"`
	ImageMIME       string    `json:"image_mime,omitempty"`
	ImageBase64     string    `json:"image_base64,omitempty"`
	FileName        string    `json:"file_name,omitempty"`
	FileMIME        string    `json:"file_mime,omitempty"`
	FileSize        int       `json:"file_size,omitempty"`
	FileDownloadURL string    `json:"file_download_url,omitempty"`
}

type FilePayload struct {
	Name       string `json:"name,omitempty"`
	MIME       string `json:"mime"`
	DataBase64 string `json:"data_base64"`
}

type CreateEntryRequest struct {
	Text string       `json:"text,omitempty"`
	File *FilePayload `json:"file,omitempty"`
}

type WSMessage struct {
	Type    string     `json:"type"`
	Entry   *EntryDTO  `json:"entry,omitempty"`
	Entries []EntryDTO `json:"entries,omitempty"`
}
