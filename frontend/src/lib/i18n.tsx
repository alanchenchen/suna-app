import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { DICT } from "./i18n-dict";

/**
 * 轻量 i18n：中英文双语，无第三方依赖。
 * - 语言检测：localStorage 偏好 > 浏览器语言（navigator.language）
 * - 切换后持久化，界面即时生效（React state 驱动重渲染）
 */

export type Locale = "zh" | "en";

const STORAGE_KEY = "suna-locale";

/** 检测系统语言：浏览器语言前缀匹配 zh → 中文，否则英文。 */
export function detectLocale(): Locale {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (saved === "zh" || saved === "en") return saved;
  } catch {
    // localStorage 不可用时回落到浏览器语言。
  }
  return navigator.language.toLowerCase().startsWith("zh") ? "zh" : "en";
}

export function saveLocale(locale: Locale) {
  try {
    window.localStorage.setItem(STORAGE_KEY, locale);
  } catch {
    // 持久化失败不影响本次会话。
  }
}

export type Translate = (
  key: string,
  params?: Record<string, string | number>,
) => string;

/** 翻译实现：取当前 locale 文案，替换 {param} 占位符；缺失时回退中文。 */
function translate(
  locale: Locale,
  key: string,
  params?: Record<string, string | number>,
) {
  let text = DICT[key]?.[locale] ?? DICT[key]?.zh ?? key;
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replaceAll(`{${name}}`, String(value));
    }
  }
  return text;
}

const LocaleContext = createContext<{
  locale: Locale;
  t: Translate;
  changeLocale: (locale: Locale) => void;
}>({
  locale: "zh",
  t: (key) => key,
  changeLocale: () => undefined,
});

// 模块级当前语言：供非组件模块（sessionActions/runtimeEvents 等）做 toast/
// 错误文案翻译。由 LocaleProvider 同步维护，避免这些模块依赖 React context。
let currentLocale: Locale = "zh";

/** 非组件模块取当前语言（只读）。 */
export function getCurrentLocale(): Locale {
  return currentLocale;
}

/** 非组件模块用模块级语言翻译（与 useT 同一字典）。 */
export function t(
  key: string,
  params?: Record<string, string | number>,
): string {
  return translate(currentLocale, key, params);
}

/** 全局语言 Provider：应用壳包裹后，任意组件用 useT() 取翻译函数。 */
export function LocaleProvider({ children }: { children: ReactNode }) {
  const [locale, setLocale] = useState<Locale>(detectLocale);
  useEffect(() => {
    document.documentElement.lang = locale;
    currentLocale = locale;
  }, [locale]);
  const changeLocale = useCallback((next: Locale) => {
    setLocale(next);
    saveLocale(next);
  }, []);
  const t = useMemo<Translate>(
    () => (key, params) => translate(locale, key, params),
    [locale],
  );
  return (
    <LocaleContext.Provider value={{ locale, t, changeLocale }}>
      {children}
    </LocaleContext.Provider>
  );
}

/** 组件内取翻译函数。 */
export function useT(): Translate {
  return useContext(LocaleContext).t;
}

/** 组件内取当前语言。 */
export function useLocale(): Locale {
  return useContext(LocaleContext).locale;
}

/** 组件内取语言切换函数。 */
export function useChangeLocale() {
  return useContext(LocaleContext).changeLocale;
}

/** 兼容旧调用：createTranslator(locale) 仍可用（含插值参数）。 */
export function createTranslator(locale: Locale): Translate {
  return (key, params) => translate(locale, key, params);
}
