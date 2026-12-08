package parser

import (
	"encoding/json"
	"mime/multipart"
	"testing"
	"time"
)

func TestAnthropicFileParseRequest(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		op     FileOp
		id     string
		ok     bool
	}{
		{"upload", "POST", "v1/files", FileOpUpload, "", true},
		{"list", "GET", "v1/files", FileOpList, "", true},
		{"retrieve", "GET", "v1/files/abc", FileOpRetrieve, "abc", true},
		{"delete", "DELETE", "v1/files/abc", FileOpDelete, "abc", true},
		{"content", "GET", "v1/files/abc/content", FileOpDownload, "abc", true},
		{"url id", "GET", "v1/files/https://img.test/i/abc", FileOpRetrieve, "https://img.test/i/abc", true},
		{"url content", "GET", "v1/files/https://img.test/i/abc/content", FileOpDownload, "https://img.test/i/abc", true},
		{"trailing slash", "GET", "v1/files/abc/", FileOpRetrieve, "abc", true},
		{"other path", "GET", "v1/messages", 0, "", false},
		{"post id", "POST", "v1/files/abc", 0, "", false},
		{"delete content", "DELETE", "v1/files/abc/content", 0, "", false},
	}
	for _, c := range cases {
		op, id, ok := AnthropicFile.ParseFileRequest(c.method, c.path)
		if ok != c.ok || (c.ok && (op != c.op || id != c.id)) {
			t.Fatalf("%s: got (%v, %q, %v), want (%v, %q, %v)", c.name, op, id, ok, c.op, c.id, c.ok)
		}
	}
}

func TestAnthropicFileParseAPIKey(t *testing.T) {
	if got := AnthropicFile.ParseAPIKey(map[string][]string{"X-Api-Key": {"sk-x"}}); got != "sk-x" {
		t.Fatalf("x-api-key = %q", got)
	}
	if got := AnthropicFile.ParseAPIKey(map[string][]string{"Authorization": {"Bearer sk-b"}}); got != "sk-b" {
		t.Fatalf("bearer = %q", got)
	}
	// x-api-key 优先
	if got := AnthropicFile.ParseAPIKey(map[string][]string{
		"X-Api-Key":     {"sk-x"},
		"Authorization": {"Bearer sk-b"},
	}); got != "sk-x" {
		t.Fatalf("priority = %q, want sk-x", got)
	}
	if got := AnthropicFile.ParseAPIKey(nil); got != "" {
		t.Fatalf("empty = %q", got)
	}
}

func TestAnthropicFileParseUpload(t *testing.T) {
	fh := &multipart.FileHeader{Filename: "cat.png"}
	got, err := AnthropicFile.ParseUpload(&FileUpload{
		Files: map[string][]*multipart.FileHeader{"file": {fh}},
	})
	if err != nil || got != fh {
		t.Fatalf("ParseUpload = (%v, %v), want file header", got, err)
	}
	// Anthropic 只认 file 字段，不认 files
	if _, err := AnthropicFile.ParseUpload(&FileUpload{
		Files: map[string][]*multipart.FileHeader{"files": {fh}},
	}); err == nil {
		t.Fatal("ParseUpload should reject files field")
	}
	if _, err := AnthropicFile.ParseUpload(&FileUpload{}); err == nil {
		t.Fatal("ParseUpload should reject empty form")
	}
}

func TestAnthropicFileFormatFile(t *testing.T) {
	created := time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
	body, err := AnthropicFile.FormatFile(FileItem{
		ID:        "https://img.test/i/abc",
		Filename:  "cat.png",
		MimeType:  "image/png",
		SizeBytes: 123,
		CreatedAt: created,
	})
	if err != nil {
		t.Fatalf("format file: %v", err)
	}
	var got struct {
		ID           string `json:"id"`
		Type         string `json:"type"`
		Filename     string `json:"filename"`
		MimeType     string `json:"mime_type"`
		SizeBytes    int64  `json:"size_bytes"`
		CreatedAt    string `json:"created_at"`
		Downloadable bool   `json:"downloadable"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != "https://img.test/i/abc" || got.Type != "file" || got.Filename != "cat.png" ||
		got.MimeType != "image/png" || got.SizeBytes != 123 || !got.Downloadable ||
		got.CreatedAt != "2026-12-08T06:00:00Z" {
		t.Fatalf("unexpected object: %+v", got)
	}
}

func TestAnthropicFileFormatDeleted(t *testing.T) {
	body, err := AnthropicFile.FormatDeleted("https://img.test/i/abc")
	if err != nil {
		t.Fatalf("format deleted: %v", err)
	}
	var got struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Deleted bool   `json:"deleted"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != "https://img.test/i/abc" || got.Type != "file_deleted" || !got.Deleted {
		t.Fatalf("unexpected deleted: %+v", got)
	}
}

func TestAnthropicFileFormatError(t *testing.T) {
	body := AnthropicFile.FormatError(401, "missing api key")
	var got struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Type != "error" || got.Error.Type != "authentication_error" || got.Error.Message != "missing api key" {
		t.Fatalf("unexpected error body: %+v", got)
	}
	if AnthropicFile.FormatError(404, "") == nil {
		t.Fatalf("empty message should still produce a body")
	}
}
