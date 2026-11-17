package transcode

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// relayTrace writes relay diagnostics to a file. The plugin host does not
// forward plugin stderr, so a file is the only way to observe the relay from
// outside the process. Set SILO_RELAY_TRACE to a path to enable it.
var (
	traceOnce sync.Once
	traceFile *os.File
)

func relayTrace(format string, args ...any) {
	traceOnce.Do(func() {
		path := strings.TrimSpace(os.Getenv("SILO_RELAY_TRACE"))
		if path == "" {
			// Default inside the plugin's own data dir, which is writable and
			// readable from the pod without host-side env configuration.
			path = "/var/lib/continuum/plugins/silo.ramindex.dispatcharr/relay-trace.log"
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		traceFile = f
	})
	if traceFile == nil {
		return
	}
	fmt.Fprintf(traceFile, "%s %s\n", time.Now().Format(time.RFC3339Nano), fmt.Sprintf(format, args...))
}

// redactURL keeps the scheme, host and path but drops the query and userinfo,
// which can carry provider credentials.
func redactURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return "<unparseable>"
	}
	parsed.User = nil
	if parsed.RawQuery != "" {
		parsed.RawQuery = "<redacted>"
	}
	return parsed.String()
}
