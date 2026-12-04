/**
 * Student Directory CRUD Controller
 */

let currentUser = null;
let allClasses = [];
let allStudents = [];
let searchTimer = null;

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  currentUser = user;

  if (user.role !== "admin" && user.role !== "teacher") {
    const notice = document.getElementById("access-notice");
    const ws = document.getElementById("students-workspace");
    if (notice) {
      notice.textContent = "Access Denied: Only administrators and teachers can view the Student Directory.";
      notice.style.display = "block";
    }
    if (ws) ws.style.display = "none";
    return;
  }

  if (user.role === "admin") {
    const btnOpen = document.getElementById("btn-open-enroll");
    if (btnOpen) {
      btnOpen.style.display = "inline-flex";
      btnOpen.addEventListener("click", openCreateStudentModal);
    }
  }

  setupListeners();
  await loadLookups();
  await loadStudents();
});

function setupListeners() {
  const searchEl = document.getElementById("studentSearch");
  const filterClass = document.getElementById("filterClass");
  const filterSection = document.getElementById("filterSection");
  const resetBtn = document.getElementById("btnResetFilters");
  const modalClass = document.getElementById("stClassId");
  const form = document.getElementById("studentModalForm");

  if (searchEl) {
    searchEl.addEventListener("input", () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(loadStudents, 220);
    });
  }

  if (filterClass) {
    filterClass.addEventListener("change", () => {
      populateSectionOptions(filterClass.value, filterSection, "All Sections");
      loadStudents();
    });
  }

  if (filterSection) {
    filterSection.addEventListener("change", loadStudents);
  }

  if (resetBtn) {
    resetBtn.addEventListener("click", () => {
      if (searchEl) searchEl.value = "";
      if (filterClass) filterClass.value = "";
      populateSectionOptions("", filterSection, "All Sections");
      loadStudents();
    });
  }

  if (modalClass) {
    modalClass.addEventListener("change", () => {
      populateSectionOptions(modalClass.value, document.getElementById("stSectionId"), "Select Section");
    });
  }

  if (form) {
    form.addEventListener("submit", handleSaveStudent);
  }

  // Close modals on backdrop click
  ["student-modal-backdrop", "profile-modal-backdrop"].forEach((id) => {
    const el = document.getElementById(id);
    if (el) {
      el.addEventListener("click", (e) => {
        if (e.target === el) {
          el.classList.remove("open");
        }
      });
    }
  });
}

async function loadLookups() {
  try {
    const res = await Auth.fetchWithAuth("/api/students/lookups");
    if (!res.ok) return;
    const data = await res.json();
    allClasses = (Array.isArray(data.classes) ? data.classes : []).sort((a, b) =>
      String(a.name || "").localeCompare(String(b.name || ""), undefined, { numeric: true })
    );

    const statClasses = document.getElementById("stat-total-classes");
    if (statClasses) statClasses.textContent = allClasses.length;

    const filterClass = document.getElementById("filterClass");
    const modalClass = document.getElementById("stClassId");

    if (filterClass) {
      filterClass.innerHTML = `<option value="">All Classes</option>` +
        allClasses.map((c) => `<option value="${c.id}">${escapeHTML(c.name)}</option>`).join("");
    }
    if (modalClass) {
      modalClass.innerHTML = `<option value="">Select Class</option>` +
        allClasses.map((c) => `<option value="${c.id}">${escapeHTML(c.name)}</option>`).join("");
    }
  } catch (err) {
    console.warn("Failed to load student lookups:", err);
  }
}

function populateSectionOptions(classID, selectEl, defaultLabel) {
  if (!selectEl) return;
  const cls = allClasses.find((c) => String(c.id) === String(classID));
  const sections = cls && Array.isArray(cls.sections) ? cls.sections : [];

  selectEl.innerHTML = `<option value="">${defaultLabel}</option>` +
    sections.map((sec) => `<option value="${sec.id}">${escapeHTML(sec.name)}</option>`).join("");
}

async function loadStudents() {
  const tbody = document.getElementById("studentsTableBody");
  if (tbody) {
    tbody.innerHTML = `<tr><td colspan="6" class="empty-state">Loading student records...</td></tr>`;
  }

  const search = (document.getElementById("studentSearch")?.value || "").trim();
  const classID = document.getElementById("filterClass")?.value || "";
  const sectionID = document.getElementById("filterSection")?.value || "";

  const params = new URLSearchParams();
  if (search) params.set("search", search);
  if (classID) params.set("class_id", classID);
  if (sectionID) params.set("section_id", sectionID);

  const url = params.toString() ? `/api/students?${params.toString()}` : "/api/students";

  try {
    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) throw new Error("Failed to fetch students");
    const data = await res.json();
    const list = Array.isArray(data.students) ? data.students : [];

    // Preserve baseline totals when unfiltered
    if (!search && !classID && !sectionID) {
      allStudents = list;
      const activeCount = list.filter((s) => !s.user || s.user.is_active !== false).length;
      document.getElementById("stat-total-students").textContent = list.length;
      document.getElementById("stat-active-students").textContent = activeCount;
    }

    document.getElementById("stat-filtered-count").textContent = list.length;
    renderStudentsTable(list);
  } catch (err) {
    console.error("Failed to load students:", err);
    if (tbody) {
      tbody.innerHTML = `<tr><td colspan="6" class="empty-state" style="color: var(--danger);">Unable to load students. Please try again.</td></tr>`;
    }
  }
}

