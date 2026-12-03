package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const receiptName = ".suna-app-runtime.json"
const managedBinaryLimit = 256 << 20

// 安装路径不足以证明归属。收据只记录本 App 写入的物理文件及其内容，
// 不是 Runtime 配置，也不授权覆盖后来放到同一路径的文件。
type installReceipt struct {
	FileID string `json:"file_id"`
	SHA256 string `json:"sha256"`
}

func stageInstallReceipt(binary, digest string) (string, error) {
	f, err := os.Open(binary)
	if err != nil {
		return "", err
	}
	id, err := installedFileID(f)
	_ = f.Close()
	if err != nil {
		return "", err
	}
	r, err := os.CreateTemp(filepath.Dir(binary), ".suna-receipt-*")
	if err != nil {
		return "", err
	}
	if err = errors.Join(json.NewEncoder(r).Encode(installReceipt{id, digest}), r.Close()); err != nil {
		_ = os.Remove(r.Name())
		return "", err
	}
	return r.Name(), nil
}

func readInstallReceipt(dir *os.Root) (installReceipt, error) {
	var rec installReceipt
	info, err := dir.Lstat(receiptName)
	if err != nil {
		return rec, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return rec, errors.New("invalid Runtime installation receipt")
	}
	f, err := dir.Open(receiptName)
	if err != nil {
		return rec, err
	}
	defer f.Close()
	if err := matchOpenFile(f, info); err != nil {
		return rec, err
	}
	dec := json.NewDecoder(io.LimitReader(f, 4097))
	if err := dec.Decode(&rec); err != nil {
		return rec, err
	}
	if err := dec.Decode(new(any)); err != io.EOF || rec.FileID == "" || len(rec.SHA256) != sha256.Size*2 {
		return rec, errors.New("invalid Runtime installation receipt")
	}
	return rec, nil
}

func matchOpenFile(f *os.File, info os.FileInfo) error {
	actual, err := f.Stat()
	if err != nil {
		return err
	}
	if !actual.Mode().IsRegular() || !os.SameFile(info, actual) || actual.Size() != info.Size() || !actual.ModTime().Equal(info.ModTime()) {
		return errors.New("Runtime installation changed")
	}
	return nil
}

func verifiedInstalledFile(dir *os.Root, name string, info os.FileInfo) error {
	receipt, err := readInstallReceipt(dir)
	if err != nil {
		return fmt.Errorf("cannot verify App-installed Runtime: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > managedBinaryLimit {
		return errors.New("not a regular App-installed Runtime")
	}
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := matchOpenFile(f, info); err != nil {
		return err
	}
	id, err := installedFileID(f)
	if err != nil || id != receipt.FileID {
		return errors.New("Runtime file identity does not match the App installation")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, managedBinaryLimit+1))
	if err != nil || n != info.Size() || hex.EncodeToString(h.Sum(nil)) != receipt.SHA256 {
		return errors.New("Runtime contents do not match the App installation")
	}
	return matchOpenFile(f, info)
}
