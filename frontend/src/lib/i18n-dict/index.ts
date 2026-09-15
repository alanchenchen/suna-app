/**
 * 翻译字典：按域分片后合并。新增文案请在对应分片登记。
 */

import type { Dict } from "./types";
import { shell } from "./shell";
import { connect } from "./connect";
import { settings } from "./settings";
import { chat } from "./chat";
import { activity } from "./activity";
import { chrome } from "./chrome";
import { misc } from "./misc";
import { resources } from "./resources";

export const DICT: Dict = {
  ...shell,
  ...connect,
  ...settings,
  ...chat,
  ...activity,
  ...chrome,
  ...misc,
  ...resources,
};
