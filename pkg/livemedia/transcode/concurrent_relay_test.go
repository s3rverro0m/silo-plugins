package transcode

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestRelayAllowsConcurrentInputFetches reproduces the hang seen when Silo
// opens the relay input URL more than once (player re-init, probe, retry).
// Today the second fetch gets 409 "stream is already active" and the player
// spins forever, because relay sessions never transition to a failed state.
func TestRelayAllowsConcurrentInputFetches(t *testing.T) {
	var fetches atomic.Int32
	release := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		w.Header().Set("Content-Type", "video/mp2t")
		w.Write([]byte("video-bytes"))
		w.(http.Flusher).Flush()
		<-release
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

	// First reader holds the input open, mimicking a live player.
	first, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Body.Close()
	if _, err = io.ReadFull(first.Body, make([]byte, 11)); err != nil {
		t.Fatal(err)
	}

	// A second fetch of the same input must be served, not rejected.
	second, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	if second.StatusCode != 200 {
		body, _ := io.ReadAll(second.Body)
		t.Fatalf("concurrent input fetch rejected: %d %s", second.StatusCode, body)
	}
	if _, err = io.ReadFull(second.Body, make([]byte, 11)); err != nil {
		t.Fatal(err)
	}

	close(release)
	select {
	case <-time.After(time.Second):
		t.Fatal("readers did not finish")
	default:
	}
}
