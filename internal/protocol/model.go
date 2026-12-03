package protocol

// Ref 返回模型的稳定引用，格式为 "<provider>/<model>"。
//
// 这是 session.model_ref 与 config.active_model 使用的同一格式，
// 由 Runtime 定义（internal/config/model.go）。
func (m ConfigModel) Ref() string {
	if m.Provider == "" {
		return m.Model
	}
	return m.Provider + "/" + m.Model
}
