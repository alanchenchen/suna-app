/**
 * Runtime 公开协议的基础类型（与 Suna Runtime docs/protocol 对齐）。
 * 由 runtimeTypes 入口统一导出，其余协议类型分片共享此处的 JSON 与握手类型。
 */

export type JSONPrimitive = string | number | boolean | null;
export type JSONValue =
  JSONPrimitive | JSONValue[] | { [key: string]: JSONValue };
export type JSONRecord = Record<string, JSONValue>;

export type RuntimeCatalog = {
  methods: string[];
  notifications: string[];
  features: string[];
};

export type RuntimeHello = {
  runtime_version: string;
  transport: string;
  catalog: RuntimeCatalog;
  content_sources: Record<string, boolean>;
  limits?: Record<string, number>;
  metadata?: JSONRecord;
};

export type AttachmentRef = {
  kind: "path" | "url" | "attachment";
  path?: string;
  url?: string;
  mime_type?: string;
  name?: string;
  size?: number;
};

export type MessagePart =
  { type: "text"; text: string } | { type: "image"; source: AttachmentRef };
