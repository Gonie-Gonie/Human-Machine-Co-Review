package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPreviewResolvesOnlyCurrentDocument(t *testing.T) {
	var preview pdfPreview
	old := preview.replace([]byte("first"))
	current := preview.replace([]byte("second"))
	if old == current {
		t.Fatal("a new document must receive a new URL")
	}
	for _, path := range []string{old, "/paper-preview/unknown/document.pdf", "/src/go.mod"} {
		w := httptest.NewRecorder()
		preview.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("unexpected status for %s: %d", path, w.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, current, nil)
	req.Header.Set("Range", "bytes=1-3")
	w := httptest.NewRecorder()
	preview.ServeHTTP(w, req)
	if w.Code != http.StatusPartialContent || w.Body.String() != "eco" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected range response: %d %q", w.Code, w.Body.String())
	}
	preview.replace(nil)
	w = httptest.NewRecorder()
	preview.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatal("opening a non-PDF document must retire the PDF URL")
	}
}
