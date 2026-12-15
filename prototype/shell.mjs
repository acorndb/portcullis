import fs from "node:fs";
import path from "node:path";

const ICONS = {
  home: '<path d="m3 10 9-7 9 7v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M9 21V12h6v9"/>',
  database: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 11v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
  fileText: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8Z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/>',
  plusSquare: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M8 12h8M12 8v8"/>',
  checkSquare: '<path d="m9 11 3 3L22 4"/><path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11"/>',
  shield: '<path d="M20 13c0 5-3.5 7.5-8 9-4.5-1.5-8-4-8-9V5l8-3 8 3Z"/><path d="m9 12 2 2 4-4"/>',
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>',
  settings: '<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2Z"/><circle cx="12" cy="12" r="3"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  bell: '<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  command: '<path d="M18 3a3 3 0 0 0-3 3v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 0 0 3-3Z"/>',
  chevronDown: '<path d="m6 9 6 6 6-6"/>',
  chevronRight: '<path d="m9 18 6-6-6-6"/>',
  play: '<path d="M6 3l14 9-14 9Z"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  table: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18M3 15h18M9 3v18M15 3v18"/>',
  lock: '<rect width="18" height="11" x="3" y="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
  arrowRight: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  check: '<path d="M20 6 9 17l-5-5"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  alert: '<path d="m21.7 18-8-14a2 2 0 0 0-3.4 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3Z"/><path d="M12 9v4M12 17h.01"/>',
  clock: '<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>',
  server: '<rect width="20" height="8" x="2" y="2" rx="2"/><rect width="20" height="8" x="2" y="14" rx="2"/><path d="M6 6h.01M6 18h.01"/>',
  key: '<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/>',
  more: '<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>',
  folder: '<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.7-.9L9.6 3.9A2 2 0 0 0 7.9 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>',
  refresh: '<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>',
  logOut: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
  filter: '<path d="M22 3H2l8 9.46V19l4 2v-8.54Z"/>',
  calendar: '<path d="M8 2v4M16 2v4"/><rect width="18" height="18" x="3" y="4" rx="2"/><path d="M3 10h18"/>',
  hash: '<path d="M4 9h16M4 15h16M10 3 8 21M16 3l-2 18"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  megaphone: '<path d="m3 11 18-5v12L3 14v-3Z"/><path d="M11.6 16.8a3 3 0 1 1-5.8-1.6"/>',
  tool: '<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/>',
  code: '<path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/>',
  columns: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M12 3v18"/>',
  copy: '<rect width="14" height="14" x="8" y="8" rx="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>',
  activity: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  workflow: '<rect width="8" height="8" x="3" y="3" rx="2"/><path d="M7 11v4a2 2 0 0 0 2 2h4"/><rect width="8" height="8" x="13" y="13" rx="2"/>',
  book: '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2Z"/>',
  dollar: '<line x1="12" x2="12" y1="2" y2="22"/><path d="M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"/>',
  layers: '<path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 12.5-9.17 4.16a2 2 0 0 1-1.66 0L2 12.5"/><path d="m22 17.5-9.17 4.16a2 2 0 0 1-1.66 0L2 17.5"/>',
  panel: '<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>',
  save: '<path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2Z"/><path d="M17 21v-8H7v8M7 3v5h8"/>',
  user: '<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>',
  eye: '<path d="M2.06 12.35a1 1 0 0 1 0-.7C3.65 7.6 7.5 4.5 12 4.5s8.35 3.1 9.94 7.15a1 1 0 0 1 0 .7C20.35 16.4 16.5 19.5 12 19.5s-8.35-3.1-9.94-7.15Z"/><circle cx="12" cy="12" r="3"/>',
  send: '<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>',
  archive: '<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>',
};

export function icon(name, size = 16, cls = "") {
  return `<svg class="${cls}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] ?? ""}</svg>`;
}

const NAV_GROUPS = [
  {
    key: "top",
    items: [{ key: "home", label: "首页", href: "home.html", icon: "home" }],
  },
  {
    key: "workbench",
    label: "工作台",
    items: [
      { key: "tickets", label: "工单管理", href: "workbench-tickets.html", icon: "fileText", badge: "2" },
      { key: "query", label: "SQL 查询", href: "query-console.html", icon: "code" },
    ],
  },
  {
    key: "audit",
    label: "审计",
    items: [{ key: "audit", label: "审计记录", href: "audit-records.html", icon: "shield" }],
  },
  {
    key: "admin",
    label: "管理",
    adminOnly: true,
    items: [
      { key: "diagnostics", label: "SQL 诊断", href: "admin-diagnostics.html", icon: "activity" },
      { key: "users", label: "用户", href: "admin-users.html", icon: "users" },
      { key: "datasources", label: "数据源", href: "datasource-access.html", icon: "database" },
      { key: "flows", label: "流程", href: "admin-flows.html", icon: "workflow" },
      { key: "groups", label: "权限组", href: "admin-groups.html", icon: "shield" },
      { key: "announcements", label: "公告管理", href: "admin-announcements.html", icon: "megaphone" },
      { key: "settings", label: "系统设置", href: "admin-settings.html", icon: "settings" },
    ],
  },
  {
    key: "backup",
    label: "备份恢复",
    dbaOnly: true,
    items: [
      { key: "backup", label: "备份", href: "backup.html", icon: "archive" },
      { key: "restore", label: "恢复", href: "restore.html", icon: "refresh" },
    ],
  },
  {
    key: "review",
    label: "审核引擎",
    adminOnly: true,
    items: [
      { key: "providers", label: "Provider管理", href: "review-providers.html", icon: "key" },
      { key: "skills", label: "审核技能", href: "review-skills.html", icon: "tool" },
      { key: "knowledge", label: "内部经验", href: "review-knowledge.html", icon: "book" },
      { key: "budget", label: "AI预算", href: "review-budget.html", icon: "dollar" },
      { key: "rulesets", label: "规则集", href: "review-rulesets.html", icon: "layers" },
    ],
  },
];

