import { useState } from "react";
import { ConfirmDialog } from "../../components/ui/ConfirmDialog";
import { useT } from "../../lib/i18n";
import type { ConfigModel } from "../../lib/runtimeBridge";
import { ModelForm } from "./ModelForm";
import {
  EMPTY_DRAFT,
  draftToModel,
  fromModel,
  modelRef,
  type ModelDraft,
} from "./modelDraft";
import type { SettingsTabProps } from "./RuntimeSettings";

/** 模型 Tab：列表 + 新增/编辑（对齐 TUI 表单）+ 删除 + 激活（设计 §10.2）。 */
export function ModelsTab({
  cap,
  config,
  onConfig,
  rpc,
  modelDiscovery,
  discoverModels,
}: SettingsTabProps) {
  const t = useT();
  const [editing, setEditing] = useState<ConfigModel | "new" | undefined>();
  const [draft, setDraft] = useState<ModelDraft>(EMPTY_DRAFT);
  const [error, setError] = useState<string>();
  const [discovering, setDiscovering] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<ConfigModel>();

  function startEdit(model: ConfigModel | "new") {
    setError(undefined);
    setDraft(model === "new" ? EMPTY_DRAFT : fromModel(model));
    setEditing(model);
  }

  async function discover() {
    if (!draft.provider.trim() || discovering || !discoverModels) return;
    setDiscovering(true);
    try {
      await discoverModels(draft.provider.trim());
    } finally {
      setDiscovering(false);
    }
  }

  function pickDiscovered(modelName: string) {
    setDraft((value) => ({ ...value, model: modelName }));
  }

  async function save() {
    if (!draft.provider.trim() || !draft.model.trim()) {
      setError(t("models.error.required"));
      return;
    }
    if (!draft.base_url.trim()) {
      setError(t("models.error.endpoint"));
      return;
    }
    try {
      const next = await rpc("config.set", {
        action: "upsert_model",
        model: draftToModel(draft),
        api_key: draft.api_key.trim() || undefined,
      });
      onConfig(next);
      setEditing(undefined);
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : t("models.error.save"),
      );
    }
  }

  async function remove(model: ConfigModel) {
    // 确认已上移到 ConfirmDialog：这里只执行删除。
    const hasKey = model.has_api_key;
    try {
      const next = await rpc("config.set", {
        action: "delete_model",
        model_ref: modelRef(model),
        delete_api_key: hasKey,
      });
      onConfig(next);
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : t("models.error.delete"),
      );
    }
  }

  async function activate(model: ConfigModel) {
    try {
      const next = await rpc("config.set", {
        action: "activate_model",
        active_model: modelRef(model),
      });
      onConfig(next);
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : t("models.error.activate"),
      );
    }
  }

  if (!config) return null;
  const activeRef = config.active_model;

  return (
    <div className="grid gap-4">
      <div className="flex items-center justify-between">
        <h3 className="m-0 text-[13px] font-extrabold text-ink">
          {t("models.title")}
        </h3>
        <button
          className="cursor-pointer rounded-lg bg-blue px-3 py-1.5 text-[12px] font-bold text-white transition-colors duration-150 hover:bg-blue-strong"
          onClick={() => startEdit("new")}
          type="button"
        >
          {t("models.add")}
        </button>
      </div>

      {editing ? (
        <ModelForm
          cap={cap}
          discovering={discovering}
          draft={draft}
          editing={editing}
          error={error}
          modelDiscovery={modelDiscovery}
          onCancel={() => setEditing(undefined)}
          onDiscover={() => void discover()}
          onDraft={setDraft}
          onPickDiscovered={pickDiscovered}
          onSubmit={() => void save()}
        />
      ) : (
        config.models.map((model) => {
          const ref = modelRef(model);
          const active = ref === activeRef;
          return (
            <div
              className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-b border-line py-2.5 text-[13px]"
              key={ref}
            >
              <span className="min-w-0 flex-1 basis-48">
                <span className="flex min-w-0 items-center gap-1.5">
                  <strong className="min-w-0 break-all text-ink">{ref}</strong>
                  {active && (
                    <span className="rounded-sm bg-green-soft px-1.5 py-px text-[10px] font-bold text-green">
                      {t("models.inUse")}
                    </span>
                  )}
                </span>
                <small className="mt-0.5 block truncate text-[11px] font-normal text-ink-muted">
                  {model.protocol}
                  {model.base_url ? ` · ${model.base_url}` : ""}
                  {model.context_window ? ` · ${model.context_window} ctx` : ""}
                </small>
              </span>
              <span className="flex shrink-0 items-center gap-2">
                {!active && (
                  <button
                    className="cursor-pointer text-[11px] font-bold text-blue-strong transition-opacity duration-150 hover:opacity-75"
                    onClick={() => void activate(model)}
                    type="button"
                  >
                    {t("models.setDefault")}
                  </button>
                )}
                <button
                  className="cursor-pointer text-[11px] font-bold text-ink-muted transition-opacity duration-150 hover:text-ink"
                  onClick={() => startEdit(model)}
                  type="button"
                >
                  {t("models.edit")}
                </button>
                <button
                  className="cursor-pointer text-[11px] font-bold text-rose transition-opacity duration-150 hover:opacity-75"
                  onClick={() => setPendingDelete(model)}
                  type="button"
                >
                  {t("models.delete")}
                </button>
              </span>
            </div>
          );
        })
      )}
      {!editing && config.models.length === 0 && (
        <p className="text-[13px] text-ink-muted">{t("models.empty")}</p>
      )}
      <ConfirmDialog
        busy={false}
        confirmLabel={t("models.delete")}
        danger
        description={
          pendingDelete?.has_api_key
            ? t("models.deleteConfirm", {
                name: pendingDelete ? modelRef(pendingDelete) : "",
              })
            : t("models.deleteConfirmSimple", {
                name: pendingDelete ? modelRef(pendingDelete) : "",
              })
        }
        onConfirm={() => {
          if (pendingDelete) void remove(pendingDelete);
          setPendingDelete(undefined);
        }}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(undefined);
        }}
        open={Boolean(pendingDelete)}
        title={t("models.deleteTitle")}
      />
    </div>
  );
}
