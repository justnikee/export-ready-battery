package services

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func TestExportCertificateUsesOwnedPrivateStorage(t *testing.T) {
	tenantID := uuid.New()
	key := tenantID.String() + "/ais.pdf"
	const body = "%PDF-1.7 test certificate"
	var checks, downloads atomic.Int32
	var publicBucket atomic.Bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Error("unexpected storage request credentials or method")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/storage/v1/bucket/compliance-docs":
			checks.Add(1)
			if publicBucket.Load() {
				_, _ = io.WriteString(w, `{"public":true}`)
				return
			}
			_, _ = io.WriteString(w, `{"public":false}`)
		case "/storage/v1/object/authenticated/compliance-docs/" + key:
			downloads.Add(1)
			_, _ = io.WriteString(w, body)
		default:
			t.Errorf("unexpected storage request %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	storage := &StorageService{supabaseURL: server.URL, serviceRoleKey: "fixture-token", client: server.Client()}
	service := &ExportJobService{storageService: storage, logger: logger}

	for _, ref := range []string{uuid.New().String() + "/ais.pdf", tenantID.String() + "//ais.pdf", "https://example.test/file.pdf"} {
		if data, ok := service.fetchCertificateFile(t.Context(), tenantID, ref); ok || len(data) != 0 {
			t.Errorf("unexpected certificate from invalid reference %q", ref)
		}
	}
	if checks.Load() != 0 || downloads.Load() != 0 {
		t.Fatal("invalid references should be rejected before contacting storage")
	}

	data, ok := service.fetchCertificateFile(t.Context(), tenantID, storage.PublicURL("compliance-docs", key))
	if !ok || string(data) != body {
		t.Fatalf("owned reference returned %q, ok=%v", data, ok)
	}
	if _, err := storage.DownloadPrivateFileFromBucket(t.Context(), "compliance-docs", key, int64(len(body)-1)); err == nil {
		t.Fatal("oversized response was accepted")
	}
	publicBucket.Store(true)
	if data, ok := service.fetchCertificateFile(t.Context(), tenantID, key); ok || len(data) != 0 {
		t.Fatal("certificate from a public bucket was accepted")
	}
	if checks.Load() != 3 || downloads.Load() != 2 {
		t.Fatal("public bucket verification must stop the object download")
	}
}
