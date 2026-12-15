import { icon, page, pageHead, write } from "./shell.mjs";
import "./extra-pages.mjs";

const engine = (kind, text) => `<div class="engine ${kind}">${text}</div>`;

const avatar = (name, cls = "") =>
  `<div class="avatar sm ${cls}">${name.slice(0, 1)}</div>`;


const badge = (text, tone = "gray", ic = "") =>
  `<span class="badge badge-${tone}">${ic ? icon(ic, 11) : ""}${text}</span>`;
const link = (text, href = "#") =>
  `<a class="link" href="${href}" data-toast="原型：${text}">${text}</a>`;

/* ------------------------------------------------------------------ home */
const dbRow = ({ kind, label, engineText, dbType, version, host, owner, ownerCls, level, levelTone, recent }) => `
  <tr>
    <td>
      <div class="row">
        ${engine(kind, engineText)}
        <div>
          <div class="td-strong">${label}</div>
          <div class="td-sub">${host}</div>
        </div>
      </div>
    </td>
    <td>${dbType}</td>
    <td class="mono" style="font-size:11.5px">${version}</td>
    <td><div class="row">${avatar(owner, ownerCls)}<span>${owner}</span></div></td>
    <td>${badge(level, levelTone)}</td>
    <td>${badge("可查询", "green", "check")}</td>
    <td class="muted-2">${recent}</td>
    <td><a class="link" href="database-detail.html">查看</a></td>
  </tr>`;

const home = page({
  active: "home",
  title: "首页",
  content: `
  ${pageHead("首页", "")}
  <div class="card notice-card">
    <div class="notice-head">
      <div class="notice-icon">${icon("megaphone", 17)}</div>
      <span class="card-title">系统公告</span>
      <span class="badge badge-amber">1 条重要</span>
      <div class="grow"></div>
      <a class="btn-link" href="#" data-toast="原型：查看全部公告">查看全部公告 →</a>
    </div>
    <div class="notice-grid">
      <div class="notice-item">
        <div class="ann-ico amber">${icon("tool", 15)}</div>
        <div>
          <div class="ann-title">demo_shop 主库维护</div>
          <div class="ann-body">11-30 22:00–23:00 进行主库切换，期间查询自动路由到只读副本，变更工单暂停执行。</div>
          <div class="ann-meta"><span class="badge badge-amber">维护</span><span>11-30 09:00</span></div>
        </div>
      </div>
      <div class="notice-item">
        <div class="ann-ico blue">${icon("megaphone", 15)}</div>
        <div>
          <div class="ann-title">v4.0.0-rc.12 已发布</div>
          <div class="ann-body">SQL 查询改为数据库优先；导出统一走工单审批，审批人默认为数据库负责人或管理员。</div>
          <div class="ann-meta"><span class="badge badge-blue">发布</span><span>11-29 20:10</span></div>
        </div>
      </div>
      <div class="notice-item">
        <div class="ann-ico green">${icon("shield", 15)}</div>
        <div>
          <div class="ann-title">数据库负责人制度上线</div>
          <div class="ann-body">创建数据库的人自动成为负责人，可把查询权限授予其他成员；管理员保留管理操作审批权。</div>
          <div class="ann-meta"><span class="badge badge-green">安全</span><span>11-28 11:30</span></div>
        </div>
      </div>
    </div>
  </div>

  <div class="grid-home" style="margin-top:14px">
    <div class="card">
      <div class="card-head">
        <span class="card-title">我的数据库</span>
        <span class="badge badge-gray">4</span>
        <div class="grow"></div>
        <div class="input-search" style="width:200px">
          <input class="input" placeholder="搜索数据库…" />
          ${icon("search", 14)}
        </div>
      </div>
      <div class="table-wrap">
        <table class="table" data-paginate="10">
          <thead><tr><th>数据库</th><th>数据库类型</th><th>版本</th><th>负责人</th><th>等级</th><th>权限</th><th>最近使用</th><th>操作</th></tr></thead>
          <tbody>
            ${dbRow({ kind: "mysql", label: "demo_shop", engineText: "MY", dbType: "MySQL", version: "8.0.34", host: "192.168.215.12:3306", owner: "林晓", ownerCls: "", level: "C 级", levelTone: "blue", recent: "今天 10:42" })}
            ${dbRow({ kind: "mysql", label: "demo_billing", engineText: "MY", dbType: "MySQL", version: "8.0.29", host: "192.168.215.13:3306", owner: "周扬", ownerCls: "blue", level: "B 级", levelTone: "amber", recent: "昨天 18:20" })}
            ${dbRow({ kind: "pg", label: "demo_analytics", engineText: "PG", dbType: "PostgreSQL", version: "16.3", host: "192.168.215.21:5432", owner: "陈默", ownerCls: "violet", level: "C 级", levelTone: "blue", recent: "11-28 15:06" })}
            ${dbRow({ kind: "pg", label: "demo_crm", engineText: "PG", dbType: "PostgreSQL", version: "16.1", host: "192.168.215.22:5432", owner: "林晓", ownerCls: "", level: "B 级", levelTone: "amber", recent: "11-27 09:31" })}
          </tbody>
        </table>
      </div>
      <div class="card-foot">共 4 个数据库 · 均可查询；导出需创建工单审批</div>
    </div>

    <div class="stack">
      <div class="card">
        <div class="card-head">
          <span class="card-title">待我处理</span>
          <div class="grow"></div>
          <a class="btn-link" href="workbench-tickets.html">去处理</a>
        </div>
        <div class="card-body" style="padding-top:6px;padding-bottom:6px">
          <div class="summary-row">
            <span class="summary-key">导出工单</span>
            <span class="summary-val"><span class="badge badge-amber">2 条待审批</span></span>
          </div>
          <div class="summary-row">
            <span class="summary-key">变更工单</span>
            <span class="summary-val"><span class="badge badge-amber">3 条待审批</span></span>
          </div>
          <div class="summary-row">
            <span class="summary-key">权限申请</span>
            <span class="summary-val"><span class="badge badge-gray">0 条</span></span>
          </div>
        </div>
      </div>
    </div>
  </div>`,
});
write("home.html", home);

/* ------------------------------------------------------------ query console */
const dbSelect = (activeKey) => `
  <div class="card db-select-card">
    <div class="card-body" style="padding:12px 14px">
      <div class="label" style="margin-bottom:6px">数据库</div>
      <select class="select" id="db-select" aria-label="选择数据库">
        <optgroup label="MySQL">
          <option value="demo_shop" ${activeKey === "demo_shop" ? "selected" : ""}>demo_shop</option>
          <option value="demo_billing" ${activeKey === "demo_billing" ? "selected" : ""}>demo_billing</option>
        </optgroup>
        <optgroup label="PostgreSQL">
          <option value="demo_analytics" ${activeKey === "demo_analytics" ? "selected" : ""}>demo_analytics</option>
          <option value="demo_crm" ${activeKey === "demo_crm" ? "selected" : ""}>demo_crm</option>
        </optgroup>
      </select>
      <div class="hint" style="margin-top:6px">仅显示你有查询权限的数据库</div>
    </div>
  </div>`;

const tableList = (tables) =>
  tables
    .map(
      (name, i) => `
      <div class="tree-item ${i === 2 ? "active" : ""}" data-table="${name}">
        ${icon("table", 13)}<span>${name}</span>
      </div>`,
    )
    .join("");

const sqlShop = `<span class="sql-k">select</span>
  o.id,
  o.status,
  o.total_amount,
  c.name <span class="sql-k">as</span> customer_name,
  o.created_at
<span class="sql-k">from</span> orders o
<span class="sql-k">join</span> customers c <span class="sql-k">on</span> c.id = o.customer_id
<span class="sql-k">where</span> o.created_at &gt;= <span class="sql-s">'2026-11-01'</span>
<span class="sql-k">order by</span> o.created_at <span class="sql-k">desc</span>
<span class="sql-k">limit</span> 100;`;

const sqlAnalytics = `<span class="sql-k">select</span>
  event_name,
  <span class="sql-f">count</span>(*) <span class="sql-k">as</span> events,
  <span class="sql-f">count</span>(<span class="sql-k">distinct</span> user_id) <span class="sql-k">as</span> users
<span class="sql-k">from</span> events
<span class="sql-k">where</span> occurred_at &gt;= <span class="sql-s">'2026-11-01'</span>
<span class="sql-k">group by</span> event_name
<span class="sql-k">order by</span> events <span class="sql-k">desc</span>
<span class="sql-k">limit</span> 50;`;

const gutters = (n) =>
  Array.from({ length: n }, (_, i) => `<div>${i + 1}</div>`).join("");

const resultRows = [
  ["10482", "paid", "1,286.00", "上海蓝湖科技", "2026-11-30 09:42:11"],
  ["10481", "pending", "328.50", "杭州云栖商贸", "2026-11-30 09:38:02"],
  ["10480", "paid", "4,960.00", "北京知行数据", "2026-11-30 09:21:47"],
  ["10479", "refunded", "899.00", "深圳前海网络", "2026-11-30 08:55:19"],
  ["10478", "paid", "2,150.00", "成都星河互娱", "2026-11-29 22:10:05"],
  ["10477", "pending", "76.00", "武汉光谷软件", "2026-11-29 21:44:30"],
  ["10476", "paid", "13,420.00", "广州南沙物流", "2026-11-29 20:18:12"],
  ["10475", "cancelled", "420.00", "南京建邺传媒", "2026-11-29 19:02:55"],
];

const resultTable = `
  <table class="table result-table">
    <thead><tr><th>id</th><th>status</th><th class="num">total_amount</th><th>customer_name</th><th>created_at</th></tr></thead>
    <tbody>
      ${resultRows
        .map(
          (r) => `<tr><td>${r[0]}</td><td>${r[1]}</td><td class="num">${r[2]}</td><td>${r[3]}</td><td>${r[4]}</td></tr>`,
        )
        .join("")}
    </tbody>
  </table>`;

