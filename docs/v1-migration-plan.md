# v4 → v1 迁移计划（存量功能保留盘点）

日期：2026-12-02。范围：把 v4 存量功能按"新平台（`/api/v1` + database-first）仍需保留"重新归类，并分批迁移。
状态标记：✅ 已完成 / 🟡 本轮进行 / ⏸ 阻塞 / ❓ 待确认 / 🗑 建议淘汰。

## 1. 判定口径

- 新平台以 `/api/v1` 为唯一前端契约（thrift IDL → hz → orval `client-v1`），v4 客户端冻结、只减不增。
- "保留"= 产品上仍需要；"迁移"= 前端与后端都切到 v1；"暂留 v4"= 功能保留但接口迁移成本高，先留在 v4 管理面。
- 工单统一模型已替代 change-order 语义，但执行、时间线、评论、回滚、SQL 明文查看等**尚未进入新模型**，这些功能默认"保留"，不能随旧页面一起删。

## 2. 保留 / 迁移矩阵

### 2.1 已迁移到 v1（✅）

| 功能 | v1 接口 | 备注 |
|---|---|---|
| 系统公告 | `GET /announcements/current`、`/announcements`、`PUT /publication` | 首页/管理页已用 |
| 数据库目录（列表/详情/表统计/成员/授权） | `/databases`、`/databases/{id}`、`/tables`、`/members` | 本轮补全 owner/等级/环境/引擎版本/can_query |
| 统一工单（草稿/提交/审批/预检） | `/work-orders` 9 个接口 | 2026-12-02 合并 main |

### 2.2 本轮迁移（🟡 Batch A）

- 首页 `/workspace`：公告 + 数据库列表改为 v1 游标分页；待办计数与「待执行 / 我的授权 / 最近活动」统一读 `GET /api/v1/home`。
- 数据库详情 `/databases/:id`：连接/实例/字符集/表统计/最近工单全部走 v1。
- 数据源授权页 `/databases/:id/access`：成员列表 + 移除走 v1（管理员）；**新增成员需要用户选择器**，v1 没有用户目录接口，暂留按钮禁用。
- `v1-databases` mock：mock 预览与页面测试不再打空。

### 2.3 保留并计划迁移（🟡 / ⏸）

| 功能 | 现状 | 计划 |
|---|---|---|
| 审计记录 `/records` | ✅ `GET /api/v1/audit-events`（复用 dashboard 审计读，id 游标） | 页面已切；❓普通用户是否可见仍待确认 |
| SQL 查询台 `/query` | ✅ `POST /databases/{id}/query` + 元数据/分页/取消/历史（database-first 控制台） | 已切 v1；会话只作为服务端内部实现，不对客户端暴露 |
| 数据库成员授权（新增） | ✅ 授权弹窗复用 v4 管理端用户列表，调用 v1 `POST /members` | 移除走 v1 `DELETE`；用户选择器后续可换 v1 用户目录 |
| 个人中心 `/profile` | ✅ `GET /api/v1/users/me`、`POST /api/v1/users/me/password` | 前端已切；数据仍读 PG 身份库（见 Batch G） |
| 登录 / 登出 / LDAP / OIDC | ✅ `/api/v1/auth/*`（复用 v4 handler 与 cookie/CSRF 语义） | 前端已切；OIDC start_url 指向 v1 |
| 当前用户流程目录 | ✅ `GET /api/v1/users/me/flows` + 流程数据源元数据 3 个 | submission-wizard / review / diagnostics / assistant / query 已切 |
| 首页待办聚合 | ✅ `GET /api/v1/home` | 计数 + 待执行列表 + 我的授权 + 最近活动 |

### 2.4 保留、暂留 v4 管理面（功能多、迁移成本高）

- 认证/会话、`/users/me`、OIDC/LDAP 的 v4 路由保留（前端不再调用）；**身份数据已迁 MySQL**（`t_users`/`t_auth_sessions`/`t_identity_providers`/`t_external_identities`/`t_admin_login_security`），v1 与 v4 身份接口都读写新表。
- 旧的 v4 跨域 `users` join（changeorder/notification/query/dashboard）按业主口径保持不动：这些是旧生产路径，后续新逻辑只读 MySQL 用户表；不要求旧 join 跟随新用户。
- 系统管理：用户、数据源（admin）、流程、权限组、系统设置、公告管理。
- 审核引擎：Provider、审核技能、内部经验、AI 预算、规则集。
- 通知中心/通知规则、SQL 诊断、AI 助手、迁移工具、运维/备份占位页。

