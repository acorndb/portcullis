import { icon, page, pageHead, write } from "./shell.mjs";

const badge = (text, tone = "gray") => `<span class="badge badge-${tone}">${text}</span>`;
const link = (text, href = "#") => `<a class="link" href="${href}" data-toast="原型：${text}">${text}</a>`;
const btnPrimary = (label) => `<button class="btn btn-primary" data-toast="原型：${label}">${icon("plus", 14)}${label}</button>`;
const field = (label, control, hint = "") =>
  `<div class="field"><span class="label">${label}</span>${control}${hint ? `<span class="hint">${hint}</span>` : ""}</div>`;
const input = (value = "", placeholder = "") => `<input class="input" value="${value}" placeholder="${placeholder}" />`;
const area = (value) => `<textarea class="textarea">${value}</textarea>`;
const select = (options, selected = 0) =>
  `<select class="select">${options.map((option, index) => `<option ${index === selected ? "selected" : ""}>${option}</option>`).join("")}</select>`;
const toggle = (on = true) => `<span class="toggle ${on ? "on" : ""}"></span>`;
const actions = (label = "保存") =>
  `<div class="action-bar"><div class="grow"></div><button class="btn btn-primary" data-toast="原型：${label}成功">${label}</button></div>`;

const tableCard = ({ title, searchPlaceholder = "搜索…", columns, rows, pageSize = 10 }) => `
  <div class="card">
    <div class="card-head">
      <span class="card-title">${title}</span>
      <div class="grow"></div>
      <div class="input-search" style="width:230px">${icon("search", 14)}<input class="input" placeholder="${searchPlaceholder}" /></div>
    </div>
    <div class="table-wrap">
      <table class="table" data-paginate="${pageSize}">
        <thead><tr>${columns.map((column) => `<th>${column}</th>`).join("")}</tr></thead>
        <tbody>${rows.map((row) => `<tr>${row.map((cell) => `<td>${cell}</td>`).join("")}</tr>`).join("")}</tbody>
      </table>
    </div>
  </div>`;

const adminListPage = ({
  active,
  title,
  subtitle,
  primary,
  listTitle,
  searchPlaceholder,
  columns,
  rows,
  formTitle,
  formBody,
}) => {
  const table = tableCard({ title: listTitle ?? title, searchPlaceholder: searchPlaceholder ?? "搜索…", columns, rows });
  const content = formBody
    ? `<div class="admin-grid">${table}<div class="card"><div class="card-head"><span class="card-title">${formTitle ?? "新建"}</span></div><div class="card-body">${formBody}</div>${actions()}</div></div>`
    : table;
  return page({
    active,
    title,
    content: `${pageHead(title, subtitle ?? "", primary ? btnPrimary(primary) : "")}${content}`,
  });
};

/* ------------------------------------------------------------------ login */
const loginHtml = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>登录 · Portcullis 原型</title>
  <link rel="stylesheet" href="styles.css?v=3" />
</head>
<body>
  <div class="login-page">
    <div class="login-wrap">
      <div class="login-brand">
        <div class="logo"></div>
        <h1>Portcullis</h1>
        <p>统一数据库查询、变更与授权平台</p>
        <div class="login-points">
          <span>${icon("database", 15)}按数据库授权，登录即可查询</span>
          <span>${icon("shield", 15)}变更与导出全链路审批</span>
          <span>${icon("checkSquare", 15)}审计、回滚与执行记录可追溯</span>
        </div>
      </div>
      <div class="login-card">
        <h2>登录</h2>
        <p class="sub">使用公司账号或本地账号进入平台</p>
        <button class="btn sso-btn" data-toast="原型：跳转企业 SSO">${icon("key", 14)}企业 SSO（OIDC）</button>
        <div class="login-divider">或使用本地账号</div>
        ${field("用户名", input("lin.xiao", "请输入用户名"))}
        ${field("密码", `<input class="input" type="password" value="********" />`)}
        <button class="btn btn-primary" style="width:100%" data-toast="原型：登录成功">登录</button>
        <p class="login-foot">忘记密码请联系管理员。<br/>管理员重置：<span class="mono">./portcullis --reset-admin-password</span></p>
      </div>
    </div>
  </div>
  <div class="proto-badge">原型稿 · 非真实数据</div>
  <div class="toast" id="toast"></div>
  <script src="app.js"></script>
