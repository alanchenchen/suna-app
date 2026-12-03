package app

import "encoding/json"

// jsonUnmarshal 是 encoding/json 的薄包装，便于测试替换。
var jsonUnmarshal = json.Unmarshal