const historyTable = (kind = "shop") => {
  const rows =
    kind === "analytics"
      ? [
          ["11-30 10:42:18", "select event_name, count(*) as events … limit 50", "ok", "12ms"],
          ["11-30 10:31:02", "select count(distinct user_id) from sessions", "ok", "4ms"],
          ["11-30 09:58:44", "select * from daily_metrics order by day desc limit 30", "ok", "7ms"],
          ["11-29 18:22:10", "select * from funnel_steps where step > 3", "fail", "—"],
          ["11-29 17:05:36", "select * from users_dim limit 50", "ok", "23ms"],
        ]
      : [
          ["11-30 10:42:18", "select o.id, o.status, o.total_amount … limit 100", "ok", "12ms"],
          ["11-30 10:31:02", "select count(*) from orders where status = 'paid'", "ok", "4ms"],
          ["11-30 09:58:44", "select * from customers limit 50", "ok", "7ms"],
          ["11-29 18:22:10", "select * from orders where created_at > '2026-11-01'", "fail", "—"],
          ["11-29 17:05:36", "select * from order_items where order_id = 10482", "ok", "23ms"],
        ];
  return `
  <table class="table result-table">
    <thead><tr><th>开始时间</th><th>SQL</th><th>状态</th><th>耗时</th><th></th></tr></thead>
    <tbody>
      ${rows
        .map(
          ([time, sql, state, cost]) =>
            `<tr><td>${time}</td><td>${sql}</td><td>${state === "ok" ? '<span class="status-ok">成功</span>' : '<span class="status-fail">失败</span>'}</td><td>${cost}</td><td><a class="link" href="#">再次执行</a></td></tr>`,
        )
        .join("")}
    </tbody>
  </table>`;
};

const consoleShell = ({ dsKey, engineName, tables, sql, gutterCount, historyActive = false, historyKind = "shop" }) => `
  ${pageHead("SQL 查询", "")}
  <div class="console">
    <div class="console-left">
      ${dbSelect(dsKey)}
      <div class="card tables-card">
        <div class="card-head">
          <span class="card-title">表 <span id="table-count" class="muted-2">(${tables.length})</span></span>
          <div class="grow"></div>
          <span class="muted-2" id="table-engine" style="font-size:11px">${engineName}</span>
        </div>
        <div class="card-body" style="padding:8px 8px 0">
          <div class="input-search">${icon("search", 14)}<input class="input" placeholder="搜索表名…" /></div>
        </div>
        <div class="tables-list" id="table-list">${tableList(tables)}</div>
        <div class="card-foot" id="table-foot">显示 ${tables.length} / ${tables.length} 张表</div>
      </div>
    </div>

    <div class="console-right">
      <div class="card editor-card">
        <div class="editor-tabs">
          <div class="editor-tab active">查询 1 ${icon("x", 11)}</div>
          <button class="icon-btn" style="width:24px;height:24px" data-toast="原型：新建查询标签">${icon("plus", 13)}</button>
          <div class="grow"></div>
        </div>
        <div class="editor-toolbar">
          <span class="muted-2" style="font-size:11.5px">Schema</span>
          <select class="select" style="width:148px;height:30px" aria-label="选择 Schema">
            <option>public</option>
            <option>analytics</option>
          </select>
          <button class="btn btn-primary btn-sm">${icon("play", 13)}运行</button>
          <button class="btn btn-sm" data-toast="原型：格式化 SQL">${icon("code", 13)}格式化</button>
          <div class="grow"></div>
          <a class="btn btn-sm" href="assistant.html">${icon("info", 13)}AI 助手</a>
          <a class="btn btn-sm" href="export-ticket.html">${icon("download", 13)}导出工单</a>
          <button class="icon-btn" data-toast="原型：更多操作">${icon("more", 16)}</button>
        </div>
        <div class="sql-editor">
          <div class="gutter">${gutters(gutterCount)}</div>
          <pre class="sql-code">${sql}</pre>
        </div>
        <div class="result-tabs">
          <div class="result-tab ${historyActive ? "" : "active"}" data-tab="result">结果 (8)</div>
          <div class="result-tab ${historyActive ? "active" : ""}" data-tab="history">执行记录</div>
        </div>
        <div class="result-panel" data-panel="result" ${historyActive ? "hidden" : ""}>
          ${resultTable}
          <div class="result-status"><span class="status-ok">执行成功</span><span>12ms</span><span>返回 8 行</span><div class="grow"></div><span>已加载 8 行 · 结果完整</span></div>
        </div>
        <div class="result-panel" data-panel="history" ${historyActive ? "" : "hidden"}>
          ${historyTable(historyKind)}
        </div>
      </div>
    </div>
  </div>`;

write(
  "query-console.html",
  page({
    active: "query",
    title: "SQL 查询",
    contentClass: "flush",
    content: consoleShell({
      dsKey: "demo_shop",
      engineName: "MySQL 8.0",
      tables: ["customers", "products", "orders", "order_items", "payments", "refunds", "coupons", "shipments"],
      sql: sqlShop,
      gutterCount: 12,
    }),
  }),
);

write(
  "query-switch.html",
  page({
    active: "query",
    title: "SQL 查询 · 切换数据库",
    contentClass: "flush",
    content: consoleShell({
      dsKey: "demo_analytics",
      engineName: "PostgreSQL 16",
      tables: ["events", "daily_metrics", "sessions", "users_dim", "funnel_steps"],
      sql: sqlAnalytics,
      gutterCount: 9,
      historyActive: true,
      historyKind: "analytics",
    }),
  }),
);

