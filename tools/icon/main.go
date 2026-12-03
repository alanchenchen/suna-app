// 生成打包用的图标。用法：go run ./tools/icon
package main

import (
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	appui "github.com/alanchenchen/suna-app/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	// 用空对话的 84 DIP 宠物，画布留出 1/8 的透明边距。
	petSize = 84
	canvas  = 112
	size    = 1024
)

func main() {
	out := filepath.Join("resources", "icon.png")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		log.Fatal(err)
	}
	file, err := os.Create(out)
	if err != nil {
		log.Fatal(err)
	}
	encodeErr := png.Encode(file, render())
	closeErr := file.Close()
	if encodeErr != nil {
		log.Fatal(encodeErr)
	}
	if closeErr != nil {
		log.Fatal(closeErr)
	}
	log.Printf("wrote %s (%d×%d)", out, size, size)
}

func render() *image.RGBA {
	// 直接复用 App 的静态空闲表情；透明画布不影响眼睛的浅色填充。
	pet := appui.NewPet(petSize)
	theme := appui.LightTheme()
	return ui.Render(func(c *ui.Context) {
		transparent := *c.Theme()
		transparent.Background = ui.Color{}
		c.SetTheme(&transparent)
		ui.Column(c).Fill().Center().Children(func() { pet.View(c, theme) })
	}, canvas, canvas, float32(size)/canvas)
}
