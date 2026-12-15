const DS = {
  demo_shop: {
    engine: "MySQL",
    label: "demo_shop",
    owner: "林晓",
    tables: ["customers", "products", "orders", "order_items", "payments", "refunds", "coupons", "shipments"],
  },
  demo_billing: {
    engine: "MySQL",
    label: "demo_billing",
    owner: "周扬",
    tables: ["invoices", "payments", "plans", "subscriptions", "credit_notes", "dunning_events"],
  },
  demo_analytics: {
    engine: "PostgreSQL",
    label: "demo_analytics",
    owner: "陈默",
    tables: ["events", "daily_metrics", "sessions", "users_dim", "funnel_steps"],
  },
  demo_crm: {
    engine: "PostgreSQL",
    label: "demo_crm",
    owner: "林晓",
    tables: ["accounts", "contacts", "deals", "activities", "pipelines"],
  },
};

function toast(message) {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = message;
  el.classList.add("show");
  clearTimeout(window.__toastTimer);
  window.__toastTimer = setTimeout(() => el.classList.remove("show"), 1800);
}

function tableRow(name) {
  return `<div class="tree-item" data-table="${name}">
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18M3 15h18M9 3v18M15 3v18"/></svg>
    <span>${name}</span>
  </div>`;
}

function switchDatasource(key) {
  const ds = DS[key];
  if (!ds) return;

  const select = document.getElementById("db-select");
  if (select && select.value !== key) select.value = key;

  const list = document.getElementById("table-list");
  if (list) list.innerHTML = ds.tables.map(tableRow).join("");
  const count = document.getElementById("table-count");
  if (count) count.textContent = `(${ds.tables.length})`;
  const foot = document.getElementById("table-foot");
  if (foot) foot.textContent = `显示 ${ds.tables.length} / ${ds.tables.length} 张表`;
  const engineEl = document.getElementById("table-engine");
  if (engineEl) engineEl.textContent = ds.engine;

  toast(`已切换到 ${ds.engine} · ${ds.label}（原型演示）`);
}

document.addEventListener("change", (event) => {
  if (event.target.id === "db-select") {
    switchDatasource(event.target.value);
  }
});

document.addEventListener("click", (event) => {
  const dsItem = event.target.closest(".ds-item[data-ds]");
  if (dsItem) {
    switchDatasource(dsItem.dataset.ds);
    return;
  }

  const tab = event.target.closest("[data-tab]");
  if (tab) {
    const group = tab.parentElement;
    group.querySelectorAll("[data-tab]").forEach((node) => node.classList.remove("active"));
    tab.classList.add("active");
    const panelName = tab.dataset.tab;
    const root = tab.closest(".editor-card") || tab.closest(".card") || document;
    root.querySelectorAll("[data-panel]").forEach((panel) => {
      panel.hidden = panel.dataset.panel !== panelName;
    });
    return;
  }

  const seg = event.target.closest(".segmented span");
  if (seg) {
    seg.parentElement.querySelectorAll("span").forEach((node) => node.classList.remove("active"));
    seg.classList.add("active");
    toast(`已选择「${seg.textContent.trim()}」（原型演示）`);
    return;
  }

  const table = event.target.closest("[data-table], .tree-item");
  if (table && table.closest(".tables-list")) {
    const name = table.dataset.table || table.textContent.trim();
    toast(`已插入 SELECT 模板：${name}（原型演示）`);
    return;
  }

  const action = event.target.closest("[data-toast]");
  if (action) {
    toast(action.dataset.toast);
  }
});

window.toast = toast;

/* Pagination for every data table marked with data-paginate. */
document.querySelectorAll("table[data-paginate]").forEach((table) => {
  const tbody = table.tBodies[0];
  if (!tbody) return;
  const rows = Array.from(tbody.rows);
  let pageSize = Number(table.dataset.paginate) || 10;
  let page = 1;

  const pager = document.createElement("div");
  pager.className = "pager";

  const wrap = table.closest(".table-wrap");
  if (wrap && wrap.hasAttribute("data-panel")) {
    table.after(pager);
  } else if (wrap && wrap.parentElement && wrap.parentElement.classList.contains("card")) {
    wrap.after(pager);
  } else {
    table.after(pager);
  }

  const render = () => {
    const visible =
      typeof table.__filter === "function" ? rows.filter((row) => table.__filter(row)) : rows;
    const totalPages = Math.max(1, Math.ceil(visible.length / pageSize));
    if (page > totalPages) page = totalPages;
    const start = (page - 1) * pageSize;
    rows.forEach((row) => {
      row.hidden = true;
    });
    visible.slice(start, start + pageSize).forEach((row) => {
      row.hidden = false;
    });

    const sizes = Array.from(new Set([pageSize, 5, 10, 20])).sort((a, b) => a - b);
    const numbers = Array.from({ length: totalPages }, (_, index) => index + 1)
      .map(
        (number) =>
          `<button type="button" data-page="${number}" class="${number === page ? "active" : ""}">${number}</button>`,
      )
      .join("");

    pager.innerHTML = `
      <span class="pager-total">共 ${visible.length} 条</span>
      <div class="grow"></div>
      <label class="pager-size">每页
        <select data-page-size>
          ${sizes.map((size) => `<option value="${size}" ${size === pageSize ? "selected" : ""}>${size}</option>`).join("")}
        </select> 条
      </label>
      <div class="pager-pages">
        <button type="button" data-page-prev ${page === 1 ? "disabled" : ""}>‹</button>
        ${numbers}
        <button type="button" data-page-next ${page === totalPages ? "disabled" : ""}>›</button>
      </div>`;
  };

  pager.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button) return;
    const totalPages = Math.max(1, Math.ceil(rows.length / pageSize));
    if (button.hasAttribute("data-page-prev")) page = Math.max(1, page - 1);
    else if (button.hasAttribute("data-page-next")) page = Math.min(totalPages, page + 1);
    else if (button.dataset.page) page = Number(button.dataset.page);
    else return;
    render();
  });

  table.__repaginate = () => {
    page = 1;
    render();
  };

  pager.addEventListener("change", (event) => {
    if (!event.target.matches("[data-page-size]")) return;
    pageSize = Number(event.target.value) || pageSize;
    page = 1;
    render();
  });

  render();
});

