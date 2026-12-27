package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fork-prepare derives the public key from MYGO_UPDATER_PRIVATE_KEY, patches
// build files, and verifies the signed bundled NetEase plugin archive.
func TestForkPreparePatchesAndVerifies(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privB64 := base64.StdEncoding.EncodeToString(priv)
	pubB64 := base64.StdEncoding.EncodeToString(pub)

	dir := t.TempDir()
	mustWrite := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("mygo.json", []byte(`{"name":"Cloudy","version":"1.5.5","updates":{"publicKey":"old","github":"nya-owo/cloudy"}}`+"\n"))
	mustWrite("internal/plugin/release.go", []byte("package plugin\nvar publicKey = \"old\"\n"))
	mustWrite("internal/app/ui_source_setup.go", []byte("package app\nconst netEaseRepo = \"nya-owo/cloudy-netease\"\n"))
	mustWrite("internal/app/updatesource.go", []byte("package app\nconst releasesURL = \"https://github.com/nya-owo/cloudy/releases/\"\n"))
	mustWrite("internal/app/whats_new.go", []byte("package app\nconst releaseRepo = \"nya-owo/cloudy\"\n"))
	mustWrite("internal/app/channel.go", []byte("package app\nconst releaseTagPrefix = \"v\"\n"))
	mustWrite("internal/app/links.go", []byte("package app\nvar manualDownloadURL = \"https://pan.quark.cn/s/example\"\n"))
	archive := []byte("fake-zip-payload")
	mustWrite("internal/app/bundled/netease.zip", archive)
	mustWrite("internal/app/bundled/netease.sig", []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, archive))+"\n"))

	if err := run(dir, "alkali210/cloudy", "alkali210/cloudy-netease", "1.5.5-multi.1", "fork-", "", privB64, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	var cfg struct {
		Version string `json:"version"`
		Updates struct {
			GitHub    string `json:"github"`
			PublicKey string `json:"publicKey"`
		} `json:"updates"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Version != "1.5.5-multi.1" || cfg.Updates.GitHub != "alkali210/cloudy" || cfg.Updates.PublicKey != pubB64 {
		t.Fatalf("patched mygo.json = %+v, want version=1.5.5-multi.1 repo=alkali210/cloudy key=%s", cfg, pubB64)
	}
	relGo, _ := os.ReadFile(filepath.Join(dir, "internal/plugin/release.go"))
	if !strings.Contains(string(relGo), `var publicKey = "`+pubB64+`"`) {
		t.Fatalf("release.go not patched: %s", relGo)
	}
	setupGo, _ := os.ReadFile(filepath.Join(dir, "internal/app/ui_source_setup.go"))
	if !strings.Contains(string(setupGo), `const netEaseRepo = "alkali210/cloudy-netease"`) {
		t.Fatalf("ui_source_setup.go not patched: %s", setupGo)
	}
	updateGo, _ := os.ReadFile(filepath.Join(dir, "internal/app/updatesource.go"))
	if !strings.Contains(string(updateGo), `const releasesURL = "https://github.com/alkali210/cloudy/releases/"`) {
		t.Fatalf("updatesource.go not patched: %s", updateGo)
	}
	whatsNewGo, _ := os.ReadFile(filepath.Join(dir, "internal/app/whats_new.go"))
	if !strings.Contains(string(whatsNewGo), `const releaseRepo = "alkali210/cloudy"`) {
		t.Fatalf("whats_new.go not patched: %s", whatsNewGo)
	}
	channelGo, _ := os.ReadFile(filepath.Join(dir, "internal/app/channel.go"))
	if !strings.Contains(string(channelGo), `const releaseTagPrefix = "fork-"`) {
		t.Fatalf("channel.go not patched: %s", channelGo)
	}
	linksGo, _ := os.ReadFile(filepath.Join(dir, "internal/app/links.go"))
	if !strings.Contains(string(linksGo), `var manualDownloadURL = ""`) {
		t.Fatalf("links.go not patched: %s", linksGo)
	}

	// Tampered bundled zip must be rejected.
	mustWrite("internal/app/bundled/netease.zip", []byte("tampered"))
	if err := run(dir, "alkali210/cloudy", "alkali210/cloudy-netease", "", "fork-", "", privB64, false); err == nil {
		t.Fatal("expected verification failure for tampered netease.zip")
	}
}
