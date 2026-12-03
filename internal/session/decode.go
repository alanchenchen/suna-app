package session

import "encoding/json"

// decode 把 notification params 解码到 out；失败表示 Runtime 发来了本包不认识的
// 结构，调用方应忽略该条通知而不是中断连接。
func decode(data []byte, out any) error {
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}