</body>
</html>`;
write("login.html", loginHtml);

/* ------------------------------------------------------------------- 403/404 */
const simpleState = (code, title, description) => `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8" /><meta name="viewport" content="width=device-width, initial-scale=1" />
<title>${title} · Portcullis 原型</title><link rel="stylesheet" href="styles.css?v=3" /></head>
<body><div class="login-page"><div class="card" style="width:420px;max-width:100%"><div class="card-body">
<div class="empty"><div class="empty-icon">${icon("shield", 26)}</div><h3>${code} · ${title}</h3><p>${description}</p>
<div class="empty-actions"><a class="btn btn-primary" href="home.html">返回首页</a></div></div>
</div></div></div><div class="proto-badge">原型稿 · 非真实数据</div></body></html>`;
write("403.html", simpleState("403", "没有访问权限", "当前账号没有访问该页面的权限，请联系管理员。"));
write("404.html", simpleState("404", "页面不存在", "你访问的页面可能已被移动或删除。"));

/* ----------------------------------------------------------------- audit */
write(
  "audit-records.html",
  page({
    active: "audit",
    title: "审计记录",
    content: `
    ${pageHead("审计记录", "", `<button class="btn" data-toast="原型：导出审计记录">${icon("download", 14)}导出</button>`)}
    <div class="card" style="margin-bottom:12px">
      <div class="card-body row" style="gap:8px;padding:12px 14px">
        <select class="select" style="width:130px"><option>全部动作</option><option>查询</option><option>提交工单</option><option>审批</option><option>授权</option></select>
        <select class="select" style="width:130px"><option>全部结果</option><option>成功</option><option>失败</option><option>拒绝</option></select>
        <input class="input" style="width:180px" placeholder="操作人…" />
        <input class="input" style="width:220px" placeholder="时间范围：最近 7 天" />
        <div class="grow"></div>
        <button class="btn btn-primary btn-sm" data-toast="原型：已应用筛选">筛选</button>
      </div>
    </div>
    ${tableCard({
      title: "全部记录",
      searchPlaceholder: "搜索资源或请求 ID…",
      columns: ["时间", "操作人", "动作", "资源", "结果", "来源 IP"],
      rows: [
        ["11-30 10:42:18", "林晓", "query.execute", "<span class='mono'>demo_shop</span>", badge("成功", "green"), "10.2.4.18"],
        ["11-30 10:40:02", "周扬", "change_order.approved", "CHG-20261130-001", badge("成功", "green"), "10.2.4.31"],
        ["11-30 10:12:44", "林晓", "change_order.submitted", "CHG-20261130-001", badge("成功", "green"), "10.2.4.18"],
        ["11-30 09:15:06", "陈默", "query_access.granted", "<span class='mono'>demo_analytics</span>", badge("成功", "green"), "10.2.5.7"],
        ["11-30 08:58:31", "吴桐", "query.execute", "<span class='mono'>demo_crm</span>", badge("拒绝", "red"), "10.2.6.12"],
        ["11-29 18:40:11", "周扬", "change_order.scheduled", "CHG-20261129-007", badge("成功", "green"), "10.2.4.31"],
        ["11-29 16:42:09", "林晓", "export.approved", "EXP-20261129-003", badge("成功", "green"), "10.2.4.18"],
        ["11-29 11:02:55", "陈默", "export.rejected", "EXP-20261129-004", badge("成功", "green"), "10.2.5.7"],
      ],
    })}`,
  }),
);

/* ----------------------------------------------------------------- profile */
write(
  "profile.html",
  page({
    active: "audit",
    title: "个人中心",
    content: `
    ${pageHead("个人中心", "")}
    <div class="admin-grid">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">身份信息</span>${badge("SSO 用户", "blue")}</div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">用户名</span><span class="summary-val mono">lin.xiao</span></div>
            <div class="summary-row"><span class="summary-key">显示名</span><span class="summary-val">林晓</span></div>
            <div class="summary-row"><span class="summary-key">邮箱</span><span class="summary-val">lin.xiao@corp</span></div>
            <div class="summary-row"><span class="summary-key">账号来源</span><span class="summary-val">企业 OIDC</span></div>
            <div class="summary-row"><span class="summary-key">角色</span><span class="summary-val">平台管理员</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">安全</span></div>
          <div class="card-body">
            <div class="hint" style="margin-bottom:10px">当前账号由企业身份提供商管理，密码与登录策略由 IdP 负责。</div>
            <div class="row"><span class="chip">MFA 已启用</span><span class="chip">最近登录 今天 09:02</span></div>
          </div>
        </div>
      </div>
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">外观</span></div>
          <div class="card-body">
            ${field("主题", select(["浅色", "深色"]))}
            ${field("语言", select(["简体中文", "English"]))}
            ${field("时区", select(["Asia/Shanghai（默认）", "UTC"]))}
          </div>
          ${actions("保存偏好")}
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">登录记录</span></div>
          <div class="card-body" style="padding-top:6px">
            <div class="summary-row"><span class="summary-key">今天 09:02</span><span class="summary-val">Chrome · 10.2.4.18</span></div>
            <div class="summary-row"><span class="summary-key">昨天 18:20</span><span class="summary-val">Chrome · 10.2.4.18</span></div>
            <div class="summary-row"><span class="summary-key">11-28 09:10</span><span class="summary-val">Safari · 10.2.4.22</span></div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------------- assistant */
