/**
 * Student ID Cards & QR Pass Management Controller
 */

let currentUser = null;
let currentLookups = [];
let targetRegenStudentID = null;
let targetRegenRow = null;

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  currentUser = user;

  const rolePill = document.getElementById("role-pill");
  if (rolePill) {
    rolePill.textContent = `${user.name} (${user.role.toUpperCase()})`;
  }

  const adminView = document.getElementById("admin-view");
  const studentView = document.getElementById("student-view");

  if (user.role === "admin") {
    if (adminView) adminView.style.display = "block";
    setupAdminView();
  } else if (user.role === "student") {
    if (studentView) studentView.style.display = "block";
    setupStudentView();
  } else {
    // Teachers or other staff
    const alertBox = document.getElementById("status-alert");
    const alertText = document.getElementById("status-alert-text");
    if (alertBox && alertText) {
      alertBox.style.display = "flex";
      alertText.textContent = "Only administrators and students can access ID Cards & QR Passes.";
    }
  }
});

/* ==========================================================================
   Admin View Implementation
   ========================================================================== */
async function setupAdminView() {
  const filterClass = document.getElementById("filter-class");
  const btnBatch = document.getElementById("btn-download-batch");

  await loadClassLookups();

  if (filterClass) {
    filterClass.addEventListener("change", async () => {
      const val = filterClass.value;
      if (!val) {
        if (btnBatch) btnBatch.disabled = true;
        document.getElementById("class-student-count").textContent = "0 students";
        document.getElementById("table-subtitle").textContent = "Select a class above";
        renderEmptyStudentsTable("Please select a class from the dropdown above to view students and ID cards.");
        return;
      }

      const [classID, sectionID] = val.split("_");
      const matched = currentLookups.find((l) => String(l.class_id) === classID && String(l.section_id) === sectionID);
      const studentCount = matched ? matched.student_count : 0;

      document.getElementById("class-student-count").textContent = `${studentCount} students`;
      document.getElementById("table-subtitle").textContent = `Class ID ${classID} (Section ID ${sectionID})`;
      if (btnBatch) btnBatch.disabled = false;

      await loadStudentsForClass(classID, sectionID);
    });
  }

  if (btnBatch) {
    btnBatch.addEventListener("click", () => {
      const val = filterClass ? filterClass.value : "";
      if (!val) return;
      const [classID, sectionID] = val.split("_");

      let url = `/api/gate/cards?class_id=${encodeURIComponent(classID)}`;
      if (sectionID && sectionID !== "0") {
        url += `&section_id=${encodeURIComponent(sectionID)}`;
      }

      // Open download in new tab / trigger download
      downloadWithAuth(url, `batch-cards-class-${classID}.pdf`);
    });
  }

  // Confirm modal button
  const btnConfirmRegen = document.getElementById("btn-confirm-regen");
  if (btnConfirmRegen) {
    btnConfirmRegen.addEventListener("click", executeRegenerateQR);
  }
}

async function loadClassLookups() {
  try {
    const res = await Auth.fetchWithAuth("/api/gate/lookups");
    if (!res.ok) throw new Error("Failed to load lookups");
    const data = await res.json();
    currentLookups = (Array.isArray(data) ? data : []).sort((a, b) => {
      const c = String(a.class_name || "").localeCompare(String(b.class_name || ""), undefined, { numeric: true });
      return c !== 0 ? c : String(a.section_name || "").localeCompare(String(b.section_name || ""), undefined, { numeric: true });
    });

    const select = document.getElementById("filter-class");
    if (!select) return;

    if (currentLookups.length === 0) {
      select.innerHTML = `<option value="">No active classes found</option>`;
      return;
    }

    select.innerHTML = `<option value="">-- Choose Class & Section --</option>` +
      currentLookups.map((l) => {
        const sec = String(l.section_name || "").toLowerCase().startsWith("section") ? l.section_name : `Section ${l.section_name}`;
        return `
        <option value="${l.class_id}_${l.section_id}">
          ${escapeHTML(l.class_name)} &bull; ${escapeHTML(sec)} (${l.student_count} students)
        </option>`;
      }).join("");
  } catch (err) {
    console.error("Error loading lookups:", err);
    showToast("Failed to load class list", "error");
  }
}

