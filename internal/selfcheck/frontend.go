package selfcheck

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"task134-irrigate/internal/webfs"
)

// assertFrontendServed verifies that the embedded frontend is reachable over
// HTTP and actually contains the page (covers the "frontend page served via
// HTTP" acceptance requirement without standing up a long-lived server).
func assertFrontendServed() error {
	handler := http.FileServer(http.FS(webfs.FS()))
	srv := httptest.NewServer(handler)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		return fmt.Errorf("fetch frontend: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("frontend status: want 200, got %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read frontend: %w", err)
	}
	if len(b) == 0 {
		return fmt.Errorf("frontend body empty")
	}
	if !strings.Contains(string(b), "灌区配水调度引擎") {
		return fmt.Errorf("frontend missing expected title")
	}
	return nil
}