write(
  "assistant.html",
  page({
    active: "query",
    title: "AI 助手",
    content: `
    ${pageHead("AI 助手", "", `<a class="btn" href="query-console.html">${icon("code", 14)}返回 SQL 查询</a>`)}
    <div class="knowledge-grid">
      <div class="card">
        <div class="card-head"><span class="card-title">会话</span><div class="grow"></div><button class="icon-btn" data-toast="原型：新建会话">${icon("plus", 14)}</button></div>
        <div class="knowledge-list">
          <div class="knowledge-item active"><div class="td-strong">orders 加 status 列风险</div><div class="td-sub">今天 10:20 · demo_shop</div></div>
          <div class="knowledge-item"><div class="td-strong">优化慢查询</div><div class="td-sub">昨天 16:02 · demo_shop</div></div>
          <div class="knowledge-item"><div class="td-strong">生成月度对账 SQL</div><div class="td-sub">11-28 · demo_billing</div></div>
        </div>
      </div>
      <div class="card" style="display:flex;flex-direction:column;min-height:560px">
        <div class="card-head">
          <span class="card-title">orders 加 status 列风险</span>
          <span class="badge badge-gray">只读上下文</span>
          <div class="grow"></div>
          <span class="chip">demo_shop</span><span class="chip">public</span>
        </div>
        <div class="card-body" style="flex:1;display:flex;flex-direction:column;gap:14px">
          <div style="align-self:flex-end;max-width:78%;background:var(--primary);color:#fff;padding:10px 12px;border-radius:12px 12px 2px 12px;font-size:12.5px;line-height:19px">orders 表加 status 列有什么风险？</div>
          <div style="max-width:86%;background:#f7f8fa;padding:12px;border-radius:12px 12px 12px 2px;font-size:12.5px;line-height:20px">
            <div class="td-strong" style="margin-bottom:6px">结论：可以执行，但建议低峰期并准备回滚</div>
            <div class="muted">orders 预估 128 万行。MySQL 8.0 支持 instant add column，但新增索引仍可能锁表。</div>
            <div class="row" style="gap:6px;margin-top:10px;flex-wrap:wrap">
              <span class="chip">${icon("alert", 12)}大表加列</span>
              <span class="chip">${icon("clock", 12)}建议 02:00 执行</span>
            </div>
            <div style="border:1px solid var(--border);border-radius:8px;background:#fff;padding:9px 10px;margin-top:10px;font-family:var(--mono);font-size:11px;line-height:18px">
              ALTER TABLE orders ADD COLUMN status varchar(32) NOT NULL DEFAULT 'pending';
            </div>
            <div class="row" style="gap:8px;margin-top:10px"><span class="badge badge-green">已生成 SQL 草稿</span><a class="btn-link" href="submit-ticket.html">去创建工单 →</a></div>
          </div>
        </div>
        <div class="action-bar" style="padding:10px 12px">
          <div class="row" style="gap:6px;flex-wrap:wrap">
            <span class="chip">平台帮助</span><span class="chip">SQL 优化</span><span class="chip">生成 SQL</span>
          </div>
          <div class="grow"></div>
          <input class="input" style="width:320px" placeholder="描述你的问题，或粘贴 SQL…" />
          <button class="btn btn-primary btn-sm" data-toast="原型：已发送">${icon("send", 13)}发送</button>
        </div>
      </div>
    </div>`,
  }),
);

/* ----------------------------------------------------------------- users */
write(
  "admin-users.html",
  adminListPage({
    active: "users",
    title: "用户",
    subtitle: "",
    primary: "新建用户",
    listTitle: "用户列表",
    searchPlaceholder: "搜索用户名、显示名或邮箱…",
    columns: ["用户名", "显示名", "邮箱", "来源", "角色", "状态", "操作"],
    rows: [
      ["<span class='mono'>admin</span>", "平台管理员", "admin@corp", "本地", badge("管理员", "violet"), badge("启用", "green"), link("编辑")],
      ["<span class='mono'>lin.xiao</span>", "林晓", "lin.xiao@corp", "SSO", badge("管理员", "violet"), badge("启用", "green"), link("编辑")],
      ["<span class='mono'>zhou.yang</span>", "周扬", "zhou.yang@corp", "SSO", badge("用户", "gray"), badge("启用", "green"), link("编辑")],
      ["<span class='mono'>chen.mo</span>", "陈默", "chen.mo@corp", "SSO", badge("用户", "gray"), badge("启用", "green"), link("编辑")],
      ["<span class='mono'>wu.tong</span>", "吴桐", "wu.tong@corp", "本地", badge("用户", "gray"), badge("禁用", "red"), link("编辑")],
      ["<span class='mono'>li.na</span>", "李娜", "li.na@corp", "SSO", badge("用户", "gray"), badge("启用", "green"), link("编辑")],
    ],
    formTitle: "新建用户",
    formBody: `
      ${field("用户名", input("", "登录名"))}
      ${field("显示名", input(""))}
      ${field("邮箱", input(""))}
      ${field("角色", select(["用户", "管理员"]))}
      ${field("初始密码", `<input class="input" type="password" placeholder="至少 12 位" />`)}
      <div class="switch-row"><span class="label" style="margin:0">启用账号</span>${toggle(true)}</div>
      <div class="hint" style="margin-top:10px">SSO 用户首次登录时自动创建，不需要在这里建号。</div>`,
  }),
);

