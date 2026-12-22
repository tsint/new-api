package sessionaudit

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func TestBuildAuditFilePathSanitizesSessionAndModel(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputDir = t.TempDir()

	input := WriteInput{
		SessionID: "../req/../../evil",
		UserID:    42,
		Username:  "../huang dc/../../evil",
		Model:     "../gpt:4o mini",
		Now:       time.UnixMilli(1782144000123),
	}

	path, err := BuildAuditFilePath(cfg, input)
	if err != nil {
		t.Fatalf("BuildAuditFilePath error: %v", err)
	}

	wantDir := filepath.Join(cfg.OutputDir, "huang_dc_.._.._evil")
	if filepath.Dir(path) != wantDir {
		t.Fatalf("dir = %q, want %q", filepath.Dir(path), wantDir)
	}
	if !strings.HasPrefix(filepath.Base(path), "1782144000123_req_.._.._evil_") {
		t.Fatalf("base = %q, want sanitized session prefix", filepath.Base(path))
	}
	if strings.Contains(path, ".."+string(os.PathSeparator)) {
		t.Fatalf("path contains traversal segment: %q", path)
	}
	if !strings.HasSuffix(path, "_gpt_4o_mini.jsonl") {
		t.Fatalf("base = %q, want sanitized model suffix", filepath.Base(path))
	}
}

func TestBuildAuditFilePathFallsBackToUserIDWhenUsernameMissing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputDir = t.TempDir()

	path, err := BuildAuditFilePath(cfg, WriteInput{
		SessionID: "req_abc",
		UserID:    42,
		Model:     "gpt-4o",
		Now:       time.UnixMilli(1782144000123),
	})
	if err != nil {
		t.Fatalf("BuildAuditFilePath error: %v", err)
	}

	wantDir := filepath.Join(cfg.OutputDir, "user_42")
	if filepath.Dir(path) != wantDir {
		t.Fatalf("dir = %q, want fallback user id dir %q", filepath.Dir(path), wantDir)
	}
}

func TestWriteRequestAuditWritesFormattedRequestBodyOnly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.SampleRate = 1
	cfg.OutputDir = t.TempDir()
	cfg.CaptureRequestHeaders = true

	headers := http.Header{}
	headers.Set("Authorization", "Bearer secret")

	input := WriteInput{
		RequestID:   "req_abc",
		SessionID:   "req_abc",
		UserID:      42,
		Username:    "huangdc",
		TokenID:     7,
		TokenName:   "prod-key",
		Model:       "gpt-4o-mini",
		Path:        "/v1/chat/completions",
		RelayMode:   1,
		ChannelID:   12,
		Group:       "default",
		IsStream:    true,
		RequestBody: []byte(`{"model":"gpt-4o-mini","messages":[{"role":"user","content":"你好"}]}`),
		Headers:     headers,
		Now:         time.UnixMilli(1782144000123),
	}

	path, err := WriteRequestAudit(cfg, input)
	if err != nil {
		t.Fatalf("WriteRequestAudit error: %v", err)
	}
	if filepath.Base(filepath.Dir(path)) != "huangdc" {
		t.Fatalf("audit dir = %q, want username dir huangdc", filepath.Dir(path))
	}
	if !strings.HasSuffix(filepath.Base(path), ".jsonl") {
		t.Fatalf("file name = %q, want .jsonl suffix", filepath.Base(path))
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "\"request_body\"") || strings.Contains(content, "Bearer secret") {
		t.Fatalf("audit content should not wrap body in envelope or include headers:\n%s", content)
	}
	want := "{\n  \"model\": \"gpt-4o-mini\",\n  \"messages\": [\n    {\n      \"role\": \"user\",\n      \"content\": \"你好\"\n    }\n  ]\n}\n"
	if content != want {
		t.Fatalf("audit content =\n%s\nwant:\n%s", content, want)
	}
}

func TestWriteRequestAuditDoesNotTruncateLargeBody(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputDir = t.TempDir()
	cfg.MaxRequestBodyBytes = 12

	path, err := WriteRequestAudit(cfg, WriteInput{
		RequestID:   "req_full",
		UserID:      42,
		Username:    "huangdc",
		Model:       "gpt-4o-mini",
		RequestBody: []byte(`{"messages":[{"role":"user","content":"hello"}]}`),
		Now:         time.UnixMilli(1782144000123),
	})
	if err != nil {
		t.Fatalf("WriteRequestAudit error: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	var decoded map[string]any
	if err := common.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("audit content should be valid complete JSON, got %q: %v", string(data), err)
	}
}

func TestWriteRequestAuditOmitsBodyWhenDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.SampleRate = 1
	cfg.OutputDir = t.TempDir()
	cfg.CaptureRequestBody = false

	path, err := WriteRequestAudit(cfg, WriteInput{
		RequestID:   "req_no_body",
		SessionID:   "req_no_body",
		UserID:      1,
		Model:       "gpt-4o",
		RequestBody: []byte(`{"secret":"value"}`),
		Now:         time.UnixMilli(1782144000123),
	})
	if err != nil {
		t.Fatalf("WriteRequestAudit error: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	if string(data) != "{}\n" {
		t.Fatalf("audit content = %q, want empty object when capture disabled", string(data))
	}
}

func TestWriteRequestAuditGeneratesSessionIDWhenMissing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputDir = t.TempDir()

	path, err := WriteRequestAudit(cfg, WriteInput{
		UserID:      1,
		Model:       "gpt-4o",
		RequestBody: []byte(`{"model":"gpt-4o"}`),
		Now:         time.UnixMilli(1782144000123),
	})
	if err != nil {
		t.Fatalf("WriteRequestAudit error: %v", err)
	}

	sessionPart := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if !strings.Contains(sessionPart, "_sess_") {
		t.Fatalf("path %q should contain generated session id", path)
	}
}

func TestCleanupUserAuditLogsDeletesOnlyOldestFilesForSameUser(t *testing.T) {
	cfg := DefaultConfig()
	cfg.OutputDir = t.TempDir()
	cfg.MaxBytesPerUser = 30

	userDir := filepath.Join(cfg.OutputDir, "huangdc")
	otherUserDir := filepath.Join(cfg.OutputDir, "user_99")
	if err := os.MkdirAll(userDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(otherUserDir, 0755); err != nil {
		t.Fatal(err)
	}

	oldFile := writeSizedFile(t, filepath.Join(userDir, "100_old.jsonl"), 20)
	currentFile := writeSizedFile(t, filepath.Join(userDir, "200_current.jsonl"), 20)
	otherUserFile := writeSizedFile(t, filepath.Join(otherUserDir, "050_other.jsonl"), 20)

	oldTime := time.Now().Add(-2 * time.Hour)
	currentTime := time.Now()
	_ = os.Chtimes(oldFile, oldTime, oldTime)
	_ = os.Chtimes(currentFile, currentTime, currentTime)
	_ = os.Chtimes(otherUserFile, oldTime, oldTime)

	if err := CleanupUserAuditLogs(cfg, WriteInput{UserID: 42, Username: "huangdc"}, currentFile); err != nil {
		t.Fatalf("CleanupUserAuditLogs error: %v", err)
	}

	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("oldest same-user file should be deleted, stat err=%v", err)
	}
	if _, err := os.Stat(currentFile); err != nil {
		t.Fatalf("current file should remain: %v", err)
	}
	if _, err := os.Stat(otherUserFile); err != nil {
		t.Fatalf("other user file should not be deleted: %v", err)
	}
}

func writeSizedFile(t *testing.T, path string, size int) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}
