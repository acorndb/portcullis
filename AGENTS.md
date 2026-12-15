# AGENTS.md

约束本仓库所有编码、测试与回归工作，人工提交与 AI 改动均适用。

## 优先级

- 正确性与回归安全 > 安全/数据一致性 > 可维护性 > 风格。
- 与既有实现冲突时遵循既有模式；确需偏离，在变更说明中写清理由与影响。
- 先搜仓库既有能力，不凭空发明接口、约定或依赖。
- 如实汇报：失败贴输出，跳过要说明，未验证不得声称通过。

## 常用命令

```bash
# backend/
go build -tags nomsgpack -o ../bin/portcullis ./cmd/portcullis
go test -tags nomsgpack ./...
PORTCULLIS_REQUIRE_INTEGRATION=1 go test -tags "nomsgpack integration" ./...  # 需真实 MySQL 元数据库（目标库 PG 套件另需 PG）

# frontend/
pnpm typecheck && pnpm lint && pnpm test

# repo root
make backend-test
make backend-lint
make frontend-build && make frontend-test
```

---

## 一、编码与 CR 审查口径（10 项）

写代码时即遵守，不要等 CR 返工。

1. **不重复造轮子**：先查 `internal/`、各领域 `internal/models/<domain>/`、`biz/service/<domain>/`、前端 `src/shared/`；语义重叠必须复用，稍作适配即可满足的旧函数也必须复用；确认无法复用时写明理由。

2. **注释克制**：代码注释统一用英文。只写函数/类型功能说明与约束、副作用、并发/幂等、兼容性等注意点；不复述代码，不写调试过程、历史事故、变更记录、被否决方案或显而易见细节。导出标识符注释以其名称开头。

3. **实现优雅**：职责单一、命名准确；单个 HTTP handler ≤ 60 行，不混合绑定/校验/编排/持久化/响应；禁止分层穿透、参数透传爆炸、重复分支、隐式全局状态。依赖方向：`handler` → `service` → `internal`（领域与持久化），反向依赖由 depguard 拦截。

4. **参数校验内聚对象侧**：只依赖自身字段的必填/格式/范围/字段间约束，收敛为对象的 `Validate()`；依赖 DB、权限、下游、跨对象组合、HTTP 绑定的校验留在调用方。错误复用现有 errmap/envelope。

5. **判断内聚对象侧**：只读自身字段的业务谓词收敛为 `IsXxx`/`CanXxx`/`ShouldXxx`；集合级、外部上下文、协议/解析判断留在调用方，禁止同一谓词散落多层。

6. **文件合理**：文件职责单一、与主题相关；同主题实现按职责合并，单文件不混无关主题。迁移放 `db/mysql/schema.sql`（记录式 schema，只新增，不改已发布表定义）；契约真源放 `idl/thrift/`，生成物 `idl/api/portcullis-v1.yaml` 不手改。

7. **函数语义与落层**：语义直白、简洁、明确；仅做单接口流程编排/胶水、缺少通用语义的函数留在 handler 或直接内联，不下沉到 service/repo/entity/util；不为单次调用造改名/转发的薄包装。