/* ------------------------------------------------------------ datasources */
write(
  "admin-datasources.html",
  adminListPage({
    active: "datasources",
    title: "数据源",
    subtitle: "",
    primary: "新建数据源",
    listTitle: "数据源列表",
    searchPlaceholder: "搜索名称、类型或地址…",
    columns: ["名称", "类型", "地址", "数据库", "负责人", "状态", "操作"],
    rows: [
      ["<span class='mono td-strong'>demo_shop</span>", "MySQL 8.0", "192.168.215.12:3306", "demo_shop", "林晓", badge("可连接", "green"), `<a class="link" href="datasource-access.html">授权</a>`],
      ["<span class='mono td-strong'>demo_billing</span>", "MySQL 8.0", "192.168.215.13:3306", "demo_billing", "周扬", badge("可连接", "green"), `<a class="link" href="datasource-access.html">授权</a>`],
      ["<span class='mono td-strong'>demo_analytics</span>", "PostgreSQL 16", "192.168.215.21:5432", "demo_analytics", "陈默", badge("可连接", "green"), `<a class="link" href="datasource-access.html">授权</a>`],
      ["<span class='mono td-strong'>demo_crm</span>", "PostgreSQL 16", "192.168.215.22:5432", "demo_crm", "林晓", badge("可连接", "green"), `<a class="link" href="datasource-access.html">授权</a>`],
    ],
    formTitle: "新建数据源",
    formBody: `
      ${field("名称", input("demo_payment"))}
      ${field("引擎", select(["MySQL", "PostgreSQL", "OceanBase"]))}
      <div class="inline-fields">${field("主机", input("192.168.215.30"))}${field("端口", input("3306"))}</div>
      ${field("数据库名", input("demo_payment"))}
      ${field("负责人", select(["林晓", "周扬", "陈默"]))}
      ${field("只读账号", input("portcullis_demo"))}
      ${field("密码", `<input class="input" type="password" value="********" />`)}
      <div class="switch-row"><span class="label" style="margin:0">启用 TLS</span>${toggle(false)}</div>
      <button class="btn" style="width:100%;margin-top:12px" data-toast="原型：连接测试通过">${icon("activity", 14)}测试连接</button>`,
  }),
);

/* ----------------------------------------------------------------- flows */
write(
  "admin-flows.html",
  adminListPage({
    active: "flows",
    title: "流程",
    subtitle: "",
    primary: "新建流程",
    listTitle: "流程列表",
    searchPlaceholder: "搜索流程名称…",
    columns: ["流程名称", "类型", "数据源 / 阶段", "审批", "执行", "状态", "操作"],
    rows: [
      ["订单变更流程", badge("变更", "blue"), "demo_shop → demo_billing", "双人审批", "DBA 执行", badge("启用", "green"), link("编辑")],
      ["数据订正流程", badge("变更", "blue"), "demo_billing", "单人审批", "DBA 执行", badge("启用", "green"), link("编辑")],
      ["用户查询", badge("查询", "gray"), "4 个数据库", "免审批", "—", badge("启用", "green"), link("编辑")],
      ["导出审批", badge("导出（待实现）", "amber"), "demo_shop", "负责人或管理员", "系统导出", badge("草稿", "gray"), link("编辑")],
    ],
    formTitle: "新建流程",
    formBody: `
      ${field("流程名称", input(""))}
      ${field("类型", select(["结构变更（DDL）", "数据变更（DML）", "查询", "导出（待实现）"]))}
      ${field("数据源", select(["demo_shop", "demo_billing", "demo_analytics", "demo_crm"]))}
      ${field("审批人", select(["双人审批（前后端负责人）", "单人审批", "免审批"]))}
      ${field("执行人", select(["DBA 值班组", "自助执行"]))}
      <div class="switch-row"><span class="label" style="margin:0">启用流程</span>${toggle(true)}</div>
      <div class="hint" style="margin-top:10px">流程在工单提交后冻结；修改只影响新工单。</div>`,
  }),
);

