package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type accessTokenResponse struct {
	Token        string    `json:"token"`
	ExpiresAt    time.Time `json:"expires_at"`
	Permissions  any       `json:"permissions,omitempty"`
	Repositories any       `json:"repositories,omitempty"`
}

type apiError struct {
	Message          string `json:"message"`
	DocumentationURL string `json:"documentation_url"`
}

const privateKeyEnvVar = "GITHUB_APP_PRIVATE_KEY"

func main() {
	clientID := flag.String("client_id", "", "GitHub App Client ID (recommended for JWT iss)")
	pemPath := flag.String("pem", "", "Path to downloaded GitHub App private key PEM file (fallback when GITHUB_APP_PRIVATE_KEY is empty)")
	installationID := flag.Int64("installation_id", 0, "GitHub App installation ID")
	apiBase := flag.String("api_base", "https://api.github.com", "GitHub API base URL")
	jwtTTLSeconds := flag.Int64("jwt_ttl_seconds", 540, "JWT validity in seconds (must be <= 600)")
	apiVersion := flag.String("api_version", "2022-11-28", "GitHub API version header")
	printJWT := flag.Bool("print_jwt", false, "Print intermediate JWT (not recommended)")
	flag.Parse()

	if err := run(*clientID, *pemPath, *installationID, *apiBase, *jwtTTLSeconds, *apiVersion, *printJWT); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(clientID, pemPath string, installationID int64, apiBase string, jwtTTLSeconds int64, apiVersion string, printJWT bool) error {
	issuer := strings.TrimSpace(clientID)
	if issuer == "" {
		return errors.New("--client_id is required")
	}
	if installationID <= 0 {
		return errors.New("--installation_id must be > 0")
	}
	if jwtTTLSeconds <= 0 || jwtTTLSeconds > 600 {
		return errors.New("--jwt_ttl_seconds must be between 1 and 600")
	}

	privateKey, err := readPrivateKey(pemPath, os.Getenv(privateKeyEnvVar))
	if err != nil {
		return err
	}

	jwt, err := makeJWT(issuer, time.Now().UTC(), time.Duration(jwtTTLSeconds)*time.Second, privateKey)
	if err != nil {
		return fmt.Errorf("failed to create jwt: %w", err)
	}

	if printJWT {
		fmt.Println(jwt)
	}

	resp, err := createInstallationToken(apiBase, installationID, apiVersion, jwt)
	if err != nil {
		return err
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(resp)
}

func readPrivateKey(path, envPEM string) (*rsa.PrivateKey, error) {
	data, err := getPrivateKeyPEMData(path, envPEM)
	if err != nil {
		return nil, err
	}

	for {
		block, rest := pem.Decode(data)
		if block == nil {
			return nil, errors.New("no private key block found in pem data")
		}
		if strings.Contains(block.Type, "PRIVATE KEY") {
			key, err := parseRSAKey(block.Bytes)
			if err != nil {
				return nil, fmt.Errorf("failed to parse private key: %w", err)
			}
			return key, nil
		}
		data = rest
	}
}

func getPrivateKeyPEMData(path, envPEM string) ([]byte, error) {
	if strings.TrimSpace(envPEM) != "" {
		return []byte(envPEM), nil
	}
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("--pem is required when GITHUB_APP_PRIVATE_KEY is empty")
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("failed to read pem file: %w", err)
	}
	return data, nil
}

func parseRSAKey(der []byte) (*rsa.PrivateKey, error) {
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}
	pkcs8, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := pkcs8.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return key, nil
}

func makeJWT(issuer string, now time.Time, ttl time.Duration, key *rsa.PrivateKey) (string, error) {
	headerJSON, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	})
	if err != nil {
		return "", err
	}

	payloadJSON, err := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(),
		"exp": now.Add(ttl).Unix(),
		"iss": issuer,
	})
	if err != nil {
		return "", err
	}

	enc := base64.RawURLEncoding
	header := enc.EncodeToString(headerJSON)
	payload := enc.EncodeToString(payloadJSON)
	signingInput := header + "." + payload

	h := crypto.SHA256.New()
	_, _ = h.Write([]byte(signingInput))
	digest := h.Sum(nil)

	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest)
	if err != nil {
		return "", err
	}

	return signingInput + "." + enc.EncodeToString(sig), nil
}

func createInstallationToken(apiBase string, installationID int64, apiVersion, jwt string) (*accessTokenResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(apiBase), "/")
	url := base + "/app/installations/" + strconv.FormatInt(installationID, 10) + "/access_tokens"

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte("{}")))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var ghErr apiError
		if err := json.Unmarshal(body, &ghErr); err == nil && ghErr.Message != "" {
			return nil, fmt.Errorf("github api %d: %s (%s)", resp.StatusCode, ghErr.Message, ghErr.DocumentationURL)
		}
		return nil, fmt.Errorf("github api %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out accessTokenResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}
	if out.Token == "" {
		return nil, errors.New("github api returned empty token")
	}
	return &out, nil
}