async function loadStudentsForClass(classID, sectionID) {
  renderEmptyStudentsTable("Loading student roster...");

  try {
    let url = `/api/gate/today?class_id=${encodeURIComponent(classID)}`;
    if (sectionID && sectionID !== "0") {
      url += `&section_id=${encodeURIComponent(sectionID)}`;
    }

    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) throw new Error("Failed to fetch students");
    const data = await res.json();
    const students = data.students || [];

    if (students.length === 0) {
      renderEmptyStudentsTable("No active students found in this class/section.");
      return;
    }

    renderStudentsTable(students);
  } catch (err) {
    console.error("Error loading students:", err);
    renderEmptyStudentsTable("Failed to load students for this class.");
  }
}

function renderStudentsTable(students) {
  const tbody = document.getElementById("students-tbody");
  if (!tbody) return;

  tbody.innerHTML = students.map((s) => {
    const photoCell = s.photo
      ? `<img src="/api/gate/photo/${s.student_id}" alt="Photo" style="width: 44px; height: 52px; object-fit: cover; border-radius: 4px; border: 1px solid #cbd5e1;" onerror="this.src=''; this.style.display='none'; this.nextElementSibling.style.display='flex';">
         <div style="display: none; width: 44px; height: 52px; background: #e2e8f0; border-radius: 4px; align-items: center; justify-content: center; font-size: 1.25rem;">👤</div>`
      : `<div style="width: 44px; height: 52px; background: #e2e8f0; border-radius: 4px; display: flex; align-items: center; justify-content: center; font-size: 1.25rem; color: #94a3b8;">👤</div>`;

    return `
      <tr id="student-row-${s.student_id}">
        <td>${photoCell}</td>
        <td><span class="gate-badge-pill" style="font-size: 0.8125rem;">${escapeHTML(s.roll || "-")}</span></td>
        <td style="font-weight: 600; color: #0f172a;">${escapeHTML(s.name || "Student")}</td>
        <td style="color: var(--text-muted); font-size: 0.875rem;">${escapeHTML(s.class_name || "")} (${escapeHTML(s.section || "")})</td>
        <td style="text-align: center;">
          <div class="qr-thumb-preview" style="margin: 0 auto;">
            <img id="qr-thumb-${s.student_id}" src="/api/gate/qr/${s.student_id}?format=png" alt="QR" class="qr-thumb-img">
          </div>
        </td>
        <td style="text-align: center;">
          <span id="version-badge-${s.student_id}" class="gate-badge-pill" style="background: #f1f5f9; color: #475569; border-color: #cbd5e1; font-size: 0.75rem;">Active</span>
        </td>
        <td style="text-align: right;">
          <div style="display: flex; gap: 0.5rem; justify-content: flex-end; flex-wrap: wrap;">
            <button type="button" class="btn-gate btn-gate-outline" style="font-size: 0.75rem; padding: 0.35rem 0.65rem;" onclick="downloadSingleCard(${s.student_id}, '${escapeHTML(s.roll || s.student_id)}')">
              <span>📥 ID Card</span>
            </button>
            <button type="button" class="btn-gate btn-gate-danger" style="font-size: 0.75rem; padding: 0.35rem 0.65rem;" onclick="openRegenModal(${s.student_id}, '${escapeHTML(s.name || "Student")}', '${escapeHTML(s.roll || "-")}')">
              <span>🔄 Regen QR</span>
            </button>
          </div>
        </td>
      </tr>
    `;
  }).join("");
}

function renderEmptyStudentsTable(msg) {
  const tbody = document.getElementById("students-tbody");
  if (tbody) {
    tbody.innerHTML = `<tr><td colspan="7" style="text-align: center; color: var(--text-muted); padding: 2.5rem;">${escapeHTML(msg)}</td></tr>`;
  }
}

/* ==========================================================================
   Student View Implementation
   ========================================================================== */