/* ---------------------------------------------------------------- empty */
write(
  "query-empty.html",
  page({
    active: "query",
    title: "SQL 查询 · 无可用数据库",
    content: `
    ${pageHead("SQL 查询", "")}
    <div class="console">
      <div class="console-left">
        <div class="card ds-card" style="max-height:none">
          <div class="card-head"><span class="card-title">我的数据库</span><div class="grow"></div><span class="badge badge-gray">0</span></div>
          <div class="ds-list">
            <div class="empty" style="padding:26px 12px">
              <div class="empty-icon" style="width:42px;height:42px;border-radius:12px">${icon("database", 20)}</div>
              <p style="font-size:12px">暂无已授权的数据库</p>
            </div>
          </div>
          <div class="card-foot">联系数据库负责人或管理员开通</div>
        </div>
        <div class="card" style="flex:1">
          <div class="card-head"><span class="card-title">可申请的数据库</span></div>
          <div class="ds-list">
            <div class="ds-item" style="cursor:default">
              ${engine("pg", "PG")}
              <div class="grow"><div class="name">demo_crm</div><div class="meta">负责人 林晓 · PostgreSQL</div></div>
              <span class="badge badge-amber">需申请</span>
            </div>
            <div style="padding:8px 9px">
              <button class="btn btn-sm" data-toast="原型：已提交 demo_crm 的访问申请">${icon("send", 13)}申请访问</button>
            </div>
          </div>
          <div class="card-foot">申请由数据库负责人或管理员审批</div>
        </div>
      </div>
      <div class="console-right">
        <div class="card" style="flex:1;display:flex;align-items:center;justify-content:center">
          <div class="empty">
            <div class="empty-icon">${icon("database", 26)}</div>
            <h3>暂无可用数据库</h3>
            <p>你还没有可查询的数据库。请联系数据库负责人或管理员开通；已提交的申请会在这里显示进度。</p>
            <div class="empty-actions">
              <button class="btn btn-primary" data-toast="原型：已提交 demo_crm 的访问申请">${icon("send", 14)}申请访问 demo_crm</button>
              <button class="btn" data-toast="原型：查看申请记录">查看申请记录</button>
            </div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------- submit ticket */
write(
  "submit-ticket.html",
  page({
    active: "tickets",
    title: "创建工单",
    content: `
    ${pageHead("创建工单", "选择数据库和工单类型，填写变更内容并完成预审。", `<a class="btn" href="workbench-tickets.html">${icon("fileText", 14)}返回工单管理</a>`)}
    <div class="card" style="max-width:1080px">
      <div class="form-section">
        <div class="field">
          <span class="label">数据库 <span class="req">*</span></span>
          <select class="select">
            <optgroup label="MySQL">
              <option selected>MySQL · demo_shop（你负责）</option>
              <option>MySQL · demo_billing</option>
            </optgroup>
            <optgroup label="PostgreSQL">
              <option>PostgreSQL · demo_analytics</option>
              <option>PostgreSQL · demo_crm</option>
            </optgroup>
          </select>
        </div>
        <div class="field" style="margin-bottom:0">
          <span class="label">工单类型 <span class="req">*</span></span>
          <select class="select" id="ticket-type">
            <option selected>结构变更（DDL）</option>
            <option>数据变更（DML）</option>
          </select>
          <span class="hint">已根据 SQL 自动识别为结构变更；同一张工单不能混写 DDL 与 DML。</span>
        </div>
      </div>

      <div class="form-section">
        <div class="form-section-title">工单信息</div>
        <div class="field">
          <span class="label">变更原因 <span class="req">*</span></span>
          <textarea class="textarea">订单状态字段用于新版本订单流转，默认 pending；上线前已完成历史数据回填。</textarea>
        </div>
        <div class="field" style="margin-bottom:0">
          <span class="label">执行时间</span>
          <label class="radio-row">
            <input type="radio" name="exec-time" />
            <span class="radio-title">审批通过后立即执行</span>
            <span class="hint">直接进入执行队列，不额外排期</span>
          </label>
          <label class="radio-row">
            <input type="radio" name="exec-time" checked />
            <span class="radio-title">定时执行</span>
            <input class="input" style="max-width:220px;margin-left:12px" value="2026-12-01 02:00" />
          </label>
        </div>
      </div>

      <div class="form-section">
        <div class="form-section-title">SQL</div>
        <div style="border:1px solid var(--border);border-radius:8px;overflow:hidden">
          <div class="sql-editor" style="height:176px">
            <div class="gutter">${gutters(6)}</div>
            <pre class="sql-code"><span class="sql-k">ALTER TABLE</span> orders
  <span class="sql-k">ADD COLUMN</span> status <span class="sql-k">varchar</span>(32) <span class="sql-k">NOT NULL DEFAULT</span> <span class="sql-s">'pending'</span>;

<span class="sql-k">CREATE INDEX</span> idx_orders_status <span class="sql-k">ON</span> orders (status);

<span class="sql-k">ALTER TABLE</span> order_items
  <span class="sql-k">ADD COLUMN</span> discount_amount <span class="sql-k">decimal</span>(10,2) <span class="sql-k">NOT NULL DEFAULT</span> 0;</pre>
          </div>
        </div>
        <div class="row" style="margin-top:10px">
          <button class="btn" data-toast="原型：正在运行 AI 预审">${icon("refresh", 14)}运行预审</button>
          <span class="hint">预审按语句逐条返回结果，在下方展示；有阻断项时不能提交。</span>
        </div>
      </div>

      <div class="form-section">
        <div class="form-section-title">预审结果 <span class="badge badge-green">通过</span></div>
        <div class="review-filters">
          <span class="chip active" data-filter="all">全部 3</span>
          <span class="chip" data-filter="passed">通过 1</span>
          <span class="chip" data-filter="warning">提示 2</span>
          <span class="chip" data-filter="blocked">阻断 0</span>
        </div>
        <div class="precheck-ok" style="margin-bottom:10px">${icon("check", 14)}3 条语句 · 0 个阻断项 · 2 条提示 · 耗时 8s</div>
        <div class="review-list">
          <div class="review-item" data-status="passed">
            <button class="review-head" type="button" data-review-head>
              <span class="stmt-index">1</span>
              <span class="badge badge-gray">ALTER TABLE</span>
              <span class="stmt-preview mono">ALTER TABLE orders ADD COLUMN status varchar(32) NOT NULL DEFAULT 'pending';</span>
              <span class="badge badge-green">通过</span>
              <span class="review-count">0 条发现</span>
              <span class="review-chev">${icon("chevronDown", 14)}</span>
            </button>
            <div class="review-body">
              <div class="review-empty">该语句未发现问题。</div>
            </div>
          </div>
          <div class="review-item open" data-status="warning">
            <button class="review-head" type="button" data-review-head>
              <span class="stmt-index">2</span>
              <span class="badge badge-gray">CREATE INDEX</span>
              <span class="stmt-preview mono">CREATE INDEX idx_orders_status ON orders (status);</span>
              <span class="badge badge-amber">提示</span>
              <span class="review-count">1 条发现</span>
              <span class="review-chev">${icon("chevronDown", 14)}</span>
            </button>
            <div class="review-body">
              <div class="finding">
                <span class="badge badge-amber">提示</span>
                <div>
                  <div class="td-strong">大表建索引建议走 OSC 或低峰期</div>
                  <div class="td-sub">orders 预估 128 万行，原生 CREATE INDEX 可能锁表。</div>
                </div>
              </div>
            </div>
          </div>
          <div class="review-item" data-status="warning">
            <button class="review-head" type="button" data-review-head>
              <span class="stmt-index">3</span>
              <span class="badge badge-gray">ALTER TABLE</span>
              <span class="stmt-preview mono">ALTER TABLE order_items ADD COLUMN discount_amount decimal(10,2) NOT NULL DEFAULT 0;</span>
              <span class="badge badge-amber">提示</span>
              <span class="review-count">1 条发现</span>
              <span class="review-chev">${icon("chevronDown", 14)}</span>
            </button>
            <div class="review-body">
              <div class="finding">
                <span class="badge badge-amber">提示</span>
                <div>
                  <div class="td-strong">新增列带默认值</div>
                  <div class="td-sub">order_items 预估 390 万行，建议在低峰期执行。</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="action-bar">
        <button class="btn" data-toast="原型：草稿已保存">${icon("save", 14)}保存草稿</button>
        <div class="grow"></div>
        <a class="btn btn-primary" href="workbench-tickets.html">${icon("send", 14)}提交审批</a>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------- export ticket */
write(
  "export-ticket.html",
  page({
    active: "tickets",
    title: "发起导出工单",
    content: `
    ${pageHead("发起导出工单", "导出需要审批，通过后可在我的工单下载。", `<a class="btn" href="query-console.html">${icon("code", 14)}返回查询</a>`)}
    <div class="grid-main">
      <div class="card">
        <div class="form-section">
          <div class="form-section-title">数据来源 <span class="badge badge-blue">由查询带入</span></div>
          <div class="row" style="margin-bottom:12px">
            ${engine("mysql", "MY")}
            <div><div class="td-strong">MySQL · demo_shop</div><div class="td-sub">负责人 林晓 · 你当前有查询权限</div></div>
            <div class="grow"></div>
            <a class="btn-link" href="query-console.html">修改来源</a>
          </div>
          <div style="border:1px solid var(--border);border-radius:8px;background:#fafbfc;padding:10px 12px;font-family:var(--mono);font-size:11.5px;line-height:19px;color:#3f4650">
            <span class="sql-k">select</span> o.id, o.status, o.total_amount, c.name, o.created_at<br/>
            <span class="sql-k">from</span> orders o <span class="sql-k">join</span> customers c <span class="sql-k">on</span> c.id = o.customer_id<br/>
            <span class="sql-k">where</span> o.created_at &gt;= <span class="sql-s">'2026-11-01'</span> <span class="sql-k">limit</span> 100000;
          </div>
          <div class="hint" style="margin-top:8px">导出执行的是提交时的 SQL 快照；调整 SQL 请回到SQL 查询重新发起。</div>
        </div>

        <div class="form-section">
          <div class="form-section-title">导出设置</div>
          <div class="field">
            <span class="label">导出范围</span>
            <div class="segmented"><span class="active">当前结果集（1,240 行）</span><span>自定义上限</span></div>
          </div>
          <div class="form-row">
            <div class="field">
              <span class="label">文件格式</span>
              <select class="select"><option>CSV（UTF-8，逗号分隔）</option><option>XLSX</option></select>
            </div>
            <div class="field">
              <span class="label">文件名</span>
              <input class="input" value="demo_shop_orders_20261130" />
            </div>
          </div>
          <div class="field">
            <span class="label">申请说明</span>
            <textarea class="textarea">对账需要导出 11 月订单明细，仅在财务内部分析使用。</textarea>
          </div>
          <div class="hint">手机号、邮箱会按数据库脱敏规则处理；导出链接 24 小时内有效。</div>
        </div>

        <div class="action-bar">
          <button class="btn" data-toast="原型：草稿已保存">${icon("save", 14)}保存草稿</button>
          <div class="grow"></div>
          <a class="btn btn-primary" href="workbench-tickets.html">${icon("send", 14)}提交审批</a>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">审批信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">审批人</span><span class="summary-val">负责人 林晓 或管理员</span></div>
            <div class="summary-row"><span class="summary-key">预计行数</span><span class="summary-val">1,240 行</span></div>
            <div class="summary-row"><span class="summary-key">文件大小</span><span class="summary-val">约 180 KB</span></div>
            <div class="summary-row"><span class="summary-key">下载有效期</span><span class="summary-val">24 小时</span></div>
            <div class="summary-row"><span class="summary-key">脱敏</span><span class="summary-val">手机号、邮箱</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">处理流程</span></div>
          <div class="card-body">
            <div class="timeline">
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">提交导出申请</div><div class="tl-sub">冻结 SQL、范围和脱敏规则</div></div></div>
              <div class="tl-step"><div class="tl-dot current"></div><div><div class="tl-title">负责人或管理员审批</div><div class="tl-sub">任一通过即可</div></div></div>
              <div class="tl-step"><div class="tl-dot"></div><div><div class="tl-title">生成并下载</div><div class="tl-sub">我的工单中下载，24 小时有效</div></div></div>
            </div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------- export approval */
const exportRow = ({ no, ds, applicant, rows, status, tone, time, selected = false }) => `
  <tr class="${selected ? "selected" : ""}" style="${selected ? "background:#f0f6ff" : ""}">
    <td class="mono" style="font-size:11.5px">${no}</td>
    <td><div class="td-strong">${ds}</div><div class="td-sub">${rows} 行</div></td>
    <td>${applicant}</td>
    <td>${badge(status, tone)}</td>
    <td class="muted-2">${time}</td>
  </tr>`;

write(
  "export-approval.html",
  page({
    active: "tickets",
    title: "待我审批 · 导出工单",
    content: `
    ${pageHead("待我审批", "导出工单由数据库负责人或管理员审批，任一通过即可。")}
    <div class="row" style="gap:18px;border-bottom:1px solid var(--border);margin-bottom:14px">
      <a class="result-tab" href="workbench-tickets.html">变更工单 (3)</a>
      <span class="result-tab active">导出工单 (2)</span>
      <div class="grow"></div>
      <span class="muted-2" style="font-size:11.5px;padding-bottom:9px">审批复用提交时冻结的 SQL 与脱敏规则</span>
    </div>
    <div class="grid-main">
      <div class="card">
        <div class="table-wrap">
          <table class="table" data-paginate="5">
            <thead><tr><th>单号</th><th>数据库 / 行数</th><th>申请人</th><th>状态</th><th>提交时间</th></tr></thead>
            <tbody>
              ${exportRow({ no: "EXP-20261130-002", ds: "demo_shop", rows: "1,240", applicant: "周扬", status: "待审批", tone: "amber", time: "今天 10:42", selected: true })}
              ${exportRow({ no: "EXP-20261130-001", ds: "demo_billing", rows: "860", applicant: "陈默", status: "待审批", tone: "amber", time: "今天 09:15" })}
              ${exportRow({ no: "EXP-20261129-006", ds: "demo_shop", rows: "12,400", applicant: "周扬", status: "已通过", tone: "green", time: "昨天 16:20" })}
              ${exportRow({ no: "EXP-20261129-004", ds: "demo_analytics", rows: "32,000", applicant: "陈默", status: "已拒绝", tone: "red", time: "昨天 11:02" })}
              ${exportRow({ no: "EXP-20261128-003", ds: "demo_crm", rows: "420", applicant: "林晓", status: "已完成", tone: "blue", time: "11-28 15:12" })}
            </tbody>
          </table>
        </div>
        <div class="card-foot">2 条待审批 · 审批后立即生成导出文件</div>
      </div>

      <div class="card">
        <div class="card-head">
          <span class="card-title mono" style="font-size:12.5px">EXP-20261130-002</span>
          ${badge("待审批", "amber")}
        </div>
        <div class="card-body" style="padding-top:4px">
          <div class="summary-row"><span class="summary-key">申请人</span><span class="summary-val">周扬</span></div>
          <div class="summary-row"><span class="summary-key">数据库</span><span class="summary-val">MySQL · demo_shop</span></div>
          <div class="summary-row"><span class="summary-key">范围 / 格式</span><span class="summary-val">1,240 行 · CSV</span></div>
          <div class="summary-row"><span class="summary-key">脱敏</span><span class="summary-val">手机号、邮箱</span></div>
          <div class="summary-row"><span class="summary-key">提交时间</span><span class="summary-val">今天 10:42</span></div>
          <div class="field" style="margin-top:14px;margin-bottom:0">
            <span class="label">来源 SQL</span>
            <div style="border:1px solid var(--border);border-radius:8px;background:#fafbfc;padding:10px 12px;font-family:var(--mono);font-size:11px;line-height:18px;color:#3f4650">
              select o.id, o.status, o.total_amount,<br/>c.name, o.created_at<br/>
              from orders o join customers c on c.id = o.customer_id<br/>
              where o.created_at &gt;= '2026-11-01' limit 100000;
            </div>
          </div>
        </div>
        <div class="action-bar">
          <button class="btn btn-danger" data-toast="原型：请填写拒绝原因">${icon("x", 14)}拒绝</button>
          <div class="grow"></div>
          <button class="btn btn-primary" data-toast="原型：已通过，导出文件生成中">${icon("check", 14)}通过</button>
        </div>
        <div class="card-body" style="border-top:1px solid var(--border-soft);padding-top:12px">
          <div class="timeline">
            <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">周扬 提交申请</div><div class="tl-sub">今天 10:42</div></div></div>
            <div class="tl-step"><div class="tl-dot current"></div><div><div class="tl-title">等待你审批</div><div class="tl-sub">你以数据库负责人身份收到</div></div></div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------- datasource access */
write(
  "datasource-access.html",
  page({
    active: "datasources",
    title: "数据库 · demo_shop",
    content: `
    ${pageHead(
      "MySQL · demo_shop",
      "数据库负责人和授权成员；负责人可把查询权限授予其他成员。",
      `<button class="btn" data-toast="原型：编辑连接配置">${icon("settings", 14)}编辑配置</button>
       <button class="btn btn-primary" data-toast="原型：添加授权成员">${icon("users", 14)}授权成员</button>`,
    )}
    <div class="grid-main">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">授权成员</span><span class="badge badge-gray">4</span><div class="grow"></div><span class="hint">导出不随查询授权开放</span></div>
          <div class="table-wrap">
            <table class="table" data-paginate="10">
              <thead><tr><th>成员</th><th>来源</th><th>权限</th><th>授权时间</th><th></th></tr></thead>
              <tbody>
                <tr>
                  <td><div class="row">${avatar("林晓")}<div><div class="td-strong">林晓</div><div class="td-sub">lin.xiao@corp</div></div></div></td>
                  <td><span class="badge badge-blue">创建者</span></td>
                  <td>${badge("查询", "green")} ${badge("管理", "violet")}</td>
                  <td class="muted-2">2026-10-01</td>
                  <td class="muted-2">负责人</td>
                </tr>
                <tr>
                  <td><div class="row">${avatar("周扬", "blue")}<div><div class="td-strong">周扬</div><div class="td-sub">zhou.yang@corp</div></div></div></td>
                  <td>负责人授予</td>
                  <td>${badge("查询", "green")}</td>
                  <td class="muted-2">2026-11-20</td>
                  <td><button class="btn btn-sm btn-danger" data-toast="原型：移除授权需要确认">移除</button></td>
                </tr>
                <tr>
                  <td><div class="row">${avatar("陈默", "violet")}<div><div class="td-strong">陈默</div><div class="td-sub">chen.mo@corp</div></div></div></td>
                  <td>管理员授予</td>
                  <td>${badge("查询", "green")}</td>
                  <td class="muted-2">2026-11-25</td>
                  <td><button class="btn btn-sm btn-danger" data-toast="原型：移除授权需要确认">移除</button></td>
                </tr>
                <tr>
                  <td><div class="row">${avatar("吴桐", "green")}<div><div class="td-strong">吴桐</div><div class="td-sub">wu.tong@corp</div></div></div></td>
                  <td>负责人授予</td>
                  <td>${badge("查询", "green")}</td>
                  <td class="muted-2">2026-11-28</td>
                  <td><button class="btn btn-sm btn-danger" data-toast="原型：移除授权需要确认">移除</button></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="card-foot">成员拥有该数据库全部表的只读查询权限；申请导出仍需走工单审批</div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">管理操作</span><span class="badge badge-amber">需管理员审批</span></div>
          <div class="card-body">
            <div class="summary-row"><span class="summary-key">修改连接配置</span><span class="summary-val"><button class="btn btn-sm" data-toast="原型：发起配置变更工单">发起变更</button></span></div>
            <div class="summary-row"><span class="summary-key">删除数据库</span><span class="summary-val"><button class="btn btn-sm btn-danger" data-toast="原型：删除需要管理员审批">申请删除</button></span></div>
            <div class="summary-row"><span class="summary-key">查看审计记录</span><span class="summary-val"><a class="btn-link" href="#">打开审计</a></span></div>
          </div>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">连接信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">引擎</span><span class="summary-val">MySQL 8.0</span></div>
            <div class="summary-row"><span class="summary-key">地址</span><span class="summary-val mono" style="font-size:11.5px">192.168.215.12:3306</span></div>
            <div class="summary-row"><span class="summary-key">数据库</span><span class="summary-val mono">demo_shop</span></div>
            <div class="summary-row"><span class="summary-key">表数量</span><span class="summary-val">8</span></div>
            <div class="summary-row"><span class="summary-key">状态</span><span class="summary-val">${badge("可连接", "green")}</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">负责人</span></div>
          <div class="card-body">
            <div class="row">${avatar("林晓")}<div><div class="td-strong">林晓</div><div class="td-sub">lin.xiao@corp · 创建于 2026-10-01</div></div></div>
            <div class="divider"></div>
            <div class="hint">负责人可以授权其他成员查询；管理操作（改配置、删除）由管理员审批。</div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------------ workbench tickets */
const detailHref = (no) =>
  no.startsWith("EXP-") ? "ticket-detail-export.html" : "ticket-detail-change.html";

const approvalHref = (no) =>
  no.startsWith("EXP-") ? "export-approval.html" : "ticket-detail-change.html";

const ticketRow = ({ no, type, dbName, dbType, applicant, time, status, tone, href, action = "查看" }) => `
  <tr>
    <td class="mono" style="font-size:11.5px">${no}</td>
    <td>${type}</td>
    <td class="mono">${dbName}</td>
    <td>${dbType}</td>
    <td>${applicant}</td>
    <td class="muted-2">${time}</td>
    <td>${badge(status, tone)}</td>
    <td><a class="link" href="${href}">${action}</a></td>
  </tr>`;

write(
  "workbench-tickets.html",
  page({
    active: "tickets",
    title: "工单管理",
    content: `
    ${pageHead("工单管理", "", `<a class="btn btn-primary" href="submit-ticket.html">${icon("plus", 14)}创建工单</a>`)}
    <div class="card">
      <div class="card-head" style="gap:0;padding:0 14px">
        <div class="row" style="gap:18px">
          <span class="result-tab active" data-tab="mine" style="padding:13px 2px">我的工单 (11)</span>
          <span class="result-tab" data-tab="approvals" style="padding:13px 2px">待我审批 (5)</span>
        </div>
        <div class="grow"></div>
        <div class="input-search" style="width:220px;margin:9px 0">${icon("search", 14)}<input class="input" placeholder="搜索工单编号、数据库或申请人…" /></div>
        <select class="select" style="width:116px;height:30px;margin-left:8px" aria-label="工单类型">
          <option>全部类型</option>
          <option>结构变更</option>
          <option>数据变更</option>
          <option>数据导出</option>
        </select>
      </div>
      <div class="table-wrap" data-panel="mine">
        <table class="table" data-paginate="5">
          <thead><tr><th>工单编号</th><th>工单类型</th><th>数据库名称</th><th>数据库类型</th><th>申请人</th><th>创建时间</th><th>工单状态</th><th>操作</th></tr></thead>
          <tbody>
            ${ticketRow({ no: "CHG-20261130-001", type: "结构变更", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "今天 10:12", status: "审批中", tone: "amber", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "—", type: "结构变更", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "今天 09:40", status: "草稿", tone: "gray", href: "submit-ticket.html", action: "继续编辑" })}
            ${ticketRow({ no: "CHG-20261129-007", type: "数据变更", dbName: "demo_billing", dbType: "MySQL", applicant: "林晓", time: "昨天 18:40", status: "待执行", tone: "blue", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "—", type: "数据变更", dbName: "demo_billing", dbType: "MySQL", applicant: "林晓", time: "昨天 17:12", status: "草稿", tone: "gray", href: "submit-ticket.html", action: "继续编辑" })}
            ${ticketRow({ no: "EXP-20261129-003", type: "数据导出", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "昨天 16:20", status: "已通过", tone: "green", href: "ticket-detail-export.html" })}
            ${ticketRow({ no: "—", type: "数据导出", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "11-28 15:00", status: "草稿", tone: "gray", href: "export-ticket.html", action: "继续编辑" })}
            ${ticketRow({ no: "CHG-20261128-012", type: "结构变更", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "11-28 14:02", status: "已完成", tone: "green", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "CHG-20261128-004", type: "数据变更", dbName: "demo_crm", dbType: "PostgreSQL", applicant: "林晓", time: "11-28 09:15", status: "已拒绝", tone: "red", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "EXP-20261127-002", type: "数据导出", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "11-27 15:12", status: "已完成", tone: "green", href: "ticket-detail-export.html" })}
            ${ticketRow({ no: "CHG-20261126-009", type: "结构变更", dbName: "demo_analytics", dbType: "PostgreSQL", applicant: "林晓", time: "11-26 11:30", status: "执行中", tone: "blue", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "EXP-20261125-001", type: "数据导出", dbName: "demo_billing", dbType: "MySQL", applicant: "林晓", time: "11-25 10:05", status: "已拒绝", tone: "red", href: "ticket-detail-export.html" })}
          </tbody>
        </table>
      </div>
      <div class="table-wrap" data-panel="approvals" hidden>
        <table class="table" data-paginate="5">
          <thead><tr><th>工单编号</th><th>工单类型</th><th>数据库名称</th><th>数据库类型</th><th>申请人</th><th>创建时间</th><th>工单状态</th><th>操作</th></tr></thead>
          <tbody>
            ${ticketRow({ no: "CHG-20261130-001", type: "结构变更", dbName: "demo_shop", dbType: "MySQL", applicant: "林晓", time: "今天 10:12", status: "审批中", tone: "amber", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "CHG-20261130-002", type: "数据变更", dbName: "demo_billing", dbType: "MySQL", applicant: "周扬", time: "今天 09:48", status: "审批中", tone: "amber", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "CHG-20261129-011", type: "结构变更", dbName: "demo_analytics", dbType: "PostgreSQL", applicant: "陈默", time: "昨天 17:20", status: "审批中", tone: "amber", href: "ticket-detail-change.html" })}
            ${ticketRow({ no: "EXP-20261130-002", type: "数据导出", dbName: "demo_shop", dbType: "MySQL", applicant: "周扬", time: "今天 10:42", status: "审批中", tone: "amber", href: "export-approval.html" })}
            ${ticketRow({ no: "EXP-20261130-001", type: "数据导出", dbName: "demo_billing", dbType: "MySQL", applicant: "陈默", time: "今天 09:15", status: "审批中", tone: "amber", href: "export-approval.html" })}
          </tbody>
        </table>
      </div>
    </div>`,
  }),
);

/* ------------------------------------------------------- ticket detail: change */
write(
  "ticket-detail-change.html",
  page({
    active: "tickets",
    title: "工单详情 · CHG-20261130-001",
    content: `
    ${pageHead(
      "orders 增加 status 列",
      "CHG-20261130-001 · 提交于今天 10:12",
      `<button class="btn" data-toast="原型：SQL 已复制">${icon("code", 14)}复制 SQL</button>
       <button class="btn btn-danger" data-toast="原型：撤回工单需要填写原因">${icon("x", 14)}撤回工单</button>`,
    )}
    <div class="row" style="margin:-6px 0 16px;gap:8px">
      <span class="badge badge-blue">${icon("hash", 11)}结构变更</span>
      <span class="badge badge-amber">审批中</span>
      <span class="muted-2" style="font-size:12px">MySQL · demo_shop</span>
    </div>

    <div class="grid-main">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">基本信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">工单类型</span><span class="summary-val">结构变更（DDL）</span></div>
            <div class="summary-row"><span class="summary-key">数据库</span><span class="summary-val">MySQL · demo_shop</span></div>
            <div class="summary-row"><span class="summary-key">提交人</span><span class="summary-val">林晓</span></div>
            <div class="summary-row"><span class="summary-key">提交时间</span><span class="summary-val">2026-11-30 10:12</span></div>
            <div class="summary-row"><span class="summary-key">期望执行</span><span class="summary-val">2026-12-01 02:00</span></div>
            <div class="summary-row"><span class="summary-key">回滚保护</span><span class="summary-val">已启用 · DDL 前后结构快照</span></div>
            <div class="summary-row"><span class="summary-key">审核路径</span><span class="summary-val">双人审批 · DBA 执行</span></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">SQL 与预审</span><span class="badge badge-green">${icon("check", 11)}预审通过</span></div>
          <div class="card-body">
            <div style="border:1px solid var(--border);border-radius:8px;overflow:hidden">
              <div class="sql-editor" style="height:150px">
                <div class="gutter">${gutters(3)}</div>
                <pre class="sql-code"><span class="sql-k">ALTER TABLE</span> orders
  <span class="sql-k">ADD COLUMN</span> status <span class="sql-k">varchar</span>(32) <span class="sql-k">NOT NULL DEFAULT</span> <span class="sql-s">'pending'</span>,
  <span class="sql-k">ADD INDEX</span> idx_orders_status (status);</pre>
              </div>
            </div>
            <div class="precheck-ok" style="margin-top:12px">${icon("check", 14)}AI 预审通过 · 0 个阻断项 · 2 条提示</div>
            <div class="row" style="margin-top:10px;gap:6px;flex-wrap:wrap">
              <span class="chip">${icon("info", 12)}大表加列建议走 OSC</span>
              <span class="chip">${icon("info", 12)}索引命名符合规范</span>
            </div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">审批进度</span><div class="grow"></div><span class="muted-2" style="font-size:11.5px">当前：后端负责人审批</span></div>
          <div class="card-body">
            <div class="timeline">
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">林晓 提交工单</div><div class="tl-sub">今天 10:12 · 冻结 SQL、预审结果与回滚策略</div></div></div>
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">前端负责人 周扬 已通过</div><div class="tl-sub">今天 10:40 · 影响范围可接受</div></div></div>
              <div class="tl-step"><div class="tl-dot current"></div><div><div class="tl-title">后端负责人 陈默 审批中</div><div class="tl-sub">已等待 1 小时 12 分</div></div></div>
              <div class="tl-step"><div class="tl-dot"></div><div><div class="tl-title">DBA 执行</div><div class="tl-sub">审批通过后按期望时间执行</div></div></div>
            </div>
          </div>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">审批操作</span><span class="badge badge-amber">待你审批</span></div>
          <div class="card-body">
            <div class="hint" style="margin-bottom:12px">你以数据库负责人身份收到此工单；审批复用提交时冻结的 SQL 与预审结果。</div>
            <div class="row" style="gap:8px">
              <button class="btn btn-danger" data-toast="原型：请填写拒绝原因">${icon("x", 14)}拒绝</button>
              <button class="btn btn-primary" data-toast="原型：已通过，进入下一节点">${icon("check", 14)}通过</button>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">执行信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">执行人</span><span class="summary-val">DBA 值班组</span></div>
            <div class="summary-row"><span class="summary-key">执行方式</span><span class="summary-val">原生 DDL（大表可转 OSC）</span></div>
            <div class="summary-row"><span class="summary-key">当前状态</span><span class="summary-val">${badge("待执行", "gray")}</span></div>
            <div class="summary-row"><span class="summary-key">最近更新</span><span class="summary-val">今天 10:40</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">相关工单</span></div>
          <div class="card-body" style="padding-top:8px">
            <div class="summary-row"><span class="summary-key">同数据库最近工单</span><span class="summary-val"><a class="link" href="workbench-tickets.html">查看 3 条</a></span></div>
            <div class="summary-row"><span class="summary-key">回滚工单</span><span class="summary-val muted-2">执行完成后可生成</span></div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* -------------------------------------------------------- ticket detail: export */
write(
  "ticket-detail-export.html",
  page({
    active: "tickets",
    title: "工单详情 · EXP-20261129-003",
    content: `
    ${pageHead(
      "导出 orders 明细",
      "EXP-20261129-003 · 提交于昨天 16:20",
      `<button class="btn" data-toast="原型：SQL 已复制">${icon("code", 14)}复制 SQL</button>
       <button class="btn btn-primary" data-toast="原型：开始下载 CSV 文件">${icon("download", 14)}下载文件</button>`,
    )}
    <div class="row" style="margin:-6px 0 16px;gap:8px">
      <span class="badge badge-violet">${icon("hash", 11)}数据导出</span>
      <span class="badge badge-green">已通过</span>
      <span class="muted-2" style="font-size:12px">MySQL · demo_shop</span>
    </div>

    <div class="grid-main">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">基本信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">工单类型</span><span class="summary-val">数据导出（Export）</span></div>
            <div class="summary-row"><span class="summary-key">数据库</span><span class="summary-val">MySQL · demo_shop</span></div>
            <div class="summary-row"><span class="summary-key">申请人</span><span class="summary-val">周扬</span></div>
            <div class="summary-row"><span class="summary-key">提交时间</span><span class="summary-val">2026-11-29 16:20</span></div>
            <div class="summary-row"><span class="summary-key">审批人</span><span class="summary-val">林晓（数据库负责人）</span></div>
            <div class="summary-row"><span class="summary-key">通过时间</span><span class="summary-val">2026-11-29 16:42</span></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">导出内容</span></div>
          <div class="card-body">
            <div style="border:1px solid var(--border);border-radius:8px;background:#fafbfc;padding:10px 12px;font-family:var(--mono);font-size:11.5px;line-height:19px;color:#3f4650">
              <span class="sql-k">select</span> o.id, o.status, o.total_amount, c.name, o.created_at<br/>
              <span class="sql-k">from</span> orders o <span class="sql-k">join</span> customers c <span class="sql-k">on</span> c.id = o.customer_id<br/>
              <span class="sql-k">where</span> o.created_at &gt;= <span class="sql-s">'2026-11-01'</span> <span class="sql-k">limit</span> 100000;
            </div>
            <div class="summary-row" style="margin-top:8px"><span class="summary-key">导出范围</span><span class="summary-val">1,240 行</span></div>
            <div class="summary-row"><span class="summary-key">文件格式</span><span class="summary-val">CSV（UTF-8）</span></div>
            <div class="summary-row"><span class="summary-key">文件名</span><span class="summary-val mono" style="font-size:11.5px">demo_shop_orders_20261129.csv</span></div>
            <div class="summary-row"><span class="summary-key">脱敏</span><span class="summary-val">手机号、邮箱</span></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">审批记录</span></div>
          <div class="card-body">
            <div class="timeline">
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">周扬 提交导出申请</div><div class="tl-sub">昨天 16:20 · 冻结 SQL、范围与脱敏规则</div></div></div>
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">林晓 通过</div><div class="tl-sub">昨天 16:42 · 仅用于财务对账</div></div></div>
              <div class="tl-step"><div class="tl-dot done"></div><div><div class="tl-title">文件生成完成</div><div class="tl-sub">昨天 16:43 · 有效期 24 小时</div></div></div>
            </div>
          </div>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">文件下载</span></div>
          <div class="card-body">
            <div class="row" style="gap:10px;margin-bottom:12px">
              <div class="ann-ico green" style="width:38px;height:38px;border-radius:10px">${icon("download", 17)}</div>
              <div class="grow">
                <div class="td-strong mono" style="font-size:11.5px">demo_shop_orders_20261129.csv</div>
                <div class="td-sub">CSV · 约 180 KB · 1,240 行</div>
              </div>
            </div>
            <button class="btn btn-primary" style="width:100%" data-toast="原型：开始下载 CSV 文件">${icon("download", 14)}下载文件</button>
            <div class="hint" style="margin-top:8px">下载有效期 24 小时；过期后可联系负责人重新发起。</div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">安全说明</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">下载权限</span><span class="summary-val">仅申请人本人</span></div>
            <div class="summary-row"><span class="summary-key">审计</span><span class="summary-val">已记录导出操作</span></div>
            <div class="summary-row"><span class="summary-key">转发</span><span class="summary-val">禁止转发，文件含水印</span></div>
          </div>
        </div>
        <div class="card">
          <div class="card-head"><span class="card-title">相关操作</span></div>
          <div class="card-body" style="padding-top:8px">
            <div class="summary-row"><span class="summary-key">再次导出</span><span class="summary-val"><a class="link" href="export-ticket.html">发起新工单</a></span></div>
            <div class="summary-row"><span class="summary-key">查看数据库</span><span class="summary-val"><a class="link" href="query-console.html">打开 SQL 查询</a></span></div>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------- database detail */
write(
  "database-detail.html",
  page({
    active: "home",
    title: "数据库详情 · demo_shop",
    content: `
    ${pageHead(
      "MySQL · demo_shop",
      "MySQL 8.0.34 · 192.168.215.12:3306 · 8 张表",
      `<a class="btn" href="export-ticket.html">${icon("download", 14)}发起导出工单</a>
       <a class="btn btn-primary" href="query-console.html">${icon("code", 14)}进入 SQL 查询</a>`,
    )}
    <div class="row" style="margin:-6px 0 16px;gap:8px">
      <span class="badge badge-green">${icon("check", 11)}可查询</span>
      <span class="badge badge-blue">C 级</span>
      <span class="badge badge-amber">Staging</span>
      <span class="muted-2" style="font-size:12px">负责人 林晓 · 最近使用 今天 10:42</span>
    </div>

    <div class="card" style="margin-bottom:14px">
      <div class="card-body" style="padding:14px 16px 12px">
        <div class="row" style="gap:8px">
          <span class="muted-2" style="font-size:12px">连接地址</span>
          <span class="mono" style="font-size:12px">jdbc:mysql://192.168.215.12:3306/demo_shop</span>
          <button class="icon-btn" style="margin-left:auto;width:26px;height:26px" data-toast="原型：连接地址已复制">${icon("copy", 14)}</button>
        </div>
        <div class="divider" style="margin:10px 0"></div>
        <div class="row" style="gap:22px;flex-wrap:wrap;font-size:12px">
          <span><span class="summary-key">数据库版本</span> <b>8.0.34</b></span>
          <span><span class="summary-key">代理版本</span> <b>8.0.34</b></span>
          <span><span class="summary-key">字符集</span> <b>utf8mb4</b></span>
          <span><span class="summary-key">排序规则</span> <b>utf8mb4_0900_ai_ci</b></span>
        </div>
        <div class="row" style="gap:8px;margin-top:12px;flex-wrap:wrap">
          <span class="chip">环境 · Staging</span>
          <span class="chip">业务等级 · C 级</span>
          <span class="chip">Binlog · 运行中</span>
          <span class="chip">同步方式 · 异步</span>
          <span class="chip">有效期 · 永久</span>
        </div>
      </div>
    </div>

    <div class="grid-main">
      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">实例信息</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">数据库类型</span><span class="summary-val">MySQL</span></div>
            <div class="summary-row"><span class="summary-key">数据库版本</span><span class="summary-val">8.0.34</span></div>
            <div class="summary-row"><span class="summary-key">数据库名</span><span class="summary-val mono">demo_shop</span></div>
            <div class="summary-row"><span class="summary-key">实例 ID</span><span class="summary-val mono" style="font-size:11.5px">mysql-demo-shop-prod</span></div>
            <div class="summary-row"><span class="summary-key">表数量</span><span class="summary-val">8</span></div>
            <div class="summary-row"><span class="summary-key">创建时间</span><span class="summary-val">2026-10-01 14:20</span></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">归属与部署</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">归属区域</span><span class="summary-val">中国-上海</span></div>
            <div class="summary-row"><span class="summary-key">IDC</span><span class="summary-val">sh-01</span></div>
            <div class="summary-row"><span class="summary-key">部署方式</span><span class="summary-val">云数据库 RDS</span></div>
            <div class="summary-row"><span class="summary-key">可用区</span><span class="summary-val">上海二区</span></div>
          </div>
        </div>

        <div class="card">
          <div class="card-head">
            <span class="card-title">数据表</span><span class="badge badge-gray">8</span>
            <div class="grow"></div>
            <div class="input-search" style="width:180px">${icon("search", 14)}<input class="input" placeholder="搜索表名…" /></div>
          </div>
          <div class="table-wrap">
            <table class="table" data-paginate="5">
              <thead><tr><th>表名</th><th class="num">行数</th><th class="num">大小</th><th>最近变更</th><th>操作</th></tr></thead>
              <tbody>
                <tr><td class="mono td-strong">customers</td><td class="num">12,840</td><td class="num">4.2 MB</td><td class="muted-2">11-28 14:02</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">products</td><td class="num">2,310</td><td class="num">1.1 MB</td><td class="muted-2">11-26 09:15</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">orders</td><td class="num">1,284,902</td><td class="num">620 MB</td><td class="muted-2">今天 10:41</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">order_items</td><td class="num">3,921,003</td><td class="num">1.4 GB</td><td class="muted-2">今天 10:41</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">payments</td><td class="num">1,204,532</td><td class="num">380 MB</td><td class="muted-2">昨天 18:20</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">refunds</td><td class="num">8,120</td><td class="num">3.1 MB</td><td class="muted-2">11-27 16:40</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">coupons</td><td class="num">420</td><td class="num">0.2 MB</td><td class="muted-2">11-20 11:02</td><td><a class="link" href="query-console.html">查询</a></td></tr>
                <tr><td class="mono td-strong">shipments</td><td class="num">982,110</td><td class="num">210 MB</td><td class="muted-2">11-29 20:18</td><td><a class="link" href="query-console.html">查询</a></td></tr>
              </tbody>
            </table>
          </div>
          <div class="card-foot">共 8 张表 · 数据统计为最近一次采集结果</div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">最近工单</span><div class="grow"></div><a class="btn-link" href="workbench-tickets.html">查看全部</a></div>
          <div class="card-body" style="padding-top:6px">
            <div class="summary-row">
              <span class="summary-key mono" style="font-size:11.5px">CHG-20261130-001</span>
              <span class="summary-val">orders 增加 status 列</span>
              <span>${badge("审批中", "amber")}</span>
            </div>
            <div class="summary-row">
              <span class="summary-key mono" style="font-size:11.5px">EXP-20261129-003</span>
              <span class="summary-val">导出 orders 明细</span>
              <span>${badge("已通过", "green")}</span>
            </div>
            <div class="summary-row">
              <span class="summary-key mono" style="font-size:11.5px">CHG-20261128-012</span>
              <span class="summary-val">新增 idx_orders_created</span>
              <span>${badge("已完成", "green")}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="stack">
        <div class="card">
          <div class="card-head"><span class="card-title">我的权限</span></div>
          <div class="card-body" style="padding-top:4px">
            <div class="summary-row"><span class="summary-key">查询</span><span class="summary-val">${badge("可用", "green")}</span></div>
            <div class="summary-row"><span class="summary-key">变更</span><span class="summary-val">${badge("可发起 · 需审批", "amber")}</span></div>
            <div class="summary-row"><span class="summary-key">导出</span><span class="summary-val">${badge("需工单审批", "amber")}</span></div>
            <div class="hint" style="margin-top:10px">查询权限由数据库负责人授权；变更和导出仍需走工单审批。</div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">负责人</span></div>
          <div class="card-body">
            <div class="row">${avatar("林晓")}<div><div class="td-strong">林晓</div><div class="td-sub">lin.xiao@corp · 创建于 2026-10-01</div></div></div>
            <div class="divider"></div>
            <div class="hint">负责人可以授权其他成员查询；导出和变更由负责人或管理员审批。</div>
          </div>
        </div>

        <div class="card">
          <div class="card-head"><span class="card-title">快捷操作</span></div>
          <div class="card-body" style="display:flex;flex-direction:column;gap:8px">
            <a class="btn" href="query-console.html" style="justify-content:flex-start">${icon("code", 14)}进入 SQL 查询</a>
            <a class="btn" href="export-ticket.html" style="justify-content:flex-start">${icon("download", 14)}发起导出工单</a>
            <a class="btn" href="workbench-tickets.html" style="justify-content:flex-start">${icon("fileText", 14)}查看该库工单</a>
          </div>
        </div>
      </div>
    </div>`,
  }),
);

/* --------------------------------------------------------- backup & restore */
const op = (text, msg) => `<a class="link" href="#" data-toast="原型：${msg}">${text}</a>`;

const policyCard = ({ name, desc, tone, status, dbs, mode, schedule, retention, storage, last }) => `
  <div class="card policy-card">
    <div class="card-head">
      <div>
        <div class="card-title">${name}</div>
        <div class="card-sub" style="margin-top:3px">${desc}</div>
      </div>
      <div class="grow"></div>
      ${badge(status, tone)}
    </div>
    <div class="card-body">
      <div class="policy-meta"><span class="k">适用数据库</span><span class="v">${dbs}</span></div>
      <div class="policy-meta"><span class="k">备份方式</span><span class="v">${mode}</span></div>
      <div class="policy-meta"><span class="k">调度</span><span class="v">${schedule}</span></div>
      <div class="policy-meta"><span class="k">保留期</span><span class="v">${retention}</span></div>
      <div class="policy-meta"><span class="k">存储位置</span><span class="v">${storage}</span></div>
      <div class="policy-meta"><span class="k">最近一次</span><span class="v">${last}</span></div>
    </div>
    <div class="policy-foot">
      <button class="btn btn-sm" data-toast="原型：已提交一次手动备份">立即备份</button>
      <button class="btn btn-sm btn-ghost" data-toast="原型：编辑策略「${name}」">编辑</button>
      <div class="grow"></div>
      <a class="btn-link" href="#" data-toast="原型：查看该策略的执行历史">历史 →</a>
    </div>
  </div>`;

const backupRow = ({ kind, id, task, db, sub, mode, start, end, restoreAt, second, status, tone, ops }) => `
  <tr data-kind="${kind}">
    <td><div class="td-strong mono" style="font-size:11.5px">${id}</div><div class="td-sub">任务 #${task}</div></td>
    <td><div class="td-strong mono" style="font-size:12px">${db}</div><div class="td-sub">${sub}</div></td>
    <td>${mode}</td>
    <td class="muted-2">${start}</td>
    <td class="muted-2">${end}</td>
    <td>${restoreAt}</td>
    <td>${second ? `<span class="badge badge-blue">是</span>` : `<span class="muted-2">否</span>`}</td>
    <td>${badge(status, tone)}</td>
    <td class="nowrap">${ops}</td>
  </tr>`;

const backupSets = [
  ["data", "BS-20261202-0086", "0086", "demo_shop", "MySQL 8.0 · 127.0.0.1:3306 · shop", "全量", "12-02 04:32:16", "12-02 04:37:36", "12-02 04:37:35", true, "已完成", "green"],
  ["data", "BS-20261202-0085", "0085", "demo_billing", "MySQL 8.0 · 127.0.0.1:3306 · billing", "增量", "12-02 04:32:15", "12-02 04:36:52", "12-02 04:36:51", false, "已完成", "green"],
  ["data", "BS-20261202-0084", "0084", "demo_shop", "MySQL 8.0 · 127.0.0.1:3306 · shop", "增量", "12-02 04:02:11", "12-02 04:06:40", "12-02 04:06:39", true, "已完成", "green"],
  ["data", "BS-20261202-0083", "0083", "demo_crm", "MySQL 8.0 · 10.20.3.15:3306 · crm", "全量", "12-02 04:01:02", "12-02 04:03:18", "12-02 04:03:17", false, "已完成", "green"],
  ["log", "BS-LOG-20261202-0042", "0042", "demo_shop", "MySQL 8.0 · binlog 归档", "日志", "12-02 04:00:00", "12-02 04:30:00", "12-02 04:30:00", false, "已完成", "green"],
  ["log", "BS-LOG-20261202-0041", "0041", "demo_billing", "MySQL 8.0 · binlog 归档", "日志", "12-02 04:00:00", "12-02 04:30:00", "12-02 04:30:00", false, "进行中", "blue"],
  ["data", "BS-20261201-0082", "0082", "demo_shop", "MySQL 8.0 · 127.0.0.1:3306 · shop", "全量", "12-01 04:32:10", "12-01 04:37:44", "12-01 04:37:43", true, "已完成", "green"],
  ["data", "BS-20261201-0081", "0081", "demo_billing", "MySQL 8.0 · 127.0.0.1:3306 · billing", "全量", "12-01 04:32:09", "12-01 04:37:01", "12-01 04:37:00", false, "已完成", "green"],
  ["data", "BS-20261130-0080", "0080", "demo_analytics", "PostgreSQL 16 · 10.20.3.21:5432 · analytics", "全量", "11-30 03:02:00", "11-30 03:08:12", "11-30 03:08:11", false, "已完成", "green"],
  ["log", "BS-LOG-20261130-0040", "0040", "demo_analytics", "PostgreSQL 16 · WAL 归档", "日志", "11-30 03:00:00", "11-30 03:10:00", "11-30 03:10:00", false, "已完成", "green"],
  ["secondary", "BS-2ND-20261202-0009", "0009", "demo_shop", "全量备份集 → 异地对象存储", "二次备份", "12-02 05:10:02", "12-02 05:42:18", "—", false, "已完成", "green"],
  ["secondary", "BS-2ND-20261201-0008", "0008", "demo_billing", "全量备份集 → 异地对象存储", "二次备份", "12-01 05:10:01", "12-01 05:39:47", "—", false, "已完成", "green"],
  ["data", "BS-20261130-0079", "0079", "demo_shop", "MySQL 8.0 · 127.0.0.1:3306 · shop", "全量", "11-30 04:32:08", "11-30 04:37:23", "11-30 04:37:22", true, "已完成", "green"],
  ["data", "BS-20261129-0078", "0078", "demo_crm", "MySQL 8.0 · 10.20.3.15:3306 · crm", "全量", "11-29 04:01:05", "11-29 04:02:40", "—", false, "失败", "red"],
  ["data", "BS-20261129-0077", "0077", "demo_shop", "MySQL 8.0 · 127.0.0.1:3306 · shop", "全量", "11-29 04:31:58", "11-29 04:37:05", "11-29 04:37:04", true, "已完成", "green"],
  ["cleanup", "CLN-20261202-0003", "0003", "全部数据库", "按策略保留期清理 · 释放 420 GB", "清理", "12-02 04:00:00", "12-02 04:02:11", "—", false, "已完成", "green"],
  ["data", "BS-20261128-0076", "0076", "demo_billing", "MySQL 8.0 · 127.0.0.1:3306 · billing", "全量", "11-28 04:32:04", "11-28 04:36:57", "11-28 04:36:56", false, "已完成", "green"],
  ["cleanup", "CLN-20261201-0002", "0002", "全部数据库", "按策略保留期清理 · 释放 386 GB", "清理", "12-01 04:00:00", "12-01 04:01:52", "—", false, "已完成", "green"],
];

const restoreRow = ({ kind, id, source, target, mode, point, actor, start, end, status, tone, ops }) => `
  <tr data-kind="${kind}">
    <td class="td-strong mono" style="font-size:11.5px">${id}</td>
    <td class="mono muted-2" style="font-size:11.5px">${source}</td>
    <td class="td-strong mono" style="font-size:12px">${target}</td>
    <td>${mode}</td>
    <td class="muted-2">${point}</td>
    <td>${actor}</td>
    <td class="muted-2">${start}</td>
    <td class="muted-2">${end}</td>
    <td>${badge(status, tone)}</td>
    <td class="nowrap">${ops}</td>
  </tr>`;

const restoreRecords = [
  { kind: "done", id: "RS-20261202-0004", source: "BS-20261202-0086", target: "demo_shop_restore_tmp", mode: "按备份集", point: "12-02 04:37:35", actor: "林晓", start: "12-02 10:12:04", end: "12-02 10:31:26", status: "已完成", tone: "green", ops: op("详情", "查看恢复明细与校验结果") },
  { kind: "running", id: "RS-20261202-0003", source: "BS-20261201-0082", target: "demo_billing", mode: "按时间点", point: "12-01 18:00:00", actor: "陈磊", start: "12-02 10:02:11", end: "—", status: "执行中", tone: "blue", ops: op("取消", "取消该恢复任务（原型）") },
  { kind: "failed", id: "RS-20261202-0002", source: "BS-20261130-0080", target: "demo_analytics", mode: "按时间点", point: "11-30 02:55:00", actor: "林晓", start: "12-02 09:40:00", end: "12-02 09:58:31", status: "失败", tone: "red", ops: op("详情", "查看失败原因：目标库连接中断") },
  { kind: "done", id: "RS-20261201-0001", source: "BS-20261130-0079", target: "demo_shop", mode: "按备份集", point: "11-30 04:37:22", actor: "周舟", start: "12-01 15:20:08", end: "12-01 15:52:47", status: "已完成", tone: "green", ops: op("详情", "查看恢复明细与校验结果") },
  { kind: "done", id: "RS-20261130-0002", source: "BS-20261128-0076", target: "demo_billing_test", mode: "按备份集", point: "11-28 04:36:56", actor: "陈磊", start: "11-30 14:02:19", end: "11-30 14:28:05", status: "已完成", tone: "green", ops: op("详情", "查看恢复明细与校验结果") },
  { kind: "done", id: "RS-20261130-0001", source: "BS-20261129-0077", target: "demo_shop", mode: "按时间点", point: "11-29 04:37:04", actor: "林晓", start: "11-30 09:15:40", end: "11-30 09:44:12", status: "已完成", tone: "green", ops: op("详情", "查看恢复明细与校验结果") },
];

const kindChip = (label, kind, table, icon_ = "") =>
  `<span class="chip ${kind === "all" ? "active" : ""}" data-kind-filter="${kind}" data-kind-table="${table}">${icon_ ? icon(icon_, 12) : ""}${label}</span>`;

write(
  "backup.html",
  page({
    active: "backup",
    title: "备份",
    content: `
  ${pageHead(
    "备份",
    "",
    `<button class="btn btn-primary" data-toast="原型：新建备份策略">${icon("plus", 14)}新建备份策略</button>`,
  )}
  <div class="card" style="margin-bottom:12px">
    <div class="card-body row" style="gap:8px;padding:12px 14px">
      <span class="chip blue">${icon("archive", 12)}启用策略 2 个</span>
      <span class="chip">近 24h 备份 8 次 · 成功 7 · 进行中 1</span>
      <span class="chip">备份集 18 个 · 占用 1.8 TB</span>
      <span class="chip">可恢复至 11-28 04:36</span>
      <div class="grow"></div>
      <span class="muted-2" style="font-size:11.5px">最近扫描：今天 10:42</span>
    </div>
  </div>
  <div class="card">
    <div class="section-head">
      <span class="section-title">备份策略</span>
      <span class="badge badge-gray">3</span>
    </div>
    <div class="policy-grid">
      ${policyCard({
        name: "核心业务每日全量",
        desc: "MySQL · 生产库",
        status: "启用",
        tone: "green",
        dbs: "demo_shop<br/>demo_billing",
        mode: "全量 + binlog 归档",
        schedule: "每天 02:00",
        retention: "30 天（全量保留 7 份）",
        storage: "本地 NFS · /backup/mysql",
        last: `${badge("成功", "green")} 今天 02:04`,
      })}
      ${policyCard({
        name: "分析库每周全量",
        desc: "PostgreSQL · 生产库",
        status: "启用",
        tone: "green",
        dbs: "demo_analytics",
        mode: "全量 + WAL 归档",
        schedule: "每周日 03:00",
        retention: "90 天",
        storage: "对象存储 · s3://ops-pg",
        last: `${badge("成功", "green")} 11-30 03:08`,
      })}
      ${policyCard({
        name: "测试库每日全量",
        desc: "MySQL · 测试环境",
        status: "已暂停",
        tone: "gray",
        dbs: "demo_crm",
        mode: "全量",
        schedule: "每天 04:00",
        retention: "7 天",
        storage: "本地磁盘 · /data/backup",
        last: `${badge("失败", "red")} 11-29 04:01`,
      })}
    </div>

    <div class="section-head with-rule">
      <span class="section-title">备份列表</span>
      <span class="badge badge-gray">18</span>
      <div class="grow"></div>
      <div class="input-search" style="width:200px">${icon("search", 14)}<input class="input" placeholder="搜索备份集或数据库…" /></div>
      <select class="select" style="width:150px;height:30px" aria-label="数据库">
        <option>全部数据库</option>
        <option>demo_shop</option>
        <option>demo_billing</option>
        <option>demo_analytics</option>
        <option>demo_crm</option>
      </select>
    </div>
    <div class="card-body row" style="padding:0 16px 12px">
      <div class="kind-filters">
        ${kindChip("全部 18", "all", "#backup-table")}
        ${kindChip("数据备份 11", "data", "#backup-table")}
        ${kindChip("日志备份 3", "log", "#backup-table")}
        ${kindChip("二次备份 2", "secondary", "#backup-table")}
        ${kindChip("清理任务 2", "cleanup", "#backup-table")}
      </div>
    </div>
    <div class="table-wrap">
      <table class="table" id="backup-table" data-paginate="10">
        <thead><tr><th>备份集</th><th>所属数据库</th><th>备份方式</th><th>开始时间</th><th>结束时间</th><th>可恢复时间点</th><th>二次备份</th><th>状态</th><th>操作</th></tr></thead>
        <tbody>
          ${backupSets
            .map(([kind, id, , db, sub, mode, start, end, restoreAt, second, status, tone], index) =>
              backupRow({
                kind,
                id,
                task: 118 - index,
                db,
                sub,
                mode,
                start,
                end,
                restoreAt,
                second,
                status,
                tone,
                ops:
                  kind === "cleanup"
                    ? op("详情", "查看清理明细")
                    : kind === "secondary"
                      ? op("查看", "查看二次备份详情")
                      : `${op("恢复", `从 ${id} 发起恢复`)} <span class="muted-2">·</span> ${op("下载", "下载备份文件（DBA）")}`,
              }),
            )
            .join("")}
        </tbody>
      </table>
    </div>
  </div>`,
  }),
);

write(
  "restore.html",
  page({
    active: "restore",
    title: "恢复",
    content: `
  ${pageHead(
    "恢复",
    "",
    `<button class="btn btn-primary" data-toast="原型：发起恢复（选择备份集与目标数据库）">${icon("refresh", 14)}发起恢复</button>`,
  )}
  <div class="card" style="margin-bottom:12px">
    <div class="card-body row" style="gap:8px;padding:12px 14px">
      <span class="chip blue">${icon("refresh", 12)}恢复任务 6 个</span>
      <span class="chip">执行中 1</span>
      <span class="chip">已完成 4</span>
      <span class="chip">失败 1</span>
      <div class="grow"></div>
      <span class="muted-2" style="font-size:11.5px">最近恢复：今天 10:31</span>
    </div>
  </div>
  <div class="card">
    <div style="padding:14px 16px 0">
      <div class="callout">
        ${icon("alert", 14)}
        <span>恢复会覆盖目标库中的同名对象，操作全程写入审计；生产库恢复默认需要管理员审批后再执行，建议先恢复到临时库校验。</span>
      </div>
    </div>
    <div class="section-head">
      <span class="section-title">恢复记录</span>
      <span class="badge badge-gray">6</span>
      <div class="grow"></div>
      <div class="input-search" style="width:200px">${icon("search", 14)}<input class="input" placeholder="搜索恢复任务或目标库…" /></div>
    </div>
    <div class="card-body row" style="padding:0 16px 12px">
      <div class="kind-filters">
        ${kindChip("全部 6", "all", "#restore-table")}
        ${kindChip("执行中 1", "running", "#restore-table")}
        ${kindChip("已完成 4", "done", "#restore-table")}
        ${kindChip("失败 1", "failed", "#restore-table")}
      </div>
    </div>
    <div class="table-wrap">
      <table class="table" id="restore-table" data-paginate="10">
        <thead><tr><th>恢复任务</th><th>来源备份集</th><th>目标数据库</th><th>恢复方式</th><th>恢复时间点</th><th>发起人</th><th>开始时间</th><th>结束时间</th><th>状态</th><th>操作</th></tr></thead>
        <tbody>
          ${restoreRecords.map(restoreRow).join("")}
        </tbody>
      </table>
    </div>
  </div>`,
  }),
);

/* ----------------------------------------------------------------- index */
const screens = [
  ["01", "首页", "所有数据库列表 + 系统公告 + 待我处理", "home.html"],
  ["02", "SQL 查询 · 主工作台", "数据库、表树、SQL、结果与执行记录", "query-console.html"],
  ["03", "SQL 查询 · 切换数据库", "切换数据库后的表列表与执行记录", "query-switch.html"],
  ["04", "SQL 查询 · 无权限", "无可用数据库 / 申请访问", "query-empty.html"],
  ["05", "工单管理", "我的工单 + 待我审批，创建工单在管理页内", "workbench-tickets.html"],
  ["06", "创建工单", "数据库与类型下拉、变更原因、立即执行、预审结果", "submit-ticket.html"],
  ["07", "导出工单 · 发起", "从查询上下文带入 SQL，提交审批", "export-ticket.html"],
  ["08", "导出工单 · 审批", "负责人/管理员审批与下载", "export-approval.html"],
  ["09", "数据库 · 负责人与授权", "负责人、成员授权、管理操作", "datasource-access.html"],
  ["10", "工单详情 · 变更", "工单类型、SQL 与预审、审批进度、执行信息", "ticket-detail-change.html"],
  ["11", "工单详情 · 导出", "工单类型、导出范围、审批记录与文件下载", "ticket-detail-export.html"],
  ["12", "数据库详情", "类型/版本/等级、连接信息、实例与归属、表清单", "database-detail.html"],
];


const moreScreens = [
  ["13", "登录", "本地账号 / 企业 SSO", "login.html"],
  ["14", "审计记录", "操作审计、筛选与导出", "audit-records.html"],
  ["15", "个人中心", "身份、安全、外观、显示", "profile.html"],
  ["16", "AI 助手", "会话、意图、SQL 草稿", "assistant.html"],
  ["17", "用户管理", "用户 CRUD、角色、删除影响", "admin-users.html"],
  ["18", "数据源管理", "连接、凭证、授权入口", "admin-datasources.html"],
  ["19", "流程管理", "变更 / 查询 / 导出流程", "admin-flows.html"],
  ["20", "权限组", "成员与流程授权", "admin-groups.html"],
  ["21", "公告管理", "当前公告与历史版本", "admin-announcements.html"],
  ["22", "系统设置", "查询 / 执行 / 品牌 / IdP / 通知", "admin-settings.html"],
  ["23", "SQL 诊断", "慢 SQL 与负载趋势", "admin-diagnostics.html"],
  ["24", "Provider 管理", "AI Provider、模型与优先级", "review-providers.html"],
  ["25", "审核技能", "Prompt 技能与严重级别", "review-skills.html"],
  ["26", "内部经验", "知识条目与评估", "review-knowledge.html"],
  ["27", "AI 预算", "预算、单价与调用", "review-budget.html"],
  ["28", "规则集", "技能组合与流程绑定", "review-rulesets.html"],
  ["29", "403", "无权限页面", "403.html"],
  ["30", "404", "页面不存在", "404.html"],
  ["31", "备份", "备份策略、备份集列表与清理任务", "backup.html"],
  ["32", "恢复", "恢复记录与发起恢复", "restore.html"],
];

const index = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Portcullis 原型 · 索引</title>
  <link rel="stylesheet" href="styles.css?v=3" />
</head>
<body style="background:#f5f6f8">
  <div class="index-wrap">
    <div class="index-head"><div class="logo" style="width:38px;height:38px;border-radius:11px"></div><h1 class="index-title">Portcullis 交互原型</h1></div>
    <p class="index-sub">数据库优先的查询工作台 · 工单管理 · 系统公告。全部为静态原型，使用演示数据。</p>
    <div class="index-grid">
      ${screens
        .map(
          ([no, title, desc, href]) => `
        <a class="index-card" href="${href}">
          <div class="index-num">${no}</div>
          <h3>${title}</h3>
          <p>${desc}</p>
        </a>`,
        )
        .join("")}
    </div>
    <h2 class="index-section">补充页面 · 管理端与系统</h2>
    <div class="index-grid">
      ${moreScreens
        .map(
          ([no, title, desc, href]) => `
        <a class="index-card" href="${href}">
          <div class="index-num">${no}</div>
          <h3>${title}</h3>
          <p>${desc}</p>
        </a>`,
        )
        .join("")}
    </div>
  </div>
</body>
</html>`;
write("index.html", index);
