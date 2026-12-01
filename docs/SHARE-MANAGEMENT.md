# 分享管理

文件管理负责选中文件、创建链接或读取蓝奏外链。分享记录页提供本机回执、云端分享和蓝奏目录分享。

| 网盘 | 文件管理 | 已有分享 |
| --- | --- | --- |
| 夸克 | 创建普通或合并分享，设置新链接的提取码及期限 | 分页浏览、读取链接、查看受限文件、单项或批量撤销 |
| 123 云盘 | 创建免费或付费分享。免费分享支持合并，付费分享遵循平台审核 | 免费和付费分别浏览。支持读取、撤销，以及符合条件的主题和下载设置编辑。免费分享可编辑有效期 |
| 百度网盘 | 创建普通或合并分享，设置新链接的提取码及期限 | 分页浏览、读取、编辑期限、激活冻结链接和撤销 |
| 光鸭 | 创建普通或合并分享 | 分页浏览、读取、编辑符合条件的提取码与有效期，以及撤销 |
| 蓝奏云 | 读取文件和文件夹的原外链 | 按目录读取、复制和编辑提取码，支持从本机回执定位原目录 |
| 诚通网盘（网页登录） | 创建单项分享，链接和随机提取码由诚通生成 | 网页端未提供分享列表或撤销入口，MultiPan 不读取已有分享 |
| 诚通 WebDAV 与通用 WebDAV | 使用各自的文件管理功能 | 公开分享需要服务商提供独立授权 |

## 需要新链接时

在「分享记录 → 本机操作记录」找到创建回执，点击「重新分享」。MultiPan 会打开原目录并核对原项目，全部匹配后直接打开设置窗口。合并分享沿用原项目范围，生成一条链接。确认前可调整提取码和有效期。原来设置了提取码时，窗口默认启用保护并生成新码。123 付费分享沿用原金额作为初始值，并重新确认提交审核。

原项目变更时请使用「打开原文件目录」检查。百度回执需要保存原文件 ID 才能进入重新分享。提交结果待核对时，通过新回执检查原请求。网盘返回相同链接时，窗口会明确显示。重新分享成功且新旧链接可区分时，可从新回执点击「撤销旧链接」。确认窗口同时显示要撤销和要保留的链接，提交前会核对两者。更早的重新分享回执未保存新旧关联，仍可在云端分享中处理旧链接。

旧链接撤销回执显示在新分享记录上，重新打开页面或重启后仍可查看。状态待确认时，点击「检查旧链接撤销结果」只读核对。重新分享或撤销仍依赖原回执时，清理筛选记录会保留它。本机回执中的链接和提取码是上次记录的读取结果。使用「检查原结果」可只读核对支持的回执。处理中的或待确认的操作先核对结果，再决定后续操作。

## 待确认的服务商能力

