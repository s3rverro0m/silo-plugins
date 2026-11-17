package transcode

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRelaySurvivesClientReconnect reproduces the player spinning forever:
// a viewer that disconnects mid-stream (abort, retry, probe) must not tear
// down the session, because the player reconnects and polls status.
func TestRelaySurvivesClientReconnect(t *testing.T) {
	release := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp2t")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		for i := 0; i < 200; i++ {
			if _, err := w.Write([]byte("0123456789")); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-release:
				return
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}))
	defer source.Close()

	manager := New(Config{Root: t.TempDir(), MaxSessions: 8})
	defer manager.Close()

	session, err := manager.StartRelay("viewer", "channel", source.URL, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	target, err := manager.RelayURL(session.ID, "viewer", "input")
	if err != nil {
		t.Fatal(err)
	}

	// First connection: read a little, then abort like a player re-initialising.
	first, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(first.Body, make([]byte, 20)); err != nil {
		t.Fatal(err)
	}
	first.Body.Close()

	// Give the handler time to unwind.
	time.Sleep(150 * time.Millisecond)

	// The session must still exist for the reconnect and for status polling.
	if _, err = manager.Status(session.ID, "viewer"); err != nil {
		t.Fatalf("session died after client disconnect: %v", err)
	}

	second, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	if second.StatusCode != 200 {
		t.Fatalf("reconnect rejected: %d", second.StatusCode)
	}
	if _, err = io.ReadFull(second.Body, make([]byte, 20)); err != nil {
		t.Fatalf("reconnect delivered no bytes: %v", err)
	}

	close(release)
}
