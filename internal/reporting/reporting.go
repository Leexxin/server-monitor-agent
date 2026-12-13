// Package reporting sends bounded, current host snapshots to an explicitly configured center.
package reporting

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"sma/internal/model"
	"sma/internal/securefile"
)

const DefaultCenterURL = "http://192.168.33.124:8080"

type Config struct {
	AutoEnroll      bool   `json:"autoEnroll,omitempty"`
	CenterURL       string `json:"centerUrl"`
	EnrollmentToken string `json:"enrollmentToken"`
	AgentURL        string `json:"agentUrl,omitempty"`
}

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func ReadConfig(path string) (Config, error) {
	var c Config
	if err := securefile.Check(path); err != nil {
		return c, err
	}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 8193))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil {
		return c, errors.New("invalid center configuration")
	}
	if d.Decode(new(any)) != io.EOF {
		return c, errors.New("invalid trailing center configuration")
	}
	u, err := url.Parse(c.CenterURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || !keyPattern.MatchString(c.EnrollmentToken) {
		return c, errors.New("invalid center URL or report key")
	}
	c.CenterURL = strings.TrimSuffix(c.CenterURL, "/")
	return c, nil
}

type Source interface {
	Get(context.Context) (model.Snapshot, error)
}
type Reporter struct {
	Client  *http.Client
	Version string
}

func New(version string) *Reporter {
	return &Reporter{Client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}, Version: version}
}
func (r *Reporter) Send(ctx context.Context, c Config, s model.Snapshot) (time.Duration, error) {
	s.AgentVersion = r.Version
	body, err := json.Marshal(s)
	if err != nil || len(body) > 1_000_000 {
		return 0, errors.New("snapshot encoding failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.CenterURL+reportPath(c), bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("invalid report endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.EnrollmentToken)
	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, errors.New("center unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, errors.New("center rejected report")
	}
	var result struct {
		State string `json:"state"`
		Next  int    `json:"nextReportSeconds"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result); err != nil {
		return 0, errors.New("invalid report response")
	}
	if result.State != "pending" && result.State != "accepted" && result.State != "ignored" {
		return 0, errors.New("invalid report state")
	}
	if result.Next < 30 || result.Next > 300 {
		result.Next = 30
	}
	return time.Duration(result.Next) * time.Second, nil
}

// Missing configuration disables reporting. Configuration is reread for rotation/revocation.
// No disk queue: offline periods are gaps, never replayed as current/healthy data.
func (r *Reporter) Run(ctx context.Context, path string, source Source, logger *slog.Logger) {
	backoff := 5 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		delay := 30 * time.Second
		c, err := ReadConfig(path)
		if errors.Is(err, os.ErrNotExist) {
			delay = 30 * time.Second
		} else {
			if err == nil {
				sample, e := source.Get(ctx)
				err = e
				if err == nil {
					delay, err = r.Send(ctx, c, sample)
				}
			}
			if err != nil {
				logger.Warn("center report deferred")
				delay = backoff
				backoff *= 2
				if backoff > 60*time.Second {
					backoff = 60 * time.Second
				}
			} else {
				backoff = 5 * time.Second
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func reportPath(c Config) string {
	if c.AutoEnroll {
		return "/api/agent-discovery"
	}
	return "/api/agent-reports"
}

// Initialize is called during installation, before the service starts. Never replaces
// an existing identity; upgrades and reinstallations retain their approval and key.
func Initialize(path, centerURL string) error {
	if _, err := os.Stat(path); err == nil {
		_, err = ReadConfig(path)
		return err
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if centerURL == "off" {
		return nil
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	c := Config{CenterURL: centerURL, EnrollmentToken: base64.RawURLEncoding.EncodeToString(key[:]), AutoEnroll: true}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Windows installation creates this directory with SYSTEM/Administrators-only ACL.
	if err := securefile.Protect(path, false); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	if _, err = f.Write(append(data, '\n')); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if _, err = ReadConfig(path); err != nil {
		return err
	}
	ok = true
	return nil
}
