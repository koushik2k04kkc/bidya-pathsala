(() => {
  "use strict";

  let currentUser = null;
  let staffChart = null;

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clearChildren(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function showError(msg) {
    const box = document.getElementById("eng-error-box");
    if (!box) return;
    if (!msg) {
      box.style.display = "none";
      box.textContent = "";
      return;
    }
    box.textContent = msg;
    box.style.display = "block";
  }

  function toast(msg, kind = "info") {
    if (window.UI && typeof window.UI.showToast === "function") {
      window.UI.showToast(msg, kind);
    }
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    currentUser = user;

    if (user.role === "gate_staff") {
      showError("Access Denied: Study Streaks & Badges is unavailable to gate staff.");
      return;
    }

    document.getElementById("btn-eng-refresh")?.addEventListener("click", () => {
      if (user.role === "student") loadStudentView();
      else loadStaffView();
    });

    if (user.role === "student") {
      document.getElementById("eng-student-view").style.display = "flex";
      document.getElementById("eng-board-optin-toggle")?.addEventListener("change", toggleBoardOptIn);
      await loadStudentView();
    } else {
      document.getElementById("eng-staff-view").style.display = "flex";
      if (user.role === "admin") {
        const recalcBtn = document.getElementById("btn-eng-recalc");
        if (recalcBtn) {
          recalcBtn.style.display = "inline-flex";
          recalcBtn.addEventListener("click", runAdminRecalculate);
        }
      }
      document.getElementById("eng-staff-class-select")?.addEventListener("change", loadStaffView);
      await loadStaffView();
    }
  });

  async function loadStudentView() {
    showError("");
    try {
      const [meRes, badgesRes, boardRes] = await Promise.all([
        Auth.fetchWithAuth("/api/engage/me"),
        Auth.fetchWithAuth("/api/engage/badges"),
        Auth.fetchWithAuth("/api/engage/board"),
      ]);

      const me = await meRes.json();
      if (!meRes.ok) {
        showError(me.error || "Failed loading streak data.");
        return;
      }

      document.getElementById("eng-st-current").textContent = String(me.current_streak || 0);
      document.getElementById("eng-st-longest").textContent = `${me.longest_streak || 0} days`;
      document.getElementById("eng-st-badge-count").textContent = String((me.badges_earned || []).length);
      document.getElementById("eng-cal-tz").textContent = `Timezone: ${me.time_zone || "Asia/Dhaka"}`;
      document.getElementById("eng-early-bird-note").textContent = `This month early QR check-ins: ${me.monthly_early_bird_count || 0} / 10`;

      const toggle = document.getElementById("eng-board-optin-toggle");
      if (toggle) toggle.checked = Boolean(me.board_opted_in);

      if (me.next_badge) {
        document.getElementById("eng-next-label").textContent = `Next: ${me.next_badge.emoji} ${me.next_badge.name}`;
        document.getElementById("eng-next-detail").textContent = `${me.next_badge.current} / ${me.next_badge.target} days (${me.next_badge.remaining} to go)`;
        document.getElementById("eng-next-bar").style.width = `${me.next_badge.percent}%`;
      } else {
        document.getElementById("eng-next-label").textContent = "All Streak Milestones Unlocked";
        document.getElementById("eng-next-detail").textContent = "100+ school days achieved!";
        document.getElementById("eng-next-bar").style.width = "100%";
      }

      renderCalendar(me.calendar || []);

      if (badgesRes.ok) {
        const bd = await badgesRes.json();
        renderBadgesGrid(bd.badges || []);
      }
      if (boardRes.ok) {
        const brd = await boardRes.json();
        renderBoardTable(brd.entries || []);
      }
    } catch (_) {
      showError("Network error while loading achievements.");
    }
  }

  function renderCalendar(tiles) {
    const grid = document.getElementById("eng-cal-grid");
    clearChildren(grid);
    const symbolMap = {
      present: { sym: "✓", cls: "eng-day-present", label: "Present" },
      late: { sym: "L", cls: "eng-day-late", label: "Late" },
      absent: { sym: "✕", cls: "eng-day-absent", label: "Absent" },
      pending: { sym: "…", cls: "eng-day-pending", label: "Pending" },
      no_school: { sym: "-", cls: "eng-day-off", label: "No School" },
    };

    tiles.forEach((t) => {
      const cfg = symbolMap[t.status] || symbolMap.no_school;
      const cell = el("div", `eng-cal-tile ${cfg.cls}`);
      cell.title = `${t.date}: ${cfg.label}`;
      cell.appendChild(el("span", "eng-cal-sym", cfg.sym));
      cell.appendChild(el("span", "", t.day_label || t.date));
      grid.appendChild(cell);
    });
  }

  function renderBadgesGrid(items) {
    const grid = document.getElementById("eng-badges-grid");
    clearChildren(grid);
    items.forEach((b) => {
      const card = el("div", `eng-badge-card ${b.earned ? "earned" : "locked"}`);
      const head = el("div", "");
      head.style.display = "flex";
      head.style.justifyContent = "space-between";
      head.style.alignItems = "center";

      const title = el("strong", "", `${b.emoji} ${b.name}`);
      const pill = el("span", b.earned ? "badge badge-success" : "badge badge-muted", b.earned ? "Earned" : "Locked");
      head.appendChild(title);
      head.appendChild(pill);
      card.appendChild(head);

      card.appendChild(el("p", "", b.description));
      const meta = el("small", "text-muted", b.earned && b.awarded_at ? `Unlocked ${new Date(b.awarded_at).toLocaleDateString()} (${b.earned_count}x)` : `Rule: ${b.rule}`);
      card.appendChild(meta);
      grid.appendChild(card);
    });
  }

  function renderBoardTable(entries) {
    const tbody = document.getElementById("eng-board-tbody");
    clearChildren(tbody);
    if (!entries.length) {
      const tr = el("tr");
      const td = el("td", "empty-state", "No classmates have opted into the streak board yet.");
      td.colSpan = 4;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    entries.forEach((e) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", `#${e.rank}`));
      tr.appendChild(el("td", "", e.is_me ? `${e.name} (You)` : e.name));
      tr.appendChild(el("td", "", `🔥 ${e.current_streak} days`));
      tr.appendChild(el("td", "", `${e.badge_count} badges`));
      tbody.appendChild(tr);
    });
  }

  async function toggleBoardOptIn(e) {
    const checked = Boolean(e.target.checked);
    try {
      const res = await Auth.fetchWithAuth("/api/engage/board-optin", {
        method: "PUT",
        body: JSON.stringify({ opted_in: checked }),
      });
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        showError(d.error || "Unable to update opt-in preference.");
        e.target.checked = !checked;
        return;
      }
      toast(checked ? "Joined class streak board" : "Removed from class streak board", "success");
      const boardRes = await Auth.fetchWithAuth("/api/engage/board");
      if (boardRes.ok) {
        const brd = await boardRes.json();
        renderBoardTable(brd.entries || []);
      }
    } catch (_) {
      e.target.checked = !checked;
    }
  }

  async function loadStaffView() {
    showError("");
    const sel = document.getElementById("eng-staff-class-select");
    const cid = sel?.value || "";
    const qs = cid ? `?class_id=${encodeURIComponent(cid)}` : "";
    try {
      const res = await Auth.fetchWithAuth(`/api/engage/overview${qs}`);
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Unable to load engagement overview.");
        return;
      }

      if (sel && sel.options.length <= 1 && Array.isArray(data.classes)) {
        clearChildren(sel);
        const allOpt = el("option", "", currentUser.role === "admin" ? "All Classes" : "All Assigned Classes");
        allOpt.value = "";
        sel.appendChild(allOpt);
        data.classes.forEach((c) => {
          const opt = el("option", "", c.name);
          opt.value = String(c.id);
          sel.appendChild(opt);
        });
        if (cid) sel.value = cid;
      }

      document.getElementById("eng-ov-students").textContent = String(data.total_students || 0);
      document.getElementById("eng-ov-avg-streak").textContent = `${Number(data.average_streak || 0).toFixed(1)} days`;
      document.getElementById("eng-ov-badges").textContent = String(data.total_badges_awarded || 0);
      document.getElementById("eng-ov-broke").textContent = String(data.streak_broke_count || 0);

      renderStaffChart(data.badges_by_type || []);
      renderBrokeTable(data.streak_broke_students || []);
    } catch (_) {
      showError("Network error loading overview.");
    }
  }

  function renderStaffChart(rows) {
    if (typeof Chart === "undefined") return;
    if (staffChart) {
      staffChart.destroy();
      staffChart = null;
    }
    const ctx = document.getElementById("eng-staff-chart")?.getContext("2d");
    if (!ctx) return;
    const cs = getComputedStyle(document.documentElement);
    const primary = cs.getPropertyValue("--primary").trim() || "#2563eb";
    const textCol = cs.getPropertyValue("--text-secondary").trim() || "#64748b";
    const gridCol = cs.getPropertyValue("--border").trim() || "#e2e8f0";

    staffChart = new Chart(ctx, {
      type: "bar",
      data: {
        labels: rows.map((r) => `${r.emoji} ${r.name}`),
        datasets: [{ label: "Badges Awarded", data: rows.map((r) => r.count), backgroundColor: primary, borderRadius: 6 }],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: { legend: { display: false } },
        scales: {
          x: { ticks: { color: textCol }, grid: { display: false } },
          y: { beginAtZero: true, ticks: { color: textCol, precision: 0 }, grid: { color: gridCol } },
        },
      },
    });
  }

  function renderBrokeTable(rows) {
    const tbody = document.getElementById("eng-broke-tbody");
    clearChildren(tbody);
    if (!rows.length) {
      const tr = el("tr");
      const td = el("td", "text-muted", "No broken streaks recorded in the past 7 days.");
      td.colSpan = 4;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    rows.forEach((r) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", r.name));
      tr.appendChild(el("td", "", r.roll_number));
      tr.appendChild(el("td", "", r.class_name));
      tr.appendChild(el("td", "", `${r.prior_streak} days`));
      tbody.appendChild(tr);
    });
  }

  async function runAdminRecalculate() {
    showError("");
    const btn = document.getElementById("btn-eng-recalc");
    if (btn) btn.disabled = true;
    try {
      const res = await Auth.fetchWithAuth("/api/engage/recalculate", { method: "POST" });
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Recalculation failed.");
        return;
      }
      toast(`Evaluated ${data.students_evaluated} student(s); awarded ${data.badges_awarded} new badge(s).`, "success");
      await loadStaffView();
    } catch (_) {
      showError("Network error running batch recalculation.");
    } finally {
      if (btn) btn.disabled = false;
    }
  }
})();
