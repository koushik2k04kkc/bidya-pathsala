/**
 * Faculty & Teacher Directory CRUD Controller
 */

let tcCurrentUser = null;
let tcAllTeachers = [];
let tcClasses = [];
let tcSubjects = [];
let tcSearchTimer = null;

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  tcCurrentUser = user;

  const isAdmin = user.role === "admin";
  const adminBtns = document.getElementById("teacher-admin-buttons");
  if (adminBtns && isAdmin) {
    adminBtns.style.display = "flex";
  }
  const actionsCol = document.getElementById("teacherActionsCol");
  if (actionsCol && !isAdmin) {
    actionsCol.style.display = "none";
  }

  setupTeacherListeners();
  await loadTeacherLookups();
  await loadTeachers();
});

function setupTeacherListeners() {
  const btnAdd = document.getElementById("btn-open-add-teacher");
  const btnAssign = document.getElementById("btn-open-assign");
  const searchEl = document.getElementById("teacherSearch");
  const resetBtn = document.getElementById("btnResetTeacherSearch");
  const teacherForm = document.getElementById("teacherModalForm");
  const assignForm = document.getElementById("assignSubjectForm");
  const assignClass = document.getElementById("assignClassId");

  if (btnAdd) btnAdd.addEventListener("click", openCreateTeacherModal);
  if (btnAssign) btnAssign.addEventListener("click", () => openAssignModal(0));

  if (searchEl) {
    searchEl.addEventListener("input", () => {
      clearTimeout(tcSearchTimer);
      tcSearchTimer = setTimeout(() => loadTeachers(searchEl.value), 220);
    });
  }

  if (resetBtn) {
    resetBtn.addEventListener("click", () => {
      if (searchEl) searchEl.value = "";
      loadTeachers("");
    });
  }

  if (assignClass) {
    assignClass.addEventListener("change", () => {
      populateAssignSubjectOptions(assignClass.value);
    });
  }

  if (teacherForm) teacherForm.addEventListener("submit", handleSaveTeacher);
  if (assignForm) assignForm.addEventListener("submit", handleAssignSubject);

  ["teacher-modal-backdrop", "assign-modal-backdrop"].forEach((id) => {
    const el = document.getElementById(id);
    if (el) {
      el.addEventListener("click", (e) => {
        if (e.target === el) el.classList.remove("open");
      });
    }
  });
}

async function loadTeacherLookups() {
  try {
    const res = await Auth.fetchWithAuth("/api/teachers/lookups");
    if (!res.ok) return;
    const data = await res.json();
    tcClasses = (Array.isArray(data.classes) ? data.classes : []).sort((a, b) =>
      String(a.name || "").localeCompare(String(b.name || ""), undefined, { numeric: true })
    );
    tcSubjects = Array.isArray(data.subjects) ? data.subjects : [];

    const clsSelect = document.getElementById("assignClassId");
    if (clsSelect) {
      clsSelect.innerHTML = `<option value="">Select Class</option>` +
        tcClasses.map((c) => `<option value="${c.id}">${escapeHTML(c.name)}</option>`).join("");
    }
    populateAssignSubjectOptions("");
  } catch (err) {
    console.warn("Failed to load teacher lookups:", err);
  }
}

function populateAssignSubjectOptions(classID) {
  const subSelect = document.getElementById("assignSubjectId");
  if (!subSelect) return;

  const filtered = classID
    ? tcSubjects.filter((s) => String(s.class_id) === String(classID))
    : tcSubjects;

  subSelect.innerHTML = `<option value="">Select Subject</option>` +
    filtered
      .map((s) => {
        const clsLabel = s.class && s.class.name ? ` (${s.class.name})` : "";
        return `<option value="${s.id}">${escapeHTML(s.name)} [${escapeHTML(s.code)}]${escapeHTML(clsLabel)}</option>`;
      })
      .join("");
}

