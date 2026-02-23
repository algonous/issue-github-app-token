package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMakeJWTClaimsAndSignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	now := time.Unix(1_700_000_000, 0).UTC()
	tok, err := makeJWT("Iv1.testclient", now, 9*time.Minute, key)
	if err != nil {
		t.Fatalf("make jwt: %v", err)
	}

	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("unexpected jwt segments: %d", len(parts))
	}

	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}

	if got := payload["iss"]; got != "Iv1.testclient" {
		t.Fatalf("unexpected iss: %#v", got)
	}

	iat := int64(payload["iat"].(float64))
	exp := int64(payload["exp"].(float64))
	if iat != now.Add(-60*time.Second).Unix() {
		t.Fatalf("unexpected iat: %d", iat)
	}
	if exp != now.Add(9*time.Minute).Unix() {
		t.Fatalf("unexpected exp: %d", exp)
	}

	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode sig: %v", err)
	}
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, h[:], sig); err != nil {
		t.Fatalf("verify signature: %v", err)
	}
}

func TestCreateInstallationToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/app/installations/123/access_tokens" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test.jwt" {
			t.Fatalf("unexpected authorization: %s", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"ghs_test","expires_at":"2026-02-23T00:00:00Z"}`))
	}))
	defer ts.Close()

	resp, err := createInstallationToken(ts.URL, 123, "2022-11-28", "test.jwt")
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	if resp.Token != "ghs_test" {
		t.Fatalf("unexpected token: %s", resp.Token)
	}
}

func TestRunRequiresClientID(t *testing.T) {
	if err := run("", "x.pem", 1, "https://api.github.com", 540, "2022-11-28", false); err == nil {
		t.Fatal("expected error for missing client id")
	}
}

func TestGetPrivateKeyPEMDataPrefersEnv(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(filePath, []byte("FILE_VALUE"), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	data, err := getPrivateKeyPEMData(filePath, "ENV_VALUE")
	if err != nil {
		t.Fatalf("get data: %v", err)
	}
	if string(data) != "ENV_VALUE" {
		t.Fatalf("unexpected data source: %q", string(data))
	}
}

func TestGetPrivateKeyPEMDataRequiresSource(t *testing.T) {
	if _, err := getPrivateKeyPEMData("", ""); err == nil {
		t.Fatal("expected error for missing env and pem path")
	}
}

func TestReadPrivateKeyFromEnvPEM(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	parsed, err := readPrivateKey("", string(pemBytes))
	if err != nil {
		t.Fatalf("read private key: %v", err)
	}
	if parsed.N.Cmp(key.N) != 0 {
		t.Fatal("parsed key does not match original key")
	}
}