这些页面继续走 v4 客户端；等 v1 有对应用户/管理接口后逐页迁移，不在本轮动。

### 2.5 保留但新工单模型尚未覆盖（❓重点确认）

| 能力 | 旧位置 | 影响 |
|---|---|---|
| 执行（execution attempts/schedules/verification） | v4 `/change-orders/{id}/execution-*` | **已删除（2026-12-04）**：v4 执行 HTTP 面、`service/execution`、执行模型与 `portcullis_job` worker 一并下线；执行流程后续重新设计。新工单暂时停在 `pending_execution` |
| ~~时间线、评论~~ | v4 `/timeline`、`/comments` | **已删除（2026-12-02）**：后续不打算支持，审批步骤的决策记录已覆盖 |
| ~~回滚工单~~ | v4 `/rollback-drafts` | **已删除（2026-12-02）**：不再生成回滚草稿；执行期 `order_rollback_evidences` 保留 |
| ~~SQL 明文查看/复制审计~~ | v4 `/sql-reveals`、`/sql-copy-events` | **已删除（2026-12-02）**：v1 详情直接返回明文 `sql_text`，不再单独做查看/复制审计 |
| 导出文件生成/下载/保留策略 | v4 无（原型占位） | 新工单有 `export` 元数据，无文件生成与下载接口 |
| 权限申请（query-access-requests/grants） | v4 一整套 | **已决定不做**：控制台按成员/创建者/管理员授权，管理端授权后续用 RBAC「查询员」角色实现，不恢复自助申请 |

### 2.7 已从 v4 删除（2026-12-02，查询域收敛）

查询域改用 database-first 控制台后，以下 v4 实现已删除（前后端 + OpenAPI）：

- 接口：`query-access-requests`（5）、`query-grants`（5）、`/query/orders`、`query-sessions`（8）、`/query-executions/{id}/pages`、`/users/me/flows/{id}/datasources/{ds}/metadata/{schemas,tables,columns}`（3）。
- 后端：`handler/query` 的对应 handler、`devviewas.go`、查询域集成测试；`handler/query` 只保留 flow 掩码规则与执行调度。
- 前端：旧查询工作台、查询权限申请/审批页、`/changes` 查询工单 tab 与相关测试。
- 明确保留：`service/query` 引擎（v1 查询、调度器、生命周期共用）、`query_sessions`/`query_executions` 表（v1 使用）、`query_grants`/`query_access_requests` 表（用户删除影响评估、通知模板、设置影响评估仍引用，暂不删表）、`/admin/flows/*/masking-rules`。
- 执行链路已于 2026-12-04 全量下线：`change-orders/*/execution-*` 端点、`handler/execution`、`handler/query` 的调度路由、`service/execution`、`internal/models/execution`、`portcullis_job` 与 `job.inline_workers` 配置；PG 执行表与迁移保留，后续重设计执行流程时再决定复用或重建。

### 2.6 建议淘汰（🗑，确认后执行）

- `features/workorders/provisional-workorders.ts`（已删）。
- 旧 `/changes/*` 草稿/工单页面与 `/approvals/*` 审批队列入口：已被 `/tickets` 取代；后端 v4 只保留提单/审批/读取的最小链路（见 2.8）。
- v4 `change-drafts` 前端草稿工作台：新模型草稿就是 `state=draft` 工单。
- `provisional-databases` 中已被 v1 取代的页面引用（查询台仍用，随查询台一起下线）。

### 2.8 已从 v4 删除（2026-12-02，工单交互收敛）

确认后续不再支持的旧工单交互，HTTP 表面已删除（OpenAPI path 同步删除）：

- 撤回/作废：`POST /change-orders/{id}/withdrawal`、`/voidance`
- 评论/时间线：`GET|POST /change-orders/{id}/comments`、`GET /change-orders/{id}/timeline`
- 复制/回滚草稿：`POST /change-orders/{id}/draft-copies`、`/rollback-drafts`
- SQL 查看/复制审计：`POST /change-orders/{id}/sql-reveals`、`/sql-copy-events`
- 旧草稿：`/change-drafts` 全部 7 个接口（list/create/get/update/delete、`PUT /sql`、`POST /sql-reveals`）