/* Collapsible sidebar groups (state survives navigation). */
const NAV_COLLAPSE_KEY = "portcullis-proto-nav-collapsed";
let collapsedGroups = new Set();
try {
  collapsedGroups = new Set(JSON.parse(localStorage.getItem(NAV_COLLAPSE_KEY) || "[]"));
} catch {
  collapsedGroups = new Set();
}

document.querySelectorAll(".nav-group-block").forEach((group) => {
  const key = group.dataset.group;
  const toggle = group.querySelector(".nav-group-toggle");
  const apply = (isCollapsed) => {
    group.classList.toggle("collapsed", isCollapsed);
    if (toggle) toggle.setAttribute("aria-expanded", String(!isCollapsed));
  };
  apply(collapsedGroups.has(key));
  if (!toggle) return;
  toggle.addEventListener("click", () => {
    const next = !group.classList.contains("collapsed");
    apply(next);
    if (next) collapsedGroups.add(key);
    else collapsedGroups.delete(key);
    try {
      localStorage.setItem(NAV_COLLAPSE_KEY, JSON.stringify([...collapsedGroups]));
    } catch {
      /* prototype: ignore storage failures */
    }
  });
});

/* Prototype-only role switch: admin / dba / user views filter nav groups and actions. */
const ROLE_KEY = "portcullis-proto-role";
const ROLE_ORDER = ["admin", "dba", "user"];
const ROLE_LABEL = { admin: "平台管理员", dba: "DBA", user: "普通用户" };
let protoRole = "admin";
try {
  const storedRole = localStorage.getItem(ROLE_KEY);
  protoRole = ROLE_ORDER.includes(storedRole) ? storedRole : "admin";
} catch {
  protoRole = "admin";
}

const applyRole = (nextRole) => {
  protoRole = nextRole;
  document.body.classList.toggle("is-user", protoRole === "user");
  document.body.classList.toggle("is-dba", protoRole === "dba");
  document.querySelectorAll(".role-label").forEach((el) => {
    el.textContent = ROLE_LABEL[protoRole];
  });
  document.querySelectorAll("[data-role-toggle]").forEach((el) => {
    el.textContent = "切换视角";
  });
};

applyRole(protoRole);
document.querySelectorAll("[data-role-toggle]").forEach((button) => {
  button.addEventListener("click", () => {
    const nextRole = ROLE_ORDER[(ROLE_ORDER.indexOf(protoRole) + 1) % ROLE_ORDER.length];
    try {
      localStorage.setItem(ROLE_KEY, nextRole);
    } catch {
      /* prototype: ignore storage failures */
    }
    applyRole(nextRole);
  });
});

/* Review result rows: expand one statement at a time, filter by severity. */
document.querySelectorAll("[data-review-head]").forEach((head) => {
  head.addEventListener("click", () => {
    head.closest(".review-item")?.classList.toggle("open");
  });
});
document.querySelectorAll(".review-filters [data-filter]").forEach((chip) => {
  chip.addEventListener("click", () => {
    document.querySelectorAll(".review-filters [data-filter]").forEach((item) => item.classList.remove("active"));
    chip.classList.add("active");
    const filter = chip.dataset.filter;
    document.querySelectorAll(".review-item[data-status]").forEach((item) => {
      item.hidden = filter !== "all" && item.dataset.status !== filter;
    });
  });
});

/* Kind filters for paginated lists (rows carry data-kind). */
document.querySelectorAll("[data-kind-filter]").forEach((chip) => {
  chip.addEventListener("click", () => {
    chip.closest(".kind-filters").querySelectorAll("[data-kind-filter]").forEach((node) => node.classList.remove("active"));
    chip.classList.add("active");
    const table = document.querySelector(chip.dataset.kindTable || "");
    if (!table) return;
    const kind = chip.dataset.kindFilter;
    table.__filter = kind === "all" ? null : (row) => row.dataset.kind === kind;
    table.__repaginate?.();
  });
});

/* Collapse the sidebar from the header toggle. */
const SIDEBAR_KEY = "portcullis-proto-sidebar";
let sidebarCollapsed = false;
try {
  sidebarCollapsed = localStorage.getItem(SIDEBAR_KEY) === "collapsed";
} catch {
  sidebarCollapsed = false;
}

const applySidebar = (collapsed) => {
  sidebarCollapsed = collapsed;
  document.body.classList.toggle("sidebar-collapsed", collapsed);
  document.querySelectorAll("[data-sidebar-toggle]").forEach((button) => {
    button.setAttribute("aria-pressed", String(collapsed));
  });
};

applySidebar(sidebarCollapsed);
document.querySelectorAll("[data-sidebar-toggle]").forEach((button) => {
  button.addEventListener("click", () => {
    const next = !sidebarCollapsed;
    try {
      localStorage.setItem(SIDEBAR_KEY, next ? "collapsed" : "open");
    } catch {
      /* prototype: ignore storage failures */
    }
    applySidebar(next);
  });
});