async function loadTeachers(search = "") {
  const tbody = document.getElementById("teachersTableBody");
  if (tbody) {
    tbody.innerHTML = `<tr><td colspan="6" class="empty-state">Loading teacher directory...</td></tr>`;
  }

  const q = (search || "").trim();
  const url = q ? `/api/teachers?search=${encodeURIComponent(q)}` : "/api/teachers";

  try {
    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) throw new Error("Failed to fetch teachers");
    const data = await res.json();
    const list = Array.isArray(data.teachers) ? data.teachers : [];

    if (!q) {
      tcAllTeachers = list;
      const activeCount = list.filter((t) => !t.user || t.user.is_active !== false).length;
      const assignmentCount = list.reduce(
        (acc, t) => acc + (Array.isArray(t.teacher_subjects) ? t.teacher_subjects.length : 0),
        0
      );
      document.getElementById("stat-total-teachers").textContent = list.length;
      document.getElementById("stat-active-teachers").textContent = activeCount;
      document.getElementById("stat-total-assignments").textContent = assignmentCount;

      const assignTeacherSel = document.getElementById("assignTeacherId");
      if (assignTeacherSel) {
        assignTeacherSel.innerHTML = `<option value="">Select Teacher</option>` +
          list.map((t) => `<option value="${t.id}">${escapeHTML(t.user ? t.user.name : `Teacher #${t.id}`)}</option>`).join("");
      }
    }

    renderTeachersTable(list);
  } catch (err) {
    console.error("Failed to fetch teachers:", err);
    if (tbody) {
      tbody.innerHTML = `<tr><td colspan="6" class="empty-state" style="color: var(--danger);">Unable to load teachers.</td></tr>`;
    }
  }
}

function renderTeachersTable(teachers) {
  const tbody = document.getElementById("teachersTableBody");
  if (!tbody) return;
  const isAdmin = tcCurrentUser && tcCurrentUser.role === "admin";

  if (teachers.length === 0) {
    tbody.innerHTML = `
      <tr>
        <td colspan="6" class="empty-state">
          <div style="font-size: 1.8rem; margin-bottom: 0.4rem;">👨‍🏫</div>
          <div>No teachers found matching your search.</div>
        </td>
      </tr>`;
    return;
  }

  tbody.innerHTML = teachers.map((tc) => {
    const name = tc.user ? tc.user.name : "Teacher";
    const email = tc.user ? tc.user.email : "-";
    const initial = (name || "T").trim().charAt(0).toUpperCase();
    const isActive = !tc.user || tc.user.is_active !== false;
    const joinStr = tc.join_date ? String(tc.join_date).slice(0, 10) : "-";

    const subjects = Array.isArray(tc.teacher_subjects) ? tc.teacher_subjects : [];
    const subjectPills = subjects.length > 0
      ? subjects
          .map((ts) => {
            const subName = ts.subject ? ts.subject.name : `Subject #${ts.subject_id}`;
            const clsName = ts.class ? ts.class.name : `Class #${ts.class_id}`;
            return `<span class="badge badge-info" style="margin: 0.1rem 0.2rem 0.1rem 0;">${escapeHTML(clsName)}: ${escapeHTML(subName)}</span>`;
          })
          .join("")
      : `<span style="color:var(--text-muted);font-size:0.8rem;">No subjects assigned</span>`;

    const statusBadge = isActive
      ? `<span class="badge badge-success">Active</span>`
      : `<span class="badge badge-danger">Inactive</span>`;

    const actionsCell = isAdmin
      ? `
        <td style="text-align:right;">
          <div style="display:inline-flex;gap:0.4rem;flex-wrap:wrap;justify-content:flex-end;">
            <button type="button" class="btn btn-sm btn-outline" onclick="openAssignModal(${tc.id})">📚 Assign</button>
            <button type="button" class="btn btn-sm btn-outline" onclick="openEditTeacherModal(${tc.id})">✏️ Edit</button>
            <button type="button" class="btn btn-sm btn-danger-outline" onclick="deleteTeacher(${tc.id}, '${escapeAttr(name)}')">🗑️</button>
          </div>
        </td>`
      : "";

    return `
      <tr>
        <td>
          <div style="display:flex;align-items:center;gap:0.75rem;">
            <span class="bp-avatar-dot" style="width:34px;height:34px;font-size:0.85rem;">${escapeHTML(initial)}</span>
            <div>
              <div style="font-weight:700;color:var(--text-main);">${escapeHTML(name)}</div>
              <div style="font-size:0.78rem;color:var(--text-muted);">${escapeHTML(email)} &bull; Joined ${escapeHTML(joinStr)}</div>
            </div>
          </div>
        </td>
        <td>${escapeHTML(tc.phone || "-")}</td>
        <td>${escapeHTML(tc.qualification || "-")}</td>
        <td><div style="max-width:260px;display:flex;flex-wrap:wrap;">${subjectPills}</div></td>
        <td>${statusBadge}</td>
        ${actionsCell}
      </tr>
    `;
  }).join("");
}

