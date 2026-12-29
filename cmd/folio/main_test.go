package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadValidation(t *testing.T) {
	t.Setenv("FOLIO_TOKEN", "")
	t.Setenv("FOLIO_URL", "https://example.invalid")
	file := filepath.Join(t.TempDir(), "test.MD")
	if err := os.WriteFile(file, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ path, url, msg string }{
		{file, "https://example.invalid", "FOLIO_TOKEN"},
		{file, "http://example.invalid", "HTTPS"},
		{file + ".exe", "https://example.invalid", "HTML or Markdown"},
	} {
		t.Setenv("FOLIO_URL", tc.url)
		err := run([]string{"upload", tc.path}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Fatal(err)
		}
	}
}
