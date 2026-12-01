# 2026-11-30 协议检查：夸克原生盘内复制（第二轮）

本轮只读取公开资料与源码，未安装或执行其中脚本，未向真实账号发请求。

## 结论

仍不接入夸克原生盘内复制。公开资料中没有任何一处同时给出：可确认的写入端点、同名冲突策略、异步结果协议（任务号与完成状态），以及与当前网页登录凭据的兼容性。现有实现都是第三方对网页接口的复写，不能替代上述证据。

## 证据

| 来源 | 声称/行为 | 缺什么 |
| --- | --- | --- |
| [quark-clouddrive/quarkclouddrive_offical file-ops.md](https://github.com/quark-clouddrive/quarkclouddrive_offical/blob/main/skills/quarkclouddrive/references/file-ops.md)（官方 Skill） | 文件操作只有浏览、创建文件夹、移动；另有单独的「整理复制」`organize-copy`，是把匹配项复制进新建目录并消耗权益次数 | 没有「复制到指定已有目录」命令；官方未提供该能力 |
| [OpenList quark_uc driver.go](https://github.com/OpenListTeam/OpenList/blob/main/drivers/quark_uc/driver.go) | `func (d *QuarkOrUC) Copy(...) error { return errs.NotSupport }` | 驱动作者明确不实现 |
| [MichealJl/quark-nd-mcp client.go](https://github.com/MichealJl/quark-nd-mcp/blob/main/quark/client.go) | `Copy` 向 `/file/copy` POST `{action_type:1, exclude_fids:[], filelist, to_pdir_fid}`，与 `Move` 的请求体完全同形；错误只按 `status/code` 抛异常 | 未处理任务号、`finish`、同名冲突；无真实账号测试记录 |
| [zhangjingwei/kuake_cli spec.md](https://github.com/zhangjingwei/kuake_cli/blob/main/specs/architecture/spec.md) | API 索引表列出 `/file/copy` | 只有路径表，没有参数、响应或冲突语义 |
| [imeiming/quark-drive quark_cli.py](https://github.com/imeiming/quark-drive/blob/main/scripts/quark_cli.py) | `copy_files` 调 `/file/copy`，请求体与 move 同形 | 同上；0.80 轮已记录 |
| [zhaocongqi/clouddrive-auto-save quark_apis.md](https://github.com/zhaocongqi/clouddrive-auto-save/blob/main/docs/quark_apis.md) | 文件接口清单无 `/file/copy`；删除、移动均返回 `task_id` 并提供 `/task` 轮询 | 不能据此推断 copy 的返回结构 |

另查 [ali-quark-drive](https://www.npmjs.com/package/ali-quark-drive)：其 `copy` 走 Playwright 浏览器自动化，不是接口协议，不能作为协议证据。

## 若要继续，需要的最小证据

1. 用真实账号在网页端执行一次「复制到已有目录」，抓包确认端点、请求体与响应（是否 `task_id`/`finish`）。
2. 目标目录存在同名项时服务端的行为：覆盖、重命名、拒绝，还是新建副本。
3. 异步任务查询方式与终态判定（`/task` 的 `status` 值），以及失败时是否留下半成品。
4. 该接口是否受会员或权益次数限制。

以上任一项缺失，都不足以安全实现「复制到已有目录」并在失败时不重复写入。当前界面与文档继续维持「夸克暂不提供盘内复制」。

## 真实账号网页端实测（2026-11-30）

经用户授权，用独立 Edge 配置目录打开 pan.quark.cn，通过 DevTools 协议只记录网盘接口请求（排除 cookie 与 authorization），由用户手动操作。抓包与临时配置在分析后删除。

**界面**：文件右键菜单只有「打开 / 下载 / 分享 / 移动到… / 重命名 / 删除」，没有「复制」或「复制到」。截图见用户提供的 `20261130191248.webp`（未入仓）。

**流量**：314 条事件中，`/file/*` 写入类只有 `POST /1/clouddrive/file/move`，没有任何 `/file/copy` 请求。搬动文件两次（含一次同名冲突）全部落在 move 上。测试中途账号出现全屏提示「账号涉嫌违规已被封禁，暂时无法使用该功能」，文件列表不再渲染；因此本次只证明该账号网页端的行为，不代表正常账号一定相同。

**move 协议（实测）**：
- 请求：`POST https://drive-pc.quark.cn/1/clouddrive/file/move?pr=ucpro&fr=pc`，body `{"action_type":1,"to_pdir_fid":"<目标目录>","filelist":["<fid>"],"exclude_fids":[]}`。
- 成功响应：`{"status":200,"code":0,"data":{"task_id":"…","finish":true}}`，同步完成，无后续 `/task` 轮询。
- 空 `filelist`：`400 code 14001 "Bad Parameter: [current_dir_fid,filelist 不能同时为空]"`。
- 同名冲突：目标已有 `test.txt` 时，再次把同名文件移入，服务端自动改名 `test(1).txt`，不覆盖、不拒绝、不提示。这是 move 的冲突策略，不能外推到 copy。

**结论**：网页端没有复制入口，也没有复制流量；服务端是否另有未公开的复制接口仍不确定。按项目「不凭猜测开放写入接口」的约束，不实现夸克原生复制，维持现有能力限制。

核验者 Codex，2026-11-30 Asia/Shanghai；这是当时公开资料与单账号实测证据，不是服务商能力永久声明，也不构成真实账号验收。
