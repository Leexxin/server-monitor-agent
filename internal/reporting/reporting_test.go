package reporting

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sma/internal/model"
	"sma/internal/securefile"
	"strings"
	"testing"
	"time"
)

func TestSendSnapshotAndRedirect(t *testing.T) {
	key := strings.Repeat("a", 43)
	calls := 0
	center := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/agent-reports" || r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("wrong endpoint or authorization")
		}
		var s model.Snapshot
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			t.Error(err)
		}
		if s.AgentVersion != "v0.3.0-dev" || s.Host.Hostname != "push-node" {
			t.Error("missing version or identity")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"state":"pending","nextReportSeconds":30}`)
	}))
	defer center.Close()
	reporter := New("v0.3.0-dev")
	delay, err := reporter.Send(context.Background(), Config{CenterURL: center.URL, EnrollmentToken: key}, model.Snapshot{Host: model.Host{Hostname: "push-node"}})
	if err != nil || delay != 30*time.Second || calls != 1 {
		t.Fatalf("send failed %v %v", delay, err)
	}
	targetCalls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls++ }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	_, err = reporter.Send(context.Background(), Config{CenterURL: redirect.URL, EnrollmentToken: key}, model.Snapshot{})
	if err == nil || targetCalls != 0 {
		t.Fatal("redirect leaked report credential")
	}
}
func TestProtectedConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "center.json")
	c := Config{CenterURL: "http://127.0.0.1:8080", EnrollmentToken: strings.Repeat("b", 43)}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err := securefile.Protect(path, false); err != nil {
		t.Fatal(err)
	}
	got, err := ReadConfig(path)
	if err != nil || got != c {
		t.Fatalf("valid config %v", err)
	}
	for _, u := range []string{"http://user:secret@host", "http://host/path", "file:///tmp/test", "http://host?secret=a", "http://host#x"} {
		c.CenterURL = u
		b, _ = json.Marshal(c)
		os.WriteFile(path, b, 0600)
		if _, err := ReadConfig(path); err == nil {
			t.Fatalf("accepted %s", u)
		}
	}
}
func TestStoppedContextDoesNotReport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	New("dev").Run(ctx, "missing", nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}
