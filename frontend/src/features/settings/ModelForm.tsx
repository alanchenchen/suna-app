/**
 * 模型新增 / 编辑表单：字段布局对齐 TUI 表单，含 Provider 模型发现。
 * 提交与 RPC 由 ModelsTab 负责，本组件只维护草稿交互。
 */

import { Select } from "../../components/ui/Select";
import { useT } from "../../lib/i18n";
import type { ConfigModel } from "../../lib/runtimeBridge";
import { PROTOCOLS, type ModelDraft } from "./modelDraft";

type ModelFormProps = {
  cap: (feature: string) => boolean;
  discovering: boolean;
  draft: ModelDraft;
  /** 编辑中的模型；"new" 表示新增（决定 API key 占位文案）。 */
  editing: ConfigModel | "new";
  error?: string;
  modelDiscovery?: Record<
    string,
    { models?: string[]; error_message?: string }
  >;
  onCancel: () => void;
  onDiscover: () => void;
  onDraft: (next: ModelDraft) => void;
  onPickDiscovered: (name: string) => void;
  onSubmit: () => void;
};

export function ModelForm({
  cap,
  discovering,
  draft,
  editing,
  error,
  modelDiscovery,
  onCancel,
  onDiscover,
  onDraft,
  onPickDiscovered,
  onSubmit,
}: ModelFormProps) {
  const t = useT();
  const provider = draft.provider.trim();
  const discovered = modelDiscovery?.[provider];

  return (
    <form
      className="grid gap-3 rounded-xl border border-blue/30 bg-blue-soft/25 p-3.5"
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
    >
      <div className="grid grid-cols-2 gap-2.5">
        <Field
          label="Provider"
          onChange={(value) => onDraft({ ...draft, provider: value })}
          required
          value={draft.provider}
        />
        <label className="grid gap-1 text-[11px] font-bold text-ink-soft">
          {t("models.protocol")}
          <Select
            ariaLabel={t("models.protocol")}
            onValueChange={(value) => onDraft({ ...draft, protocol: value })}
            options={PROTOCOLS.map((value) => ({ value, label: value }))}
            value={draft.protocol}
          />
        </label>
      </div>
      <Field
        label={t("models.modelName")}
        onChange={(value) => onDraft({ ...draft, model: value })}
        required
        value={draft.model}
      />
      {provider && (
        <div className="flex items-center gap-2">
          <button
            className="cursor-pointer rounded-lg border border-blue/30 bg-blue-soft/30 px-2.5 py-1.5 text-[11px] font-bold text-blue-strong transition-colors duration-150 hover:bg-blue-soft/50 disabled:cursor-not-allowed disabled:opacity-45"
            disabled={discovering}
            onClick={onDiscover}
            type="button"
          >
            {discovering ? t("models.discovering") : t("models.discover")}
          </button>
          {discovering && (
            <small className="text-[11px] text-ink-muted">
              {t("models.discoverHint")}
            </small>
          )}
        </div>
      )}
      {!discovering && discovered?.models?.length ? (
        <div className="flex flex-wrap gap-1.5 rounded-lg border border-line bg-surface-raised p-2">
          {discovered.models.map((name) => (
            <button
              className="cursor-pointer rounded-[6px] border border-line bg-surface-solid px-2 py-1 text-[11px] font-semibold text-ink transition-colors duration-150 hover:border-blue/40 hover:text-blue-strong"
              key={name}
              onClick={() => onPickDiscovered(name)}
              type="button"
            >
              {name}
            </button>
          ))}
        </div>
      ) : null}
      {!discovering && discovered?.error_message && (
        <small className="text-[11px] font-semibold text-rose">
          {discovered.error_message}
        </small>
      )}
      <Field
        label="Endpoint"
        onChange={(value) => onDraft({ ...draft, base_url: value })}
        placeholder="https://api.example.com"
        required
        value={draft.base_url}
      />
      <Field
        label="API Key"
        onChange={(value) => onDraft({ ...draft, api_key: value })}
        placeholder={
          editing !== "new" && editing.has_api_key
            ? t("models.endpointKeep")
            : t("models.endpointOptional")
        }
        type="password"
        value={draft.api_key}
      />
      {/* auth_mode：由 catalog.features 控制可见性（协议 §8）。
          bearer 需要 config.model.auth_mode.bearer，both 需要 both。 */}
      {(cap("config.model.auth_mode.bearer") ||
        cap("config.model.auth_mode.both")) && (
        <label className="grid gap-1 text-[11px] font-bold text-ink-soft">
          {t("models.authMode")}
          <Select
            ariaLabel={t("models.authMode")}
            onValueChange={(value) => onDraft({ ...draft, auth_mode: value })}
            options={[
              { value: "default", label: t("models.authModeDefault") },
              ...(cap("config.model.auth_mode.bearer")
                ? [{ value: "bearer", label: "Bearer" }]
                : []),
              ...(cap("config.model.auth_mode.both")
                ? [{ value: "both", label: "Both" }]
                : []),
            ]}
            value={draft.auth_mode}
          />
        </label>
      )}
      <div className="grid grid-cols-2 gap-2.5">
        <Field
          label="Context Window"
          onChange={(value) => onDraft({ ...draft, context_window: value })}
          placeholder="128000"
          type="number"
          value={draft.context_window}
        />
        <Field
          label="Max Output"
          onChange={(value) => onDraft({ ...draft, max_output_tokens: value })}
          placeholder="8192"
          type="number"
          value={draft.max_output_tokens}
        />
      </div>
      <Field
        label={t("models.strengths")}
        onChange={(value) => onDraft({ ...draft, strengths: value })}
        value={draft.strengths}
      />
      <Field
        label={t("models.subtaskFor")}
        onChange={(value) => onDraft({ ...draft, subtask_for: value })}
        value={draft.subtask_for}
      />
      {error && (
        <small className="text-[12px] font-semibold text-rose">{error}</small>
      )}
      <div className="flex justify-end gap-2">
        <button
          className="cursor-pointer rounded-lg border border-line bg-surface px-3 py-1.5 text-[12px] font-bold text-ink-soft transition-colors duration-150 hover:bg-surface-subtle"
          onClick={onCancel}
          type="button"
        >
          {t("models.cancel")}
        </button>
        <button
          className="cursor-pointer rounded-lg bg-blue px-3 py-1.5 text-[12px] font-bold text-white transition-colors duration-150 hover:bg-blue-strong"
          type="submit"
        >
          {t("models.save")}
        </button>
      </div>
    </form>
  );
}

/** 表单字段：统一 label + input 形态。 */
function Field({
  label,
  value,
  onChange,
  placeholder,
  required,
  type = "text",
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  required?: boolean;
  type?: string;
}) {
  return (
    <label className="grid gap-1 text-[11px] font-bold text-ink-soft">
      {label}
      <input
        className="rounded-lg border border-line bg-surface-raised px-2.5 py-2 text-[12px] text-ink focus:border-blue/50 focus:ring-2 focus:ring-blue/25 focus:outline-none"
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        required={required}
        type={type}
        value={value}
      />
    </label>
  );
}