/* --------------------------------------------------------------- groups */
write(
  "admin-groups.html",
  adminListPage({
    active: "groups",
    title: "权限组",
    subtitle: "",
    primary: "新建权限组",
    listTitle: "权限组列表",
    searchPlaceholder: "搜索名称或成员…",
    columns: ["名称", "成员", "授权流程", "状态", "操作"],
    rows: [
      ["普通用户查询组", "12 人", "用户查询", badge("启用", "green"), link("编辑")],
      ["DBA 组", "3 人", "订单变更流程、数据订正流程", badge("启用", "green"), link("编辑")],
      ["财务组", "5 人", "数据订正流程", badge("启用", "green"), link("编辑")],
      ["临时项目组", "2 人", "用户查询", badge("停用", "gray"), link("编辑")],
    ],
    formTitle: "新建权限组",
    formBody: `
      ${field("名称", input(""))}
      ${field("成员", `<input class="input" placeholder="搜索用户…" />`)}
      ${field("授权流程", `<input class="input" placeholder="搜索流程…" />`)}
      <div class="switch-row"><span class="label" style="margin:0">启用</span>${toggle(true)}</div>
      <div class="hint" style="margin-top:10px">数据库负责人/授权模型落地后，这里会收敛为数据库授权。</div>`,
  }),
);

/* --------------------------------------------------------- announcements */
write(
  "admin-announcements.html",
  page({
    active: "announcements",
    title: "公告管理",
    content: `
    ${pageHead("公告管理", "", btnPrimary("新建公告"))}
    <div class="card" style="margin-bottom:14px">
      <div class="card-head"><span class="card-title">当前公告</span>${badge("已发布", "green")}<div class="grow"></div><span class="muted-2" style="font-size:11.5px">版本 12 · 11-30 09:00 发布</span></div>
      <div class="card-body">
        <div class="td-strong" style="margin-bottom:6px">demo_shop 主库维护</div>
        <div class="muted" style="font-size:12.5px;line-height:20px">11-30 22:00–23:00 进行主库切换，期间查询自动路由到只读副本，变更工单暂停执行。</div>
      </div>
    </div>
    <div class="admin-grid">
      ${tableCard({
        title: "历史版本",
        searchPlaceholder: "搜索标题…",
        columns: ["#", "标题", "发布人", "状态", "发布时间", "操作"],
        rows: [
          ["12", "demo_shop 主库维护", "林晓", badge("当前", "green"), "11-30 09:00", link("查看")],
          ["11", "v4.0.0-rc.12 已发布", "林晓", badge("历史", "gray"), "11-29 20:10", link("发布")],
          ["10", "数据源负责人制度上线", "周扬", badge("历史", "gray"), "11-28 11:30", link("发布")],
          ["9", "导出统一走工单审批", "林晓", badge("历史", "gray"), "11-27 10:00", link("发布")],
        ],
      })}
      <div class="card">
        <div class="card-head"><span class="card-title">新建公告</span></div>
        <div class="card-body">
          ${field("标题", input(""))}
          ${field("类型", select(["维护", "发布", "安全"]))}
          ${field("内容（Markdown）", `<textarea class="textarea" style="height:140px" placeholder="支持受限 Markdown…"></textarea>`)}
          <div class="switch-row"><span class="label" style="margin:0">置顶显示</span>${toggle(false)}</div>
        </div>
        ${actions("发布公告")}
      </div>
    </div>`,
  }),
);

