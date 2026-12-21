package ui

import "github.com/alanchenchen/suna-app/internal/protocol"

// supportsTemperature 按 runtime.hello 的 catalog 决定是否展示采样温度。
//
// 旧 Runtime 不保存该字段，展示输入只会让用户以为存进去了。
func (w *ModelWizard) supportsTemperature() bool {
	return w.hello != nil && w.hello.Catalog.HasFeature(protocol.FeatureModelTemperature)
}