function openCreateTeacherModal() {
  document.getElementById("editTeacherId").value = "";
  document.getElementById("teacher-modal-title").textContent = "Add New Teacher";
  document.getElementById("btnSubmitTeacher").textContent = "Add Teacher";
  document.getElementById("teacherModalForm").reset();
  document.getElementById("teacherFormError").style.display = "none";

  document.getElementById("tcEmailGroup").style.display = "block";
  document.getElementById("tcPasswordGroup").style.display = "block";
  document.getElementById("tcEmail").required = true;
  document.getElementById("tcPassword").required = true;
  document.getElementById("tcStatusGroup").style.display = "none";

  document.getElementById("teacher-modal-backdrop").classList.add("open");
}

async function openEditTeacherModal(id) {
  try {
    const res = await Auth.fetchWithAuth(`/api/teachers/${id}`);
    if (!res.ok) {
      UI.showToast("Failed to load teacher details", "error");
      return;
    }
    const data = await res.json();
    const tc = data.teacher;
    if (!tc) return;

    document.getElementById("editTeacherId").value = tc.id;
    document.getElementById("teacher-modal-title").textContent = `Edit Teacher — ${tc.user ? tc.user.name : ""}`;
    document.getElementById("btnSubmitTeacher").textContent = "Save Changes";
    document.getElementById("teacherFormError").style.display = "none";

    document.getElementById("tcEmailGroup").style.display = "none";
    document.getElementById("tcPasswordGroup").style.display = "none";
    document.getElementById("tcEmail").required = false;
    document.getElementById("tcPassword").required = false;
    document.getElementById("tcStatusGroup").style.display = "block";

    document.getElementById("tcName").value = tc.user ? tc.user.name : "";
    document.getElementById("tcPhone").value = tc.phone || "";
    document.getElementById("tcQualification").value = tc.qualification || "";
    document.getElementById("tcJoinDate").value = tc.join_date ? String(tc.join_date).slice(0, 10) : "";
    document.getElementById("tcIsActive").value = (!tc.user || tc.user.is_active !== false) ? "true" : "false";

    document.getElementById("teacher-modal-backdrop").classList.add("open");
  } catch (err) {
    UI.showToast("Unable to open teacher editor", "error");
  }
}

function closeTeacherModal() {
  document.getElementById("teacher-modal-backdrop").classList.remove("open");
}