function formatSectionLabel(secName) {
  if (!secName) return "-";
  return String(secName).toLowerCase().startsWith("section") ? secName : `Section ${secName}`;
}

function renderStudentsTable(students) {
  const tbody = document.getElementById("studentsTableBody");
  if (!tbody) return;

  if (students.length === 0) {
    tbody.innerHTML = `
      <tr>
        <td colspan="6" class="empty-state">
          <div style="font-size: 1.8rem; margin-bottom: 0.4rem;">🎒</div>
          <div>No students match your current search or filter.</div>
        </td>
      </tr>`;
    return;
  }

  const isAdmin = currentUser && currentUser.role === "admin";

  tbody.innerHTML = students.map((st) => {
    const name = st.user ? st.user.name : "Student";
    const email = st.user ? st.user.email : "-";
    const isActive = !st.user || st.user.is_active !== false;
    const initial = (name || "S").trim().charAt(0).toUpperCase();
    const className = st.class ? st.class.name : `Class #${st.class_id}`;
    const secLabel = formatSectionLabel(st.section ? st.section.name : `#${st.section_id}`);
    const guardianLine = st.guardian_name || "-";
    const guardianPhone = st.guardian_phone || "-";

    const statusBadge = isActive
      ? `<span class="badge badge-success">Active</span>`
      : `<span class="badge badge-danger">Inactive</span>`;

    const adminActions = isAdmin
      ? `
        <button type="button" class="btn btn-sm btn-outline" onclick="openEditStudentModal(${st.id})">✏️ Edit</button>
        <button type="button" class="btn btn-sm btn-danger-outline" onclick="deleteStudent(${st.id}, '${escapeAttr(name)}')">🗑️</button>
      `
      : "";

    return `
      <tr>
        <td>
          <div style="display:flex;align-items:center;gap:0.75rem;">
            <span class="bp-avatar-dot" style="width:34px;height:34px;font-size:0.85rem;">${escapeHTML(initial)}</span>
            <div>
              <div style="font-weight:700;color:var(--text-main);">${escapeHTML(name)}</div>
              <div style="font-size:0.78rem;color:var(--text-muted);">${escapeHTML(email)}</div>
            </div>
          </div>
        </td>
        <td style="white-space:nowrap;"><span class="badge badge-info">Roll ${escapeHTML(st.roll_number || "-")}</span></td>
        <td style="white-space:nowrap;">
          <div style="font-weight:600;">${escapeHTML(className)}</div>
          <div style="font-size:0.78rem;color:var(--text-muted);">${escapeHTML(secLabel)}</div>
        </td>
        <td>
          <div style="font-weight:500;">${escapeHTML(guardianLine)}</div>
          <div style="font-size:0.78rem;color:var(--text-muted);">${escapeHTML(guardianPhone)}</div>
        </td>
        <td>${statusBadge}</td>
        <td style="text-align:right;white-space:nowrap;">
          <div style="display:inline-flex;gap:0.35rem;flex-wrap:nowrap;justify-content:flex-end;">
            <button type="button" class="btn btn-sm btn-outline" onclick="viewStudentProfile(${st.id})">👁️ View</button>
            ${adminActions}
          </div>
        </td>
      </tr>
    `;
  }).join("");
}

function openCreateStudentModal() {
  document.getElementById("editStudentId").value = "";
  document.getElementById("student-modal-title").textContent = "Enroll New Student";
  document.getElementById("btnSubmitStudent").textContent = "Enroll Student";

  const form = document.getElementById("studentModalForm");
  if (form) form.reset();

  document.getElementById("modalFormError").style.display = "none";
  document.getElementById("emailFieldGroup").style.display = "block";
  document.getElementById("passwordFieldGroup").style.display = "block";
  document.getElementById("stEmail").required = true;
  document.getElementById("stPassword").required = true;
  document.getElementById("activeStatusGroup").style.display = "none";

  populateSectionOptions("", document.getElementById("stSectionId"), "Select Section");
  document.getElementById("student-modal-backdrop").classList.add("open");
}

