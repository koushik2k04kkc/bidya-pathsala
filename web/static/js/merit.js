(() => {
  "use strict";

  let currentUser = null;
  let allClasses = [];
  let currentMeritData = null;
  let currentPage = 1;
  const pageSize = 25;

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const box = document.getElementById("merit-error-box");
    if (!box) return;
    if (!msg) {
      box.style.display = "none";
      box.textContent = "";
      return;
    }
    box.textContent = msg;
    box.style.display = "block";
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    currentUser = user;

    if (user.role === "gate_staff") {
      showError("Access Denied: Merit lists are available to administrators, teachers, and students.");
      return;
    }

    if (user.role === "student") {
      initStudentView();
    } else {
      initStaffView();
    }
  });

  async function initStudentView() {
    const view = document.getElementById("merit-student-view");
    if (view) view.style.display = "block";

    try {
      const res = await Auth.fetchWithAuth("/api/merit/lookups");
      if (res.ok) {
        const data = await res.json();
        const sessSelect = document.getElementById("student-merit-session");
        const sessions = Array.isArray(data.sessions) && data.sessions.length ? data.sessions : ["2026"];
        if (sessSelect) {
          sessSelect.innerHTML = sessions.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join("");
        }
      }
    } catch (e) {
      console.warn("Lookups load failed", e);
    }

    const loadBtn = document.getElementById("btn-student-merit-load");
    if (loadBtn) loadBtn.addEventListener("click", loadStudentRank);
    ["student-merit-session", "student-merit-exam"].forEach((id) => {
      const el = document.getElementById(id);
      if (el) el.addEventListener("change", loadStudentRank);
    });

    await loadStudentRank();
  }

  async function loadStudentRank() {
    const loading = document.getElementById("student-merit-loading");
    const unpubBox = document.getElementById("student-merit-unpublished");
    const body = document.getElementById("student-merit-card-body");
    const session = document.getElementById("student-merit-session")?.value || "2026";
    const examType = document.getElementById("student-merit-exam")?.value || "all";

    showError("");
    if (unpubBox) unpubBox.style.display = "none";
    if (body) body.style.display = "none";
    if (loading) loading.style.display = "block";

    try {
      const params = new URLSearchParams({ session, exam_type: examType });
      const res = await Auth.fetchWithAuth(`/api/merit/mine?${params.toString()}`);
      const data = await res.json();

      if (loading) loading.style.display = "none";

      if (res.status === 404) {
        if (unpubBox) {
          unpubBox.textContent = data.error || "Merit list has not been published yet for this session and exam type.";
          unpubBox.style.display = "block";
        }
        return;
      }
      if (!res.ok) {
        showError(data.error || "Unable to load your merit rank.");
        return;
      }

      if (body) {
        let statusBadge = `<span class="badge badge-success">Ranked</span>`;
        if (data.status === "failed") {
          statusBadge = `<span class="badge badge-danger">Failed</span>`;
        } else if (data.status === "incomplete") {
          statusBadge = `<span class="badge badge-amber">Incomplete Results</span>`;
        }

        const rankText = data.class_rank > 0 ? `#${data.class_rank}` : "Not Ranked";
        const tieTag = data.is_tie ? ` <span class="badge badge-info">Tie</span>` : "";
        const extraNotes = [];
        if (Array.isArray(data.failed_subjects) && data.failed_subjects.length) {
          extraNotes.push(`<div class="alert-box alert-error" style="display:block; margin-top: 1rem;">Failed Subject(s): ${esc(data.failed_subjects.join(", "))}</div>`);
        }
        if (Array.isArray(data.missing_subjects) && data.missing_subjects.length) {
          extraNotes.push(`<div class="alert-box alert-info" style="display:block; margin-top: 1rem;">Missing Subject(s): ${esc(data.missing_subjects.join(", "))}</div>`);
        }

        body.innerHTML = `
          <div class="merit-rank-hero">
            <div>
              <div class="merit-metric-label">Your Class Merit Rank</div>
              <div class="merit-rank-number">${esc(rankText)}${tieTag}</div>
              <div style="font-size:0.84rem; color: var(--text-secondary); margin-top:0.25rem;">
                ${esc(data.student_name)} &bull; Roll ${esc(data.roll_number)} &bull; ${esc(data.class_name)} (${esc(data.section_name || "-")})
              </div>
            </div>
            <div style="text-align:right;">
              ${statusBadge}
              <div style="font-size:0.78rem; color: var(--text-muted); margin-top:0.35rem;">
                Out of ${data.total_ranked ?? 0} ranked students
              </div>
            </div>
          </div>
          <div class="merit-metrics-row">
            <div class="merit-metric-box">
              <div class="merit-metric-label">Section Rank</div>
              <div class="merit-metric-val">${data.section_rank > 0 ? "#" + data.section_rank : "-"}</div>
            </div>
            <div class="merit-metric-box">
              <div class="merit-metric-label">Total Marks</div>
              <div class="merit-metric-val">${Number(data.total_marks || 0).toFixed(2)} / ${Number(data.full_marks || 0).toFixed(0)}</div>
            </div>
            <div class="merit-metric-box">
              <div class="merit-metric-label">Percentage</div>
              <div class="merit-metric-val">${Number(data.percentage || 0).toFixed(2)}%</div>
            </div>
            <div class="merit-metric-box">
              <div class="merit-metric-label">GPA / Grade</div>
              <div class="merit-metric-val">${Number(data.gpa || 0).toFixed(2)} (${esc(data.grade || "-")})</div>
            </div>
          </div>
          ${extraNotes.join("")}
        `;
        body.style.display = "block";
      }
    } catch (err) {
      if (loading) loading.style.display = "none";
      showError("Network error while checking your rank.");
    }
  }

  async function initStaffView() {
    const view = document.getElementById("merit-staff-view");
    const actions = document.getElementById("merit-staff-actions");
    const pubBtn = document.getElementById("btn-merit-publish");
    if (view) view.style.display = "block";
    if (actions) actions.style.display = "flex";
    if (pubBtn && currentUser.role === "admin") {
      pubBtn.style.display = "inline-flex";
      pubBtn.addEventListener("click", togglePublish);
    }

    document.getElementById("btn-merit-load")?.addEventListener("click", () => {
      currentPage = 1;
      loadClassMerit();
    });
    document.getElementById("merit-class-select")?.addEventListener("change", () => {
      populateSectionSelect();
      currentPage = 1;
      loadClassMerit();
    });
    ["merit-section-select", "merit-session-select", "merit-exam-select"].forEach((id) => {
      document.getElementById(id)?.addEventListener("change", () => {
        currentPage = 1;
        loadClassMerit();
      });
    });
    document.getElementById("merit-search-input")?.addEventListener("input", () => {
      currentPage = 1;
      renderRankedTable();
    });
    document.getElementById("merit-prev-page")?.addEventListener("click", () => {
      if (currentPage > 1) {
        currentPage--;
        renderRankedTable();
      }
    });
    document.getElementById("merit-next-page")?.addEventListener("click", () => {
      currentPage++;
      renderRankedTable();
    });
    document.getElementById("btn-merit-csv")?.addEventListener("click", () => downloadExport("csv"));
    document.getElementById("btn-merit-pdf")?.addEventListener("click", () => downloadExport("pdf"));

    await loadStaffLookups();
  }

  async function loadStaffLookups() {
    try {
      const res = await Auth.fetchWithAuth("/api/merit/lookups");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Failed to load merit options.");
        return;
      }
      allClasses = Array.isArray(data.classes) ? data.classes : [];
      const classSelect = document.getElementById("merit-class-select");
      if (classSelect) {
        classSelect.innerHTML = `<option value="">Select Class</option>` +
          allClasses.map((c) => `<option value="${c.id}">${esc(c.name)}</option>`).join("");
        if (allClasses.length > 0) {
          classSelect.value = String(allClasses[0].id);
        }
      }

      const sessions = Array.isArray(data.sessions) && data.sessions.length ? data.sessions : ["2026"];
      const sessSelect = document.getElementById("merit-session-select");
      if (sessSelect) {
        sessSelect.innerHTML = sessions.map((s) => `<option value="${esc(s)}">${esc(s)}</option>`).join("");
      }

      populateSectionSelect();
      if (allClasses.length > 0) {
        await loadClassMerit();
      } else {
        document.getElementById("merit-empty").style.display = "block";
      }
    } catch (err) {
      showError("Unable to load merit lookup options.");
    }
  }

  function populateSectionSelect() {
    const classID = document.getElementById("merit-class-select")?.value;
    const secSelect = document.getElementById("merit-section-select");
    if (!secSelect) return;
    const cls = allClasses.find((c) => String(c.id) === String(classID));
    const sections = cls && Array.isArray(cls.sections) ? cls.sections : [];
    secSelect.innerHTML = `<option value="">All Sections</option>` +
      sections.map((s) => `<option value="${s.id}">${esc(s.name)}</option>`).join("");
  }

  function currentFilterParams() {
    const classID = document.getElementById("merit-class-select")?.value || "";
    const sectionID = document.getElementById("merit-section-select")?.value || "";
    const session = document.getElementById("merit-session-select")?.value || "2026";
    const examType = document.getElementById("merit-exam-select")?.value || "all";
    return { classID, sectionID, session, examType };
  }

  async function loadClassMerit() {
    const { classID, sectionID, session, examType } = currentFilterParams();
    if (!classID) {
      document.getElementById("merit-results-container").style.display = "none";
      document.getElementById("merit-empty").style.display = "block";
      return;
    }

    showError("");
    document.getElementById("merit-empty").style.display = "none";
    document.getElementById("merit-results-container").style.display = "none";
    document.getElementById("merit-loading").style.display = "block";

    const params = new URLSearchParams({ class_id: classID, session, exam_type: examType });
    if (sectionID) params.set("section_id", sectionID);

    try {
      const res = await Auth.fetchWithAuth(`/api/merit?${params.toString()}`);
      const data = await res.json();
      document.getElementById("merit-loading").style.display = "none";

      if (!res.ok) {
        showError(data.error || "Failed to generate merit list.");
        return;
      }

      currentMeritData = data;
      updateStaffDashboard(data);
    } catch (err) {
      document.getElementById("merit-loading").style.display = "none";
      showError("Network error while loading merit list.");
    }
  }

  function updateStaffDashboard(data) {
    const sum = data.summary || {};
    document.getElementById("merit-kpi-ranked").textContent = sum.ranked_count ?? 0;
    document.getElementById("merit-kpi-failed").textContent = sum.failed_count ?? 0;
    document.getElementById("merit-kpi-incomplete").textContent = sum.incomplete_count ?? 0;
    document.getElementById("merit-kpi-passrate").textContent =
      `${Number(sum.pass_rate || 0).toFixed(1)}% / ${Number(sum.highest_gpa || 0).toFixed(2)}`;

    // Publication banner & button state
    const pubBanner = document.getElementById("merit-pub-banner");
    const pubBtn = document.getElementById("btn-merit-publish");
    const isPub = Boolean(data.publication && data.publication.published);

    if (pubBanner) {
      pubBanner.style.display = "block";
      if (isPub) {
        const dt = data.publication.published_at ? new Date(data.publication.published_at).toLocaleString() : "";
        pubBanner.textContent = `Published: Students in ${data.class_name} (${data.session}) can now see their personal merit rank.${dt ? " Published at " + dt : ""}`;
      } else {
        pubBanner.textContent = `Draft Mode: Merit list for ${data.class_name} (${data.session}) is currently hidden from students until published by Admin.`;
      }
    }
    if (pubBtn && currentUser.role === "admin") {
      pubBtn.textContent = isPub ? "Unpublish Merit List" : "Publish Merit List";
      pubBtn.className = isPub ? "btn btn-danger-outline" : "btn-primary";
    }

    if (!sum.has_data) {
      document.getElementById("merit-empty").style.display = "block";
      document.getElementById("merit-results-container").style.display = "none";
      return;
    }

    document.getElementById("merit-empty").style.display = "none";
    document.getElementById("merit-results-container").style.display = "flex";

    renderToppers(data.toppers || []);
    renderRankedTable();
    renderFailedTable(data.failed_list || []);
    renderIncompleteTable(data.incomplete_list || []);
    renderSubjectHighest(data.subject_highest || []);
  }

  function renderToppers(toppers) {
    const grid = document.getElementById("merit-toppers-grid");
    if (!grid) return;
    if (toppers.length === 0) {
      grid.innerHTML = `<div class="card empty-state" style="grid-column:1/-1;">No passing ranked toppers yet.</div>`;
      return;
    }

    const medals = { 1: "🥇", 2: "🥈", 3: "🥉" };
    grid.innerHTML = toppers.slice(0, 6).map((t) => {
      const rankClass = t.class_rank <= 3 ? `merit-rank-${t.class_rank}` : "";
      const medal = medals[t.class_rank] || "🏅";
      return `
        <div class="merit-topper-card ${rankClass}">
          <div class="merit-topper-head">
            <span class="badge badge-info">Class #${t.class_rank}${t.is_tie ? " (Tie)" : ""} &bull; Sec #${t.section_rank}</span>
            <span class="merit-medal">${medal}</span>
          </div>
          <div class="merit-topper-name">${esc(t.name)}</div>
          <div class="merit-topper-meta">Roll ${esc(t.roll_number)} &bull; ${esc(t.section_name || "-")}</div>
          <div class="merit-topper-scores">
            <span><strong>GPA ${Number(t.gpa).toFixed(2)}</strong> (${esc(t.grade)})</span>
            <span>${Number(t.total_marks).toFixed(0)}/${Number(t.full_marks).toFixed(0)} (${Number(t.percentage).toFixed(1)}%)</span>
          </div>
        </div>
      `;
    }).join("");
  }

  function renderRankedTable() {
    const tbody = document.getElementById("merit-tbody");
    const badge = document.getElementById("merit-ranked-badge");
    const info = document.getElementById("merit-page-info");
    const label = document.getElementById("merit-page-label");
    const prevBtn = document.getElementById("merit-prev-page");
    const nextBtn = document.getElementById("merit-next-page");
    if (!tbody || !currentMeritData) return;

    const search = (document.getElementById("merit-search-input")?.value || "").trim().toLowerCase();
    const list = (currentMeritData.merit_list || []).filter((e) => {
      if (!search) return true;
      return String(e.name || "").toLowerCase().includes(search) ||
        String(e.roll_number || "").toLowerCase().includes(search) ||
        String(e.section_name || "").toLowerCase().includes(search);
    });

    if (badge) badge.textContent = `${list.length} Ranked`;

    const totalPages = Math.max(1, Math.ceil(list.length / pageSize));
    if (currentPage > totalPages) currentPage = totalPages;
    const start = (currentPage - 1) * pageSize;
    const pageRows = list.slice(start, start + pageSize);

    if (info) {
      info.textContent = list.length === 0 ? "Showing 0-0 of 0" : `Showing ${start + 1}-${start + pageRows.length} of ${list.length}`;
    }
    if (label) label.textContent = `Page ${currentPage} of ${totalPages}`;
    if (prevBtn) prevBtn.disabled = currentPage <= 1;
    if (nextBtn) nextBtn.disabled = currentPage >= totalPages;

    if (pageRows.length === 0) {
      tbody.innerHTML = `<tr><td colspan="9" class="empty-state">No ranked students match your filter.</td></tr>`;
      return;
    }

    tbody.innerHTML = pageRows.map((e) => `
      <tr>
        <td><strong>#${e.class_rank}</strong> ${e.is_tie ? `<span class="badge badge-info">Tie</span>` : ""}</td>
        <td>#${e.section_rank}${e.is_section_tie ? ` <span class="badge badge-muted">Tie</span>` : ""}</td>
        <td><strong>${esc(e.name)}</strong></td>
        <td>${esc(e.roll_number)}</td>
        <td>${esc(e.section_name || "-")}</td>
        <td>${Number(e.total_marks).toFixed(2)} / ${Number(e.full_marks).toFixed(0)}</td>
        <td>${Number(e.percentage).toFixed(2)}%</td>
        <td><strong>${Number(e.gpa).toFixed(2)}</strong></td>
        <td><span class="badge ${e.grade === "F" ? "badge-danger" : "badge-success"}">${esc(e.grade)}</span></td>
      </tr>
    `).join("");
  }

  function renderFailedTable(list) {
    const card = document.getElementById("merit-failed-card");
    const tbody = document.getElementById("merit-failed-tbody");
    const badge = document.getElementById("merit-failed-badge");
    if (!card || !tbody) return;
    if (list.length === 0) {
      card.style.display = "none";
      return;
    }
    card.style.display = "block";
    if (badge) badge.textContent = `${list.length} Failed`;
    tbody.innerHTML = list.map((e) => `
      <tr>
        <td><strong>${esc(e.name)}</strong></td>
        <td>${esc(e.roll_number)}</td>
        <td>${esc(e.section_name || "-")}</td>
        <td>${Number(e.total_marks).toFixed(2)} / ${Number(e.full_marks).toFixed(0)}</td>
        <td>${Number(e.percentage).toFixed(2)}%</td>
        <td><span class="badge badge-danger">${Number(e.gpa).toFixed(2)} (F)</span></td>
        <td>${esc((e.failed_subjects || []).join(", "))}</td>
      </tr>
    `).join("");
  }

  function renderIncompleteTable(list) {
    const card = document.getElementById("merit-incomplete-card");
    const tbody = document.getElementById("merit-incomplete-tbody");
    const badge = document.getElementById("merit-incomplete-badge");
    if (!card || !tbody) return;
    if (list.length === 0) {
      card.style.display = "none";
      return;
    }
    card.style.display = "block";
    if (badge) badge.textContent = `${list.length} Incomplete`;
    tbody.innerHTML = list.map((e) => `
      <tr>
        <td><strong>${esc(e.name)}</strong></td>
        <td>${esc(e.roll_number)}</td>
        <td>${esc(e.section_name || "-")}</td>
        <td>${Number(e.total_marks).toFixed(2)} / ${Number(e.full_marks).toFixed(0)}</td>
        <td><span class="badge badge-amber">Missing: ${esc((e.missing_subjects || []).join(", "))}</span></td>
      </tr>
    `).join("");
  }

  function renderSubjectHighest(items) {
    const tbody = document.getElementById("merit-subject-highest-tbody");
    if (!tbody) return;
    if (items.length === 0) {
      tbody.innerHTML = `<tr><td colspan="5" class="empty-state">No subject highest records available.</td></tr>`;
      return;
    }
    tbody.innerHTML = items.map((s) => {
      const scorersHtml = (s.scorers || []).map((sc) =>
        `<span class="badge badge-info" style="margin:0.12rem;">${esc(sc.name)} (Roll ${esc(sc.roll_number)}, ${esc(sc.section_name || "-")})</span>`
      ).join(" ");
      return `
        <tr>
          <td><strong>${esc(s.subject_name)}</strong></td>
          <td><span class="badge badge-muted">${esc(s.subject_code || "-")}</span></td>
          <td><strong>${Number(s.highest_marks).toFixed(2)}</strong> / ${Number(s.full_marks).toFixed(0)} ${s.is_tie ? `<span class="badge badge-amber">Tie</span>` : ""}</td>
          <td>${Number(s.percentage).toFixed(2)}%</td>
          <td>${scorersHtml}</td>
        </tr>
      `;
    }).join("");
  }

  async function togglePublish() {
    const { classID, session, examType } = currentFilterParams();
    if (!classID) return;
    const isPublished = Boolean(currentMeritData && currentMeritData.publication && currentMeritData.publication.published);
    const method = isPublished ? "DELETE" : "POST";

    try {
      const res = await Auth.fetchWithAuth("/api/merit/publish", {
        method,
        body: JSON.stringify({ class_id: Number(classID), session, exam_type: examType }),
      });
      const data = await res.json();
      if (!res.ok) {
        UI.showToast(data.error || "Operation failed", "error");
        return;
      }
      UI.showToast(data.message || "Updated publication state", "success");
      await loadClassMerit();
    } catch (err) {
      UI.showToast("Failed to update publication state", "error");
    }
  }

  async function downloadExport(format) {
    const { classID, sectionID, session, examType } = currentFilterParams();
    if (!classID) {
      UI.showToast("Please select a class first", "warning");
      return;
    }
    const params = new URLSearchParams({ class_id: classID, session, exam_type: examType });
    if (sectionID) params.set("section_id", sectionID);
    const endpoint = `/api/merit/export.${format}?${params.toString()}`;

    try {
      const res = await Auth.fetchWithAuth(endpoint);
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        UI.showToast(err.error || `Failed to export ${format.toUpperCase()}`, "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `merit-list-${session}-${examType}.${format}`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      UI.showToast(`Downloaded ${format.toUpperCase()} sheet`, "success");
    } catch (err) {
      UI.showToast(`Error downloading ${format.toUpperCase()}`, "error");
    }
  }
})();