- **夸克**已有链接的提取码和期限修改：网页端不支持。官方帮助只列出创建时的设置项和历史分享状态筛选。[夸克使用手册](https://www.quark.cn/documents/help/file-share)
  已核对的官方 CloudDrive 技能文档只列出创建分享、分享详情、分享内搜索和已转存分享的更新列表，没有修改已有分享设置的命令。[夸克 CloudDrive 分享文档](https://github.com/quark-clouddrive/quarkclouddrive_offical/blob/main/skills/quarkclouddrive/references/file-share.md)
  2026-11-28 按公开源码穷举：第三方封装只有创建、分享详情、`share/password`（换链接口令，入参仅 `share_id`）、撤销，`share/update|edit|modify` 零命中。
  2026-11-30 真实账号实测：登录后分享列表项的菜单只有「复制链接 / 取消分享 / 查看链接/提取码」，没有编辑入口；当前网页 bundle `cloud-drive-web/4.6.9` 的 `/1/clouddrive/share/` 下只有 `batch`、`delete`、`invalid/file/list`、`mypage/detail`、`notify/follow`、`password`、`password/batch`、`sharepage/*`、`update_list`、`update_record/delete`，没有修改提取码或期限的写入接口。`share/password` 重新生成链接口令（入参 `share_id`），不是改提取码，也不改期限。结论：维持不支持，若后续官方开放再复核。
- **123 云盘**已有链接的提取码和已发布付费内容改价需要可确认的写入接口。当前网页更新请求包含主题、期限、下载权限、流量，以及适用的普通分享游客单价。[123 网页分享设置实现](https://statics.123pan.com/123pan-resources/prod/dist/src_pages_ShareList_ShareList_tsx.44c550a8f80136723960.1794308315.chunk.js)
  2026-11-28 在网页端脚本里定位到分享更新与撤销的具体请求，与现有实现一致：更新为 `PUT /restful/goapi/v1/share/update`，请求体含 `shareId`、`expiration`、`shareName`、`trafficSwitch`、`isTraffic`、`isTrafficLimit`、`trafficLimitNumber`、`trafficLimitNumberUnit`，以及普通分享可选的 `noLoginStdAmount`；撤销为 `POST /share/delete`，请求体含 `driveId`、`shareInfoList[{shareId}]`、`isPayShare`、`event: "shareCancel"`、`operatePlace`。编辑弹窗表单里没有提取码字段，因此**改提取码**仍无依据，待真实账号抓包。
  2026-12-01 真实账号实测：「分享链接设置」弹窗可改有效期与「下载付费」的文件体积单价，分享形式一栏灰字提示「分享形式不支持修改，如有需要请重新发起分享」，没有提取码输入项。把单价改为 0.1 后发出 `PUT https://api.123278.com/b/api/restful/goapi/v1/share/update`，JSON 体为 `{"shareId":"79707449","expiration":"2099-12-12T08:00:00+08:00","shareName":"dsa","trafficSwitch":1,"trafficLimitSwitch":1,"trafficLimit":0,"noLoginStdAmount":10}`，返回 `{"code":0,"message":"ok",…}`；回读 `GET /b/api/share/list` 同一行由 `noLoginStdAmount:0,"noLoginStdAmountDesc":"默认"` 变为 `noLoginStdAmount:10,"noLoginStdAmountDesc":"￥0.10/G"`。该字段是**分/GB**（10–200 对应 0.10–2.00 元/GB），属于普通分享的游客下载付费，与内容付费 `payAmount` 不是同一模型。MultiPan 当前只在编辑时保留原单价、不提供改价入口；按 2026-12-01 用户决定「只记录，不接入」，界面继续保持现有限期/主题/下载权限/流量上限编辑。
- **百度网盘**个人版已有链接的**提取码**修改仍无依据；**期限**修改已由真实账号抓包确认并已实现。网页实现中还可核对链接激活。[百度个人版网页实现](https://nd-static.bdstatic.com/m-static/v20-main/home/js/home.ab023ea6.js)
  2026-11-28 按分享管理页面的脚本穷举 `/share/*`：确认撤销 `POST /share/cancel`（`shareid_list`）、列表 `GET /share/record`，以及 `POST /share/mexpire`（form-urlencoded）的调用点与参数。
  2026-11-30 真实账号实测：「分享记录」页把「永久有效」改为「7 天」后发出 `POST https://pan.baidu.com/share/mexpire?app_id=250528&channel=chunlei&clienttype=0&web=1`，form 体为 `share_id=<纯数字>&expire_time=<Unix 秒>&op_expire_days=7`；改回永久为 `expire_time=-1&op_expire_days=-1`。成功响应 `{"ExpireDate":"2026-12-07 12:49:15","ExpireTime":1796618955,"ExpireType":0,"errno":0,…}`，永久时 `ExpireDate:""`、`ExpireTime:0`、`ExpireType:1`。实现位置 `internal/transfer/share_settings_baidu.go:41`，与该抓包一致；回读核对用 `share/record` 的 `expiredType/expiredTime`。提取码列只有显示/隐藏按钮，前端脚本中也没有修改提取码的写入，维持不改提取码。
- **蓝奏云**完整的已发布分享列表及独立撤销需要可确认的接口。现有目录入口展示文件或文件夹外链。[蓝奏帮助](https://www.lanzou.com/q/zh/wt.htm)
  2026-11-30 复核两个公开实现：[zaxtyson/LanZouCloud-API](https://github.com/zaxtyson/LanZouCloud-API/blob/master/lanzou/api/core.py) 只有分享密码开关（文件夹 `task=16`、文件 `task=23`）与按 ID 读取分享信息，没有“我的分享”列表或撤销命令；[Alist 蓝奏驱动](https://github.com/AlistGo/alist/blob/main/drivers/lanzou/util.go) 同样只解析分享页。结论：保持按目录读取外链；要新增列表或撤销，需在蓝奏网页端确认对应请求。
  2026-11-30 真实账号实测：登录 `up.woozooo.com/mydisk.php` 的文件列表后没有“我的分享/已发布分享”入口；对文件夹执行分享只发出 `POST /doupload.php task=18&folder_id=…`，返回 `{"zt":1,"info":{"name":…,"pwd":"brjg","onof":"1","is_newd":"https://<自定义域名>","new_url":"https://<域名>/b0rblfvgh"}}`，与现有 `internal/transfer/share_lanzou.go:328` 的读取实现一致；文件菜单只有“密码选项”开关，没有列表或撤销入口。结论维持：蓝奏分享只能按目录读取与改密码，不提供独立撤销。

完整取证记录（含每条命中的文件位置与失败记录）见 `docs/drafts/share-write-apis.md`，该目录不随仓库发布。要解锁剩余能力（夸克改提取码/期限、123 改提取码、百度改提取码）需要在该网盘网页端真实操作一次对应修改，再把请求头与请求体发来；123 的游客下载单价（`noLoginStdAmount`，分/GB）已有真实抓包，但按 2026-12-01 决定只记录、暂不接入界面。

## 诚通网盘分享

使用诚通网盘网页登录账号时，可在文件管理里对当前目录的单个文件或文件夹创建分享。实现只提交一个项目，请求与诚通网页版一致：`POST https://api.ctfile.com/home/file/share/create-individual-links`，JSON 体 `workspace_id`、`ids`（文件夹为 `d<数字>`，文件为 `f<数字>`），复用账号已有的 Bearer 令牌。

- 返回 `data.share_links[0].url`（形如 `https://url65.ctfile.com/d/<owner>-<id>-<token>?p=<提取码>`）和 `data.share_links[0].passcode`。与网页版一致，链接保留 `p` 参数，打开链接无需再手动输入提取码；提取码同时单独显示并随「复制完整分享信息」附带。
- 提取码由诚通随机生成，有效期由诚通决定，MultiPan 不提交也不支持设置这两项。
- 同一项目再次提交返回同一链接和提取码，行为幂等；但 MultiPan 仍按创建处理，结果待确认时不会自动重试。
- 诚通网页端只有 `create-individual-links` 和 `push-individual-links` 两个分享写接口，没有列表、撤销或修改设置接口，因此 MultiPan 不提供诚通已有分享的读取和撤销。
- 只支持诚通网页登录账号；WebDAV 形式的诚通账号没有对应网页会话，继续不参与分享。
- 真实账号验收（2026-12-01）：应用内创建成功，结果链接自带 `?p=`，直接打开可用；复制完整信息同时给出提取码。
