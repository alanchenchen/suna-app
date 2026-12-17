package runtime

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

// StableReleaseTag reports whether tag is a canonical stable, full release tag.
func StableReleaseTag(tag string) bool {
	return strings.HasPrefix(tag, "v") && strings.Count(tag, ".") == 2 &&
		!strings.ContainsAny(tag, "+-") && semver.IsValid(tag) && semver.Canonical(tag) == tag
}

// FetchPairedTag 读同一 release 里的 suna-app-info.json，不链接进二进制：
// 发版时只维护一处，App 更新后读自己版本的元信息。
// 读不到时返回空串，调用方保留现状而不猜版本。
func FetchPairedTag(ctx context.Context, appVersion string) string {
	info, err := FetchReleaseInfo(ctx, appVersion)
	if err != nil {
		return ""
	}
	return info.RuntimeVersion
}

var installMu sync.Mutex

// Update 只将较旧的托管 Runtime 升级到配套版本。下载、校验和解包完成后，
// 同步调用 beforeReplace 确认已知 daemon 已自然退出。回调报错时不替换；安装器不停止进程。
func (i *Installer) Update(ctx context.Context, beforeReplace func() error) error {
	return i.installPinnedRelease(ctx, true, beforeReplace)
}

func (i *Installer) installPinned(ctx context.Context, replace bool) error {
	return i.installPinnedRelease(ctx, replace, nil)
}

func (i *Installer) installPinnedRelease(ctx context.Context, replace bool, beforeReplace func() error) error {
	tag := i.pairedTag(ctx)
	if !StableReleaseTag(tag) {
		return errors.New("no paired runtime version for this App release")
	}
	if replace && beforeReplace == nil {
		return errors.New("managed runtime update requires a before-replace check")
	}
	installMu.Lock()
	defer installMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if i.Client == nil {
		return errors.New("nil HTTP client")
	}
	i.progress(InstallProgress{Phase: InstallDetecting})
	name := assetName(goruntime.GOOS, goruntime.GOARCH)
	if name == "" {
		return fmt.Errorf("unsupported platform %s/%s", goruntime.GOOS, goruntime.GOARCH)
	}
	target := managedBinaryPath()
	if target == "" {
		return errors.New("cannot resolve managed runtime path")
	}
	original, err := checkTarget(target, replace, installIdentity{})
	if err != nil {
		return err
	}
	if replace {
		if err := i.checkUpgrade(ctx, target, original, tag); err != nil {
			return err
		}
	}
	base := strings.TrimRight(releaseBaseURL, "/") + "/" + tag + "/"
	archive, err := i.download(ctx, base+name)
	if err != nil {
		return err
	}
	defer os.Remove(archive)
	i.progress(InstallProgress{Phase: InstallVerify})
	if err = verifyChecksum(ctx, i.Client, base+"checksums.txt", name, archive); err != nil {
		return err
	}
	i.progress(InstallProgress{Phase: InstallUnpack})
	if err = i.publishArchive(ctx, archive, target, original, beforeReplace, tag); err != nil {
		return err
	}
	i.progress(InstallProgress{Phase: InstallDone})
	return nil
}

type installIdentity struct {
	file, dir os.FileInfo
}

// checkTarget 只验证路径、归属和文件身份；断开 daemon 后不再执行任何 CLI。
func checkTarget(target string, replace bool, original installIdentity) (installIdentity, error) {
	if !IsManagedUpdateTarget(target) {
		return installIdentity{}, errors.New("managed path changed")
	}
	owner, path := Detect()
	if owner == OwnershipUser {
		return installIdentity{}, errors.New("user runtime detected")
	}
	file, err := os.Lstat(target)
	if replace {
		if err != nil {
			return installIdentity{}, fmt.Errorf("managed runtime unavailable: %w", err)
		}
		// Windows Lstat 延迟读取 file ID；现在固定它，不能等到替换后才比较。
		if owner != OwnershipApp || path != target || !file.Mode().IsRegular() || !os.SameFile(file, file) {
			return installIdentity{}, errors.New("not an app-managed regular runtime")
		}
		if original.file != nil && (!os.SameFile(file, original.file) || file.Size() != original.file.Size() || !file.ModTime().Equal(original.file.ModTime())) {
			return installIdentity{}, errors.New("managed runtime changed")
		}
	} else {
		if owner != OwnershipNone || err == nil {
			return installIdentity{}, errors.New("runtime already installed")
		}
		if !os.IsNotExist(err) {
			return installIdentity{}, err
		}
	}
	dir, err := os.Lstat(filepath.Dir(target))
	if !replace && original.dir == nil && os.IsNotExist(err) {
		return installIdentity{}, nil // 首次安装在验证下载后才创建目录。
	}
	if err != nil || !dir.IsDir() || !os.SameFile(dir, dir) {
		return installIdentity{}, errors.New("managed directory is not a real directory")
	}
	if original.dir != nil && !os.SameFile(dir, original.dir) {
		return installIdentity{}, errors.New("managed directory changed")
	}
	return installIdentity{file: file, dir: dir}, nil
}

