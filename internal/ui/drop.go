package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/egoist/mygo/ui"
)

// windowDrop 让整个窗口接住拖入的文件。
//
// 输入卡自己也是拖放目标，MyGo 取最内层：拖到输入卡上的图片仍进附件，
// 其余区域落到这里。非图片文件转成路径文本插入草稿，用户可以直接
// 拖一个文件进来继续对话，而不是先自己复制路径。
func (s *Screen) windowDrop(root ui.Element) {
	dropped := root.DroppedFiles()
	if len(dropped) == 0 {
		return
	}
	c := s.composer
	if c.busy() || s.app.Status() != app.StatusReady {
		return
	}
	var images []string
	var paths []string
	for _, path := range dropped {
		if isImagePath(path) {
			images = append(images, path)
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			paths = append(paths, path)
		}
	}
	if len(images) > 0 {
		c.addImages(imageAttachments(images))
	}
	if len(paths) > 0 {
		c.insertPaths(paths)
	}
}

// insertPaths 把文件路径作为文本插入草稿。
//
// 用反引号包住：路径里常有空格，裸文本会被当成多个词；
// 反引号在 Markdown 里是行内代码，模型也更容易识别这是一个路径。
func (c *Composer) insertPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	quoted := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.Clean(strings.TrimSpace(path))
		if path == "" || path == "." {
			continue
		}
		quoted = append(quoted, "`"+path+"`")
	}
	if len(quoted) == 0 {
		return
	}
	text := strings.Join(quoted, " ")
	if strings.TrimSpace(c.draft) == "" {
		c.draft = text
	} else {
		c.draft = strings.TrimRight(c.draft, "\n") + "\n" + text
	}
	c.focus = true
}
