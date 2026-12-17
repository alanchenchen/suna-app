package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

func (a *App) Config() *protocol.ConfigParams {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config
}

// LoadConfig 读取配置并缓存。
func (a *App) LoadConfig(ctx context.Context, hello *protocol.HelloResult) error {
	_, err := a.callConfig(ctx, hello, protocol.MethodConfigGet, nil)
	return err
}

func (a *App) SetActiveModel(ctx context.Context, hello *protocol.HelloResult, modelRef string) error {
	params := protocol.ConfigSetParams{
		Action:      protocol.ConfigActionActivate,
		ActiveModel: modelRef,
	}
	config, err := a.callConfig(ctx, hello, protocol.MethodConfigSet, params)
	if err == nil && config.ActiveModel != modelRef {
		return fmt.Errorf("runtime did not activate the requested model")
	}
	return err
}

// SaveModel 新增模型与可选的新凭据；按需在同一个事务中设为默认模型。
// 未提供新凭据时，Runtime 继续使用该 provider 的已保存凭据。
func (a *App) SaveModel(ctx context.Context, hello *protocol.HelloResult, before *protocol.ConfigParams, model protocol.ConfigModelInput, apiKey string, makeDefault bool) error {
	model.Provider, model.Model = strings.TrimSpace(model.Provider), strings.TrimSpace(model.Model)
	if model.Provider == "" || model.Model == "" {
		return fmt.Errorf("provider and model are required")
	}
	ref := (protocol.ConfigModel{Provider: model.Provider, Model: model.Model}).Ref()
	params := protocol.ConfigSetParams{
		Action: protocol.ConfigActionUpsertModel,
		Model:  &model,
		APIKey: strings.TrimSpace(apiKey),
	}
	// Runtime 的 upsert 在 active_model 为空时自动激活第一个模型；除非用户
	// 显式勾选，否则不要覆盖已经配置的默认模型。
	if makeDefault {
		params.ActiveModel = ref
	}
	config, err := a.callConfigIf(ctx, hello, protocol.MethodConfigSet, params, func(current *protocol.ConfigParams) error {
		if !SameModelProvider(before, current, model.Provider) {
			return ErrModelConfigChanged
		}
		if _, exists := ModelByRef(current, ref); exists {
			return ErrModelConfigChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, saved := range config.Models {
		if saved.Ref() == ref && (!makeDefault || config.ActiveModel == ref) &&
			(model.Reasoning == nil || sameReasoning(model.Reasoning, saved.Reasoning)) &&
			// 填了温度却未被回读，说明 Runtime 不认识这个字段；不当作保存成功。
			(model.Temperature == nil || sameTemperature(model.Temperature, saved.Temperature)) &&
			matchesModelList(model.Strengths, saved.Strengths) && matchesModelList(model.SubtaskFor, saved.SubtaskFor) {
			return nil
		}
	}
	return fmt.Errorf("runtime did not confirm the requested model configuration")
}

// callConfig 使用 config.set 自带的完整配置响应，避免已保存成功后因另一次
// config.get 失败而报告保存失败。请求期间已有推送时，不用旧响应覆盖它。
func (a *App) callConfig(ctx context.Context, hello *protocol.HelloResult, method string, params any) (*protocol.ConfigParams, error) {
	return a.callConfigIf(ctx, hello, method, params, nil)
}

func (a *App) callConfigIf(ctx context.Context, hello *protocol.HelloResult, method string, params any, check func(*protocol.ConfigParams) error) (*protocol.ConfigParams, error) {
	// 多个模型窗口可能同时提交。先串行化检查和写入，再读取最新快照，
	// 避免两个窗口同时把同一个 provider/model 当作新条目。
	if method == protocol.MethodConfigSet {
		operation, unlock, err := a.lockOperation(ctx)
		if err != nil {
			return nil, err
		}
		defer unlock()
		ctx = operation
	}
	a.mu.RLock()
	conn, previous, current := a.conn, a.config, a.hello
	a.mu.RUnlock()
	// 从同一锁下捕获窗口所用的连接，不让后台操作在重连后落到另一条连接。
	if conn == nil || hello == nil || current != hello {
		return nil, errNotConnected
	}
	if check != nil {
		if err := check(previous); err != nil {
			return nil, err
		}
	}
	if !hello.Catalog.HasMethod(method) {
		return nil, fmt.Errorf("runtime does not support %s", method)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := conn.Call(ctx, method, params)
	if err != nil {
		return nil, err
	}
	config, err := decodeConnectionConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s response: %w", method, err)
	}
	a.cacheConfig(conn, previous, config)
	return config, nil
}

func (a *App) cacheConfig(conn *runtime.Conn, previous, config *protocol.ConfigParams) {
	a.mu.Lock()
	updated := a.conn == conn && a.config == previous
	if updated {
		a.config = config
	}
	a.mu.Unlock()
	if updated {
		a.notify()
	}
}
