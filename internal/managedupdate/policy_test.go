package managedupdate

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"runtime"
	"testing"
	"time"
)

func TestSignedManifestBoundaries(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	id := "12345678-1234-1234-1234-123456789012"
	p := Policy{"http://center:8080", base64.StdEncoding.EncodeToString(pub), id, "http://127.0.0.1:9108"}
	m := Manifest{1, id, id, "0.2.12", runtime.GOARCH, "deb", "server-monitor-agent_0.2.12_linux_" + runtime.GOARCH + ".deb", 100, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", now.UnixMilli(), now.Add(time.Hour).UnixMilli(), "/api/agent-managed/jobs/" + id + "/package"}
	envelope := func(m Manifest) Envelope {
		b, _ := json.Marshal(m)
		return Envelope{base64.RawURLEncoding.EncodeToString(b), base64.StdEncoding.EncodeToString(ed25519.Sign(key, b))}
	}
	if _, e := Verify(p, envelope(m), now); e != nil {
		t.Fatal(e)
	}
	e := envelope(m)
	e.Manifest += "x"
	if _, err := Verify(p, e, now); err == nil {
		t.Fatal("tamper accepted")
	}
	for _, alter := range []func(*Manifest){func(m *Manifest) { m.NodeID = "other" }, func(m *Manifest) { m.Architecture = "other" }, func(m *Manifest) { m.ExpiresAt = now.Add(-time.Second).UnixMilli() }, func(m *Manifest) { m.DownloadPath = "http://evil/package" }, func(m *Manifest) { m.Size = 65 * 1024 * 1024 }, func(m *Manifest) { m.PackageKind = "exe" }} {
		bad := m
		alter(&bad)
		if _, err := Verify(p, envelope(bad), now); err == nil {
			t.Fatalf("invalid manifest accepted: %+v", bad)
		}
	}
}
func TestPolicyAndVersion(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	p := Policy{"http://center:8080", base64.StdEncoding.EncodeToString(pub), "12345678-1234-1234-1234-123456789012", "http://127.0.0.1:9108"}
	if ValidatePolicy(p) != nil {
		t.Fatal("valid policy rejected")
	}
	for _, health := range []string{"http://evil:9108", "http://127.0.0.1:9108/path", "http://user@127.0.0.1:9108"} {
		bad := p
		bad.HealthURL = health
		if ValidatePolicy(bad) == nil {
			t.Fatal("unsafe health URL")
		}
	}
	for _, pair := range [][2]string{{"0.2.12", "v0.2.11"}, {"0.3.0", "0.2.99"}, {"0.2.12", "0.2.12-rc.1"}} {
		if !Newer(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
	if Newer("0.2.11", "v0.2.11") || Newer("0.2.10", "0.2.11") {
		t.Fatal("downgrade accepted")
	}
}

func TestPackageDigestAndLength(t *testing.T) {
	data := []byte("verified package bytes")
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if err := CopyPackage(io.Discard, bytes.NewReader(data), int64(len(data)), digest); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{data[:len(data)-1], append(append([]byte{}, data...), 0), []byte("tampered package bytes")} {
		if err := CopyPackage(io.Discard, bytes.NewReader(bad), int64(len(data)), digest); err == nil {
			t.Fatal("corrupt package accepted")
		}
	}
	if err := CopyPackage(io.Discard, bytes.NewReader(data), 65*1024*1024, digest); err == nil {
		t.Fatal("oversized response accepted")
	}
}