8. **符合 Go 风格**：参照 [gocn/Google Go Style Guide](https://gocn.github.io/styleguide/docs/02-guide/)，清晰 > 简约 > 简洁 > 可维护性 > 一致；`gofmt` 无差异、MixedCaps、命名准确；错误小写无结尾标点并用 `%w` 包装；`context.Context` 首参；不滥用 `panic`。

9. **尽早返回**：异常、边界、不满足条件的分支用卫语句提前 `return`，正常主流程保持最低缩进；嵌套超过两层用卫语句或拆分函数消解。

10. **不为覆盖率扭曲代码**：覆盖率低于正确性与可读性；禁止为过 coverage-gate 造无意义分支、暴露内部状态或拆碎逻辑；提高覆盖应补有价值测试，排除项须显式声明原因，不得静默降阈值。

---

## 二、工程约束

### 后端

- Module `github.com/acorndb/portcullis/backend`；v1 传输层在 `backend/biz/handler/<domain>`，应用层在 `backend/biz/service/<domain>`，领域与持久化在 `backend/internal/models/<domain>/`；不存在 `backend/service/`、`backend/handler/` 这类顶层应用层目录。
- HTTP 传输全部属于 C 层：响应 envelope、请求解析、中间件、会话 cookie、服务器启动、健康/版本端点分别在 `backend/biz/common/{response,httpapi,httpmiddleware}`、`backend/biz/handler/{health,version}`、`backend/app/httpserver`；会话模型与 `Store` 契约在 `backend/internal/session`。`backend/internal/**` 不得 import `cloudwego/hertz`、`biz/handler/**` 或 `biz/common/**`。
- `backend/pkg/` 只放无业务语义、可原样复用的通用代码，且不得 import 本模块其他路径（depguard `pkg-no-project` 强制）；绑定本项目契约、配置或部署的跨领域基础设施放 `backend/internal/` 顶层（与领域包平级）。
- 错误码、错误类型与构造器统一在 `backend/internal/errors`：号段按域冻结（10xx 通用、11xx 身份、20xx 预审、30xx 审批执行、40xx 查询、50xx 迁移、60xx 助手、70xx 诊断），码/名称/英文文案/可重试性/所属域以该目录为唯一真源；各域不得再定义 Error 类型或数字错误码（`internal/errors/catalog_test.go` 强制）。
- 层边界由 `backend/.golangci.yml` 的 depguard 规则强制：`service/**`、`biz/service/**` 不得 import `gorm.io/gorm`、`biz/handler/**` 或 `cloudwego/hertz`；`internal/**` 不得 import `service`/`handler`/`biz/handler`/`biz/service`/`app` 或 `cloudwego/hertz`；`handler/**`、`biz/handler/**` 不得 import `gorm.io/gorm` 或 `app`；`pkg/**` 不得 import 本模块任何其他路径。CI 以 `--new-from-rev` ratchet 执行，新增违规必须清零，不得为通过门禁放宽规则。
- 构建/测试统一带 `-tags nomsgpack`；集成测试加 `//go:build integration`，复用 `testenv`/`testkit`，默认测试不依赖 DB/网络。
- 预期失败不 `panic`；HTTP 错误统一走 envelope/errmap；日志与错误不得泄漏凭据、密钥、连接串、查询结果。
- 迁移只新增、按序编号，不改已发布迁移；schema 变更同步检查 schema version 校验与 `restoreprobe`。
- API 变更同步更新 OpenAPI 并检查 gate；保持现有 envelope、分页、request-id 约定；出站校验用 `addrguard`，权限走 authorization/application 层，不旁路。
- 新增第三方依赖须说明用途、替代方案与维护风险。

### 前端

- React + TypeScript + Vite + Tailwind v4 + shadcn/ui；Node 24，pnpm 10.20。
- `src/api/generated/**` 是 orval 生成物，`src/shared/components/ui/**`、`src/shared/hooks/**` 是锁定 registry 产物：一律禁止手改，走生成/registry 流程并保持零差异。
- 用户可见文案走 i18n；颜色/主题只用设计 token；禁止裸 `absolute z-50` 浮层（用 Base UI 或 `createPortal` + `usePortalAnchor`）；长错误详情放 `TableRowErrorRow`。
- 至少跑 `typecheck`/`lint`/`test`；涉及契约加 `test:contract`，浏览器专属行为加 `test:e2e`。`check:*`、`api:*` 专项脚本执行前先确认存在。

---

## 三、测试与回归

### 分层

- **单元**：默认选择；无 DB/网络/真实时钟/随机源；表驱动 + 子测试，断言封装用 `t.Helper()`。
- **集成**：`//go:build integration`；真实 PostgreSQL/目标库；未配置用 `testenv.SkipOrFatal`，共享资源用 `testkit.AcquireNamedLock`；`PORTCULLIS_REQUIRE_INTEGRATION=1` 下必须 fail-closed，不得静默 skip。
- **契约**：后端 OpenAPI gate + 前端 contract/mock 路由检查，契约变更同步更新。
- **E2E**：仅关键旅程、编辑器/浮层/浏览器专属行为用 Playwright。
- 测试相互独立：唯一数据名、自清数据、不依赖执行顺序或共享可变状态；禁止 `time.Sleep` 等待异步、禁止依赖外网；断言可观察行为与契约，不断言私有实现细节。

### 回归纪律

- **修 Bug 先复现**：先写稳定失败的回归用例再修；无法自动化时说明原因并给最接近的自动化校验。
- **不得削弱测试换取通过**：禁止删除/跳过测试、放宽断言、降低覆盖率阈值、扩大 golden/snapshot、为测试加特判。
- **生成物只能通过仓库脚本重新生成**：golden、契约、mock fixture 禁止手改，与代码同一次变更提交。
- **有意改变行为**：同一次变更更新测试、OpenAPI、文档与迁移，并说明「行为变化 + 影响面 + 回滚方式」。
- 禁止对共享/生产库执行破坏性操作；测试数据不得含真实用户数据。

### 完成定义

- [ ] 可编译，相关单元测试通过。
- [ ] 涉及 DB/SQL/迁移/HTTP 集成时，fail-closed 集成测试通过。
- [ ] `gofmt` 无差异，`go vet` 无新增问题，`make backend-lint` 无新增问题；前端 `typecheck`/`lint`/`test` 通过。
- [ ] 契约/生成物已按脚本重新生成，工作区无意外差异。
- [ ] 无调试残留、无敏感信息、无未说明的 TODO。
- [ ] 变更说明含：做了什么、为什么、如何验证、兼容性影响。

PR 按 `.github/pull_request_template.md` 勾选：后端 `make backend-test` 与 `make backend-lint`；前端 `make frontend-build` 与 `make frontend-test`；已同意 CLA。

---

## 四、禁止速查

- 禁止先改测试/阈值让 CI 变绿，再补生产代码。
- 禁止跳过失败测试、删除回归用例、放宽断言。
- 禁止手改生成代码与锁定 registry 文件。
- 禁止绕过权限、脱敏、出站校验等安全组件「临时直连」。
- 禁止修改已发布迁移或破坏兼容性而不说明。
- 禁止隐式全局状态、跨层直连、为单次调用下沉的胶水函数。
- 禁止用无意义抽象/分支制造覆盖率。
- 禁止未经验证宣称测试通过或功能完成。