async function openEditStudentModal(id) {
  try {
    const res = await Auth.fetchWithAuth(`/api/students/${id}`);
    if (!res.ok) {
      UI.showToast("Failed to load student details", "error");
      return;
    }
    const data = await res.json();
    const st = data.student;
    if (!st) return;

    document.getElementById("editStudentId").value = st.id;
    document.getElementById("student-modal-title").textContent = `Edit Student — ${st.user ? st.user.name : ""}`;
    document.getElementById("btnSubmitStudent").textContent = "Save Changes";
    document.getElementById("modalFormError").style.display = "none";

    // Email & Password are only on create
    document.getElementById("emailFieldGroup").style.display = "none";
    document.getElementById("passwordFieldGroup").style.display = "none";
    document.getElementById("stEmail").required = false;
    document.getElementById("stPassword").required = false;
    document.getElementById("activeStatusGroup").style.display = "block";

    document.getElementById("stName").value = st.user ? st.user.name : "";
    document.getElementById("stRoll").value = st.roll_number || "";
    document.getElementById("stClassId").value = st.class_id || "";
    populateSectionOptions(st.class_id, document.getElementById("stSectionId"), "Select Section");
    document.getElementById("stSectionId").value = st.section_id || "";
    document.getElementById("stGender").value = (st.gender || "").toLowerCase();
    document.getElementById("stDOB").value = st.dob ? String(st.dob).slice(0, 10) : "";
    document.getElementById("stGuardianName").value = st.guardian_name || "";
    document.getElementById("stGuardianPhone").value = st.guardian_phone || "";
    document.getElementById("stGuardianEmail").value = st.guardian_email || "";
    document.getElementById("stAddress").value = st.address || "";
    document.getElementById("stIsActive").value = (!st.user || st.user.is_active !== false) ? "true" : "false";

    document.getElementById("student-modal-backdrop").classList.add("open");
  } catch (err) {
    console.error(err);
    UI.showToast("Unable to open student editor", "error");
  }
}

function closeStudentModal() {
  document.getElementById("student-modal-backdrop").classList.remove("open");
}

