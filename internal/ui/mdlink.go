package ui

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// mdLink 把 Markdown 链接的目标分类，供点击与右键菜单使用。
//
// 只做分流，不猜：无法确定是本机文件的目标交给系统默认处理。
type mdLink struct {
	// external 是 http/https/mailto 之类的远程目标。
	external string
	// path 是本机文件或目录的绝对路径；空表示不是本机目标。
	path string
}

// resolveMDLink 把链接目标解析成本机路径或远程地址。
//
// cwd 是当前会话的工作目录：相对路径按它解析，因为模型给出的路径
// 通常相对工作目录，而不是 App 进程的启动目录。
func resolveMDLink(target, cwd string) mdLink {
	target = strings.TrimSpace(target)
	if target == "" {
		return mdLink{}
	}
	// 锚点是文档内跳转，不打开任何外部资源。
	if strings.HasPrefix(target, "#") {
		return mdLink{}
	}
	// Windows 盘符路径会被 url.Parse 当成 scheme（C:\a 的 scheme 是 "c"），
	// 必须先按本机路径处理。
	if hasDrivePrefix(target) {
		return mdLink{path: filepath.Clean(filepath.FromSlash(target))}
	}
	if u, err := url.Parse(target); err == nil && u.Scheme != "" {
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "mailto":
			return mdLink{external: target}
		case "file":
			if p := fileURLPath(u); p != "" {
				return mdLink{path: p}
			}
			return mdLink{}
		}
		// 其他 scheme 不处理，避免把未知协议交给系统。
		return mdLink{}
	}
	// 无 scheme：按本机路径处理。
	path := target
	if strings.HasPrefix(path, "~/") || path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(path, "~"), "/"))
		}
	}
	if !filepath.IsAbs(path) {
		if cwd == "" {
			return mdLink{}
		}
		path = filepath.Join(cwd, path)
	}
	return mdLink{path: filepath.Clean(path)}
}

// hasDrivePrefix 报告 s 是否以 Windows 盘符开头，如 "C:\\a" 或 "C:/a"。
func hasDrivePrefix(s string) bool {
	if len(s) < 3 || s[1] != ':' {
		return false
	}
	c := s[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	return s[2] == '\\' || s[2] == '/'
}

// fileURLPath 把 file:// 链接的路径部分转成本机路径。
//
// file:///C:/a 的 Path 是 "/C:/a"，盘符前的斜杠要去掉；
// file://C:/a 的 Host 是盘符本身，不是主机名；
// file://server/share/a 的 Host 才是主机名，要拼回 UNC 路径。
func fileURLPath(u *url.URL) string {
	if u.Path == "" {
		return ""
	}
	path := filepath.FromSlash(u.Path)
	if u.Host != "" {
		// 盘符形式的 Host 直接拼回路径，不当主机名。
		if hasDrivePrefix(u.Host + "/") {
			return filepath.Clean(u.Host + path)
		}
		return `\\` + u.Host + path
	}
	// 剥掉盘符前的多余分隔符：/C:/a → C:/a。
	if vol := filepath.VolumeName(strings.TrimPrefix(path, string(filepath.Separator))); vol != "" {
		path = strings.TrimPrefix(path, string(filepath.Separator))
	}
	return path
}

// mdLinkOptions 返回消息流用的 Markdown 链接钩子。
//
// 只处理点击与右键菜单：链接的配色、图标交给 MyGo 默认值，
// 避免在正文里制造第二套视觉语言。locale 与 cwd 都在菜单弹出时
// 才读，因为菜单回调拿不到 ui.Context。
func mdLinkOptions(locale func() string, cwd func() string) (onLink func(string), menu func(*ui.Menu, string)) {
	onLink = func(target string) {
		link := resolveMDLink(target, cwd())
		switch {
		case link.external != "":
			// Shell.OpenPath 在 macOS 走 NSWorkspace.openURL，http(s) 也能开。
			_ = mygo.Shell.OpenPath(link.external)
		case link.path != "":
			// 不存在的路径不打开：点了没反应比打开一个错误位置更安全。
			if _, err := os.Stat(link.path); err == nil {
				_ = mygo.Shell.OpenPath(link.path)
			}
		}
	}
	menu = func(m *ui.Menu, target string) {
		msg := locales.In(locale())
		link := resolveMDLink(target, cwd())
		if link.path == "" {
			return
		}
		if m.Item(msg.MdLinkReveal()).Chosen() {
			if _, err := os.Stat(link.path); err == nil {
				mygo.Shell.ShowItemInFolder(link.path)
			}
		}
		if m.Item(msg.MdLinkCopyPath()).Chosen() {
			mygo.Clipboard.WriteText(link.path)
		}
	}
	return onLink, menu
}
