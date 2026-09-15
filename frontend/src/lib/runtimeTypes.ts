/**
 * Runtime 公开协议的类型定义（与 Suna Runtime docs/protocol 对齐）。
 * 与 runtimeBridge.ts 分离，方便各 feature 只依赖类型。
 *
 * 类型按域分片在 lib/types/ 下维护，此处仅做统一 re-export，
 * 保证既有导入路径（lib/runtimeTypes）稳定。
 */

export * from "./types";
