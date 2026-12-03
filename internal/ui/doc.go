// Package ui 用 MyGo 绘制应用界面。
//
// 视图是状态的纯函数：每一帧都从 app.App 的当前快照重建，不持有业务状态，
// 也不缓存跨会话的数据。时间线用 ui.List 虚拟化，只构建可见行。
//
// 外观只跟随系统亮暗，不读写 Runtime 的 config.theme（那是 TUI 的主题名）。
package ui