export function sidebar(active) {
  const renderItem = (item) => {
    const badge = item.badge ? `<span class="nav-badge">${item.badge}</span>` : "";
    return `<a class="nav-item ${item.key === active ? "active" : ""}" href="${item.href}" title="${item.label}">${icon(item.icon)}<span>${item.label}</span>${badge}</a>`;
  };

  const blocks = NAV_GROUPS.map((group, index) => {
    const items = group.items.map(renderItem).join("\n        ");
    if (group.label === undefined) {
      const sep = index < NAV_GROUPS.length - 1 ? `<div class="nav-sep"></div>` : "";
      return `<div class="nav-top">${items}</div>${sep}`;
    }
    const groupBadge = group.items.reduce((sum, item) => sum + (Number(item.badge) || 0), 0);
    return `<div class="nav-group-block ${group.adminOnly ? "admin-only" : ""} ${group.dbaOnly ? "dba-only" : ""}" data-group="${group.key}">
        <button class="nav-group-toggle" type="button" aria-expanded="true">
          <span>${group.label}</span>
          ${groupBadge > 0 ? `<span class="group-badge">${groupBadge}</span>` : ""}
          ${icon("chevronDown", 13, "chev")}
        </button>
        <div class="nav-items"><div class="nav-items-inner">
        ${items}
        </div></div>
      </div>`;
  }).join("\n      ");

  return `<aside class="sidebar">
    <div class="brand"><div class="logo"></div><span class="brand-name">Portcullis</span></div>
    <nav class="nav">
      ${blocks}
    </nav>
    <div class="sidebar-foot">
      <div class="avatar">林</div>
      <div class="who">
        <b>林晓</b>
        <span class="role-label">平台管理员</span>
        <button class="role-switch" type="button" data-role-toggle title="原型：切换管理员 / DBA / 普通用户视角">切换视角</button>
      </div>
    </div>
  </aside>`;
}

export function topbar() {
  return `<header class="topbar">
    <button class="icon-btn" type="button" data-sidebar-toggle aria-label="折叠侧边栏" title="折叠侧边栏">${icon("panel", 18)}</button>
    <div class="global-search">${icon("search", 14)}<span>搜索页面或输入命令…</span><kbd>⌘K</kbd></div>
    <div class="top-actions">
      <a class="version-link" href="#" data-toast="原型：打开更新日志">
        ${icon("shield", 14)}
        <span>v4.0.0-rc.12</span>
        <span class="version-sep">·</span>
        <span class="version-ok"><span class="dot-ok"></span>已是最新</span>
        <span class="version-sep">·</span>
        <span>更新日志 →</span>
      </a>
      <button class="icon-btn" aria-label="外观">${icon("moon")}</button>
      <button class="icon-btn lang-btn" aria-label="语言">文A ${icon("chevronDown", 10)}</button>
      <a class="avatar sm" href="profile.html" title="个人中心">林</a>
    </div>
  </header>`;
}

export function pageHead(title, subtitle, actions = "") {
  return `<div class="page-head">
    <div><h1 class="page-title">${title}</h1>${subtitle ? `<p class="page-sub">${subtitle}</p>` : ""}</div>
    ${actions ? `<div class="page-actions">${actions}</div>` : ""}
  </div>`;
}

export function page({ active, title, content, contentClass = "", bodyClass = "" }) {
  return `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>${title} · Portcullis 原型</title>
  <link rel="stylesheet" href="styles.css?v=3" />
</head>
<body class="${bodyClass}">
  <div class="app">
    ${sidebar(active)}
    <div class="main">
      ${topbar()}
      <div class="content ${contentClass}">
        ${content}
      </div>
    </div>
  </div>
  <div class="proto-badge">原型稿 · 非真实数据</div>
  <div class="toast" id="toast"></div>
  <script src="app.js"></script>
</body>
</html>`;
}

export function write(file, html) {
  const target = path.resolve(process.cwd(), file);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  fs.writeFileSync(target, html, "utf8");
  console.log("wrote", file);
}
