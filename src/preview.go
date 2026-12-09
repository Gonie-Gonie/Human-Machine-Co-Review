package main

import (
	"bytes"
	"crypto/rand"
	"net/http"
	"sync"
	"time"
)

// pdfPreview serves only the currently selected in-memory file. Requests never
// resolve filesystem paths. Replacing the document retires its previous URL.
type pdfPreview struct {
	mu   sync.RWMutex
	path string
	data []byte
}

func (p *pdfPreview) replace(data []byte) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.path, p.data = "", data
	if len(data) != 0 {
		p.path = "/paper-preview/" + rand.Text() + "/document.pdf"
	}
	return p.path
}

func (p *pdfPreview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.RLock()
	path, data := p.path, p.data
	p.mu.RUnlock()
	w.Header().Set("Cache-Control", "no-store")
	if path == "" || r.URL.Path != path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Type", "application/pdf")
	http.ServeContent(w, r, "document.pdf", time.Time{}, bytes.NewReader(data))
}
