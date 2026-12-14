// Package managedupdate executes signed upgrades on Linux.
package managedupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sma/internal/reporting"
	"strings"
	"syscall"
	"time"
)

func rootFile(path string) error {
	s, e := os.Lstat(path)
	if e != nil {
		return e
	}
	stat, ok := s.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || !s.Mode().IsRegular() || s.Mode().Perm()&0077 != 0 {
		return errors.New("POLICY_NOT_ROOT_PRIVATE")
	}
	return nil
}
func Init(p Policy) error {
	if os.Geteuid() != 0 {
		return errors.New("ROOT_REQUIRED")
	}
	if e := ValidatePolicy(p); e != nil {
		return e
	}
	if _, e := os.Stat(PolicyPath); e == nil {
		return errors.New("POLICY_ALREADY_EXISTS")
	}
	c, e := reporting.ReadConfig("/opt/sma/config/center.json")
	if e != nil || c.CenterURL != p.CenterURL {
		return errors.New("CENTER_MISMATCH")
	}
	if e = os.MkdirAll(filepath.Dir(PolicyPath), 0700); e != nil {
		return e
	}
	data, _ := json.MarshalIndent(p, "", "  ")
	f, e := os.OpenFile(PolicyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	_, e = f.Write(data)
	return e
}

type Worker struct {
	policy    Policy
	key       string
	client    *http.Client
	state     State
	statePath string
}

func (w *Worker) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var data io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		data = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, w.policy.CenterURL+path, data)
	if e != nil {
		return nil, errors.New("REQUEST_FAILED")
	}
	req.Header.Set("Authorization", "Bearer "+w.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, e := w.client.Do(req)
	if e != nil {
		return nil, errors.New("CENTER_UNAVAILABLE")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, errors.New("CENTER_REJECTED_REQUEST")
	}
	return res, nil
}
func (w *Worker) save() error {
	b, _ := json.Marshal(w.state)
	if e := os.WriteFile(w.statePath+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(w.statePath+".tmp", w.statePath)
}
func (w *Worker) flush(ctx context.Context) error {
	for _, event := range w.state.Events {
		r, e := w.request(ctx, "POST", "/api/agent-managed/jobs/"+w.state.JobID+"/progress", event)
		if e != nil {
			return e
		}
		r.Body.Close()
	}
	return nil
}
func (w *Worker) emit(ctx context.Context, state string, progress int, line, code string) error {
	w.state.Events = append(w.state.Events, Progress{state, progress, len(w.state.Events) + 1, line, code})
	if e := w.save(); e != nil {
		return e
	}
	return w.flush(ctx)
}
func (w *Worker) health(ctx context.Context) (string, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", w.policy.HealthURL+"/version", nil)
	if e != nil {
		return "", e
	}
	r, e := w.client.Do(req)
	if e != nil {
		return "", e
	}
	defer r.Body.Close()
	var v struct {
		Version string `json:"version"`
	}
	if r.StatusCode != 200 || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&v) != nil || !semver.MatchString(v.Version) {
		return "", errors.New("HEALTH_FAILED")
	}
	return v.Version, nil
}
func command(ctx context.Context, name string, args ...string) (string, error) {
	out, e := exec.CommandContext(ctx, name, args...).Output()
	if e != nil {
		return "", errors.New("COMMAND_FAILED")
	}
	return strings.TrimSpace(string(out)), nil
}
func (w *Worker) execute(ctx context.Context, m Manifest) error {
	dir := filepath.Dir(w.statePath)
	pkg := filepath.Join(dir, "package.deb")
	if e := w.emit(ctx, "preparing", 5, "Worker accepted signed task", ""); e != nil {
		return e
	}
	current, e := w.health(ctx)
	if e != nil {
		return errors.New("CURRENT_HEALTH_FAILED")
	}
	if !Newer(m.Version, current) {
		return errors.New("VERSION_NOT_NEWER")
	}
	if e = w.emit(ctx, "downloading", 15, "Downloading package", ""); e != nil {
		return e
	}
	r, e := w.request(ctx, "GET", m.DownloadPath, nil)
	if e != nil {
		return e
	}
	f, e := os.OpenFile(pkg, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if e != nil {
		r.Body.Close()
		return errors.New("PACKAGE_WRITE_FAILED")
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(r.Body, m.Size+1))
	f.Close()
	r.Body.Close()
	if e != nil || n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return errors.New("PACKAGE_HASH_MISMATCH")
	}
	if e = w.emit(ctx, "verifying", 50, "SHA256 and length verified", ""); e != nil {
		return e
	}
	product, e := command(ctx, "/usr/bin/dpkg-deb", "-f", pkg, "Package")
	if e != nil || product != "server-monitor-agent" {
		return errors.New("PACKAGE_PRODUCT_MISMATCH")
	}
	v, e := command(ctx, "/usr/bin/dpkg-deb", "-f", pkg, "Version")
	if e != nil || v != m.Version && v != m.Version+"-1" {
		return errors.New("PACKAGE_VERSION_MISMATCH")
	}
	arch, e := command(ctx, "/usr/bin/dpkg-deb", "-f", pkg, "Architecture")
	if e != nil || arch != m.Architecture {
		return errors.New("PACKAGE_ARCH_MISMATCH")
	}
	if _, e = command(ctx, "/usr/bin/cp", "-a", "--", "/opt/sma/config", filepath.Join(dir, "config-backup")); e != nil {
		return errors.New("CONFIG_BACKUP_FAILED")
	}
	if e = w.emit(ctx, "installing", 65, "Installing verified SMA Debian package", ""); e != nil {
		return e
	}
	w.state.Installed = true
	if e = w.save(); e != nil {
		return e
	}
	_, installErr := command(ctx, "/usr/bin/dpkg", "--force-confold", "-i", pkg)
	// Always restore the original connection, identity and auth configuration, including ownership.
	if _, e = command(ctx, "/usr/bin/cp", "-a", "--", filepath.Join(dir, "config-backup")+"/.", "/opt/sma/config/"); e != nil {
		return errors.New("CONFIG_RESTORE_FAILED")
	}
	if _, e = command(ctx, "/usr/bin/systemctl", "restart", "sma.service"); e != nil {
		return errors.New("SERVICE_RESTART_FAILED")
	}
	if installErr != nil {
		return errors.New("PACKAGE_INSTALL_FAILED")
	}
	if e = w.emit(ctx, "restoring", 90, "Original configuration restored; checking running version", ""); e != nil {
		return e
	}
	return w.finish(ctx, m)
}
func (w *Worker) finish(ctx context.Context, m Manifest) error {
	for i := 0; i < 20; i++ {
		v, e := w.health(ctx)
		if e == nil && strings.TrimPrefix(v, "v") == m.Version {
			w.state.Complete = true
			return w.emit(ctx, "succeeded", 100, "SMA service healthy at target version", "")
		}
		select {
		case <-ctx.Done():
			return errors.New("HEALTH_TIMEOUT")
		case <-time.After(time.Second):
		}
	}
	return errors.New("TARGET_HEALTH_FAILED")
}
func Run(ctx context.Context) error {
	status, err := command(ctx, "/usr/bin/dpkg-query", "-W", "-f=${db:Status-Status}", "server-monitor-agent")
	if err != nil || status != "installed" {
		return errors.New("DEBIAN_PACKAGE_REQUIRED")
	}
	if os.Geteuid() != 0 {
		return errors.New("ROOT_REQUIRED")
	}
	if e := rootFile(PolicyPath); e != nil {
		return errors.New("POLICY_UNAVAILABLE")
	}
	b, e := os.ReadFile(PolicyPath)
	if e != nil {
		return e
	}
	var p Policy
	if json.Unmarshal(b, &p) != nil || ValidatePolicy(p) != nil {
		return errors.New("INVALID_POLICY")
	}
	c, e := reporting.ReadConfig("/opt/sma/config/center.json")
	if e != nil || c.CenterURL != p.CenterURL {
		return errors.New("CENTER_MISMATCH")
	}
	if e = os.MkdirAll(StateDir, 0700); e != nil {
		return e
	}
	os.Chmod(StateDir, 0700)
	lock, e := os.OpenFile(filepath.Join(StateDir, "worker.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return nil
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	w := Worker{policy: p, key: c.EnrollmentToken, client: &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
	// Retry persisted terminal results even when the center has already closed the task.
	entries, _ := os.ReadDir(StateDir)
	for _, entry := range entries {
		if !entry.IsDir() || !uuid.MatchString(entry.Name()) {
			continue
		}
		path := filepath.Join(StateDir, entry.Name(), "state.json")
		b, e := os.ReadFile(path)
		if e == nil && json.Unmarshal(b, &w.state) == nil && w.state.Complete {
			w.statePath = path
			if w.flush(ctx) != nil {
				return errors.New("RESULT_RETRY_PENDING")
			}
		}
	}
	current, e := w.health(ctx)
	if e != nil {
		return errors.New("CURRENT_HEALTH_FAILED")
	}
	r, e := w.request(ctx, "POST", "/api/agent-managed/poll", map[string]string{"nodeId": p.NodeID, "installedVersion": current, "architecture": runtime.GOARCH, "packageKind": "deb", "workerVersion": "1"})
	if e != nil {
		return e
	}
	var poll struct {
		Job *Envelope `json:"job"`
	}
	e = json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&poll)
	r.Body.Close()
	if e != nil {
		return errors.New("INVALID_POLL_RESPONSE")
	}
	if poll.Job == nil {
		return nil
	}
	m, e := Verify(p, *poll.Job, time.Now())
	if e != nil {
		return e
	}
	dir := filepath.Join(StateDir, m.JobID)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	w.statePath = filepath.Join(dir, "state.json")
	w.state = State{JobID: m.JobID}
	if b, e = os.ReadFile(w.statePath); e == nil {
		if json.Unmarshal(b, &w.state) != nil || w.state.JobID != m.JobID {
			return errors.New("INVALID_LOCAL_STATE")
		}
	}
	if w.state.Complete {
		return w.flush(ctx)
	}
	if w.state.Installed { // A restart after dpkg began must never run dpkg again blindly.
		if e = w.flush(ctx); e != nil {
			return e
		}
		if _, e = os.Stat(filepath.Join(dir, "config-backup")); e == nil {
			command(ctx, "/usr/bin/cp", "-a", "--", filepath.Join(dir, "config-backup")+"/.", "/opt/sma/config/")
			command(ctx, "/usr/bin/systemctl", "restart", "sma.service")
		}
		e = w.finish(ctx, m)
	} else if len(w.state.Events) > 0 {
		e = errors.New("INTERRUPTED_BEFORE_INSTALL")
	} else {
		e = w.execute(ctx, m)
	}
	if e != nil && w.state.Complete {
		return e
	}
	if e != nil {
		progress := 0
		if len(w.state.Events) > 0 {
			progress = w.state.Events[len(w.state.Events)-1].Progress
		}
		code := e.Error()
		if !regexp.MustCompile(`^[A-Z0-9_]{1,60}$`).MatchString(code) {
			code = "UPDATE_FAILED"
		}
		w.state.Complete = true
		_ = w.emit(ctx, "failed", progress, "Update stopped; inspect node locally", code)
		return fmt.Errorf("%s", code)
	}
	return nil
}
