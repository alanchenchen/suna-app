package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"unicode/utf8"
)

var appTagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?$`)
var runtimeTagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// parseTagObject 只接受末尾唯一的 Runtime-Version trailer，避免说明与构建使用不同版本。
func parseTagObject(appTag string, raw []byte) (runtimeTag, notes string, err error) {
	if !appTagPattern.MatchString(appTag) {
		return "", "", fmt.Errorf("expected a v-prefixed App version tag without build metadata")
	}
	_, body, ok := bytes.Cut(raw, []byte("\n\n"))
	if !ok || !utf8.Valid(body) {
		return "", "", fmt.Errorf("invalid annotated tag object")
	}
	text := string(body)
	// 签名属于 tag 对象而不是公开说明；只接受尾部标准签名块。
	for _, marker := range []string{"\n-----BEGIN PGP SIGNATURE-----", "\n-----BEGIN SSH SIGNATURE-----", "\n-----BEGIN SIGNED MESSAGE-----"} {
		if i := strings.Index(text, marker); i >= 0 {
			text = text[:i]
			break
		}
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	count := 0
	for _, line := range lines {
		// 即使拼写大小写或格式错误也当作重复/无效 trailer，不能隐藏第二个值。
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "runtime-version:") {
			count++
		}
	}
	if count != 1 || len(lines) < 2 {
		return "", "", fmt.Errorf("annotated tag must contain exactly one Runtime-Version trailer and nonempty notes")
	}
	last := lines[len(lines)-1]
	const prefix = "Runtime-Version: "
	if !strings.HasPrefix(last, prefix) || !runtimeTagPattern.MatchString(strings.TrimPrefix(last, prefix)) {
		return "", "", fmt.Errorf("final trailer must be Runtime-Version: vX.Y.Z with a stable Runtime version")
	}
	notes = strings.TrimRight(strings.Join(lines[:len(lines)-1], "\n"), "\n")
	if strings.TrimSpace(notes) == "" {
		return "", "", fmt.Errorf("annotated tag notes must not be empty")
	}
	return strings.TrimPrefix(last, prefix), notes + "\n", nil
}

func writeMetadata(tag string) error {
	if !appTagPattern.MatchString(tag) {
		return fmt.Errorf("invalid App version tag")
	}
	ref := "refs/tags/" + tag
	kind, err := exec.Command("git", "cat-file", "-t", ref).Output()
	if err != nil || strings.TrimSpace(string(kind)) != "tag" {
		return fmt.Errorf("release tag must be annotated")
	}
	raw, err := exec.Command("git", "cat-file", "tag", ref).Output()
	if err != nil {
		return err
	}
	pin, notes, err := parseTagObject(tag, raw)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "runtime_version=%s\nprerelease=%t\nnotes_base64=%s\n", pin, strings.Contains(tag, "-"), base64.StdEncoding.EncodeToString([]byte(notes)))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
