package ui

import (
	"crypto/sha256"
	hexenc "encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// attachmentsDir 返回某个会话的附件目录。
//
// 路径由 Runtime 的 config.DataDirAttachmentsDir() + sessionID 推导
// （internal/config/paths.go:29）。Runtime 删除会话时会 RemoveAll
// 整个目录（internal/daemon/session_cleanup.go:105），因此 App 存在
// 这里的图片会随会话一起清理，不产生孤儿文件。
//
// 这与 TUI 的 attachments 目录是同一个位置，两个客户端共享同一套
// 生命周期语义。
func attachmentsDir(sessionID string) (string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", fmt.Errorf("session is required")
	}
	// session ID 由 Runtime 生成，不应包含路径分隔符；显式校验避免
	// 恶意或异常 ID 把文件写到目录之外。
	if strings.ContainsAny(sessionID, `/\`) || sessionID == "." || sessionID == ".." {
		return "", fmt.Errorf("invalid session id")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("cannot resolve user home")
	}
	return filepath.Join(home, ".suna", "attachments", sessionID), nil
}

// saveImage 把图片数据写入会话的附件目录，返回绝对路径。
//
// 文件名用内容哈希，天然去重：同一张图反复粘贴只占一份空间。
// 权限 0600：图片可能含隐私内容，只允许本人读取。
func saveImage(sessionID string, data []byte, ext string) (string, error) {
	dir, err := attachmentsDir(sessionID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create attachments dir: %w", err)
	}

	sum := sha256.Sum256(data)
	name := "sha256-" + hexenc.EncodeToString(sum[:]) + normalizeExt(ext)
	path := filepath.Join(dir, name)

	// 已存在则直接复用，不重写。
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("save image: %w", err)
	}
	return path, nil
}

// normalizeExt 规范化扩展名，默认 .png。
func normalizeExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return ".png"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if !imageExtensions[ext] {
		return ".png"
	}
	return ext
}

// imageExtFromMime 把 MIME 映射成扩展名。
func imageExtFromMime(mimeType string) string {
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/bmp":
		return ".bmp"
	case "image/heic":
		return ".heic"
	case "image/heif":
		return ".heif"
	}
	return ".png"
}
