package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStage(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var c config
	c.Name, c.Version = "Suna", "1.2.3"
	c.Updates.PublicKey = base64.StdEncoding.EncodeToString(pub)
	c.Updates.GitHub = "owner/repo"
	build := t.TempDir()
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.WriteFile(path, b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range targets {
		dir := filepath.Join(build, target)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		name := "suna-1.2.3-" + target + ".tar.gz"
		b := []byte("archive-" + target)
		sum := sha256.Sum256(b)
		m := manifest{Version: c.Version, artifact: artifact{URL: "https://github.com/owner/repo/releases/download/v1.2.3/" + name, Size: int64(len(b)), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:]))}}
		deltaName := "suna-1.2.2-to-1.2.3-" + target + ".delta"
		m.Deltas = []artifact{{URL: "https://github.com/owner/repo/releases/download/v1.2.3/" + deltaName, Size: int64(len(b)), Signature: m.Signature}}
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		fields["future_field"] = json.RawMessage(`{"value":42}`)
		data, err = json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(dir, "update-"+target+".json"), data)
		write(filepath.Join(dir, name), b)
		write(filepath.Join(dir, deltaName), b)
		installer := "suna-1.2.3-" + strings.TrimPrefix(target, "darwin-") + ".dmg"
		if strings.HasPrefix(target, "windows-") {
			installer = "suna-setup-1.2.3-" + strings.TrimPrefix(target, "windows-") + ".exe"
		}
		write(filepath.Join(dir, installer), []byte("installer"))
	}
	dest := filepath.Join(t.TempDir(), "release")
	if err := stage(build, dest, "owner/repo", "v1.2.3", "v4.5.6", c); err != nil {
		t.Fatal(err)
	}
	// App 元信息随产物发布，且被 checksums.txt 收录。
	infoData, err := os.ReadFile(filepath.Join(dest, releaseInfoName))
	if err != nil {
		t.Fatal(err)
	}
	var info releaseInfo
	if err := json.Unmarshal(infoData, &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.2.3" || info.RuntimeVersion != "v4.5.6" {
		t.Fatalf("release info = %+v", info)
	}
	if sums, err := os.ReadFile(filepath.Join(dest, "checksums.txt")); err != nil || !strings.Contains(string(sums), releaseInfoName) {
		t.Fatalf("release info missing from checksums: %v", err)
	}
	for _, target := range targets {
		data, err := os.ReadFile(filepath.Join(dest, "update-"+target+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		// 清单保持 MyGo 原样：不再注入 runtime_version。
		if _, ok := got["runtime_version"]; ok {
			t.Fatalf("%s: manifest must not carry a custom runtime_version", target)
		}
		if _, ok := got["signature"]; !ok {
			t.Fatalf("%s: signature missing", target)
		}
		var future struct {
			Value int `json:"value"`
		}
		if err := json.Unmarshal(got["future_field"], &future); err != nil || future.Value != 42 {
			t.Fatalf("%s: unknown field was not preserved: %s", target, got["future_field"])
		}
		sums, err := os.ReadFile(filepath.Join(dest, "checksums.txt"))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if !strings.Contains(string(sums), fmt.Sprintf("%x  update-%s.json\n", sum, target)) {
			t.Fatalf("%s: staged manifest checksum missing", target)
		}
	}
	for _, invalid := range []string{"", "v1.2.3-rc.1", "v01.2.3", "1.2.3"} {
		if err := stage(build, filepath.Join(t.TempDir(), "release"), "owner/repo", "v1.2.3", invalid, c); err == nil {
			t.Fatalf("accepted invalid Runtime tag %q", invalid)
		}
	}
	dir := filepath.Join(build, targets[0])
	original := []byte("archive-" + targets[0])
	archive := filepath.Join(dir, "suna-1.2.3-"+targets[0]+".tar.gz")
	write(archive, []byte(strings.Repeat("x", len(original))))
	if err := stage(build, filepath.Join(t.TempDir(), "release"), "owner/repo", "v1.2.3", "v4.5.6", c); err == nil {
		t.Fatal("accepted tampered archive of the same size")
	}
	write(archive, original)
	if err := os.Remove(filepath.Join(dir, "suna-1.2.3-"+strings.TrimPrefix(targets[0], "darwin-")+".dmg")); err != nil {
		t.Fatal(err)
	}
	if err := stage(build, filepath.Join(t.TempDir(), "release"), "owner/repo", "v1.2.3", "v4.5.6", c); err == nil {
		t.Fatal("accepted missing installer")
	}
}
