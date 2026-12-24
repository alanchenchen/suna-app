package timeline

import (
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

const skillLoadTool = "skill_load"

func (t *Timeline) handleSkillLoad(data []byte) {
	var p protocol.SkillLoadParams
	if decode(data, &p) != nil || strings.TrimSpace(p.Name) == "" {
		return
	}
	name := strings.TrimSpace(p.Name)
	status := ToolUnknown
	switch p.Status {
	case "loading":
		status = ToolRunning
	case "loaded":
		status = ToolDone
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	// 公开通知经由会话订阅分发，不带 session_id。没有 attach 时不能归属到时间线。
	if t.sessionID == "" {
		return
	}
	if e := t.entry(t.pendingSkills[name]); e != nil {
		if status == ToolDone {
			t.updateEntry(e, func(e *Entry) { e.ToolStatus = status })
			delete(t.pendingSkills, name)
		}
		return
	}
	// 通知无调用 ID；只在当前工具批次有唯一的同名 skill_load 时合并。
	// 多个候选时独立展示，绝不把状态写给错误的调用。
	if e := t.uniqueSkillTool(name); e != nil {
		t.updateEntry(e, func(e *Entry) {
			e.SkillName = name
			if status == ToolDone {
				e.SkillLoaded = true
			}
		})
		return
	}
	now := time.Now()
	t.finishStreaming(now)
	e := t.append(&Entry{Kind: KindSkillLoad, SkillName: name, ToolStatus: status})
	if status == ToolRunning {
		if t.pendingSkills == nil {
			t.pendingSkills = make(map[string]string)
		}
		t.pendingSkills[name] = e.ID
		// Runtime 不发送 phase=skill：技能加载需要由通知驱动展示阶段。
		if t.run == nil || t.run.Active() {
			t.setStage(StageSkill, now)
		}
	}
}

func (t *Timeline) uniqueSkillTool(name string) *Entry {
	var match *Entry
	for id := range t.activeTools {
		e := t.entry(id)
		if e == nil || e.Tool != skillLoadTool {
			continue
		}
		arg, _ := e.ToolParams["name"].(string)
		if strings.TrimSpace(arg) != name {
			continue
		}
		if match != nil {
			return nil
		}
		match = e
	}
	return match
}

// 缺少完成通知不能推断加载成功。清理未确认的加载状态，避免延续到下一个模型请求。
func (t *Timeline) finishSkillLoads() {
	for _, id := range t.pendingSkills {
		if e := t.entry(id); e != nil {
			t.updateEntry(e, func(e *Entry) { e.ToolStatus = ToolUnknown })
		}
	}
	t.pendingSkills = nil
}
