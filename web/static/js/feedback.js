(() => {
  "use strict";

  let currentUser = null;
  let selectedRating = 5;
  let teacherChart = null;
  let adminChart = null;
  let activeModerateID = null;

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clearChildren(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function showMsg(id, msg) {
    const box = document.getElementById(id);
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
      showMsg("fb-error-box", "Access Denied: Feedback Box is not available to gate staff.");
      return;
    }

    document.getElementById("btn-fb-refresh")?.addEventListener("click", reloadActiveRole);

    let studentFormWired = false;
    const dualContainer = document.getElementById("fb-dual-container");
    const showRoleView = async (mode) => {
      document.querySelectorAll("#fb-role-switcher .fb-tab-btn").forEach((b) => {
        b.classList.toggle("active", b.getAttribute("data-fb-roleview") === mode);
      });
      const showStudent = mode === "student" || mode === "both";
      const showSystem = mode === "system" || mode === "both";
      if (dualContainer) {
        if (mode === "both") {
          dualContainer.style.display = "grid";
          dualContainer.style.gridTemplateColumns = "repeat(auto-fit, minmax(420px, 1fr))";
          dualContainer.style.gap = "1.25rem";
          dualContainer.style.alignItems = "start";
        } else {
          dualContainer.style.display = "block";
        }
      }
      document.getElementById("fb-student-view").style.display = showStudent ? "flex" : "none";
      document.getElementById("fb-teacher-view").style.display = showSystem && user.role === "teacher" ? "flex" : "none";
      document.getElementById("fb-admin-view").style.display = showSystem && user.role === "admin" ? "block" : "none";
      if (showStudent) {
        if (!studentFormWired) {
          wireStudentForm();
          studentFormWired = true;
        }
        if (user.role === "student") {
          await loadStudentLookups();
        } else {
          const catEl = document.getElementById("fb-category");
          if (catEl && (catEl.value === "teacher" || catEl.value === "subject")) {
            catEl.value = "general";
            catEl.dispatchEvent(new Event("change"));
          }
        }
        await loadPublishedResponses("fb-student-responses");
      }
    };

    if (user.role === "student") {
      await showRoleView("student");
    } else if (user.role === "teacher") {
      document.getElementById("fb-role-switcher").style.display = "flex";
      document.getElementById("fb-btn-system-view").textContent = "👨‍🏫 Teacher View";
      document.querySelectorAll("#fb-role-switcher .fb-tab-btn").forEach((b) => {
        b.addEventListener("click", () => showRoleView(b.getAttribute("data-fb-roleview")));
      });
      await showRoleView("both");
      await loadTeacherDashboard();
      await loadPublishedResponses("fb-teacher-responses");
    } else {
      document.getElementById("fb-role-switcher").style.display = "flex";
      document.getElementById("fb-btn-system-view").textContent = "🛠️ System / Admin View";
      document.querySelectorAll("#fb-role-switcher .fb-tab-btn").forEach((b) => {
        b.addEventListener("click", () => showRoleView(b.getAttribute("data-fb-roleview")));
      });
      await showRoleView("both");
      wireAdminTabsAndModeration();
      await loadAdminDashboard();
      await loadPublishedResponses("fb-admin-responses");
    }
  });

  async function reloadActiveRole() {
    if (!currentUser) return;
    if (currentUser.role === "student") {
      await loadPublishedResponses("fb-student-responses");
    } else if (currentUser.role === "teacher") {
      await loadTeacherDashboard();
      await loadPublishedResponses("fb-teacher-responses");
      await loadPublishedResponses("fb-student-responses");
    } else {
      await loadAdminDashboard();
      await loadPublishedResponses("fb-admin-responses");
      await loadPublishedResponses("fb-student-responses");
    }
  }

  // --- STUDENT ---

  function wireStudentForm() {
    const catEl = document.getElementById("fb-category");
    const syncFields = () => {
      const cat = catEl.value;
      document.getElementById("fb-target-teacher-wrap").style.display = cat === "teacher" ? "block" : "none";
      document.getElementById("fb-target-subject-wrap").style.display = cat === "subject" ? "block" : "none";
      document.getElementById("fb-rating-wrap").style.display = cat === "teacher" || cat === "subject" ? "block" : "none";
    };
    catEl?.addEventListener("change", syncFields);
    syncFields();

    document.querySelectorAll("#fb-star-row .fb-star-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        selectedRating = Number(btn.getAttribute("data-rating") || 5);
        document.querySelectorAll("#fb-star-row .fb-star-btn").forEach((b) => {
          b.classList.toggle("active", Number(b.getAttribute("data-rating")) === selectedRating);
        });
      });
    });

    const txtEl = document.getElementById("fb-text");
    txtEl?.addEventListener("input", () => {
      document.getElementById("fb-char-counter").textContent = `${txtEl.value.length} / 1000`;
    });

    document.getElementById("fb-submit-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      showMsg("fb-error-box", "");
      showMsg("fb-success-box", "");

      const cat = catEl.value;
      const payload = { category: cat, text: txtEl.value.trim() };
      if (cat === "teacher") {
        payload.target_teacher_id = Number(document.getElementById("fb-target-teacher").value || 0) || null;
        payload.rating = selectedRating;
      } else if (cat === "subject") {
        payload.target_subject_id = Number(document.getElementById("fb-target-subject").value || 0) || null;
        payload.rating = selectedRating;
      }

      const btn = document.getElementById("btn-fb-submit");
      btn.disabled = true;
      try {
        const res = await Auth.fetchWithAuth("/api/feedback", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        const data = await res.json();
        if (!res.ok) {
          showMsg("fb-error-box", data.error || "Unable to submit feedback.");
          return;
        }
        let msg = data.message || "Submitted anonymously.";
        if (data.urgent_support_message) {
          msg += " — " + data.urgent_support_message;
        }
        showMsg("fb-success-box", msg);
        txtEl.value = "";
        document.getElementById("fb-char-counter").textContent = "0 / 1000";
        if (currentUser && currentUser.role !== "student") {
          await reloadActiveRole();
        }
      } catch (_) {
        showMsg("fb-error-box", "Network error submitting feedback.");
      } finally {
        btn.disabled = false;
      }
    });
  }

  async function loadStudentLookups() {
    try {
      const res = await Auth.fetchWithAuth("/api/feedback/lookups");
      if (!res.ok) return;
      const data = await res.json();
      const tSel = document.getElementById("fb-target-teacher");
      clearChildren(tSel);
      (data.teachers || []).forEach((t) => {
        const opt = el("option", "", t.name);
        opt.value = String(t.id);
        tSel.appendChild(opt);
      });
      const sSel = document.getElementById("fb-target-subject");
      clearChildren(sSel);
      (data.subjects || []).forEach((s) => {
        const opt = el("option", "", `${s.name} (${s.code})`);
        opt.value = String(s.id);
        sSel.appendChild(opt);
      });
    } catch (_) {}
  }

  async function loadPublishedResponses(targetID) {
    const container = document.getElementById(targetID);
    if (!container) return;
    clearChildren(container);
    try {
      const res = await Auth.fetchWithAuth("/api/feedback/responses");
      if (!res.ok) return;
      const data = await res.json();
      const list = data.responses || [];
      if (!list.length) {
        container.appendChild(el("div", "empty-state", "No campus responses published yet."));
        return;
      }
      list.forEach((item) => {
        const card = el("div", "fb-item-card");
        const meta = el("div", "");
        meta.style.display = "flex";
        meta.style.justifyContent = "space-between";
        meta.appendChild(el("span", "badge badge-muted", item.category));
        meta.appendChild(el("small", "text-muted", item.month));
        card.appendChild(meta);

        card.appendChild(el("p", "", item.text || "(Rating-only feedback)"));
        if (item.admin_response) {
          const resp = el("div", "fb-response-box");
          resp.appendChild(el("strong", "", "Campus Action: "));
          resp.appendChild(document.createTextNode(item.admin_response));
          card.appendChild(resp);
        }
        container.appendChild(card);
      });
    } catch (_) {}
  }

  // --- TEACHER ---

  async function loadTeacherDashboard() {
    showMsg("fb-error-box", "");
    try {
      const [sumRes, cmtRes] = await Promise.all([
        Auth.fetchWithAuth("/api/feedback/teacher/summary"),
        Auth.fetchWithAuth("/api/feedback/teacher/comments"),
      ]);
      if (sumRes.ok) {
        const s = await sumRes.json();
        document.getElementById("fb-tr-count").textContent = String(s.total_count || 0);
        document.getElementById("fb-tr-avg").textContent = `${Number(s.avg_rating || 0).toFixed(2)} / 5`;
        renderTeacherChart(s.monthly_trend || []);
      }
      if (cmtRes.ok) {
        const c = await cmtRes.json();
        const notice = document.getElementById("fb-tr-comments-notice");
        const listEl = document.getElementById("fb-tr-comments-list");
        clearChildren(listEl);
        if (!c.threshold_met) {
          notice.textContent = c.message || `Not enough responses yet to protect anonymity (${c.total_count}/${c.required_min}).`;
          notice.style.display = "block";
        } else {
          notice.style.display = "none";
          (c.comments || []).forEach((cm) => {
            const card = el("div", "fb-item-card");
            const top = el("div", "");
            top.style.display = "flex";
            top.style.justifyContent = "space-between";
            top.appendChild(el("span", "badge badge-warning", cm.rating ? `${cm.rating} ★` : cm.category));
            top.appendChild(el("small", "text-muted", cm.month));
            card.appendChild(top);
            card.appendChild(el("p", "", cm.text));
            listEl.appendChild(card);
          });
        }
      }
    } catch (_) {
      showMsg("fb-error-box", "Failed loading teacher feedback summary.");
    }
  }

  function renderTeacherChart(trend) {
    if (typeof Chart === "undefined") return;
    if (teacherChart) {
      teacherChart.destroy();
      teacherChart = null;
    }
    const ctx = document.getElementById("fb-teacher-chart")?.getContext("2d");
    if (!ctx) return;
    const cs = getComputedStyle(document.documentElement);
    teacherChart = new Chart(ctx, {
      type: "line",
      data: {
        labels: trend.map((t) => t.month),
        datasets: [{
          label: "Average Rating",
          data: trend.map((t) => t.avg_rating),
          borderColor: cs.getPropertyValue("--primary").trim() || "#2563eb",
          tension: 0.25,
        }],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        scales: {
          y: { beginAtZero: true, max: 5 },
        },
      },
    });
  }

  // --- ADMIN ---

  function wireAdminTabsAndModeration() {
    document.querySelectorAll("[data-fb-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        document.querySelectorAll("[data-fb-tab]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        const target = btn.getAttribute("data-fb-tab");
        ["inbox", "stats", "responses"].forEach((t) => {
          const pane = document.getElementById(`fb-tab-${t}`);
          if (pane) pane.style.display = t === target ? (t === "responses" ? "block" : "flex") : "none";
        });
      });
    });

    document.getElementById("btn-fb-adm-filter")?.addEventListener("click", loadAdminInbox);
    document.getElementById("btn-fb-adm-csv")?.addEventListener("click", async () => {
      const qs = buildAdminFilterQS();
      const res = await Auth.fetchWithAuth(`/api/feedback/export.csv?${qs}`);
      if (!res.ok) return;
      const blob = await res.blob();
      const obj = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = obj;
      a.download = "feedback-export.csv";
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(obj);
    });

    const closeMod = () => { document.getElementById("modal-fb-moderate").style.display = "none"; };
    document.getElementById("btn-close-mod-modal")?.addEventListener("click", closeMod);
    document.getElementById("btn-cancel-mod-modal")?.addEventListener("click", closeMod);

    document.getElementById("fb-moderate-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (!activeModerateID) return;
      const payload = {
        status: document.getElementById("mod-fb-status").value,
        urgent: document.getElementById("mod-fb-urgent").checked,
        flagged: document.getElementById("mod-fb-flagged").checked,
        response_published: document.getElementById("mod-fb-published").checked,
        admin_note: document.getElementById("mod-fb-note").value.trim(),
        admin_response: document.getElementById("mod-fb-response").value.trim(),
      };
      const res = await Auth.fetchWithAuth(`/api/feedback/${activeModerateID}`, {
        method: "PATCH",
        body: JSON.stringify(payload),
      });
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        showMsg("fb-error-box", d.error || "Moderation save failed.");
        return;
      }
      closeMod();
      toast("Feedback moderation updated", "success");
      await loadAdminDashboard();
      await loadPublishedResponses("fb-admin-responses");
    });
  }

  function buildAdminFilterQS() {
    const p = new URLSearchParams();
    ["category", "status", "urgent", "flagged", "month"].forEach((k) => {
      const v = document.getElementById(`fb-adm-${k}`)?.value;
      if (v) p.set(k, v);
    });
    return p.toString();
  }

  async function loadAdminDashboard() {
    await loadAdminInbox();
    await loadAdminStats();
  }

  async function loadAdminInbox() {
    const container = document.getElementById("fb-adm-inbox-list");
    clearChildren(container);
    try {
      const res = await Auth.fetchWithAuth(`/api/feedback?${buildAdminFilterQS()}`);
      if (!res.ok) return;
      const data = await res.json();
      const items = data.items || [];
      if (!items.length) {
        container.appendChild(el("div", "empty-state", "No feedback items matching filters."));
        return;
      }
      items.forEach((it) => {
        const card = el("div", `fb-item-card ${it.urgent ? "urgent" : ""}`);
        const head = el("div", "");
        head.style.display = "flex";
        head.style.justifyContent = "space-between";
        head.style.flexWrap = "wrap";
        head.style.gap = "0.4rem";

        const left = el("div", "");
        left.style.display = "flex";
        left.style.gap = "0.35rem";
        left.style.flexWrap = "wrap";
        left.appendChild(el("span", "badge badge-muted", `#${it.id} • ${it.category}`));
        if (it.urgent) left.appendChild(el("span", "badge badge-danger", "🚨 URGENT"));
        if (it.flagged) left.appendChild(el("span", "badge badge-warning", "🚩 FLAGGED"));
        if (it.rating) left.appendChild(el("span", "badge badge-success", `${it.rating} ★`));
        if (it.target_teacher_name) left.appendChild(el("span", "badge badge-muted", it.target_teacher_name));
        if (it.target_subject_name) left.appendChild(el("span", "badge badge-muted", it.target_subject_name));

        const right = el("div", "");
        right.style.display = "flex";
        right.style.gap = "0.45rem";
        right.style.alignItems = "center";
        right.appendChild(el("small", "text-muted", String(it.created_day).slice(0, 10)));
        right.appendChild(el("span", "badge badge-muted", it.status));

        const modBtn = el("button", "btn btn-outline btn-sm", "Moderate");
        modBtn.type = "button";
        modBtn.addEventListener("click", () => {
          activeModerateID = it.id;
          document.getElementById("mod-fb-id").textContent = String(it.id);
          document.getElementById("mod-fb-status").value = it.status || "new";
          document.getElementById("mod-fb-urgent").checked = Boolean(it.urgent);
          document.getElementById("mod-fb-flagged").checked = Boolean(it.flagged);
          document.getElementById("mod-fb-published").checked = Boolean(it.response_published);
          document.getElementById("mod-fb-note").value = it.admin_note || "";
          document.getElementById("mod-fb-response").value = it.admin_response || "";
          document.getElementById("modal-fb-moderate").style.display = "flex";
        });
        right.appendChild(modBtn);

        head.appendChild(left);
        head.appendChild(right);
        card.appendChild(head);
        card.appendChild(el("p", "", it.text || "(Rating only)"));
        if (it.admin_response) {
          const resp = el("div", "fb-response-box");
          resp.appendChild(el("strong", "", it.response_published ? "Published Response: " : "Draft Response: "));
          resp.appendChild(document.createTextNode(it.admin_response));
          card.appendChild(resp);
        }
        container.appendChild(card);
      });
    } catch (_) {}
  }

  async function loadAdminStats() {
    try {
      const res = await Auth.fetchWithAuth("/api/feedback/stats");
      if (!res.ok) return;
      const st = await res.json();
      document.getElementById("fb-st-total").textContent = String(st.total || 0);
      document.getElementById("fb-st-urgent").textContent = String(st.urgent_count || 0);
      document.getElementById("fb-st-flagged").textContent = String(st.flagged_count || 0);

      if (typeof Chart === "undefined") return;
      if (adminChart) {
        adminChart.destroy();
        adminChart = null;
      }
      const ctx = document.getElementById("fb-admin-chart")?.getContext("2d");
      const rows = st.teacher_ratings || [];
      if (!ctx || !rows.length) return;
      const cs = getComputedStyle(document.documentElement);
      adminChart = new Chart(ctx, {
        type: "bar",
        data: {
          labels: rows.map((r) => `${r.teacher_name} (${r.count})`),
          datasets: [{
            label: "Avg Rating",
            data: rows.map((r) => r.avg_rating),
            backgroundColor: cs.getPropertyValue("--warning").trim() || "#d97706",
            borderRadius: 6,
          }],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          scales: { y: { beginAtZero: true, max: 5 } },
        },
      });
    } catch (_) {}
  }
})();
