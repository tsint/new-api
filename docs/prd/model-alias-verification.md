# 模型别名验证与快速复查

日期：2026-11-29。代码未提交，无数据库结构变更。

## 最快验证：现成的隔离实例

最新缓存优化验证实例保留运行：<http://127.0.0.1:3108>，账号 `aliasadmin`，密码 `AliasLocal2026!`。这是本地测试账号，数据库位于 `/tmp/new-api-alias-cache-e2e/gateway.db`，与原有 3000 端口实例分开。

1. 打开“渠道管理”，编辑两个渠道，确认 A 保存 `gpt-4o|provider-a,gpt-4o-mini`，B 保存 `gpt-4o|provider-b`。
2. 打开“操练场 / Playground”，模型列表应只有 `provider-a`、`provider-b`、`gpt-4o-mini`。
3. 依次选择 `provider-a` 和 `provider-b`，输入问题发送。模拟上游分别回复 `upstream=a; model=gpt-4o`、`upstream=b; model=gpt-4o`。选普通模型则回复 `upstream=a; model=gpt-4o-mini`。
4. 查看 `/tmp/new-api-alias-e2e/requests.jsonl`，核对实际收到的模型名和路径；查看“使用日志”，模型名应为用户调用的别名。
5. 渠道列表“测试”右侧的下拉按钮打开模型测试弹窗，可直接测试别名。编辑模型为 `gpt-4o|` 应被拒绝；两个不同上游名使用同一别名也应被拒绝。

截图保存在 `/tmp/new-api-alias-e2e/`，包括模型选择器、两个上游的聊天结果和渠道模型测试成功结果。测试凭据仅用于该隔离实例。

## 在新环境重新启动

先启动模拟上游（仅使用 Python 标准库，无真实供应商凭据）：

```bash
python3 bin/model_alias_mock.py 3118 /tmp/new-api-model-alias-requests.jsonl
```

另开终端，在仓库根目录构建前端和后端，然后使用独立数据目录启动：

```bash
(cd web && bun run build)
go build -o /tmp/new-api-alias-server .
mkdir -p /tmp/new-api-alias-manual
PORT=3107 SQLITE_PATH=/tmp/new-api-alias-manual/gateway.db \
SQL_DSN='' LOG_SQL_DSN='' REDIS_CONN_STRING='' \
MEMORY_CACHE_ENABLED=true SESSION_SECRET=local-alias-verification-session \
/tmp/new-api-alias-server --log-dir /tmp/new-api-alias-manual/logs
```

端口已占用时应换一个空闲端口，或停止上一次的测试实例。浏览器初始化时选择“自用模式”可跳过自定义模型价格配置；正式使用时需要为别名配置价格/倍率。

在管理界面新建两个 OpenAI 类型渠道，填写任意测试密钥：

| 渠道 | Base URL | 模型配置 |
| --- | --- | --- |
| A | `http://127.0.0.1:3118/a` | `gpt-4o|provider-a,gpt-4o-mini` |
| B | `http://127.0.0.1:3118/b` | `gpt-4o|provider-b` |

之后按上面的 1–5 步验证。正式 API 客户端使用别名作为请求的 `model`；上游响应体的 `model` 字段沿用现有协议处理，不统一改写。

## 自动化检查

```bash
go test ./relay ./model ./relay/helper ./controller ./middleware -count=1
(cd web && bun run test)
```

本次结果：

- 上述 5 个 Go 包全部通过；前端 10 个测试文件、55 项测试全部通过；生产构建通过。
- 全量 `go test ./...` 中，Claude 的 3 个文件转换测试失败：`TestRequestOpenAI2ClaudeMessage_IgnoresUnsupportedFileContent`、`TestRequestOpenAI2ClaudeMessage_SupportsPDFFileContent`、`TestRequestOpenAI2ClaudeMessage_ConvertsTextFileContentToText`。在未修改的 HEAD 导出副本中独立运行同一包，复现了完全相同的失败。
- 新测试覆盖：别名解析、空值/多竖线/冲突/长度校验；数据库与内存两种路由；创建和编辑能力索引；重试切换渠道时替换别名映射；旧重定向兼容；显式别名绕过旧重定向；Compact 完整别名匹配与计费名称保留；上游模型同步；JSON 透传时还原别名并保留未知字段、零值、大整数与重试原文。

## 真实浏览器验证记录

通过 Playwright 操作真实管理界面创建并编辑两个渠道，在 Playground 下拉列表选择别名，发送 SSE 流式对话；另外从真实浏览器发起带令牌的 `/v1` 请求验证非流式调用。均经过真实网关、数据库、路由和 HTTP 模拟上游，无前端请求拦截。

| 验证项 | 结果 |
| --- | --- |
| 管理端保存、重新打开回显完整表达式 | 通过 |
| Playground 与 `/v1/models` 仅列出两个别名与普通模型 | 通过 |
| `provider-a` → A，`provider-b` → B，上游均收到 `gpt-4o` | 流式和非流式均通过 |
| 普通模型 `gpt-4o-mini` 保持原名转发 | 通过 |
| 开启请求体透传后，别名仍还原为上游模型名，普通模型不变 | 浏览器真实 `/v1/chat/completions` 调用通过 |
| 未暴露的原始名 `gpt-4o` 无法直接路由 | 返回预期 503 |
| 空上游、空别名、多竖线、冲突别名 | 保存被拒绝 |
| 修改为 `provider-a-renamed` 后旧名失效、新名立即生效，再恢复 | 通过，无需等待缓存刷新 |
| 令牌仅允许 `provider-b` 时，A 返回 403、B 成功 | 通过 |
| 渠道模型测试弹窗显示 `provider-a` 并测试成功 | 通过 |
| 上游同步检测不会把已配置的 `gpt-4o` 误报为新增、不会误删别名 | 新增和删除列表均为空 |
| 用量日志记录别名，另存实际上游模型名 | 通过 |