/* -------------------------------------------------------------- settings */
write(
  "admin-settings.html",
  page({
    active: "settings",
    title: "系统设置",
    content: `
    ${pageHead("系统设置", "")}
    <div class="admin-grid">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">通用</span></div>
          <div class="card-body">
            <div class="switch-row"><span><span class="label" style="margin:0">允许注册</span><span class="hint">仅影响本地账号</span></span>${toggle(false)}</div>
            ${field("系统时区", select(["Asia/Shanghai", "UTC"]), "审批与执行时间按该时区展示")}
            ${field("默认语言", select(["简体中文", "English"]))}
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">查询</span></div>
          <div class="card-body">
            <div class="switch-row"><span><span class="label" style="margin:0">查询审批</span><span class="hint">新模型默认关闭；数据库授权即查询权限</span></span>${toggle(false)}</div>
            ${field("查询超时（毫秒）", input("30000"))}
            ${field("结果行数上限", input("1000"))}
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">执行</span></div>
          <div class="card-body">
            <div class="switch-row"><span><span class="label" style="margin:0">限制执行窗口</span><span class="hint">只允许在指定时间段执行 DDL</span></span>${toggle(true)}</div>
            ${field("允许窗口", input("周一至周五 00:00–06:00"))}
            ${field("默认 OSC 工具", select(["gh-ost", "pt-osc", "原生 DDL"]))}
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">身份提供商</span><div class="grow"></div><button class="btn btn-sm" data-toast="原型：新建身份提供商">新建</button></div>
          <div class="table-wrap">
            <table class="table">
              <thead><tr><th>名称</th><th>类型</th><th>状态</th><th>最近同步</th><th>操作</th></tr></thead>
              <tbody>
                <tr><td>企业 LDAP</td><td>LDAP</td><td>${badge("启用", "green")}</td><td class="muted-2">今天 08:00</td><td>${link("编辑")}</td></tr>
                <tr><td>Corp OIDC</td><td>OIDC</td><td>${badge("启用", "green")}</td><td class="muted-2">今天 09:02</td><td>${link("编辑")}</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">品牌</span></div>
          <div class="card-body">
            ${field("产品名称", input("Portcullis"))}
            ${field("登录说明", area("统一数据库查询、变更与授权平台"))}
            <div class="hint">登录页 Logo 与 favicon 在资源管理中维护。</div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">通知</span><div class="grow"></div><button class="btn btn-sm" data-toast="原型：新建通知渠道">新建</button></div>
          <div class="table-wrap">
            <table class="table">
              <thead><tr><th>渠道</th><th>状态</th><th>操作</th></tr></thead>
              <tbody>
                <tr><td>邮件</td><td>${badge("启用", "green")}</td><td>${link("编辑")}</td></tr>
                <tr><td>飞书机器人</td><td>${badge("启用", "green")}</td><td>${link("编辑")}</td></tr>
                <tr><td>钉钉机器人</td><td>${badge("停用", "gray")}</td><td>${link("编辑")}</td></tr>
              </tbody>
            </table>
          </div>
          <div class="card-body" style="padding-top:0">
            <div class="summary-row"><span class="summary-key">通知规则</span><span class="summary-val">${link("4 条规则")}</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">变更影响</span></div>
          <div class="card-body">
            <div class="hint">保存前会评估高影响设置；查询审批关闭后，已有查询授权不再影响查询入口。</div>
            <div class="row" style="gap:8px;margin-top:10px"><span class="chip">影响等级：中</span><span class="chip">影响 4 个数据库</span></div>
          </div>
          <div class="action-bar"><button class="btn" data-toast="原型：已评估影响">评估影响</button><div class="grow"></div><button class="btn btn-primary" data-toast="原型：设置已保存">保存</button></div>
        </div>
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------------ diagnostics */
write(
  "admin-diagnostics.html",
  page({
    active: "diagnostics",
    title: "SQL 诊断",
    content: `
    ${pageHead("SQL 诊断", "", `<button class="btn" data-toast="原型：已触发手动采集">${icon("refresh", 14)}采集快照</button>`)}
    <div class="card" style="margin-bottom:12px">
      <div class="card-body row" style="gap:8px;padding:12px 14px">
        <select class="select" style="width:180px"><option>MySQL · demo_shop</option><option>PostgreSQL · demo_analytics</option></select>
        <select class="select" style="width:120px"><option>最近 1 小时</option><option>最近 24 小时</option><option>最近 7 天</option></select>
        <span class="chip">${icon("check", 12)}采集正常</span>
        <span class="chip">探针正常</span>
        <span class="chip">已覆盖 8 张表</span>
        <div class="grow"></div>
        <span class="muted-2" style="font-size:11.5px">最近采集：10:42</span>
      </div>
    </div>
    <div class="stat-grid" style="margin-bottom:12px">
      <div class="stat-card"><div class="k">慢 SQL 数</div><div class="v">12</div><div class="hint">较上周期 +3</div></div>
      <div class="stat-card"><div class="k">平均耗时</div><div class="v">184<span style="font-size:14px;font-weight:500"> ms</span></div><div class="hint">P95 1.2s</div></div>
      <div class="stat-card"><div class="k">扫描行数</div><div class="v">3.4<span style="font-size:14px;font-weight:500">M</span></div><div class="hint">全表扫描 4 条</div></div>
    </div>
    <div class="card" style="margin-bottom:12px">
      <div class="card-head"><span class="card-title">负载趋势</span><div class="grow"></div><span class="muted-2" style="font-size:11.5px">过去 24 小时</span></div>
      <div class="card-body">
        <div class="mini-bars">${[22, 30, 26, 42, 38, 55, 48, 62, 44, 58, 72, 51, 40, 35].map((h, i) => `<span class="${i === 10 ? "hot" : ""}" style="height:${h}%"></span>`).join("")}</div>
      </div>
    </div>
    ${tableCard({
      title: "慢 SQL",
      searchPlaceholder: "搜索 SQL 摘要…",
      columns: ["SQL 摘要", "调用次数", "平均耗时", "P95", "扫描行数", "操作"],
      rows: [
        ["<span class='mono'>select * from orders where status = ?</span>", "8,420", "1.8s", "4.2s", "12,840,000", link("查看")],
        ["<span class='mono'>select * from order_items where order_id = ?</span>", "3,210", "420ms", "890ms", "3,921,000", link("查看")],
        ["<span class='mono'>select count(*) from customers where email like ?</span>", "1,204", "2.6s", "6.1s", "8,900,000", link("查看")],
        ["<span class='mono'>update orders set status = ? where created_at &lt; ?</span>", "42", "8.4s", "12s", "1,284,902", link("查看")],
      ],
    })}`,
  }),
);

/* --------------------------------------------------------------- providers */
write(
  "review-providers.html",
  page({
    active: "providers",
    title: "Provider 管理",
    content: `
    ${pageHead("Provider 管理", "", btnPrimary("新建 Provider"))}
    <div class="admin-grid">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">主 Provider</span>${badge("Primary", "blue")}${badge("启用", "green")}<div class="grow"></div><button class="btn btn-sm" data-toast="原型：测试连接成功">测试连接</button></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">名称</span><span class="summary-val">Azure OpenAI · 主</span></div>
            <div class="summary-row"><span class="summary-key">模型</span><span class="summary-val mono">gpt-4.1-mini</span></div>
            <div class="summary-row"><span class="summary-key">Base URL</span><span class="summary-val mono" style="font-size:11.5px">https://corp.openai.azure.com</span></div>
            <div class="summary-row"><span class="summary-key">API Key</span><span class="summary-val">${badge("已配置", "green")}</span></div>
            <div class="summary-row"><span class="summary-key">优先级</span><span class="summary-val">1</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">备用 Provider</span>${badge("Backup", "gray")}${badge("启用", "green")}</div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">名称</span><span class="summary-val">DeepSeek · 备</span></div>
            <div class="summary-row"><span class="summary-key">模型</span><span class="summary-val mono">deepseek-chat</span></div>
            <div class="summary-row"><span class="summary-key">优先级</span><span class="summary-val">2</span></div>
          </div>
        </div>
      </div>
      <div class="card">
        <div class="card-head"><span class="card-title">编辑 Provider</span></div>
        <div class="card-body">
          ${field("名称", input("Azure OpenAI · 主"))}
          ${field("类型", select(["Azure OpenAI", "OpenAI", "DeepSeek", "Anthropic"]))}
          ${field("Base URL", input("https://corp.openai.azure.com"))}
          ${field("API Key", `<input class="input" type="password" placeholder="留空表示不修改" />`)}
          ${field("优先级", input("1"))}
          ${field("推理强度", select(["自动", "低", "中", "高"]))}
          ${field("最大输出 Tokens", input("4096"))}
          <div class="switch-row"><span class="label" style="margin:0">启用</span>${toggle(true)}</div>
        </div>
        ${actions()}
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------------------ skills */
write(
  "review-skills.html",
  adminListPage({
    active: "skills",
    title: "审核技能",
    subtitle: "",
    primary: "新建技能",
    listTitle: "审核技能",
    searchPlaceholder: "搜索技能名称…",
    columns: ["名称", "引擎", "严重级别", "状态", "操作"],
    rows: [
      ["大表加列风险", "MySQL", badge("高", "red"), badge("启用", "green"), link("编辑")],
      ["索引缺失检查", "全部", badge("中", "amber"), badge("启用", "green"), link("编辑")],
      ["跨库事务检查", "全部", badge("高", "red"), badge("启用", "green"), link("编辑")],
      ["命名规范", "全部", badge("低", "gray"), badge("启用", "green"), link("编辑")],
      ["PG 锁表风险", "PostgreSQL", badge("高", "red"), badge("停用", "gray"), link("编辑")],
    ],
    formTitle: "新建技能",
    formBody: `
      ${field("名称", input(""))}
      ${field("引擎", select(["全部", "MySQL", "PostgreSQL"]))}
      ${field("严重级别", select(["高", "中", "低"]))}
      ${field("审核提示词", area("当语句涉及大表 DDL 时，提示锁表风险并建议 OSC。"))}
      <div class="switch-row"><span class="label" style="margin:0">启用</span>${toggle(true)}</div>`,
  }),
);

/* --------------------------------------------------------------- knowledge */
write(
  "review-knowledge.html",
  page({
    active: "knowledge",
    title: "内部经验",
    content: `
    ${pageHead("内部经验", "", btnPrimary("新建经验"))}
    <div class="knowledge-grid">
      <div class="card">
        <div class="card-head"><span class="card-title">经验列表</span><div class="grow"></div><span class="badge badge-gray">5</span></div>
        <div class="card-body" style="padding:8px 10px">
          <div class="input-search">${icon("search", 14)}<input class="input" placeholder="搜索标题或范围…" /></div>
        </div>
        <div class="knowledge-list">
          <div class="knowledge-item active"><div class="td-strong">orders 大表加列必须走 OSC</div><div class="td-sub">demo_shop / orders · 高 · 已启用</div></div>
          <div class="knowledge-item"><div class="td-strong">账单表禁止物理删除</div><div class="td-sub">demo_billing / invoices · 高 · 已启用</div></div>
          <div class="knowledge-item"><div class="td-strong">客户邮箱查询要走索引</div><div class="td-sub">demo_shop / customers · 中 · 已启用</div></div>
          <div class="knowledge-item"><div class="td-strong">事件表按天分区</div><div class="td-sub">demo_analytics / events · 中 · 已启用</div></div>
          <div class="knowledge-item"><div class="td-strong">历史遗留：禁止使用 SELECT *</div><div class="td-sub">全局 · 低 · 停用</div></div>
        </div>
      </div>
      <div class="card">
        <div class="card-head"><span class="card-title">orders 大表加列必须走 OSC</span>${badge("高", "red")}${badge("已启用", "green")}<div class="grow"></div><button class="btn btn-sm" data-toast="原型：评估通过">${icon("check", 13)}评估</button></div>
        <div class="card-body">
          <div class="row" style="gap:8px;margin-bottom:12px"><span class="chip">范围：demo_shop / orders</span><span class="chip">来源：人工维护</span><span class="chip">更新于 11-28</span></div>
          ${field("经验内容", `<textarea class="textarea" style="height:180px">orders 表数据量超过 100 万行，新增列或索引必须使用 gh-ost，禁止原生 ALTER。执行窗口为工作日 00:00–06:00。</textarea>`)}
          <div class="hint">该经验会作为审核技能的一部分参与 AI 预审，不会直接阻断执行。</div>
        </div>
        ${actions()}
      </div>
    </div>`,
  }),
);

/* ---------------------------------------------------------------- budget */
write(
  "review-budget.html",
  page({
    active: "budget",
    title: "AI 预算",
    content: `
    ${pageHead("AI 预算", "")}
    <div class="stat-grid" style="margin-bottom:14px">
      <div class="stat-card"><div class="k">今日花费</div><div class="v">¥ 42.30</div><div class="hint">预算 ¥ 200.00</div></div>
      <div class="stat-card"><div class="k">预算使用率</div><div class="v">21%</div><div class="hint">低于 80% 告警阈值</div></div>
      <div class="stat-card"><div class="k">今日调用</div><div class="v">1,284</div><div class="hint">失败 6 次</div></div>
    </div>
    <div class="admin-grid">
      <div class="card">
        <div class="card-head"><span class="card-title">预算设置</span>${badge("全局预算", "blue")}</div>
        <div class="card-body">
          <div class="switch-row"><span><span class="label" style="margin:0">启用预算限制</span><span class="hint">超过日预算后暂停 AI 预审</span></span>${toggle(true)}</div>
          <div class="inline-fields">${field("币种", select(["CNY", "USD", "EUR"]))}${field("日预算", input("200.00"))}</div>
          ${field("告警阈值（%）", input("80"))}
          ${field("输入价格 / 百万 tokens", input("2.00"))}
          ${field("输出价格 / 百万 tokens", input("8.00"))}
        </div>
        ${actions()}
      </div>
      <div class="card">
        <div class="card-head"><span class="card-title">变更历史</span></div>
        <div class="table-wrap">
          <table class="table">
            <thead><tr><th>版本</th><th>修改人</th><th>时间</th><th>变更项</th></tr></thead>
            <tbody>
              <tr><td>v4</td><td>林晓</td><td>11-30 09:20</td><td>日预算 150 → 200</td></tr>
              <tr><td>v3</td><td>周扬</td><td>11-25 16:40</td><td>告警阈值 70 → 80</td></tr>
              <tr><td>v2</td><td>林晓</td><td>11-20 11:02</td><td>输出价格调整</td></tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------------- rulesets */
write(
  "review-rulesets.html",
  adminListPage({
    active: "rulesets",
    title: "规则集",
    subtitle: "",
    primary: "新建规则集",
    listTitle: "规则集",
    searchPlaceholder: "搜索规则集…",
    columns: ["名称", "技能数", "绑定流程", "状态", "操作"],
    rows: [
      ["MySQL 标准审核", "6", "订单变更流程、数据订正流程", badge("启用", "green"), link("编辑")],
      ["PostgreSQL 标准审核", "5", "—", badge("启用", "green"), link("编辑")],
      ["严格变更审核", "8", "订单变更流程", badge("启用", "green"), link("编辑")],
      ["历史规则集", "3", "—", badge("停用", "gray"), link("编辑")],
    ],
    formTitle: "新建规则集",
    formBody: `
      ${field("名称", input(""))}
      ${field("审核技能", `<input class="input" placeholder="搜索技能…" />`)}
      <div class="row" style="gap:6px;flex-wrap:wrap;margin-bottom:12px">
        <span class="chip">大表加列风险</span><span class="chip">索引缺失检查</span><span class="chip">命名规范</span>
      </div>
      <div class="switch-row"><span class="label" style="margin:0">启用</span>${toggle(true)}</div>
      <div class="hint" style="margin-top:10px">修改绑定会影响新提交的工单；已提交工单使用冻结快照。</div>`,
  }),
);