async function setupStudentView() {
  try {
    const res = await Auth.fetchWithAuth("/api/gate/qr/me");
    if (!res.ok) {
      showToast("Unable to load student QR pass", "error");
      return;
    }
    const data = await res.json();

    const myName = document.getElementById("my-name");
    const myQrImg = document.getElementById("my-qr-img");
    const btnDownload = document.getElementById("btn-download-my-card");

    if (myName) myName.textContent = currentUser.name;
    if (myQrImg) myQrImg.src = `/api/gate/qr/me?format=png&t=${Date.now()}`;
    if (btnDownload) {
      btnDownload.addEventListener("click", (e) => {
        e.preventDefault();
        downloadWithAuth("/api/gate/card/me", `my-id-card.pdf`);
      });
    }
  } catch (err) {
    console.error("Failed to load student card:", err);
  }
}

/* ==========================================================================
   Card Download Helper (Blob + Auth Header)
   ========================================================================== */
async function downloadWithAuth(url, filename) {
  try {
    showToast("Generating PDF document...", "info");
    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      showToast(err.error || "Failed to download PDF", "error");
      return;
    }

    const blob = await res.blob();
    const blobUrl = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = blobUrl;
    link.download = filename;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    setTimeout(() => URL.revokeObjectURL(blobUrl), 3000);
    showToast("Download started!", "success");
  } catch (err) {
    console.error("PDF download failed:", err);
    showToast("Error downloading PDF", "error");
  }
}

function downloadSingleCard(studentID, roll) {
  downloadWithAuth(`/api/gate/card/${studentID}`, `card-${roll}.pdf`);
}

/* ==========================================================================
   Regenerate QR Modal & Actions
   ========================================================================== */
function openRegenModal(studentID, name, roll) {
  targetRegenStudentID = studentID;
  document.getElementById("modal-student-name").textContent = name;
  document.getElementById("modal-student-roll").textContent = roll;
  const modal = document.getElementById("modal-regen-confirm");
  if (modal) modal.style.display = "flex";
}

function closeRegenModal() {
  targetRegenStudentID = null;
  const modal = document.getElementById("modal-regen-confirm");
  if (modal) modal.style.display = "none";
}

async function executeRegenerateQR() {
  if (!targetRegenStudentID) return;
  const sID = targetRegenStudentID;
  const btn = document.getElementById("btn-confirm-regen");
  if (btn) {
    btn.disabled = true;
    btn.textContent = "Regenerating...";
  }

  try {
    const res = await Auth.fetchWithAuth(`/api/gate/qr/${sID}/regenerate`, {
      method: "POST",
    });

    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      showToast(err.error || "Failed to regenerate QR code", "error");
      return;
    }

    const data = await res.json();
    closeRegenModal();

    // Cache-bust thumbnail and update version
    const qrThumb = document.getElementById(`qr-thumb-${sID}`);
    if (qrThumb) {
      qrThumb.src = `/api/gate/qr/${sID}?format=png&t=${Date.now()}`;
    }

    const verBadge = document.getElementById(`version-badge-${sID}`);
    if (verBadge) {
      verBadge.textContent = `v${data.version}`;
      verBadge.style.background = "#dbeafe";
      verBadge.style.color = "#1d4ed8";
    }

    showToast(`QR Code regenerated successfully (Version ${data.version}). Previous cards invalidated.`, "success");
  } catch (err) {
    console.error("QR regeneration failed:", err);
    showToast("Network error during QR regeneration", "error");
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = "Regenerate Now";
    }
  }
}

/* ==========================================================================
   Toast Notifications
   ========================================================================== */
function showToast(message, type = "info") {
  const container = document.getElementById("toast-container");
  if (!container) return;

  const toast = document.createElement("div");
  toast.className = `toast toast-${type}`;
  toast.textContent = message;

  container.appendChild(toast);
  setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transition = "opacity 0.3s ease";
    setTimeout(() => {
      if (toast.parentElement) container.removeChild(toast);
    }, 300);
  }, 3500);
}

function escapeHTML(str) {
  if (!str) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#039;");
}