明确保留：

- 最小 v4 提单桥：`POST /change-orders`、`GET /change-orders`、`GET /change-orders/{id}`、`POST /change-orders/{id}/approval-decisions`、`GET /change-orders/{id}/review-findings`，以及 `POST|GET /review-runs`、findings/evidence、tasks 读取；SQL 诊断和 AI 助手仍通过它提单。
- `service/changeorder`、`service/review` 的服务方法与测试（与查询域收敛的做法一致，路由删除但服务代码保留，供执行域和旧数据读取复用）。
- 数据库表与迁移（只增不改）：`change_drafts`、`draft_sql_payloads`、`order_comments`、`review_runs` 等保留；`order_comments` 不再写入。
- 授权策略/错误画像/通知事件词表保持现有分类（未挂载的 operation 按既有 unmounted-offline 方式保留），避免改动已发布迁移里的通知事件 CHECK。
- 前端 `src/api/generated/client` 是冻结产物且生成脚本不在当前工作树，未做手工删除；生产代码已无运行时引用。

## 3. 分批计划与状态

| 批次 | 内容 | 状态 |
|---|---|---|
| A | v1 数据库读模型补全（owner/等级/环境/引擎版本/can_query）+ 首页/详情/授权页 + mock | ✅ 本轮完成 |
| B | 审计记录 v1 读接口 + 页面切换 | ✅ 本轮完成 |
| C | 旧入口清理：`/changes/*`、`/approvals/*` 前端入口下线/重定向（保留后端） | 🟡 待做（需确认） |
| D | SQL 查询台接 v1 | ⏸ 等 `feat/v1-sql-query` |
| E | 执行/时间线/评论/回滚/SQL 查看进入新工单模型 | ❓ 需产品确认是否本阶段保留 |
| F | 系统管理/审核引擎管理面迁移 | ⏸ 长期 |
| G | 身份数据（t_users/t_auth_sessions/t_identity_providers/t_external_identities/t_admin_login_security）迁 MySQL + 回填 | ✅ 本轮完成；旧 v4 跨域 join 按业主口径不动 |

## 4. 验证方式

- 每批：`go build -tags nomsgpack ./...`、相关 `go test`、`pnpm typecheck`、`pnpm lint`、相关 `pnpm test`。
- live 冒烟：`/api/v1/databases`、`/databases/{id}` 列表/详情/成员；等 Docker Desktop 恢复后补跑（本轮期间 `docker ps` 持续无响应，端口仍通但后端启动阻塞在 DB 连接）。
- 已知既有失败：`admin-f10-pages-render` 的 4 个首页用例仍断言旧首页的 KPI/完成率/空公告框（在干净 HEAD 上同样失败）；`login-page`、`admin-settings-visual-consistency` 的品牌相关用例同样是既有失败。

## 5. 待确认问题

1. **执行/时间线/评论/回滚/SQL 查看**是否保留？**执行链路已定（2026-12-04）：v4 执行面与后端执行引擎全量下线，执行流程重新设计**；时间线/评论/回滚/SQL 查看仍按 2.5 的删除决定处理。
2. **导出文件**的生成、存储、下载权限与保留策略（v1 当前只有元数据字段）。
3. **权限申请**：已决定不做自助申请。管理端授权保留现有成员管理，后续用 RBAC「查询员」角色（仅 SQL 查询）实现。
4. **审计记录**对普通用户是否可见（当前 v4 仅 builtin-admin）。
5. ~~**首页待办计数**：加 v1 聚合接口还是继续读 v4 `/dashboard/me`。~~ ✅ 已定：`GET /api/v1/home` 返回计数 + 待执行 / 我的授权 / 最近活动。
6. **数据库列表的可见范围**：当前 `/api/v1/databases` 返回所有数据源（未按成员/创建人过滤），本轮只补了 `can_query` 标记；是否按权限模型收窄由你定。
7. 旧 `/changes/*`、`/approvals/*` 何时下线前端入口。
8. ~~**身份数据迁 MySQL**：确认是否作为下一批次开工。~~ ✅ 已实施：身份表落 MySQL（不做存量回填）；旧 v4 跨域 join 保持不动。

## 6. 交付记录（2026-12-02 通宵批次）

