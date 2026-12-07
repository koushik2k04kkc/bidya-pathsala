(() => {
  "use strict";

  let currentUser = null;
  let meData = null;
  let activeRoleTab = "outgoing";

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const el = document.getElementById("peer-error-box");
    if (!el) return;
    if (!msg) {
      el.style.display = "none";
      el.textContent = "";
      return;
    }
    el.textContent = msg;
    el.style.display = "block";
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    currentUser = user;

    document.getElementById("btn-peer-refresh")?.addEventListener("click", () => {
      if (currentUser.role === "student") loadStudentWorkspace();
      else if (currentUser.role === "admin" || currentUser.role === "teacher") {
        loadStaffStats();
        loadRankPairs();
      }
    });

    if (user.role === "student") {
      initStudentWorkspace();
    } else if (user.role === "admin" || user.role === "teacher") {
      document.getElementById("peer-staff-view").style.display = "block";
      initStaffRankPairs();
      await Promise.all([loadStaffStats(), loadRankPairs()]);
    } else {
      const info = document.getElementById("peer-info-banner");
      if (info) {
        info.textContent = "Peer Tutor Matching connects same-class students with peer mentors. Faculty and admins can review aggregate tutoring metrics from their portals.";
        info.style.display = "block";
      }
    }
  });

  function initStudentWorkspace() {
    document.getElementById("peer-student-view").style.display = "block";
    document.getElementById("btn-peer-find")?.addEventListener("click", loadSuggestions);
    document.getElementById("peer-subject-select")?.addEventListener("change", loadSuggestions);

    document.getElementById("tab-peer-outgoing")?.addEventListener("click", () => {
      activeRoleTab = "outgoing";
      document.getElementById("tab-peer-outgoing").classList.add("active");
      document.getElementById("tab-peer-incoming").classList.remove("active");
      loadRequests();
    });
    document.getElementById("tab-peer-incoming")?.addEventListener("click", () => {
      activeRoleTab = "incoming";
      document.getElementById("tab-peer-incoming").classList.add("active");
      document.getElementById("tab-peer-outgoing").classList.remove("active");
      loadRequests();
    });

    const msgEl = document.getElementById("peer-req-message");
    if (msgEl) {
      msgEl.addEventListener("input", () => {
        document.getElementById("peer-msg-counter").textContent = `${msgEl.value.length} / 300`;
      });
    }
    document.getElementById("btn-peer-modal-close")?.addEventListener("click", closeRequestModal);
    document.getElementById("btn-peer-modal-cancel")?.addEventListener("click", closeRequestModal);
    document.getElementById("peer-req-modal")?.addEventListener("click", (e) => {
      if (e.target.id === "peer-req-modal") closeRequestModal();
    });
    document.getElementById("peer-req-form")?.addEventListener("submit", submitRequest);

    loadStudentWorkspace();
  }

  async function loadStudentWorkspace() {
    showError("");
    try {
      const res = await Auth.fetchWithAuth("/api/peer/me");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Unable to load peer tutor profile.");
        return;
      }
      meData = data;
      document.getElementById("peer-kpi-class").textContent = `${data.class_name || "-"} (${data.section_name || "-"})`;
      document.getElementById("peer-kpi-weak").textContent = (data.weak_subjects || []).length;
      document.getElementById("peer-kpi-eligible").textContent = (data.eligible_subjects || []).length;
      document.getElementById("peer-kpi-pending").textContent = `${data.pending_outgoing_count ?? 0} / ${data.max_pending_requests ?? 3}`;

      renderSubjectSelectors(data);
      renderOptInSection(data.eligible_subjects || []);
      await Promise.all([loadMyRankPair(), loadSuggestions(), loadRequests()]);
    } catch (err) {
      showError("Network error loading peer tutor data.");
    }
  }

  async function loadMyRankPair() {
    const body = document.getElementById("peer-my-rank-pair-body");
    const badge = document.getElementById("my-pair-badge");
    if (!body) return;
    try {
      const res = await Auth.fetchWithAuth("/api/peer/my-rank-pair");
      const data = await res.json();
      if (!res.ok) {
        body.innerHTML = `<div class="empty-state" style="color: var(--danger);">${esc(data.error || "Unable to load your assigned peer partner.")}</div>`;
        return;
      }
      if (!data.has_pair) {
        if (badge) badge.textContent = data.class_name ? `${data.class_name} · Pending` : "Not Paired Yet";
        body.innerHTML = `<div class="empty-state">No class rank pair is available for ${esc(data.class_name || "your class")} yet. Once results are recorded, your topper-to-last peer partner appears here.</div>`;
        return;
      }

      if (badge) {
        badge.textContent = `Pair #${data.pair_number} · ${data.class_name || "Class"}`;
      }

      if (data.is_unpaired) {
        body.innerHTML = `
          <div style="padding: 0.85rem 1rem; border-radius: 10px; background: var(--bg-subtle, #f8fafc); border: 1px solid var(--border-color, #e2e8f0);">
            <div style="display:flex;flex-wrap:wrap;gap:0.5rem;align-items:center;margin-bottom:0.4rem;">
              <span class="badge badge-warning">${esc(data.my_role || "Self-Study (Middle Rank)")}</span>
              <span>Rank #${data.my_rank} of ${data.total_students} &bull; Roll ${esc(data.my_roll || "-")} &bull; Avg ${Number(data.my_avg_percent || 0).toFixed(1)}%</span>
            </div>
            <p style="margin:0;font-size:0.88rem;color:var(--text-secondary);">
              Your class has an odd number of students, so your middle rank is assigned to independent study this cycle. You can still browse same-class tutors below.
            </p>
          </div>
        `;
        return;
      }

      const isMentor = data.my_role === "Topper Mentor";
      const myRoleCls = isMentor ? "badge-success" : "badge-info";
      const partnerRoleCls = isMentor ? "badge-info" : "badge-success";
      const summaryNote = isMentor
        ? `You are assigned as the Topper Mentor to support ${esc(data.partner_name)} in ${esc(data.class_name)}.`
        : `${esc(data.partner_name)} is your assigned Topper Peer Tutor in ${esc(data.class_name)}.`;

      body.innerHTML = `
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:1rem;">
          <div style="padding:0.9rem 1rem;border-radius:10px;background:var(--bg-subtle,#f8fafc);border:1px solid var(--border-color,#e2e8f0);">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:0.5rem;margin-bottom:0.35rem;">
              <span style="font-size:0.78rem;text-transform:uppercase;letter-spacing:0.04em;color:var(--text-muted);">Your Position</span>
              <span class="badge ${myRoleCls}">${esc(data.my_role)}</span>
            </div>
            <div style="font-size:1.05rem;font-weight:700;">Rank #${data.my_rank} of ${data.total_students}</div>
            <div style="font-size:0.85rem;color:var(--text-secondary);margin-top:0.2rem;">
              Roll ${esc(data.my_roll || "-")} &bull; Exam Avg ${Number(data.my_avg_percent || 0).toFixed(1)}%
            </div>
          </div>
          <div style="padding:0.9rem 1rem;border-radius:10px;background:var(--primary-light,#eff6ff);border:1px solid #bfdbfe;">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:0.5rem;margin-bottom:0.35rem;">
              <span style="font-size:0.78rem;text-transform:uppercase;letter-spacing:0.04em;color:#1e40af;">Your Assigned Partner</span>
              <span class="badge ${partnerRoleCls}">${esc(data.partner_role)}</span>
            </div>
            <div style="font-size:1.05rem;font-weight:700;color:#0f172a;">${esc(data.partner_name)}</div>
            <div style="font-size:0.85rem;color:#1e3a8a;margin-top:0.2rem;">
              Rank #${data.partner_rank} &bull; Roll ${esc(data.partner_roll || "-")} &bull; Avg ${Number(data.partner_avg || 0).toFixed(1)}%
            </div>
          </div>
        </div>
        <p style="margin:0.7rem 0 0;font-size:0.86rem;color:var(--text-secondary);">${summaryNote}</p>
      `;
    } catch (err) {
      body.innerHTML = `<div class="empty-state" style="color:var(--danger);">Network error loading your assigned peer partner.</div>`;
    }
  }

  function renderSubjectSelectors(data) {
    const sel = document.getElementById("peer-subject-select");
    const chips = document.getElementById("peer-weak-chips");
    const allSubs = Array.isArray(data.all_class_subjects) ? data.all_class_subjects : [];
    const weakSubs = Array.isArray(data.weak_subjects) ? data.weak_subjects : [];

    if (sel) {
      const prev = sel.value;
      sel.innerHTML = `<option value="">Select Subject</option>` +
        allSubs.map((s) => `<option value="${s.subject_id}">${esc(s.subject_name)}${s.is_weak ? " (Recommended Focus)" : ""}</option>`).join("");
      if (prev && allSubs.some((s) => String(s.subject_id) === String(prev))) {
        sel.value = prev;
      } else if (weakSubs.length > 0) {
        sel.value = String(weakSubs[0].subject_id);
      } else if (allSubs.length > 0) {
        sel.value = String(allSubs[0].subject_id);
      }
    }

    if (chips) {
      if (weakSubs.length === 0) {
        chips.innerHTML = `<span style="font-size:0.8rem;color:var(--text-muted);">No weak subjects detected (&lt;50%). You can still choose any subject above for extra revision!</span>`;
      } else {
        chips.innerHTML = `<span style="font-size:0.8rem;color:var(--text-muted);align-self:center;">Quick focus:</span>` +
          weakSubs.map((w) => `<button type="button" class="peer-chip-btn" data-sub-chip="${w.subject_id}">📘 ${esc(w.subject_name)}</button>`).join("");
        chips.querySelectorAll("[data-sub-chip]").forEach((btn) => {
          btn.addEventListener("click", () => {
            if (sel) sel.value = btn.getAttribute("data-sub-chip");
            loadSuggestions();
          });
        });
      }
    }
  }

  async function loadSuggestions() {
    const subID = document.getElementById("peer-subject-select")?.value;
    const grid = document.getElementById("peer-suggestions-grid");
    if (!grid) return;
    if (!subID) {
      grid.innerHTML = `<div class="empty-state" style="grid-column: 1 / -1;">Select a subject to discover available peer tutors.</div>`;
      return;
    }

    grid.innerHTML = `<div class="empty-state" style="grid-column: 1 / -1;">Finding verified peer tutors in your class...</div>`;
    try {
      const res = await Auth.fetchWithAuth(`/api/peer/suggestions?subject_id=${encodeURIComponent(subID)}`);
      const data = await res.json();
      if (!res.ok) {
        grid.innerHTML = `<div class="empty-state" style="grid-column: 1 / -1; color: var(--danger);">${esc(data.error || "Failed to load tutors")}</div>`;
        return;
      }
      const list = Array.isArray(data.tutors) ? data.tutors : [];
      if (list.length === 0) {
        grid.innerHTML = `<div class="empty-state" style="grid-column: 1 / -1;">No opt-in peer tutors available for this subject right now.</div>`;
        return;
      }
      grid.innerHTML = list.map((t) => `
        <div class="peer-tutor-card">
          <div>
            <div style="display:flex;justify-content:space-between;align-items:center;gap:0.4rem;margin-bottom:0.35rem;">
              <span class="badge badge-success">${esc(t.strength_tier)}</span>
              <span class="badge badge-muted">${t.active_sessions} active</span>
            </div>
            <div class="peer-tutor-name">${esc(t.name)}</div>
            <div class="peer-tutor-meta">${esc(t.section_name || "Same Class")} &bull; ${esc(t.subject_name)}</div>
            ${t.available_days ? `<div style="font-size:0.78rem;margin-top:0.45rem;">📅 ${esc(t.available_days)}</div>` : ""}
            ${t.note ? `<p style="font-size:0.8rem;color:var(--text-secondary);margin-top:0.35rem;">"${esc(t.note)}"</p>` : ""}
          </div>
          <div>
            <button type="button" class="btn-primary" style="width:100%;" data-request-tutor="${t.tutor_student_id}" data-tutor-name="${esc(t.name)}" data-sub-id="${t.subject_id}" data-sub-name="${esc(t.subject_name)}">
              🤝 Request Session
            </button>
          </div>
        </div>
      `).join("");

      grid.querySelectorAll("[data-request-tutor]").forEach((btn) => {
        btn.addEventListener("click", () => {
          openRequestModal(
            btn.getAttribute("data-request-tutor"),
            btn.getAttribute("data-tutor-name"),
            btn.getAttribute("data-sub-id"),
            btn.getAttribute("data-sub-name")
          );
        });
      });
    } catch (err) {
      grid.innerHTML = `<div class="empty-state" style="grid-column: 1 / -1; color: var(--danger);">Error loading peer tutors.</div>`;
    }
  }

  function openRequestModal(tutorID, tutorName, subID, subName) {
    document.getElementById("peer-req-tutor-id").value = tutorID;
    document.getElementById("peer-req-subject-id").value = subID;
    document.getElementById("peer-req-summary").textContent = `Requesting peer study support from ${tutorName} for ${subName}. Your name remains hidden until ${tutorName} accepts.`;
    document.getElementById("peer-req-message").value = "";
    document.getElementById("peer-msg-counter").textContent = "0 / 300";
    document.getElementById("peer-req-modal").classList.add("open");
  }

  function closeRequestModal() {
    document.getElementById("peer-req-modal").classList.remove("open");
  }

  async function submitRequest(e) {
    e.preventDefault();
    const tutorStudentID = Number(document.getElementById("peer-req-tutor-id").value);
    const subjectID = Number(document.getElementById("peer-req-subject-id").value);
    const message = document.getElementById("peer-req-message").value.trim();

    try {
      const res = await Auth.fetchWithAuth("/api/peer/requests", {
        method: "POST",
        body: JSON.stringify({ tutor_student_id: tutorStudentID, subject_id: subjectID, message }),
      });
      const data = await res.json();
      if (!res.ok) {
        UI.showToast(data.error || "Unable to send request", "error");
        return;
      }
      closeRequestModal();
      UI.showToast("Peer tutor request sent!", "success");
      await loadStudentWorkspace();
    } catch (err) {
      UI.showToast("Network error sending request", "error");
    }
  }

  async function loadRequests() {
    const tbody = document.getElementById("peer-requests-tbody");
    if (!tbody) return;
    tbody.innerHTML = `<tr><td colspan="6" class="empty-state">Loading ${activeRoleTab} requests...</td></tr>`;

    try {
      const res = await Auth.fetchWithAuth(`/api/peer/requests?role=${encodeURIComponent(activeRoleTab)}`);
      const data = await res.json();
      if (!res.ok) {
        tbody.innerHTML = `<tr><td colspan="6" class="empty-state" style="color:var(--danger);">${esc(data.error || "Failed to load")}</td></tr>`;
        return;
      }
      const list = Array.isArray(data.requests) ? data.requests : [];
      if (list.length === 0) {
        tbody.innerHTML = `<tr><td colspan="6" class="empty-state">No ${activeRoleTab} tutoring requests yet.</td></tr>`;
        return;
      }

      tbody.innerHTML = list.map((r) => {
        const badgeCls = r.status === "accepted" ? "badge-success"
          : r.status === "completed" ? "badge-info"
          : r.status === "pending" ? "badge-amber"
          : "badge-muted";

        let actions = "";
        if (r.role === "incoming" && r.status === "pending") {
          actions = `
            <button type="button" class="btn btn-primary btn-sm" data-act="accept" data-req="${r.id}">Accept</button>
            <button type="button" class="btn btn-danger-outline btn-sm" data-act="decline" data-req="${r.id}">Decline</button>
          `;
        } else if (r.role === "outgoing" && r.status === "pending") {
          actions = `<button type="button" class="btn btn-outline btn-sm" data-act="cancel" data-req="${r.id}">Cancel</button>`;
        } else if (r.status === "accepted") {
          actions = `<button type="button" class="btn btn-outline btn-sm" data-act="complete" data-req="${r.id}">Mark Completed</button>`;
        } else {
          actions = `<span style="color:var(--text-muted);font-size:0.78rem;">Closed</span>`;
        }

        const personLabel = r.identity_visible
          ? `<strong>${esc(r.counterpart_name)}</strong>${r.counterpart_section ? `<br><small style="color:var(--text-muted);">${esc(r.counterpart_section)}</small>` : ""}`
          : `<span class="badge badge-muted">🔒 ${esc(r.counterpart_name)}</span>`;

        return `
          <tr>
            <td><span class="badge badge-muted">${esc(r.role)}</span></td>
            <td>${personLabel}</td>
            <td>${esc(r.subject_name)}</td>
            <td style="max-width:260px;">${esc(r.message || "-")}</td>
            <td><span class="badge ${badgeCls}">${esc(r.status)}</span></td>
            <td style="text-align:right;white-space:nowrap;">${actions}</td>
          </tr>
        `;
      }).join("");

      tbody.querySelectorAll("[data-act]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const id = btn.getAttribute("data-req");
          const act = btn.getAttribute("data-act");
          const res = await Auth.fetchWithAuth(`/api/peer/requests/${id}/${act}`, { method: "POST" });
          const d = await res.json();
          if (!res.ok) {
            UI.showToast(d.error || "Action failed", "error");
            return;
          }
          UI.showToast(`Request ${act}ed`, "success");
          await loadStudentWorkspace();
        });
      });
    } catch (err) {
      tbody.innerHTML = `<tr><td colspan="6" class="empty-state" style="color:var(--danger);">Error loading requests.</td></tr>`;
    }
  }

  function renderOptInSection(eligible) {
    const wrap = document.getElementById("peer-optin-list");
    if (!wrap) return;
    if (eligible.length === 0) {
      wrap.innerHTML = `<div class="empty-state">You are not yet eligible to register as a peer tutor (requires &ge; 80% average across at least 2 exam results in a subject). Keep going!</div>`;
      return;
    }

    wrap.innerHTML = eligible.map((sub) => `
      <div class="peer-optin-row" data-optin-sub="${sub.subject_id}">
        <div>
          <strong>${esc(sub.subject_name)}</strong> <span class="badge badge-muted">${esc(sub.subject_code)}</span>
          <div style="font-size:0.78rem;color:var(--text-muted);">${sub.opted_in ? "Currently Opted-In ✅" : "Not Opted-In"}</div>
        </div>
        <input type="text" class="form-input peer-optin-days" placeholder="Available days (e.g. Sun, Tue)" value="${esc(sub.available_days || "")}">
        <input type="text" class="form-input peer-optin-note" maxlength="300" placeholder="Short tutoring note..." value="${esc(sub.note || "")}">
        <div style="display:flex;gap:0.45rem;">
          <button type="button" class="btn btn-sm ${sub.opted_in ? "btn-danger-outline" : "btn-primary"} peer-btn-toggle" data-next="${!sub.opted_in}">
            ${sub.opted_in ? "Opt Out" : "Opt In"}
          </button>
          <button type="button" class="btn btn-outline btn-sm peer-btn-save" data-keep="${sub.opted_in}">Save</button>
        </div>
      </div>
    `).join("");

    wrap.querySelectorAll(".peer-optin-row").forEach((row) => {
      const subID = Number(row.getAttribute("data-optin-sub"));
      const saveRow = async (optedIn) => {
        const available_days = row.querySelector(".peer-optin-days").value.trim();
        const note = row.querySelector(".peer-optin-note").value.trim();
        const res = await Auth.fetchWithAuth("/api/peer/profile", {
          method: "PUT",
          body: JSON.stringify({ subject_id: subID, opted_in: optedIn, available_days, note }),
        });
        const d = await res.json();
        if (!res.ok) {
          UI.showToast(d.error || "Failed updating tutor preference", "error");
          return;
        }
        UI.showToast(optedIn ? "Opted in as Peer Tutor!" : "Opted out of Peer Tutoring", "success");
        await loadStudentWorkspace();
      };
      row.querySelector(".peer-btn-toggle")?.addEventListener("click", (e) => {
        saveRow(e.currentTarget.getAttribute("data-next") === "true");
      });
      row.querySelector(".peer-btn-save")?.addEventListener("click", (e) => {
        saveRow(e.currentTarget.getAttribute("data-keep") === "true");
      });
    });
  }

  async function loadStaffStats() {
    showError("");
    try {
      const res = await Auth.fetchWithAuth("/api/peer/stats");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Unable to load peer tutoring stats.");
        return;
      }
      document.getElementById("staff-peer-profiles").textContent = data.total_opted_in_profiles ?? 0;
      document.getElementById("staff-peer-tutors").textContent = data.active_tutor_students ?? 0;
      document.getElementById("staff-peer-pending").textContent = data.pending_requests ?? 0;
      document.getElementById("staff-peer-completed").textContent = `${data.accepted_requests ?? 0} / ${data.completed_requests ?? 0}`;

      const tbody = document.getElementById("staff-peer-tbody");
      const rows = Array.isArray(data.by_subject) ? data.by_subject : [];
      if (!tbody) return;
      if (rows.length === 0) {
        tbody.innerHTML = `<tr><td colspan="6" class="empty-state">No peer tutoring activity recorded yet.</td></tr>`;
        return;
      }
      tbody.innerHTML = rows.map((r) => `
        <tr>
          <td><strong>${esc(r.subject_name)}</strong></td>
          <td>${esc(r.class_name || "-")}</td>
          <td><span class="badge badge-info">${r.opted_in_tutors}</span></td>
          <td>${r.pending_requests}</td>
          <td>${r.accepted_sessions}</td>
          <td>${r.completed_sessions}</td>
        </tr>
      `).join("");
    } catch (err) {
      showError("Network error loading peer tutor statistics.");
    }
  }

  function initStaffRankPairs() {
    const filterEl = document.getElementById("rank-pair-class-filter");
    const activateBtn = document.getElementById("activate-toppers-btn");
    const refreshBtn = document.getElementById("load-rank-pairs-btn");
    const pdfBtn = document.getElementById("download-rank-pairs-pdf-btn");
    filterEl?.addEventListener("change", loadRankPairs);
    activateBtn?.addEventListener("click", activateClassToppers);
    refreshBtn?.addEventListener("click", loadRankPairs);
    pdfBtn?.addEventListener("click", downloadRankPairsPDF);
  }

  async function activateClassToppers() {
    const filterEl = document.getElementById("rank-pair-class-filter");
    const btn = document.getElementById("activate-toppers-btn");
    const selectedClassID = filterEl?.value || "";
    const qs = selectedClassID ? `?class_id=${encodeURIComponent(selectedClassID)}` : "";
    if (btn) btn.disabled = true;
    try {
      const res = await Auth.fetchWithAuth(`/api/peer/activate-toppers${qs}`, { method: "POST" });
      const data = await res.json();
      if (!res.ok) {
        UI.showToast(data.error || "Failed to activate topper tutors", "error");
        return;
      }
      const cnt = Number(data.activated_profiles || 0);
      UI.showToast(
        cnt > 0
          ? `Activated ${cnt} eligible topper tutor profile(s)!`
          : "All eligible toppers are already enrolled.",
        "success"
      );
      await Promise.all([loadStaffStats(), loadRankPairs()]);
    } catch (err) {
      UI.showToast("Network error activating topper tutors", "error");
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function loadRankPairs() {
    const container = document.getElementById("rank-pairs-container");
    const filterEl = document.getElementById("rank-pair-class-filter");
    if (!container) return;

    const selectedClassID = filterEl?.value || "";
    const qs = selectedClassID ? `?class_id=${encodeURIComponent(selectedClassID)}` : "";
    try {
      const res = await Auth.fetchWithAuth(`/api/peer/rank-pairs${qs}`);
      const data = await res.json();
      if (!res.ok) {
        container.innerHTML = `<p class="empty-state">${esc(data.error || "Unable to load rank pairs.")}</p>`;
        return;
      }

      const groups = Array.isArray(data.groups) ? data.groups : [];
      if (filterEl && !selectedClassID && groups.length > 0) {
        const opts = ['<option value="">All Classes</option>'];
        groups.forEach((g) => {
          opts.push(`<option value="${esc(String(g.class_id))}">${esc(g.class_name)} (${g.total_students} students)</option>`);
        });
        filterEl.innerHTML = opts.join("");
      }

      if (groups.length === 0) {
        container.innerHTML = `<p class="empty-state">No classes or students found for rank pairing.</p>`;
        return;
      }

      container.innerHTML = groups.map((g) => {
        const pairs = Array.isArray(g.pairs) ? g.pairs : [];
        const rowsHtml = pairs.length === 0
          ? `<tr><td colspan="4" class="empty-state">No students in this class.</td></tr>`
          : pairs.map((p) => {
              const mentorText = `#${p.mentor_rank} ${esc(p.mentor_name)} (Roll ${esc(p.mentor_roll || "-")}) — ${Number(p.mentor_avg || 0).toFixed(1)}%`;
              const menteeText = p.is_unpaired
                ? `<span class="badge badge-warning">Middle Rank / Self-Study (Odd Count)</span>`
                : `#${p.mentee_rank} ${esc(p.mentee_name)} (Roll ${esc(p.mentee_roll || "-")}) — ${Number(p.mentee_avg || 0).toFixed(1)}%`;
              const gapText = p.is_unpaired
                ? "-"
                : `${Math.max(0, Number(p.mentor_avg || 0) - Number(p.mentee_avg || 0)).toFixed(1)}%`;
              return `
                <tr>
                  <td><strong>Pair #${p.pair_number}</strong></td>
                  <td>${mentorText}</td>
                  <td>${menteeText}</td>
                  <td>${gapText}</td>
                </tr>
              `;
            }).join("");

        return `
          <div style="margin-bottom: 1.25rem;">
            <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 0.5rem;">
              <h3 style="margin: 0; font-size: 1rem;">${esc(g.class_name)}</h3>
              <span class="badge badge-info">${g.total_students} students · ${pairs.length} pairs</span>
            </div>
            <div class="bp-table-wrap">
              <table class="bp-table">
                <thead>
                  <tr>
                    <th>Pair</th>
                    <th>Topper / Mentor (Rank, Roll, Avg)</th>
                    <th>Paired Student / Mentee (Rank, Roll, Avg)</th>
                    <th>Avg Gap</th>
                  </tr>
                </thead>
                <tbody>${rowsHtml}</tbody>
              </table>
            </div>
          </div>
        `;
      }).join("");
    } catch (err) {
      container.innerHTML = `<p class="empty-state">Network error loading class-wise rank pairs.</p>`;
    }
  }

  async function downloadRankPairsPDF() {
    const filterEl = document.getElementById("rank-pair-class-filter");
    const btn = document.getElementById("download-rank-pairs-pdf-btn");
    const selectedClassID = filterEl?.value || "";
    const qs = selectedClassID ? `?class_id=${encodeURIComponent(selectedClassID)}` : "";
    if (btn) btn.disabled = true;
    try {
      const res = await Auth.fetchWithAuth(`/api/peer/rank-pairs.pdf${qs}`);
      if (!res.ok) {
        let msg = "Failed to generate PDF";
        try {
          const errData = await res.json();
          if (errData.error) msg = errData.error;
        } catch (_) {}
        UI.showToast(msg, "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = selectedClassID ? `peer-rank-pairs-class-${selectedClassID}.pdf` : "peer-rank-pairs.pdf";
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      UI.showToast("Rank Pairs PDF downloaded!", "success");
    } catch (err) {
      UI.showToast("Network error downloading PDF", "error");
    } finally {
      if (btn) btn.disabled = false;
    }
  }
})();
