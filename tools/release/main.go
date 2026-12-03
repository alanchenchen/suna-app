// Command release verifies MyGo update artifacts and stages release assets.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type artifact struct {
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
}
type manifest struct {
	artifact
	Version string     `json:"version"`
	Deltas  []artifact `json:"deltas"`
}
type config struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Updates struct {
		PublicKey string `json:"publicKey"`
		GitHub    string `json:"github"`
		TagPrefix string `json:"tagPrefix"`
	} `json:"updates"`
}

var targets = []string{"darwin-amd64", "darwin-arm64", "windows-amd64", "windows-arm64"}

func checkSigned(dir, expectedURL string, a artifact, key ed25519.PublicKey) (string, error) {
	if a.URL != expectedURL || a.Size <= 0 || a.Size > 1<<30 {
		return "", fmt.Errorf("invalid URL or size for %s", expectedURL)
	}
	u, err := url.Parse(a.URL)
	if err != nil {
		return "", err
	}
	name := filepath.Base(u.Path)
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != a.Size {
		return "", fmt.Errorf("invalid file or size: %s", name)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sig, err := base64.StdEncoding.DecodeString(a.Signature)
	if err != nil || !ed25519.Verify(key, h.Sum(nil), sig) {
		return "", fmt.Errorf("invalid signature: %s", name)
	}
	return name, nil
}

func stage(build, dest, repo, tag, runtimeTag string, c config) error {
	if !runtimeTagPattern.MatchString(runtimeTag) {
		return fmt.Errorf("invalid stable Runtime version")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(c.Updates.PublicKey))
	if err != nil || len(key) != ed25519.PublicKeySize || c.Updates.GitHub != repo || c.Updates.TagPrefix != "" && c.Updates.TagPrefix != "v" || tag != "v"+c.Version {
		return fmt.Errorf("invalid update configuration, repository, or tag")
	}
	// The app currently uses MyGo's default slug (lowercase name).
	slug := strings.ToLower(c.Name)
	if slug != "suna" {
		return fmt.Errorf("unexpected app name: %q", c.Name)
	}
	if err := os.Mkdir(dest, 0755); err != nil {
		return err
	}
	var names []string
	copyAsset := func(dir, name string) error {
		if filepath.Base(name) != name {
			return fmt.Errorf("invalid asset name: %s", name)
		}
		in, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		defer in.Close()
		info, err := in.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("invalid asset: %s", name)
		}
		out, err := os.OpenFile(filepath.Join(dest, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		names = append(names, name)
		return nil
	}
	base := "https://github.com/" + repo + "/releases/download/" + url.PathEscape(tag) + "/"
	for _, target := range targets {
		dir := filepath.Join(build, target)
		manifestName := "update-" + target + ".json"
		data, err := os.ReadFile(filepath.Join(dir, manifestName))
		if err != nil {
			return err
		}
		var m manifest
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
		if m.Version != c.Version {
			return fmt.Errorf("wrong version in %s", manifestName)
		}
		archive := slug + "-" + c.Version + "-" + target + ".tar.gz"
		if _, err := checkSigned(dir, base+url.PathEscape(archive), m.artifact, key); err != nil {
			return err
		}
		if err := copyAsset(dir, archive); err != nil {
			return err
		}
		for _, d := range m.Deltas {
			u, err := url.Parse(d.URL)
			if err != nil {
				return err
			}
			name := filepath.Base(u.Path)
			if !strings.HasPrefix(name, slug+"-") || !strings.HasSuffix(name, "-to-"+c.Version+"-"+target+".delta") {
				return fmt.Errorf("invalid delta name: %s", name)
			}
			if _, err := checkSigned(dir, base+url.PathEscape(name), d, key); err != nil {
				return err
			}
			if err := copyAsset(dir, name); err != nil {
				return err
			}
		}
		// Manifest 字段仅作展示；可信的 Runtime pin 位于签名归档内的可执行文件。
		// 使用 RawMessage 保留 MyGo 原有字段，并只在验证归档签名后写入预览字段。
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
			return fmt.Errorf("invalid manifest %s", manifestName)
		}
		pinJSON, err := json.Marshal(runtimeTag)
		if err != nil {
			return err
		}
		fields["runtime_version"] = pinJSON
		staged, err := json.MarshalIndent(fields, "", "  ")
		if err != nil {
			return err
		}
		staged = append(staged, '\n')
		if err := os.WriteFile(filepath.Join(dest, manifestName), staged, 0644); err != nil {
			return err
		}
		names = append(names, manifestName)
		var installer string
		if strings.HasPrefix(target, "darwin-") {
			installer = slug + "-" + c.Version + "-" + strings.TrimPrefix(target, "darwin-") + ".dmg"
		} else {
			installer = slug + "-setup-" + c.Version + "-" + strings.TrimPrefix(target, "windows-") + ".exe"
		}
		if err := copyAsset(dir, installer); err != nil {
			return err
		}
	}
	sort.Strings(names)
	var sums strings.Builder
	for _, name := range names {
		f, err := os.Open(filepath.Join(dest, name))
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(h.Sum(nil)), name)
	}
	return os.WriteFile(filepath.Join(dest, "checksums.txt"), []byte(sums.String()), 0644)
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "metadata" {
		if err := writeMetadata(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 6 {
		fmt.Fprintln(os.Stderr, "usage: release BUILD DEST REPOSITORY TAG RUNTIME_TAG | release metadata TAG")
		os.Exit(2)
	}
	data, err := os.ReadFile("mygo.json")
	var c config
	if err == nil {
		err = json.Unmarshal(data, &c)
	}
	if err == nil {
		err = stage(os.Args[1], os.Args[2], os.Args[3], os.Args[4], os.Args[5], c)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