| 提交 | 内容 |
|---|---|
| `92c9c55` | v1 数据库读模型补全 + 首页/详情/授权页切换 + v1 数据库 mock |
| `db9c149` | `GET /api/v1/work-order/summary` + 首页去 v4 dashboard 依赖 + 工单 mock 闭环 |
| `f8af25e` | `GET /api/v1/audit-events` + `/records` 页面切换 + 审计 mock |
| `53b5512` | 授权成员弹窗（复用 v4 用户列表，调用 v1 授权/移除） |
| 2026-12-02 查询域收敛 | 删除 v4 查询接口（access/grants/sessions/orders/旧 flow 元数据/旧执行分页）、前端旧查询与权限申请页面、对应 OpenAPI path 与测试；保留查询引擎、表与掩码/调度接口 |

验证：

- 后端 `go test -tags nomsgpack ./...` 全绿；改动包 `golangci-lint` 0 issue。
- 前端 `typecheck` 通过，改动文件 `eslint` 0 error；与本次相关的页面测试（审计检索等）通过。
- 前端全量 `pnpm test` 在本机呈现波动（同一批文件多次运行失败项不同，含 20s 超时），且失败集中在未改动的执行/审核/管理用例；干净 HEAD 上同样有 9 个既有失败，因此不判定为本轮回归，但建议在 CI 上复核。
- **live 冒烟未完成**：Docker Desktop daemon 在本轮中卡死（`docker ps`/`docker info` 无响应，PG/MySQL 端口仍可 TCP 连接但后端启动阻塞在 DB 查询）。恢复后需补：
  - `GET /api/v1/databases` / `/{id}` 的 owner/等级/环境/engine_version/can_query；
  - `GET /api/v1/work-order/summary`；
  - `GET /api/v1/audit-events`（builtin admin）；
  - 授权/移除成员。

未合并的并行工作：`feat/v1-sql-query`（4 个提交，落后 main 12 个）提供 database-first 查询台；合并前需要 rebase 并处理与数据库读模型/工单改动的冲突，等你确认后接入 `/query`。

## 7. 交付记录（个人中心 / 首页待办 → v1）

- `idl/thrift/auth.thrift`：`/api/v1/auth/{login,register,providers,ldap/login,oidc/:provider_key/start,oidc/:provider_key/callback,logout}`；handler 复用 `handler/identity.PlatformDeps`，v1 providers 的 `start_url` 指向 `/api/v1`。
- `idl/thrift/users.thrift`：`/api/v1/users/me`、`/users/me/password`、`/users/me/flows`、流程数据源元数据（schemas/tables/columns）；handler 复用 identity/workflow/query 服务。
- `idl/thrift/home.thrift`：`GET /api/v1/home`，组合 work-order 计数/列表与 catalog 授权；`workorder.ListFilter` 增加 `Sort=recent`（按 `update_time`）。
- 前端：session provider / 登录 / 个人中心 / flows 消费者 / 流程元数据消费者全部改用 `client-v1`；`stubSession` 与相关测试 mock 切到 v1 路径；新增 `v1-auth` / `v1-home` mock。
- 验证：后端 `go build` + 改动包测试 + 全量测试编译通过；前端 `typecheck`、`lint` 通过，profile/session/login/shell/flows/home 相关用例通过（保留 4 个既有 stale home 用例与 1 个既有 login 品牌用例失败）。
- **Batch G（身份数据迁 MySQL）已完成**：
  - `db/mysql/schema.sql` 新增 `t_users`/`t_auth_sessions`/`t_identity_providers`/`t_external_identities`/`t_admin_login_security`（与其他 MySQL 元数据表一致带 `t_` 前缀；identity 仓储按方言解析表名，PG 侧仍用 `users` 等原名，GORM 模型两端共用）。
  - `cmd/portcullis/main.go` 身份服务与会话存储改接 MySQL；缺 DSN 时启动失败。
  - 身份回填 CLI（`portcullis backfill-identity`）已在开发期清理中删除：项目不做存量迁移，身份表直接以 MySQL 为准。
  - 用户删除拆为两段：MySQL 身份行 + PostgreSQL 域清理（`SetDomainDB`），旧 v4 跨域 join 保持不动。
  - `ListUsers` 去掉 `ILIKE`/`DISTINCT ON`，改为可移植的 `lower()` + GORM 查询。
  - 验证：真实 PG+MySQL 下登录、`/users/me`、`/api/v1/home`、`/admin/users`、创建并删除临时用户全部通过；后端全量测试通过。
