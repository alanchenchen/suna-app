package ui

import (
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/egoist/mygo/ui"
)

// windowDrop 让整个窗口接住拖入的文件。
//
// 结果与落点无关：图片进附件，其余（含目录）转成路径文本。
// 输入卡自己也是拖放目标，MyGo 取最内层，两边走同一个 acceptDrop。
func (s *Screen) windowDrop(root ui.Element) {
	s.windowDragOver = root.FileDragOver()
	dropped := root.DroppedFiles()
	if len(dropped) == 0 {
		return
	}
	c := s.composer
	if c.busy() || s.app.Status() != app.StatusReady {
		return
	}
	c.acceptDrop(dropped)
}

// acceptDrop 把拖入的文件分派到附件或草稿。
//
// 图片进附件（模型直接看图）；其余文件与目录转成路径文本，
// 模型自己用工具读。目录也接受：“看看这个项目”是合理诉求。
func (c *Composer) acceptDrop(paths []string) {
	var images, others []string
	for _, path := range paths {
		if isImagePath(path) {
			images = append(images, path)
			continue
		}
		others = append(others, path)
	}
	if len(images) > 0 {
		c.addImages(imageAttachments(images))
	}
	if len(others) > 0 {
		c.insertPaths(others)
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