async function handleSaveTeacher(e) {
  e.preventDefault();
  const editID = document.getElementById("editTeacherId").value;
  const errBox = document.getElementById("teacherFormError");
  const btn = document.getElementById("btnSubmitTeacher");
  errBox.style.display = "none";

  const joinVal = document.getElementById("tcJoinDate").value;
  const joinISO = joinVal ? `${joinVal}T00:00:00Z` : null;

  btn.disabled = true;
  btn.textContent = editID ? "Saving..." : "Adding...";

  try {
    let url = "/api/teachers";
    let method = "POST";
    let payload;

    if (!editID) {
      payload = {
        name: document.getElementById("tcName").value.trim(),
        email: document.getElementById("tcEmail").value.trim(),
        password: document.getElementById("tcPassword").value,
        phone: document.getElementById("tcPhone").value.trim(),
        qualification: document.getElementById("tcQualification").value.trim(),
      };
      if (joinISO) payload.join_date = joinISO;
    } else {
      url = `/api/teachers/${editID}`;
      method = "PUT";
      payload = {
        name: document.getElementById("tcName").value.trim(),
        phone: document.getElementById("tcPhone").value.trim(),
        qualification: document.getElementById("tcQualification").value.trim(),
        is_active: document.getElementById("tcIsActive").value === "true",
      };
      if (joinISO) payload.join_date = joinISO;
    }

    const res = await Auth.fetchWithAuth(url, {
      method,
      body: JSON.stringify(payload),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      errBox.textContent = data.error || "Failed to save teacher.";
      errBox.style.display = "block";
      return;
    }

    closeTeacherModal();
    UI.showToast(editID ? "Teacher updated successfully" : "Teacher added successfully", "success");
    await loadTeachers(document.getElementById("teacherSearch")?.value || "");
  } catch (err) {
    errBox.textContent = "Network error while saving teacher.";
    errBox.style.display = "block";
  } finally {
    btn.disabled = false;
    btn.textContent = editID ? "Save Changes" : "Add Teacher";
  }
}

function openAssignModal(teacherID) {
  document.getElementById("assignFormError").style.display = "none";
  document.getElementById("assignSubjectForm").reset();
  if (teacherID) {
    document.getElementById("assignTeacherId").value = String(teacherID);
  }
  populateAssignSubjectOptions("");
  document.getElementById("assign-modal-backdrop").classList.add("open");
}

function closeAssignModal() {
  document.getElementById("assign-modal-backdrop").classList.remove("open");
}

async function handleAssignSubject(e) {
  e.preventDefault();
  const errBox = document.getElementById("assignFormError");
  const btn = document.getElementById("btnSubmitAssign");
  errBox.style.display = "none";

  const teacherID = parseInt(document.getElementById("assignTeacherId").value, 10);
  const classID = parseInt(document.getElementById("assignClassId").value, 10);
  const subjectID = parseInt(document.getElementById("assignSubjectId").value, 10);

  if (!teacherID || !classID || !subjectID) {
    errBox.textContent = "Please select teacher, class, and subject.";
    errBox.style.display = "block";
    return;
  }

  btn.disabled = true;
  btn.textContent = "Assigning...";

  try {
    const res = await Auth.fetchWithAuth("/api/teachers/assign-subject", {
      method: "POST",
      body: JSON.stringify({
        teacher_id: teacherID,
        class_id: classID,
        subject_id: subjectID,
      }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      errBox.textContent = data.error || "Failed to assign subject.";
      errBox.style.display = "block";
      return;
    }

    closeAssignModal();
    UI.showToast("Subject assigned successfully", "success");
    await loadTeachers(document.getElementById("teacherSearch")?.value || "");
  } catch (err) {
    errBox.textContent = "Network error while assigning subject.";
    errBox.style.display = "block";
  } finally {
    btn.disabled = false;
    btn.textContent = "Assign Subject";
  }
}

async function deleteTeacher(id, name) {
  if (!window.confirm(`Deactivate teacher "${name}"?`)) return;
  try {
    const res = await Auth.fetchWithAuth(`/api/teachers/${id}`, { method: "DELETE" });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      UI.showToast(err.error || "Failed to deactivate teacher", "error");
      return;
    }
    UI.showToast("Teacher deactivated successfully", "success");
    await loadTeachers(document.getElementById("teacherSearch")?.value || "");
  } catch (err) {
    UI.showToast("Network error while deactivating teacher", "error");
  }
}

function escapeHTML(str) {
  if (str === null || str === undefined) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#039;");
}

function escapeAttr(str) {
  return escapeHTML(str).replace(/\\/g, "\\\\");
}