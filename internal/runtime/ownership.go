package runtime

// Ownership 表示 Runtime 发现结果的优先级，不证明安装历史。
type Ownership uint8

const (
	// OwnershipNone 本机没有 Runtime。
	OwnershipNone Ownership = iota
	// OwnershipUser 用户自己装的 Runtime（在 PATH 或常见安装位置）。
	// 卸载 App 时不得触碰。
	OwnershipUser
	// OwnershipApp 从托管位置发现的 Runtime（在 ~/.suna/suna）。
	// 卸载额外要求安装收据。
	OwnershipApp
)

// Detect 判断本机 Runtime 的归属。
//
// 顺序即优先级：PATH 与常见安装位置都算用户自己装的；只有都不存在、
// 而托管目录里有，才判定为 App 装。这与 Discover 的探测顺序一致，
// 保证"用户手动装过就永远不覆盖"。
func Detect() (Ownership, string) {
	if path, err := lookPath("suna"); err == nil {
		return OwnershipUser, path
	}
	for _, candidate := range wellKnownPaths() {
		if isExecutable(candidate) {
			return OwnershipUser, candidate
		}
	}
	if managed := managedBinaryPath(); managed != "" && isExecutable(managed) {
		return OwnershipApp, managed
	}
	return OwnershipNone, ""
}

// DataDir 返回 Runtime 数据目录（~/.suna）。
//
// App 与 TUI 共用同一个目录：配置、记忆、Skill、主题都在这里，
// 不额外引入第二个数据根。
func DataDir() string {
	home, err := userHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return home + string(pathSeparator) + ".suna"
}