func (i *Installer) checkUpgrade(ctx context.Context, target string, original installIdentity, tag string) error {
	readVersion := i.readVersion
	if readVersion == nil {
		readVersion = ReadManagedVersion
	}
	version, err := readVersion(ctx, target)
	if err != nil {
		return err
	}
	cmp, err := compareReleaseVersions(version, tag)
	if err != nil {
		return err
	}
	if cmp > 0 {
		return errors.New("refusing to downgrade managed runtime")
	}
	if cmp == 0 {
		return errors.New("managed runtime is already at the paired version")
	}
	_, err = checkTarget(target, true, original)
	return err
}

// ReadManagedVersion 使用公开的 `suna version` 读取指定托管路径上的二进制版本，
// 不启动 daemon。调用方在探测前后负责验证文件身份。
func ReadManagedVersion(ctx context.Context, binary string) (string, error) {
	if !filepath.IsAbs(binary) || !IsManagedUpdateTarget(binary) {
		return "", errors.New("not an absolute managed runtime path")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "version")
	cmd.Dir = neutralDir()
	// 与 Launch 一致：不让控制台子进程在 Windows 上短暂弹出窗口。
	cmd.SysProcAttr = hiddenProcAttr()
	cmd.Env = withoutDaemonMode(os.Environ())
	cmd.WaitDelay = 100 * time.Millisecond // 子进程继承 stdout 时也有界。
	var output versionOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("read managed runtime version: %w", err)
	}
	fields := strings.Fields(string(output))
	if len(fields) != 2 || fields[0] != "suna" {
		return "", errors.New("unrecognized managed runtime version")
	}
	return fields[1], nil
}

type versionOutput []byte

func (o *versionOutput) Write(p []byte) (int, error) {
	const maxVersionOutput = 1024
	if len(*o)+len(p) > maxVersionOutput {
		return 0, errors.New("managed runtime version output is too large")
	}
	*o = append(*o, p...)
	return len(p), nil
}

// RuntimeUpgradeNeeded reports whether a valid current version is older than a
// canonical stable target. This is not a protocol compatibility check.
func RuntimeUpgradeNeeded(current, target string) bool {
	if !StableReleaseTag(target) {
		return false
	}
	order, err := compareReleaseVersions(current, target)
	return err == nil && order < 0
}

func compareReleaseVersions(a, b string) (int, error) {
	a, b = "v"+strings.TrimPrefix(a, "v"), "v"+strings.TrimPrefix(b, "v")
	// x/mod/semver 还接受 v1 和 v1.2；发布版本必须是完整三段。
	valid := func(v string) bool {
		core, _, _ := strings.Cut(v, "+")
		core, _, _ = strings.Cut(core, "-")
		return strings.Count(core, ".") == 2 && semver.IsValid(v)
	}
	if !valid(a) || !valid(b) {
		return 0, fmt.Errorf("invalid semantic version: %q or %q", a, b)
	}
	return semver.Compare(a, b), nil
}

func (i *Installer) publishArchive(ctx context.Context, archive, target string, original installIdentity, beforeReplace func() error, tag string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	replace := original.file != nil
	dir := filepath.Dir(target)
	if !replace {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	original, err := checkTarget(target, replace, original)
	if err != nil {
		return err
	}
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer reader.Close()
	want := "suna"
	if isWindows() {
		want = "suna.exe"
	}
	var binary *zip.File
	for _, f := range reader.File {
		if f.Name != want {
			continue
		}
		if binary != nil || !f.Mode().IsRegular() || f.UncompressedSize64 > managedBinaryLimit {
			return errors.New("invalid runtime archive")
		}
		binary = f
	}
	if binary == nil {
		return fmt.Errorf("archive holds no regular %s", want)
	}
	src, err := binary.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(dir, ".suna-install-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	digest := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, digest), io.LimitReader(src, managedBinaryLimit+1))
	if err != nil {
		tmp.Close()
		return err
	}
	if n > managedBinaryLimit {
		tmp.Close()
		return errors.New("runtime binary too large")
	}
	if err = tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	// 安装收据只用于卸载；失去收据就保留该二进制，不让收据阻断已验包的安装。
	receipt, _ := stageInstallReceipt(tmpPath, hex.EncodeToString(digest.Sum(nil)))
	if receipt != "" {
		defer os.Remove(receipt)
	}
	if replace {
		if _, err := checkTarget(target, true, original); err != nil {
			return err
		}
		// 版本和归属都在断开前重新验证，避免因下载期间出现的新版而断线。
		if err := i.checkUpgrade(ctx, target, original, tag); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := beforeReplace(); err != nil {
			return err
		}
	}
	// 退出确认既不锁住路径，也不能阻止其他客户端启动另一个 daemon。
	if _, err := checkTarget(target, replace, original); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if replace {
		err = os.Rename(tmpPath, target)
	} else {
		err = os.Link(tmpPath, target)
	}
	if err != nil {
		return err
	}
	// 两个文件不能跨平台原子替换。收据落盘失败不报告二进制未安装；
	// 卸载时文件与收据不匹配就保留，不从路径反推归属。
	if receipt != "" {
		_ = os.Rename(receipt, filepath.Join(dir, receiptName))
	}
	return nil
}
