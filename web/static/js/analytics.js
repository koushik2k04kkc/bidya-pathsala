(() => {
  "use strict";

  let allClasses = [];
  const charts = {};

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const el = document.getElementById("an-error-box");
    if (!el) return;
    if (!msg) {
      el.style.display = "none";
      el.textContent = "";
      return;
    }
    el.textContent = msg;
    el.style.display = "block";
  }

  function chartColors() {
    const cs = getComputedStyle(document.documentElement);
    return {
      text: cs.getPropertyValue("--text-secondary").trim() || "#64748b",
      grid: cs.getPropertyValue("--border").trim() || "#e2e8f0",
      primary: cs.getPropertyValue("--primary").trim() || "#2563eb",
      success: cs.getPropertyValue("--success").trim() || "#16a34a",
      warning: cs.getPropertyValue("--warning").trim() || "#d97706",
      danger: cs.getPropertyValue("--danger").trim() || "#dc2626",
    };
  }

  function destroyChart(name) {
    if (charts[name]) {
      charts[name].destroy();
      charts[name] = null;
    }
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }

    if (user.role !== "admin" && user.role !== "teacher") {
      showError("Access Denied: Result Analytics is available only to administrators and teachers.");
      const act = document.getElementById("an-header-actions");
      if (act) act.style.display = "none";
      return;
    }

    document.getElementById("an-workspace").style.display = "block";
    document.getElementById("btn-an-refresh")?.addEventListener("click", loadAllAnalytics);
    document.getElementById("btn-an-csv")?.addEventListener("click", downloadCSV);
    document.getElementById("an-class-select")?.addEventListener("change", () => {
      populateSections();
      loadAllAnalytics();
    });
    ["an-section-select", "an-session-select", "an-exam-select"].forEach((id) => {
      document.getElementById(id)?.addEventListener("change", loadAllAnalytics);
    });

    await loadLookups();
  });

  async function loadLookups() {
    try {
      const res = await Auth.fetchWithAuth("/api/analytics/lookups");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Unable to load analytics options.");
        return;
      }

      allClasses = Array.isArray(data.classes) ? data.classes : [];
      const clsSelect = document.getElementById("an-class-select");
      if (clsSelect) {
        clsSelect.innerHTML = `<option value="">Select Class</option>` +
          allClasses.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("");
        if (allClasses.length > 0) clsSelect.value = String(allClasses[0].id);
      }

      const sessions = Array.isArray(data.sessions) && data.sessions.length ? data.sessions : ["2026"];
      const sessSelect = document.getElementById("an-session-select");
      if (sessSelect) {
        sessSelect.innerHTML = sessions.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join("");
      }

      populateSections();
      if (allClasses.length > 0) {
        await loadAllAnalytics();
      } else {
        document.getElementById("an-nodata").style.display = "block";
      }
    } catch (err) {
      showError("Network error loading analytics lookups.");
    }
  }

  function populateSections() {
    const cid = document.getElementById("an-class-select")?.value;
    const secSel = document.getElementById("an-section-select");
    if (!secSel) return;
    const cls = allClasses.find((c) => String(c.id) === String(cid));
    const secs = cls && Array.isArray(cls.sections) ? cls.sections : [];
    secSel.innerHTML = `<option value="">All Sections</option>` +
      secs.map((s) => `<option value="${s.id}">${esc(s.name)}</option>`).join("");
  }

  function getFilters() {
    return {
      classID: document.getElementById("an-class-select")?.value || "",
      sectionID: document.getElementById("an-section-select")?.value || "",
      session: document.getElementById("an-session-select")?.value || "2026",
      examType: document.getElementById("an-exam-select")?.value || "all",
    };
  }

  async function loadAllAnalytics() {
    const { classID, sectionID, session, examType } = getFilters();
    if (!classID) {
      document.getElementById("an-content").style.display = "none";
      document.getElementById("an-nodata").style.display = "block";
      return;
    }

    showError("");
    document.getElementById("an-nodata").style.display = "none";
    document.getElementById("an-content").style.display = "none";
    document.getElementById("an-loading").style.display = "block";

    const q = new URLSearchParams({ class_id: classID, session, exam_type: examType });
    if (sectionID) q.set("section_id", sectionID);
    const qs = q.toString();

    const secQ = new URLSearchParams({ class_id: classID, session, exam_type: examType }).toString();

    try {
      const [ovRes, subRes, distRes, secRes, trRes] = await Promise.all([
        Auth.fetchWithAuth(`/api/analytics/overview?${qs}`),
        Auth.fetchWithAuth(`/api/analytics/subjects?${qs}`),
        Auth.fetchWithAuth(`/api/analytics/distribution?${qs}`),
        Auth.fetchWithAuth(`/api/analytics/sections?${secQ}`),
        Auth.fetchWithAuth(`/api/analytics/trend?${qs}`),
      ]);

      const [ov, subs, dist, secs, trend] = await Promise.all([
        ovRes.json(),
        subRes.json(),
        distRes.json(),
        secRes.json(),
        trRes.json(),
      ]);

      document.getElementById("an-loading").style.display = "none";

      if (!ovRes.ok) {
        showError(ov.error || "Failed to load analytics.");
        return;
      }

      document.getElementById("an-cache-pill").textContent = ov.cached ? "Cached (60s)" : "Fresh SQL Query";
      document.getElementById("an-kpi-appeared").textContent = `${ov.appeared ?? 0} (${ov.passed ?? 0}/${ov.failed ?? 0})`;
      document.getElementById("an-kpi-passrate").textContent = `${Number(ov.pass_rate || 0).toFixed(1)}%`;
      document.getElementById("an-kpi-gpa").textContent = Number(ov.avg_gpa || 0).toFixed(2);
      document.getElementById("an-kpi-avgpct").textContent = `${Number(ov.avg_percentage || 0).toFixed(1)}%`;
      document.getElementById("an-kpi-range").textContent = `${Number(ov.highest_total || 0).toFixed(0)} / ${Number(ov.lowest_total || 0).toFixed(0)}`;

      if (ov.no_data && (!trend || trend.no_data)) {
        document.getElementById("an-nodata").style.display = "block";
        document.getElementById("an-content").style.display = "none";
        return;
      }

      document.getElementById("an-nodata").style.display = "none";
      document.getElementById("an-content").style.display = "flex";

      renderPreviousSession(trend.session_comparison);
      renderSubjects(subs.subjects || []);
      renderDistributionChart(dist);
      renderTrendChart(trend.exam_trend || []);
      renderSections(secs.sections || []);
    } catch (err) {
      document.getElementById("an-loading").style.display = "none";
      showError("Network error while loading result analytics.");
    }
  }

  function renderPreviousSession(comp) {
    const card = document.getElementById("an-prev-session-card");
    const badge = document.getElementById("an-prev-session-badge");
    const body = document.getElementById("an-prev-session-body");
    if (!card || !body) return;

    if (!comp || !comp.has_previous || !comp.previous_session) {
      card.style.display = "none";
      return;
    }
    card.style.display = "block";
    if (badge) badge.textContent = `${comp.current_session.session} vs ${comp.previous_session.session}`;

    const fmtDelta = (d, suffix = "") => {
      const sign = d > 0 ? "+" : "";
      return `${sign}${Number(d).toFixed(2)}${suffix}`;
    };

    body.innerHTML = `
      <div class="an-delta-box">
        <div class="an-delta-label">Pass Rate Change</div>
        <div class="an-delta-value">${fmtDelta(comp.pass_rate_delta, "%")}</div>
        <div class="an-delta-sub">Prev ${comp.previous_session.pass_rate}% &rarr; Now ${comp.current_session.pass_rate}%</div>
      </div>
      <div class="an-delta-box">
        <div class="an-delta-label">Average GPA Change</div>
        <div class="an-delta-value">${fmtDelta(comp.avg_gpa_delta)}</div>
        <div class="an-delta-sub">Prev ${comp.previous_session.avg_gpa} &rarr; Now ${comp.current_session.avg_gpa}</div>
      </div>
      <div class="an-delta-box">
        <div class="an-delta-label">Average Percentage Change</div>
        <div class="an-delta-value">${fmtDelta(comp.avg_percentage_delta, "%")}</div>
        <div class="an-delta-sub">Prev ${comp.previous_session.avg_percentage}% &rarr; Now ${comp.current_session.avg_percentage}%</div>
      </div>
    `;
  }

  function renderSubjects(items) {
    const tbody = document.getElementById("an-subjects-tbody");
    if (tbody) {
      if (items.length === 0) {
        tbody.innerHTML = `<tr><td colspan="8" class="empty-state">No subject results found.</td></tr>`;
      } else {
        tbody.innerHTML = items.map((s) => {
          let diffBadge = "badge-success";
          if (s.pass_rate < 60) diffBadge = "badge-danger";
          else if (s.pass_rate < 80) diffBadge = "badge-amber";
          return `
            <tr>
              <td><span class="badge ${diffBadge}">#${s.difficulty_rank}</span></td>
              <td><strong>${esc(s.subject_name)}</strong> <span class="badge badge-muted">${esc(s.subject_code || "-")}</span></td>
              <td>${s.appeared}</td>
              <td>${s.fail_count}</td>
              <td>
                <div class="an-bar-track"><div class="an-bar-fill" style="width:${Math.min(100, s.pass_rate)}%;"></div></div>
                <strong>${Number(s.pass_rate).toFixed(1)}%</strong>
              </td>
              <td>${Number(s.avg_percentage).toFixed(2)}%</td>
              <td>${Number(s.highest_percentage).toFixed(1)}%</td>
              <td>${Number(s.lowest_percentage).toFixed(1)}%</td>
            </tr>
          `;
        }).join("");
      }
    }

    destroyChart("subjects");
    const canvas = document.getElementById("chart-an-subjects");
    if (!canvas || items.length === 0 || typeof Chart === "undefined") return;
    const c = chartColors();
    charts.subjects = new Chart(canvas, {
      type: "bar",
      data: {
        labels: items.map((s) => s.subject_name),
        datasets: [
          { label: "Avg %", data: items.map((s) => s.avg_percentage), backgroundColor: c.primary, borderRadius: 6 },
          { label: "Pass Rate %", data: items.map((s) => s.pass_rate), backgroundColor: c.success, borderRadius: 6 },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        scales: {
          y: { beginAtZero: true, max: 100, ticks: { color: c.text }, grid: { color: c.grid } },
          x: { ticks: { color: c.text }, grid: { display: false } },
        },
        plugins: { legend: { labels: { color: c.text } } },
      },
    });
  }

  function renderDistributionChart(dist) {
    destroyChart("distribution");
    const canvas = document.getElementById("chart-an-distribution");
    if (!canvas || !dist || typeof Chart === "undefined") return;
    const c = chartColors();
    const grades = Array.isArray(dist.grade_distribution) ? dist.grade_distribution : [];

    charts.distribution = new Chart(canvas, {
      type: "bar",
      data: {
        labels: grades.map((g) => g.label),
        datasets: [{
          label: "Students",
          data: grades.map((g) => g.count),
          backgroundColor: [c.success, c.primary, "#38bdf8", "#818cf8", c.warning, "#fb923c", c.danger],
          borderRadius: 6,
        }],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        scales: {
          y: { beginAtZero: true, ticks: { precision: 0, color: c.text }, grid: { color: c.grid } },
          x: { ticks: { color: c.text }, grid: { display: false } },
        },
        plugins: { legend: { display: false } },
      },
    });
  }

  function renderTrendChart(points) {
    destroyChart("trend");
    const canvas = document.getElementById("chart-an-trend");
    if (!canvas || typeof Chart === "undefined") return;
    const c = chartColors();

    charts.trend = new Chart(canvas, {
      type: "line",
      data: {
        labels: points.map((p) => p.label),
        datasets: [
          { label: "Avg %", data: points.map((p) => (p.has_data ? p.avg_percentage : null)), borderColor: c.primary, backgroundColor: c.primary, tension: 0.25 },
          { label: "Pass Rate %", data: points.map((p) => (p.has_data ? p.pass_rate : null)), borderColor: c.success, backgroundColor: c.success, tension: 0.25 },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        spanGaps: true,
        scales: {
          y: { beginAtZero: true, max: 100, ticks: { color: c.text }, grid: { color: c.grid } },
          x: { ticks: { color: c.text }, grid: { color: c.grid } },
        },
        plugins: { legend: { labels: { color: c.text } } },
      },
    });
  }

  function renderSections(items) {
    const tbody = document.getElementById("an-sections-tbody");
    if (tbody) {
      if (items.length === 0) {
        tbody.innerHTML = `<tr><td colspan="8" class="empty-state">No sections configured for this class.</td></tr>`;
      } else {
        tbody.innerHTML = items.map((sec) => `
          <tr>
            <td><strong>${esc(sec.section_name)}</strong></td>
            <td>${sec.appeared}</td>
            <td>${sec.passed}</td>
            <td>${sec.failed}</td>
            <td>${sec.has_data ? Number(sec.pass_rate).toFixed(1) + "%" : '<span class="badge badge-muted">No Data</span>'}</td>
            <td>${sec.has_data ? Number(sec.avg_gpa).toFixed(2) : "-"}</td>
            <td>${sec.has_data ? Number(sec.avg_percentage).toFixed(2) + "%" : "-"}</td>
            <td>${sec.has_data ? `${Number(sec.highest_total).toFixed(0)} / ${Number(sec.lowest_total).toFixed(0)}` : "-"}</td>
          </tr>
        `).join("");
      }
    }

    destroyChart("sections");
    const canvas = document.getElementById("chart-an-sections");
    if (!canvas || items.length === 0 || typeof Chart === "undefined") return;
    const c = chartColors();

    charts.sections = new Chart(canvas, {
      type: "bar",
      data: {
        labels: items.map((s) => s.section_name),
        datasets: [
          { label: "Avg %", data: items.map((s) => s.avg_percentage), backgroundColor: c.primary, borderRadius: 6 },
          { label: "Pass Rate %", data: items.map((s) => s.pass_rate), backgroundColor: c.warning, borderRadius: 6 },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        scales: {
          y: { beginAtZero: true, max: 100, ticks: { color: c.text }, grid: { color: c.grid } },
          x: { ticks: { color: c.text }, grid: { display: false } },
        },
        plugins: { legend: { labels: { color: c.text } } },
      },
    });
  }

  async function downloadCSV() {
    const { classID, sectionID, session, examType } = getFilters();
    if (!classID) {
      UI.showToast("Please select a class first", "warning");
      return;
    }
    const q = new URLSearchParams({ class_id: classID, session, exam_type: examType });
    if (sectionID) q.set("section_id", sectionID);
    try {
      const res = await Auth.fetchWithAuth(`/api/analytics/export.csv?${q.toString()}`);
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        UI.showToast(d.error || "CSV export failed", "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `analytics-${session}-${examType}.csv`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      UI.showToast("Analytics CSV exported", "success");
    } catch (err) {
      UI.showToast("Failed to export analytics CSV", "error");
    }
  }
})();
