package managedupdate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"time"
)

// CopyPackage bounds the response and checks the signed byte length and digest.
func CopyPackage(dst io.Writer, src io.Reader, size int64, digest string) error {
	if size < 8 || size > 64*1024*1024 {
		return errors.New("PACKAGE_SIZE_INVALID")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, size+1))
	if err != nil || n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return errors.New("PACKAGE_HASH_MISMATCH")
	}
	return nil
}

const PolicyPath = "/etc/sma/update-policy.json"
const StateDir = "/var/lib/sma-updates"

type Policy struct {
	CenterURL string `json:"centerUrl"`
	PublicKey string `json:"publicKey"`
	NodeID    string `json:"nodeId"`
	HealthURL string `json:"healthUrl"`
}
type Manifest struct {
	SchemaVersion int    `json:"schemaVersion"`
	JobID         string `json:"jobId"`
	NodeID        string `json:"nodeId"`
	Version       string `json:"version"`
	Architecture  string `json:"architecture"`
	PackageKind   string `json:"packageKind"`
	Name          string `json:"name"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	IssuedAt      int64  `json:"issuedAt"`
	ExpiresAt     int64  `json:"expiresAt"`
	DownloadPath  string `json:"downloadPath"`
}
type Envelope struct {
	Manifest  string `json:"manifest"`
	Signature string `json:"signature"`
}
type Progress struct {
	State       string `json:"state"`
	Progress    int    `json:"progress"`
	Sequence    int    `json:"sequence"`
	Line        string `json:"line"`
	FailureCode string `json:"failureCode,omitempty"`
}
type State struct {
	JobID     string     `json:"jobId"`
	Events    []Progress `json:"events"`
	Installed bool       `json:"installed"`
	Complete  bool       `json:"complete"`
}

var uuid = regexp.MustCompile(`^[a-f0-9-]{36}$`)
var semver = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([a-zA-Z0-9.]+))?$`)

func ValidatePolicy(p Policy) error {
	u, e := url.Parse(p.CenterURL)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || !uuid.MatchString(p.NodeID) {
		return errors.New("INVALID_POLICY")
	}
	key, e := base64.StdEncoding.DecodeString(p.PublicKey)
	if e != nil || len(key) != 32 {
		return errors.New("INVALID_PUBLIC_KEY")
	}
	h, e := url.Parse(p.HealthURL)
	if e != nil || h.Scheme != "http" || h.User != nil || h.RawQuery != "" || h.Fragment != "" || h.Path != "" || (h.Hostname() != "127.0.0.1" && h.Hostname() != "::1") {
		return errors.New("INVALID_HEALTH_URL")
	}
	return nil
}
func Newer(a, b string) bool {
	x, y := semver.FindStringSubmatch(a), semver.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		a, _ := strconv.Atoi(x[i])
		b, _ := strconv.Atoi(y[i])
		if a != b {
			return a > b
		}
	}
	if x[4] == "" && y[4] != "" {
		return true
	}
	return x[4] != "" && y[4] != "" && x[4] > y[4]
}
func Verify(p Policy, e Envelope, now time.Time) (Manifest, error) {
	var m Manifest
	key, err := base64.StdEncoding.DecodeString(p.PublicKey)
	if err != nil || len(key) != 32 {
		return m, errors.New("INVALID_PUBLIC_KEY")
	}
	data, err := base64.RawURLEncoding.DecodeString(e.Manifest)
	if err != nil || len(data) > 4096 {
		return m, errors.New("INVALID_MANIFEST")
	}
	sig, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil || !ed25519.Verify(key, data, sig) {
		return m, errors.New("INVALID_SIGNATURE")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil || m.SchemaVersion != 1 || !uuid.MatchString(m.JobID) || m.NodeID != p.NodeID || m.Architecture != runtime.GOARCH || m.PackageKind != "deb" || !semver.MatchString(m.Version) || m.Size < 8 || m.Size > 64*1024*1024 || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(m.SHA256) || m.ExpiresAt < now.UnixMilli() || m.IssuedAt > now.Add(30*time.Second).UnixMilli() || m.ExpiresAt-m.IssuedAt > 86400000 || m.DownloadPath != "/api/agent-managed/jobs/"+m.JobID+"/package" || m.Name != "server-monitor-agent_"+m.Version+"_linux_"+runtime.GOARCH+".deb" {
		return m, errors.New("INVALID_MANIFEST")
	}
	return m, nil
}
