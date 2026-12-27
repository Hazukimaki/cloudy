// fork-prepare configures a working tree of Cloudy for a self-signed fork
// release without committing fork-specific keys, repos, or bundled archives
// into Git. Run it in CI (or locally before building, then restore tracked
// files with git checkout).
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root")
	repo := flag.String("repo", "", "GitHub owner/repo for app updates (e.g. alkali210/cloudy)")
	pluginRepo := flag.String("plugin-repo", "", "GitHub owner/repo for the NetEase plugin (e.g. alkali210/cloudy-netease)")
	version := flag.String("version", "", "optional version override for mygo.json (without leading v)")
	tagPrefix := flag.String("tag-prefix", "fork-", "prefix for GitHub release tags (e.g. fork-)")
	pubFlag := flag.String("public-key", "", "base64 Ed25519 public key (defaults to deriving from MYGO_UPDATER_PRIVATE_KEY)")
	skipVerify := flag.Bool("skip-verify", false, "skip verifying internal/app/bundled/netease.zip against netease.sig")
	flag.Parse()

	if err := run(*root, *repo, *pluginRepo, strings.TrimPrefix(strings.TrimSpace(*version), "v"), *tagPrefix, strings.TrimSpace(*pubFlag), os.Getenv("MYGO_UPDATER_PRIVATE_KEY"), *skipVerify); err != nil {
		fmt.Fprintf(os.Stderr, "fork-prepare: %v\n", err)
		os.Exit(1)
	}
}

func derivePublicKey(privateKeyB64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(privateKeyB64))
	if err != nil {
		return "", fmt.Errorf("decode MYGO_UPDATER_PRIVATE_KEY: %w", err)
	}
	var priv ed25519.PrivateKey
	switch len(raw) {
	case ed25519.PrivateKeySize:
		priv = ed25519.PrivateKey(raw)
	case ed25519.SeedSize:
		priv = ed25519.NewKeyFromSeed(raw)
	default:
		return "", fmt.Errorf("MYGO_UPDATER_PRIVATE_KEY must be %d or %d bytes of base64, got %d", ed25519.PrivateKeySize, ed25519.SeedSize, len(raw))
	}
	pub := priv.Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(pub), nil
}

func run(root, repo, pluginRepo, version, tagPrefix, pubKeyB64, privKeyB64 string, skipVerify bool) error {
	if repo == "" {
		return errors.New("-repo is required")
	}
	if pluginRepo == "" {
		return errors.New("-plugin-repo is required")
	}
	if tagPrefix == "" {
		tagPrefix = "v"
	}
	if pubKeyB64 == "" {
		if privKeyB64 == "" {
			return errors.New("provide -public-key or set MYGO_UPDATER_PRIVATE_KEY")
		}
		var err error
		pubKeyB64, err = derivePublicKey(privKeyB64)
		if err != nil {
			return err
		}
	}
	pubBytes, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid base64 Ed25519 public key")
	}

	if err := patchMygoJSON(filepath.Join(root, "mygo.json"), repo, pubKeyB64, version); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "plugin", "release.go"), "publicKey", pubKeyB64); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "app", "ui_source_setup.go"), "netEaseRepo", pluginRepo); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "app", "updatesource.go"), "releasesURL", "https://github.com/"+repo+"/releases/"); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "app", "whats_new.go"), "releaseRepo", repo); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "app", "channel.go"), "releaseTagPrefix", tagPrefix); err != nil {
		return err
	}
	if err := patchGoStringVar(filepath.Join(root, "internal", "app", "links.go"), "manualDownloadURL", ""); err != nil {
		return err
	}
	if !skipVerify {
		if err := verifyBundled(root, ed25519.PublicKey(pubBytes)); err != nil {
			return err
		}
	}
	fmt.Printf("Prepared fork build: repo=%s pluginRepo=%s publicKey=%s", repo, pluginRepo, pubKeyB64)
	if version != "" {
		fmt.Printf(" version=%s", version)
	}
	fmt.Println()
	return nil
}

func patchMygoJSON(path, repo, pubKey, version string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	if version != "" {
		doc["version"] = version
	}
	updates, ok := doc["updates"].(map[string]any)
	if !ok {
		updates = map[string]any{}
		doc["updates"] = updates
	}
	updates["github"] = repo
	updates["publicKey"] = pubKey
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	return os.WriteFile(path, out, 0o644)
}

func patchGoStringVar(path, ident, value string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	re := regexp.MustCompile(`(?m)^((?:var|const)\s+` + regexp.QuoteMeta(ident) + `\s*=\s*)"[^"]*"`)
	if !re.Match(raw) {
		return fmt.Errorf("%s: declaration for %s not found", path, ident)
	}
	updated := re.ReplaceAll(raw, []byte(`${1}`+fmt.Sprintf("%q", value)))
	return os.WriteFile(path, updated, 0o644)
}

func verifyBundled(root string, pub ed25519.PublicKey) error {
	zipPath := filepath.Join(root, "internal", "app", "bundled", "netease.zip")
	sigPath := filepath.Join(root, "internal", "app", "bundled", "netease.sig")
	archive, err := os.ReadFile(zipPath)
	if err != nil {
		return fmt.Errorf("read bundled plugin archive: %w", err)
	}
	sigText, err := os.ReadFile(sigPath)
	if err != nil {
		return fmt.Errorf("read bundled plugin signature: %w", err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigText)))
	if err != nil {
		return fmt.Errorf("decode bundled plugin signature: %w", err)
	}
	if !ed25519.Verify(pub, archive, sig) {
		return errors.New("bundled netease.zip failed Ed25519 verification against the fork public key (download the signed release from your plugin repo first)")
	}
	return nil
}