详细运行日志位于 `/tmp/new-api-alias-tests-final.log`、`/tmp/new-api-alias-web-tests.log`、`/tmp/new-api-alias-all-tests-final.log`、`/tmp/new-api-alias-baseline-tests.log`、`/tmp/new-api-alias-web-build-final.log`。

## 平滑升级专项回归

新增 `model/channel_alias_upgrade_test.go`：直接写入旧版格式的 channels 与 abilities（不调用新版本保存或建索引代码），随后开启和关闭内存缓存分别验证全部旧模型路由；再新增别名渠道，验证新旧配置并存；最后重建旧渠道索引，确认原模型名仍然有效，数据库原始配置未改变。

覆盖普通模型、带 `/` 和 `:` 的供应商模型名、历史首尾空格、历史连续逗号和空模型配置；新别名校验不会阻断旧数据。另有控制器回归确认“新增普通模型超过 255 字节仍拒绝、历史普通模型编辑不新增长度限制”。前端渠道测试名称解析也保留历史普通名称。

快速执行专项测试：

```bash
go test ./model -run 'TestLegacyChannelModelsRemainUnchanged|TestLegacyDatabaseUpgradeRequiresNoAbilityRebuild' -count=1
go test ./controller -run TestLegacyPlainModelLengthValidationKeepsExistingSemantics -count=1
(cd web && bun run test src/helpers/channel-model-alias.test.js)
```

无需执行数据库迁移或修改旧模型名。切换到新程序后，旧模型列表、调用名称及已有模型重定向继续沿用原配置。

## 别名解析缓存优化验证

最新实例为 <http://127.0.0.1:3108>，使用旧验证库的 SQLite 在线备份独立启动，不改动原 3107 或 3000 实例。账号密码同上。只有启用内存渠道缓存时才使用预解析快照；关闭内存缓存时保留即时解析路径。

实现：`InitChannelCache` 在发布渠道前准备只读别名映射；`CacheUpdateChannel` 发布独立渠道副本；`GetModelAliases` 热路径只读取快照，遇到未缓存对象或 Models 与快照源字符串不匹配时回退解析。不新增 SQL 或数据库字段，运行时快照也不进入 JSON 响应。本轮不改变 JSON 请求体透传时必要的请求体处理。

TDD 记录：优化前，热路径测试发现含别名渠道每次读取分配 3 次、旧无别名渠道分配 2 次，单渠道更新测试发现直接复用了调用方对象；失败日志在 `/tmp/new-api-alias-cache-red.log`。实现后，模型缓存专项、旧数据库升级、模型映射、转发和控制器回归通过；新增 JSON/数据库字段隔离断言也通过 race 检查。

```bash
go test ./model ./middleware ./relay ./relay/helper ./controller -count=1
go test -race ./model -run TestAliasCache -count=1
go test ./model -run '^$' -bench BenchmarkChannelModelAliases -benchmem -benchtime=200ms -count=3
```

基准结果（本机独立运行，3 次中位数；每个模型配置一个别名）：

| 渠道模型数 | 即时解析耗时 | 预解析缓存读取耗时 | 即时解析分配 | 缓存读取分配 |
| --- | --- | --- | --- | --- |
| 10 | 975.2 ns/op | 1.610 ns/op | 1112 B/op，6 allocs/op | 0 B/op，0 allocs/op |
| 100 | 9598 ns/op | 1.561 ns/op | 11160 B/op，12 allocs/op | 0 B/op，0 allocs/op |
| 1000 | 125287 ns/op | 1.608 ns/op | 176712 B/op，23 allocs/op | 0 B/op，0 allocs/op |

无别名的 10/100/1000 模型渠道，缓存读取也均为 0 B/op、0 allocs/op，约 1.6 ns/op。这里比较同一版本的即时解析回退路径和预解析后的 getter，不包含渠道选择、上下文设置、HTTP、上游响应，也不是完整 LLM 请求延迟或吞吐压测结果。首次加载和配置刷新仍需解析并保留一份渠道映射。

真实浏览器验证（最新构建，真实 HTTP 网关与本地模拟上游，无请求拦截）：

- UI 登录、模型下拉列表只显示 `provider-a`、`provider-b`、普通模型；分别发送流式对话，核对请求模型及实际回复为上游 A/B 的 `gpt-4o`。
- 从管理界面移除 `gpt-4o|provider-a`、填入 `gpt-4o-mini|provider-a` 并提交；下一次请求 `provider-a` 立即收到 `upstream=a; model=gpt-4o-mini`，证明可见名称不变时上游映射也正确刷新。
- 浏览器真实 API 请求将别名改为 `provider-a-renamed`，旧名返回预期 503，新名立即 200；移除别名改为普通 `gpt-4o` 后旧别名失效、普通名正常。
- 恢复原配置并启用请求体透传，别名与普通模型调用均为 200、上游模型正确；验证结束后恢复原配置并关闭透传。
- 内存缓存更新前后的旧请求快照保持独立、并发读取不写共享映射、关闭缓存时读取数据库配置，均由专项回归与 race 测试验证。

构建 `go build -o /tmp/new-api-alias-cache-server .` 成功。日志：`/tmp/new-api-alias-cache-tests.log`、`/tmp/new-api-alias-cache-race.log`、`/tmp/new-api-alias-cache-bench-final.log`；最新实例运行日志：`/tmp/new-api-alias-cache-e2e/server.log`。模拟上游实际请求仍记录到 `/tmp/new-api-alias-e2e/requests.jsonl`。代码未提交。
