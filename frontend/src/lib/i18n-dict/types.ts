/** 翻译字典条目：同一 key 的中英文文案。 */
export type DictEntry = { zh: string; en: string };

export type Dict = Record<string, DictEntry>;
