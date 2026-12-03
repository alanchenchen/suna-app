package app

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

func readConnectionConfig(ctx context.Context, conn *runtime.Conn) (*protocol.ConfigParams, error) {
	raw, err := conn.Call(ctx, protocol.MethodConfigGet, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", protocol.MethodConfigGet, err)
	}
	config, err := decodeConnectionConfig(raw)
	if err != nil {
		return nil, &runtime.Error{Kind: runtime.ErrIncompatible, Err: fmt.Errorf("decode %s result: %w", protocol.MethodConfigGet, err)}
	}
	return config, nil
}

// decodeConnectionConfig 只接受完整的配置快照。Runtime 没有模型时可能把
// nil slice 编码成 null；缺少 models 字段或整个结果为 null 不是空配置。
func decodeConnectionConfig(raw json.RawMessage) (*protocol.ConfigParams, error) {
	var wire struct {
		protocol.ConfigParams
		Models      json.RawMessage `json:"models"`
		ActiveModel *string         `json:"active_model"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	if len(wire.Models) == 0 || wire.ActiveModel == nil {
		return nil, fmt.Errorf("configuration is missing models or active_model")
	}
	if err := json.Unmarshal(wire.Models, &wire.ConfigParams.Models); err != nil {
		return nil, err
	}
	wire.ConfigParams.ActiveModel = *wire.ActiveModel
	return &wire.ConfigParams, nil
}