async function handleSaveStudent(e) {
  e.preventDefault();
  const editID = document.getElementById("editStudentId").value;
  const errBox = document.getElementById("modalFormError");
  const btn = document.getElementById("btnSubmitStudent");
  errBox.style.display = "none";

  const dobVal = document.getElementById("stDOB").value;
  const dobISO = dobVal ? `${dobVal}T00:00:00Z` : null;

  const classID = parseInt(document.getElementById("stClassId").value, 10);
  const sectionID = parseInt(document.getElementById("stSectionId").value, 10);
  if (!classID || !sectionID) {
    errBox.textContent = "Please select both Class and Section.";
    errBox.style.display = "block";
    return;
  }

  btn.disabled = true;
  btn.textContent = editID ? "Saving..." : "Enrolling...";

  try {
    let url = "/api/students";
    let method = "POST";
    let payload;

    if (!editID) {
      payload = {
        name: document.getElementById("stName").value.trim(),
        email: document.getElementById("stEmail").value.trim(),
        password: document.getElementById("stPassword").value,
        roll_number: document.getElementById("stRoll").value.trim(),
        class_id: classID,
        section_id: sectionID,
        gender: document.getElementById("stGender").value,
        guardian_name: document.getElementById("stGuardianName").value.trim(),
        guardian_phone: document.getElementById("stGuardianPhone").value.trim(),
        guardian_email: document.getElementById("stGuardianEmail").value.trim(),
        address: document.getElementById("stAddress").value.trim(),
      };
      if (dobISO) payload.dob = dobISO;
    } else {
      url = `/api/students/${editID}`;
      method = "PUT";
      payload = {
        name: document.getElementById("stName").value.trim(),
        roll_number: document.getElementById("stRoll").value.trim(),
        class_id: classID,
        section_id: sectionID,
        gender: document.getElementById("stGender").value,
        guardian_name: document.getElementById("stGuardianName").value.trim(),
        guardian_phone: document.getElementById("stGuardianPhone").value.trim(),
        guardian_email: document.getElementById("stGuardianEmail").value.trim(),
        address: document.getElementById("stAddress").value.trim(),
        is_active: document.getElementById("stIsActive").value === "true",
      };
      if (dobISO) payload.dob = dobISO;
    }

    const res = await Auth.fetchWithAuth(url, {
      method,
      body: JSON.stringify(payload),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      errBox.textContent = data.error || "Failed to save student record.";
      errBox.style.display = "block";
      return;
    }

    closeStudentModal();
    UI.showToast(editID ? "Student updated successfully" : "Student enrolled successfully", "success");
    await loadStudents();
  } catch (err) {
    console.error("Save student error:", err);
    errBox.textContent = "Network error while saving student.";
    errBox.style.display = "block";
  } finally {
    btn.disabled = false;
    btn.textContent = editID ? "Save Changes" : "Enroll Student";
  }
}

async function viewStudentProfile(id) {
  try {
    const res = await Auth.fetchWithAuth(`/api/students/${id}`);
    if (!res.ok) {
      UI.showToast("Failed to load student profile", "error");
      return;
    }
    const data = await res.json();
    const st = data.student;
    if (!st) return;

    const name = st.user ? st.user.name : "Student";
    const email = st.user ? st.user.email : "-";
    const className = st.class ? st.class.name : `Class #${st.class_id}`;
    const secName = st.section ? st.section.name : `Sec #${st.section_id}`;
    const dob = st.dob ? String(st.dob).slice(0, 10) : "-";
    const isActive = !st.user || st.user.is_active !== false;

    const body = document.getElementById("profileModalBody");
    body.innerHTML = `
      <div style="display:flex;align-items:center;gap:1rem;padding-bottom:1rem;border-bottom:1px solid var(--border);margin-bottom:1rem;">
        <span class="bp-avatar-dot" style="width:52px;height:52px;font-size:1.3rem;">${escapeHTML(name.charAt(0).toUpperCase())}</span>
        <div>
          <h3 style="margin:0;font-size:1.2rem;">${escapeHTML(name)}</h3>
          <div style="color:var(--text-muted);font-size:0.88rem;">${escapeHTML(email)}</div>
          <div style="margin-top:0.35rem;display:flex;gap:0.4rem;flex-wrap:wrap;">
            <span class="badge badge-info">Roll ${escapeHTML(st.roll_number)}</span>
            <span class="badge badge-amber">${escapeHTML(className)} &bull; Section ${escapeHTML(secName)}</span>
            <span class="badge ${isActive ? "badge-success" : "badge-danger"}">${isActive ? "Active" : "Inactive"}</span>
          </div>
        </div>
      </div>

      <div class="bp-form-grid" style="font-size:0.88rem;">
        <div><strong>Gender:</strong> <span style="color:var(--text-muted);text-transform:capitalize;">${escapeHTML(st.gender || "-")}</span></div>
        <div><strong>Date of Birth:</strong> <span style="color:var(--text-muted);">${escapeHTML(dob)}</span></div>
        <div><strong>Guardian Name:</strong> <span style="color:var(--text-muted);">${escapeHTML(st.guardian_name || "-")}</span></div>
        <div><strong>Guardian Phone:</strong> <span style="color:var(--text-muted);">${escapeHTML(st.guardian_phone || "-")}</span></div>
        <div class="bp-form-full"><strong>Guardian Email:</strong> <span style="color:var(--text-muted);">${escapeHTML(st.guardian_email || "-")}</span></div>
        <div class="bp-form-full"><strong>Address:</strong> <span style="color:var(--text-muted);">${escapeHTML(st.address || "-")}</span></div>
      </div>
    `;

    const quickLinks = document.getElementById("profileQuickLinks");
    if (quickLinks) {
      if (currentUser && currentUser.role === "admin") {
        quickLinks.innerHTML = `
          <button type="button" class="btn btn-sm btn-outline" onclick="downloadAuthenticatedPDF('/api/gate/card/${st.id}', 'card-${escapeAttr(st.roll_number || st.id)}.pdf')">🪪 ID Card PDF</button>
          <button type="button" class="btn btn-sm btn-outline" onclick="downloadAuthenticatedPDF('/api/transcripts/${st.id}', 'transcript-${escapeAttr(st.roll_number || st.id)}.pdf')">📜 Transcript PDF</button>
        `;
      } else {
        quickLinks.innerHTML = "";
      }
    }

    document.getElementById("profile-modal-backdrop").classList.add("open");
  } catch (err) {
    console.error(err);
    UI.showToast("Unable to load student profile", "error");
  }
}

function closeProfileModal() {
  document.getElementById("profile-modal-backdrop").classList.remove("open");
}

async function downloadAuthenticatedPDF(url, filename) {
  try {
    UI.showToast("Preparing PDF download...", "info");
    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      UI.showToast(err.error || "Failed to generate PDF", "error");
      return;
    }
    const blob = await res.blob();
    const blobUrl = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = blobUrl;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(() => URL.revokeObjectURL(blobUrl), 3000);
  } catch (e) {
    UI.showToast("Error downloading PDF", "error");
  }
}

async function deleteStudent(id, name) {
  if (!window.confirm(`Deactivate student "${name}"? They will no longer be able to sign in or check in at the gate.`)) {
    return;
  }
  try {
    const res = await Auth.fetchWithAuth(`/api/students/${id}`, { method: "DELETE" });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      UI.showToast(err.error || "Failed to deactivate student", "error");
      return;
    }
    UI.showToast("Student deactivated successfully", "success");
    await loadStudents();
  } catch (err) {
    UI.showToast("Network error while deactivating student", "error");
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