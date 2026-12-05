(() => {
  "use strict";

  const charts = {};
  let activeReportID = null;

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const el = document.getElementById("yr-error-box");
    if (!el) return;
    if (!msg) {
      el.style.display = "none";
      el.textContent = "";
      return;
    }
    el.textContent = msg;
    el.style.display = "block";
  }

  function toast(msg, kind = "info") {
    if (window.UI && typeof window.UI.showToast === "function") {
      window.UI.showToast(msg, kind);
    }
  }

  function destroyChart(name) {
    if (charts[name]) {
      charts[name].destroy();
      charts[name] = null;
    }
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

  function fmtNum(n, decimals = 2) {
    return Number(n || 0).toFixed(decimals);
  }

  function fmtTime(iso) {
    if (!iso) return "-";
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return String(iso);
    return d.toLocaleString();
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    if (user.role !== "admin") {
      showError("Access Denied: Yearly School Report is restricted to administrators.");
      const act = document.getElementById("yr-header-actions");
      if (act) act.style.display = "none";
      return;
    }

    document.getElementById("yr-workspace").style.display = "block";
    document.getElementById("btn-yr-load")?.addEventListener("click", () => loadReport({ force: false }));
    document.getElementById("btn-yr-force")?.addEventListener("click", () => loadReport({ force: true }));
    document.getElementById("btn-yr-pdf")?.addEventListener("click", () => downloadPDF());
    document.getElementById("yr-session-select")?.addEventListener("change", () => loadReport({ force: false }));

    await loadLookups();
  });

  async function loadLookups() {
    try {
      const res = await Auth.fetchWithAuth("/api/yearly-report/lookups");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Failed to load sessions.");
        return;
      }
      const sel = document.getElementById("yr-session-select");
      const sessions = data.sessions || [];
      sel.innerHTML = sessions.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join("");
      if (data.default_session) {
        sel.value = data.default_session;
      }
      if (sel.value) {
        await loadReport({ force: false });
      }
      await loadHistory();
    } catch (e) {
      showError("Network error while loading yearly report lookups.");
    }
  }

  async function loadReport({ force = false, reportID = null } = {}) {
    const session = document.getElementById("yr-session-select")?.value;
    if (!session && !reportID) return;

    showError("");
    const loadingEl = document.getElementById("yr-loading");
    const contentEl = document.getElementById("yr-content");
    loadingEl.style.display = "block";

    try {
      let url = `/api/yearly-report?session=${encodeURIComponent(session)}&force=${force ? "true" : "false"}`;
      if (reportID) {
        url = `/api/yearly-report?report_id=${encodeURIComponent(reportID)}`;
      }
      const res = await Auth.fetchWithAuth(url);
      const data = await res.json();
      loadingEl.style.display = "none";

      if (!res.ok) {
        showError(data.error || "Failed to load yearly report.");
        contentEl.style.display = "none";
        return;
      }

      activeReportID = data.report_id || null;
      contentEl.style.display = "flex";
      renderReport(data);
      if (force) {
        toast(`Generated fresh snapshot #${data.report_id || ""}`, "success");
      }
      await loadHistory();
    } catch (e) {
      loadingEl.style.display = "none";
      showError("Error loading yearly report.");
    }
  }

  function renderReport(data) {
    const badge = document.getElementById("yr-cache-badge");
    badge.textContent = data.cached ? "Cached Snapshot (<=60s)" : "Fresh Snapshot";
    badge.className = data.cached ? "badge badge-muted" : "badge badge-success";

    document.getElementById("yr-snapshot-meta").textContent =
      `Snapshot #${data.report_id || "-"} • Generated ${fmtTime(data.generated_at)}`;
    document.getElementById("yr-school-meta").textContent =
      `${data.cover?.school_name || ""} • Session ${data.session}`;

    document.getElementById("yr-empty-banner").style.display = data.empty_report ? "block" : "none";

    // Top KPIs
    document.getElementById("yr-kpi-students").textContent =
      data.enrollment?.has_data ? String(data.enrollment.total_students) : "0";
    document.getElementById("yr-kpi-attendance").textContent =
      data.attendance?.has_data ? `${fmtNum(data.attendance.school_average_rate)}%` : "N/A";
    document.getElementById("yr-kpi-passrate").textContent =
      data.academics?.has_data ? `${fmtNum(data.academics.overall_pass_rate)}%` : "N/A";
    document.getElementById("yr-kpi-fees").textContent =
      data.fees?.has_data ? `${fmtNum(data.fees.collection_rate)}%` : "N/A";

    renderHighlights(data.highlights || []);
    renderEnrollment(data.enrollment || {});
    renderAttendance(data.attendance || {});
    renderAcademics(data.academics || {});
    renderFees(data.fees || {});
    renderCommsSafety(data.comms_safety || {});
    renderCharts(data);
  }

  function renderHighlights(highlights) {
    const list = document.getElementById("yr-highlights-list");
    const empty = document.getElementById("yr-highlights-empty");
    if (!highlights.length) {
      list.innerHTML = "";
      empty.style.display = "block";
      return;
    }
    empty.style.display = "none";
    list.innerHTML = highlights
      .map((item, idx) => `<li><span class="yr-highlight-num">${idx + 1}</span><span>${esc(item)}</span></li>`)
      .join("");
  }

  function setMetricBoxes(elId, boxes) {
    const el = document.getElementById(elId);
    if (!el) return;
    el.innerHTML = boxes
      .map((b) => `<div class="yr-metric-box"><div class="yr-metric-label">${esc(b.label)}</div><div class="yr-metric-value">${esc(b.value)}</div></div>`)
      .join("");
  }

  function renderEnrollment(enr) {
    const empty = document.getElementById("yr-enr-empty");
    const body = document.getElementById("yr-enr-body");
    if (!enr.has_data) {
      empty.textContent = enr.note || "No data available";
      empty.style.display = "block";
      body.style.display = "none";
      return;
    }
    empty.style.display = "none";
    body.style.display = "block";

    const boxes = [
      { label: "Total Students", value: enr.total_students },
      { label: "Active Classes", value: enr.total_classes },
      { label: "New Admissions", value: enr.new_admissions },
    ];
    (enr.gender_split || []).forEach((g) => {
      boxes.push({ label: g.gender, value: `${g.count} (${fmtNum(g.percentage, 1)}%)` });
    });
    setMetricBoxes("yr-enr-metrics", boxes);

    const tbody = document.getElementById("yr-enr-tbody");
    tbody.innerHTML = (enr.by_class || [])
      .map((c) => `
        <tr>
          <td><strong>${esc(c.class_name)}</strong></td>
          <td>${c.section_count}</td>
          <td>${c.male_count}</td>
          <td>${c.female_count}</td>
          <td>${c.other_count}</td>
          <td>${c.new_admissions}</td>
          <td><strong>${c.total_students}</strong></td>
          <td>${fmtNum(c.share_percent)}%</td>
        </tr>`)
      .join("");
  }

  function renderAttendance(att) {
    const empty = document.getElementById("yr-att-empty");
    const body = document.getElementById("yr-att-body");
    if (!att.has_data) {
      empty.textContent = att.note || "No data available";
      empty.style.display = "block";
      body.style.display = "none";
      return;
    }
    empty.style.display = "none";
    body.style.display = "block";

    const boxes = [
      { label: "Recorded Entries", value: att.total_records },
      { label: "School Avg Rate", value: `${fmtNum(att.school_average_rate)}%` },
      { label: "Present / Late / Absent", value: `${att.present_count} / ${att.late_count} / ${att.absent_count}` },
      { label: `Below ${att.threshold_percent || 75}%`, value: att.below_75_count },
    ];
    if (att.qr_check_in_count > 0) {
      boxes.push({ label: "QR Arrivals", value: `${att.qr_check_in_count} (${att.qr_avg_arrival_time || "-"})` });
    }
    setMetricBoxes("yr-att-metrics", boxes);

    document.getElementById("yr-att-class-tbody").innerHTML = (att.by_class || []).length
      ? att.by_class.map((c) => `<tr><td>${esc(c.class_name)}</td><td>${c.total_records}</td><td><strong>${fmtNum(c.avg_rate)}%</strong></td></tr>`).join("")
      : `<tr><td colspan="3" class="text-muted">No class breakdown available</td></tr>`;

    document.getElementById("yr-att-below-tbody").innerHTML = (att.below_75_students || []).length
      ? att.below_75_students.map((s) => `
          <tr>
            <td>${esc(s.name)}</td>
            <td>${esc(s.roll_number)}</td>
            <td>${esc(s.class_name)}</td>
            <td>${s.present_days} / ${s.total_days}</td>
            <td><span class="badge badge-danger">${fmtNum(s.rate)}%</span></td>
          </tr>`).join("")
      : `<tr><td colspan="5" class="text-muted">No students below ${att.threshold_percent || 75}% threshold</td></tr>`;
  }

  function renderAcademics(acad) {
    const empty = document.getElementById("yr-acad-empty");
    const body = document.getElementById("yr-acad-body");
    if (!acad.has_data) {
      empty.textContent = acad.note || "No data available";
      empty.style.display = "block";
      body.style.display = "none";
      return;
    }
    empty.style.display = "none";
    body.style.display = "block";

    setMetricBoxes("yr-acad-metrics", [
      { label: "Classes Evaluated", value: acad.classes_evaluated },
      { label: "Appeared / Passed / Failed", value: `${acad.total_appeared} / ${acad.total_passed} / ${acad.total_failed}` },
      { label: "Overall Pass Rate", value: `${fmtNum(acad.overall_pass_rate)}%` },
      { label: "Overall Avg GPA", value: fmtNum(acad.overall_avg_gpa) },
      { label: "Published Merit Lists", value: acad.published_merit_count },
    ]);

    document.getElementById("yr-acad-class-tbody").innerHTML = (acad.class_results || [])
      .map((c) => `
        <tr>
          <td><strong>${esc(c.class_name)}</strong></td>
          <td>${c.appeared}</td>
          <td>${c.passed}</td>
          <td>${c.failed}</td>
          <td><strong>${fmtNum(c.pass_rate)}%</strong></td>
          <td>${fmtNum(c.avg_gpa)}</td>
        </tr>`)
      .join("");

    document.getElementById("yr-acad-subject-tbody").innerHTML = (acad.subject_averages || []).length
      ? acad.subject_averages.map((s) => `
          <tr>
            <td>${esc(s.subject_name)}</td>
            <td>${s.appeared}</td>
            <td>${fmtNum(s.pass_rate)}%</td>
            <td><strong>${fmtNum(s.avg_percentage)}%</strong></td>
          </tr>`).join("")
      : `<tr><td colspan="4" class="text-muted">No subject breakdown available</td></tr>`;

    const toppers = acad.published_toppers || [];
    const topEmpty = document.getElementById("yr-acad-toppers-empty");
    const topWrap = document.getElementById("yr-acad-toppers-wrap");
    if (!toppers.length) {
      topEmpty.style.display = "block";
      topWrap.style.display = "none";
    } else {
      topEmpty.style.display = "none";
      topWrap.style.display = "block";
      document.getElementById("yr-acad-toppers-tbody").innerHTML = toppers
        .map((t) => `
          <tr>
            <td>${esc(t.class_name)}</td>
            <td>${esc(t.exam_type)}</td>
            <td><span class="badge badge-success">#${t.class_rank}${t.is_tie ? " (Tie)" : ""}</span></td>
            <td><strong>${esc(t.name)}</strong></td>
            <td>${esc(t.roll_number)}</td>
            <td>${fmtNum(t.total_marks, 1)}</td>
            <td>${fmtNum(t.percentage)}%</td>
            <td>${fmtNum(t.gpa)} (${esc(t.grade)})</td>
          </tr>`)
        .join("");
    }
  }

  function renderFees(fees) {
    const empty = document.getElementById("yr-fees-empty");
    const body = document.getElementById("yr-fees-body");
    if (!fees.has_data) {
      empty.textContent = fees.note || "No data available";
      empty.style.display = "block";
      body.style.display = "none";
      return;
    }
    empty.style.display = "none";
    body.style.display = "block";

    setMetricBoxes("yr-fees-metrics", [
      { label: "Total Invoices", value: `${fees.total_invoices} (${fees.paid_invoices} Paid)` },
      { label: "Total Billed", value: fmtNum(fees.total_billed) },
      { label: "Total Collected", value: fmtNum(fees.total_collected) },
      { label: "Total Due", value: fmtNum(fees.total_due) },
      { label: "Students With Due", value: fees.due_students_count },
    ]);

    document.getElementById("yr-fees-due-tbody").innerHTML = (fees.top_due_students || []).length
      ? fees.top_due_students.map((d) => `
          <tr>
            <td>${esc(d.name)}</td>
            <td>${esc(d.roll_number)}</td>
            <td>${esc(d.class_name)}</td>
            <td>${fmtNum(d.billed)}</td>
            <td>${fmtNum(d.paid)}</td>
            <td><span class="badge badge-warning">${fmtNum(d.due)}</span></td>
          </tr>`).join("")
      : `<tr><td colspan="6" class="text-muted">All student fee invoices are settled</td></tr>`;
  }

  function renderCommsSafety(cs) {
    const empty = document.getElementById("yr-comms-empty");
    const body = document.getElementById("yr-comms-body");
    if (!cs.has_data) {
      empty.textContent = cs.note || "No data available";
      empty.style.display = "block";
      body.style.display = "none";
      return;
    }
    empty.style.display = "none";
    body.style.display = "block";

    setMetricBoxes("yr-comms-metrics", [
      { label: "Parent Alerts", value: `${cs.total_alerts} (${cs.alerts_sent} Sent)` },
      { label: "Visitor Passes", value: cs.total_passes },
      { label: "Check-Ins / Outs", value: `${cs.checked_in_count} / ${cs.checked_out_count}` },
      { label: "Visitor Overstays", value: cs.overstay_count },
      { label: "Denied Gate Scans", value: cs.denied_scans },
    ]);

    document.getElementById("yr-comms-alerts-tbody").innerHTML = (cs.alerts_by_type || []).length
      ? cs.alerts_by_type.map((a) => `<tr><td>${esc(a.label)}</td><td><strong>${a.count}</strong></td></tr>`).join("")
      : `<tr><td colspan="2" class="text-muted">No alerts recorded in this period</td></tr>`;

    document.getElementById("yr-comms-visitors-tbody").innerHTML = cs.has_visitors
      ? `
        <tr><td>Total Passes Issued</td><td><strong>${cs.total_passes}</strong></td></tr>
        <tr><td>Checked In</td><td>${cs.checked_in_count}</td></tr>
        <tr><td>Checked Out</td><td>${cs.checked_out_count}</td></tr>
        <tr><td>Overstays Flagged</td><td><span class="badge ${cs.overstay_count > 0 ? "badge-danger" : "badge-success"}">${cs.overstay_count}</span></td></tr>
        <tr><td>Denied Gate Attempts</td><td>${cs.denied_scans}</td></tr>`
      : `<tr><td colspan="2" class="text-muted">No visitor passes recorded in this period</td></tr>`;
  }

  function renderCharts(data) {
    if (typeof Chart === "undefined") return;
    const c = chartColors();

    // 1. Enrollment Bar Chart
    destroyChart("enrollment");
    const enrItems = data.enrollment?.by_class || [];
    document.getElementById("yr-chart-enr-card").style.display = enrItems.length ? "block" : "none";
    if (enrItems.length) {
      charts.enrollment = new Chart(document.getElementById("yr-chart-enrollment").getContext("2d"), {
        type: "bar",
        data: {
          labels: enrItems.map((x) => x.class_name),
          datasets: [{ label: "Students", data: enrItems.map((x) => x.total_students), backgroundColor: c.primary, borderRadius: 6 }],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          plugins: { legend: { display: false } },
          scales: {
            x: { ticks: { color: c.text }, grid: { display: false } },
            y: { beginAtZero: true, ticks: { color: c.text, precision: 0 }, grid: { color: c.grid } },
          },
        },
      });
    }

    // 2. Attendance Trend Chart
    destroyChart("attendance");
    const attItems = data.attendance?.monthly_trend || [];
    document.getElementById("yr-chart-att-card").style.display = attItems.length ? "block" : "none";
    if (attItems.length) {
      charts.attendance = new Chart(document.getElementById("yr-chart-attendance").getContext("2d"), {
        type: "line",
        data: {
          labels: attItems.map((x) => x.label),
          datasets: [{
            label: "Attendance %",
            data: attItems.map((x) => x.rate),
            borderColor: c.success,
            backgroundColor: "rgba(22, 163, 74, 0.14)",
            fill: true,
            tension: 0.25,
          }],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          scales: {
            x: { ticks: { color: c.text }, grid: { display: false } },
            y: { beginAtZero: true, max: 100, ticks: { color: c.text }, grid: { color: c.grid } },
          },
        },
      });
    }

    // 3. Academics Class Pass Rate Chart
    destroyChart("academics");
    const acadItems = data.academics?.class_results || [];
    document.getElementById("yr-chart-acad-card").style.display = acadItems.length ? "block" : "none";
    if (acadItems.length) {
      charts.academics = new Chart(document.getElementById("yr-chart-academics").getContext("2d"), {
        type: "bar",
        data: {
          labels: acadItems.map((x) => x.class_name),
          datasets: [{ label: "Pass Rate %", data: acadItems.map((x) => x.pass_rate), backgroundColor: c.warning, borderRadius: 6 }],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          scales: {
            x: { ticks: { color: c.text }, grid: { display: false } },
            y: { beginAtZero: true, max: 100, ticks: { color: c.text }, grid: { color: c.grid } },
          },
        },
      });
    }

    // 4. Fees Billed vs Collected Chart
    destroyChart("fees");
    const feeItems = data.fees?.monthly_breakdown || [];
    document.getElementById("yr-chart-fees-card").style.display = feeItems.length ? "block" : "none";
    if (feeItems.length) {
      charts.fees = new Chart(document.getElementById("yr-chart-fees").getContext("2d"), {
        type: "bar",
        data: {
          labels: feeItems.map((x) => x.label),
          datasets: [
            { label: "Billed", data: feeItems.map((x) => x.billed), backgroundColor: c.danger, borderRadius: 5 },
            { label: "Collected", data: feeItems.map((x) => x.collected), backgroundColor: c.success, borderRadius: 5 },
          ],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          scales: {
            x: { ticks: { color: c.text }, grid: { display: false } },
            y: { beginAtZero: true, ticks: { color: c.text }, grid: { color: c.grid } },
          },
        },
      });
    }
  }

  async function loadHistory() {
    try {
      const res = await Auth.fetchWithAuth("/api/yearly-report/history?limit=15");
      if (!res.ok) return;
      const data = await res.json();
      const rows = data.history || [];
      const tbody = document.getElementById("yr-history-tbody");
      if (!rows.length) {
        tbody.innerHTML = `<tr><td colspan="5" class="text-muted">No snapshots generated yet.</td></tr>`;
        return;
      }
      tbody.innerHTML = rows
        .map((h) => `
          <tr>
            <td>#${h.id}</td>
            <td><strong>${esc(h.session)}</strong></td>
            <td>${esc(fmtTime(h.generated_at))}</td>
            <td><code>${esc(String(h.data_hash || "").slice(0, 12))}</code></td>
            <td style="display: flex; gap: 0.4rem;">
              <button type="button" class="btn btn-outline btn-sm" data-yr-view="${h.id}">View</button>
              <button type="button" class="btn btn-outline btn-sm" data-yr-pdf="${h.id}">PDF</button>
            </td>
          </tr>`)
        .join("");

      tbody.querySelectorAll("[data-yr-view]").forEach((btn) => {
        btn.addEventListener("click", () => {
          loadReport({ reportID: btn.getAttribute("data-yr-view") });
        });
      });
      tbody.querySelectorAll("[data-yr-pdf]").forEach((btn) => {
        btn.addEventListener("click", () => {
          downloadPDF(btn.getAttribute("data-yr-pdf"));
        });
      });
    } catch (_) {
      // Ignore history polling errors softly
    }
  }

  async function downloadPDF(snapshotID = null) {
    const session = document.getElementById("yr-session-select")?.value;
    let url = "";
    if (snapshotID) {
      url = `/api/yearly-report/pdf?report_id=${encodeURIComponent(snapshotID)}`;
    } else if (activeReportID) {
      url = `/api/yearly-report/pdf?report_id=${encodeURIComponent(activeReportID)}`;
    } else if (session) {
      url = `/api/yearly-report/pdf?session=${encodeURIComponent(session)}`;
    } else {
      return;
    }

    try {
      const res = await Auth.fetchWithAuth(url);
      if (!res.ok) {
        let msg = "PDF generation failed.";
        try {
          const errJson = await res.json();
          msg = errJson.error || msg;
        } catch (_) {}
        showError(msg);
        return;
      }
      const blob = await res.blob();
      const objURL = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = objURL;
      a.download = `yearly-school-report-${session || snapshotID || "report"}.pdf`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(objURL);
      toast("Downloaded Yearly School Report PDF", "success");
    } catch (e) {
      showError("Network error while downloading PDF.");
    }
  }
})();
