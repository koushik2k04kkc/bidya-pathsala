/**
 * Exam Hall Management Client Logic
 */

let hallsList = [];

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }

  if (user.role !== "admin") {
    showError("Access denied: only administrators can manage exam halls.");
    setTimeout(() => {
      window.location.href = "/seating";
    }, 2000);
    return;
  }

  // Live capacity calculation
  const rowsInput = document.getElementById("hall-rows");
  const colsInput = document.getElementById("hall-cols");
  const updateCap = () => {
    const r = parseInt(rowsInput.value, 10) || 0;
    const c = parseInt(colsInput.value, 10) || 0;
    const cap = r * c;
    const previewEl = document.getElementById("capacity-preview");
    previewEl.innerHTML = `<span>Total: <strong>${cap} seats</strong> (${r} &times; ${c})</span>`;
  };
  rowsInput.addEventListener("input", updateCap);
  colsInput.addEventListener("input", updateCap);
  updateCap();

  // Cancel edit button
  document.getElementById("btn-cancel-edit").addEventListener("click", () => {
    resetForm();
  });

  // Form submit (Add or Edit)
  document.getElementById("hall-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    await saveHall();
  });

  await fetchHalls();
});

async function fetchHalls() {
  showError("");
  showSuccess("");
  try {
    const res = await Auth.fetchWithAuth("/api/exam-halls");
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || "Failed to fetch halls");
    }
    const data = await res.json();
    hallsList = data.halls || [];
    renderHallsTable();
  } catch (err) {
    showError(err.message);
  }
}

function renderHallsTable() {
  const tbody = document.getElementById("halls-tbody");
  tbody.innerHTML = "";

  document.getElementById("hall-count-badge").textContent = `${hallsList.length} Halls`;

  if (hallsList.length === 0) {
    tbody.innerHTML = `<tr><td colspan="6" style="text-align: center; color: var(--text-muted); padding: 2rem;">No exam halls configured yet.</td></tr>`;
    return;
  }

  hallsList.forEach((h) => {
    const tr = document.createElement("tr");
    const statusBadge = h.is_active
      ? `<span class="badge-active">Active</span>`
      : `<span class="badge-inactive">Inactive</span>`;

    const toggleActionText = h.is_active ? "Deactivate" : "Activate";

    tr.innerHTML = `
      <td>#${h.id}</td>
      <td><strong>${escapeHTML(h.name)}</strong></td>
      <td>${h.rows} &times; ${h.columns}</td>
      <td><strong>${h.capacity}</strong> seats</td>
      <td>${statusBadge}</td>
      <td style="text-align: right; white-space: nowrap;">
        <button type="button" class="btn-secondary" style="padding: 0.3rem 0.6rem; font-size: 0.75rem;" onclick="startEditHall(${h.id})">✏️ Edit</button>
        <button type="button" class="btn-secondary" style="padding: 0.3rem 0.6rem; font-size: 0.75rem;" onclick="toggleHallActive(${h.id})">${toggleActionText}</button>
        <button type="button" class="btn-danger" style="padding: 0.3rem 0.6rem; font-size: 0.75rem;" onclick="deleteHall(${h.id})">🗑️ Delete</button>
      </td>
    `;
    tbody.appendChild(tr);
  });
}

function startEditHall(id) {
  const hall = hallsList.find((h) => h.id === id);
  if (!hall) return;

  document.getElementById("hall-id").value = hall.id;
  document.getElementById("hall-name").value = hall.name;
  document.getElementById("hall-rows").value = hall.rows;
  document.getElementById("hall-cols").value = hall.columns;
  document.getElementById("hall-active").checked = hall.is_active;

  document.getElementById("form-title").textContent = `✏️ Edit Exam Hall: ${hall.name}`;
  document.getElementById("btn-cancel-edit").style.display = "inline-flex";

  const r = hall.rows;
  const c = hall.columns;
  document.getElementById("capacity-preview").innerHTML = `<span>Total: <strong>${r * c} seats</strong> (${r} &times; ${c})</span>`;

  window.scrollTo({ top: 0, behavior: "smooth" });
}

function resetForm() {
  document.getElementById("hall-id").value = "";
  document.getElementById("hall-form").reset();
  document.getElementById("form-title").textContent = "➕ Add New Exam Hall";
  document.getElementById("btn-cancel-edit").style.display = "none";
  document.getElementById("hall-rows").value = 5;
  document.getElementById("hall-cols").value = 6;
  document.getElementById("capacity-preview").innerHTML = `<span>Total: <strong>30 seats</strong> (5 &times; 6)</span>`;
}

async function saveHall() {
  showError("");
  showSuccess("");

  const id = document.getElementById("hall-id").value;
  const name = document.getElementById("hall-name").value.trim();
  const rows = parseInt(document.getElementById("hall-rows").value, 10);
  const cols = parseInt(document.getElementById("hall-cols").value, 10);
  const isActive = document.getElementById("hall-active").checked;

  const payload = {
    name: name,
    rows: rows,
    columns: cols,
    is_active: isActive,
  };

  try {
    let url = "/api/exam-halls";
    let method = "POST";
    if (id) {
      url = `/api/exam-halls/${id}`;
      method = "PUT";
    }

    const res = await Auth.fetchWithAuth(url, {
      method: method,
      body: JSON.stringify(payload),
    });

    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || "Failed to save hall");
    }

    showSuccess(id ? "Exam hall updated successfully!" : "New exam hall added successfully!");
    resetForm();
    await fetchHalls();
  } catch (err) {
    showError(err.message);
  }
}

async function toggleHallActive(id) {
  const hall = hallsList.find((h) => h.id === id);
  if (!hall) return;

  try {
    const res = await Auth.fetchWithAuth(`/api/exam-halls/${id}`, {
      method: "PUT",
      body: JSON.stringify({
        name: hall.name,
        rows: hall.rows,
        columns: hall.columns,
        is_active: !hall.is_active,
      }),
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || "Failed to toggle status");
    }
    showSuccess(`Hall '${hall.name}' is now ${!hall.is_active ? "active" : "inactive"}.`);
    await fetchHalls();
  } catch (err) {
    showError(err.message);
  }
}

async function deleteHall(id) {
  const hall = hallsList.find((h) => h.id === id);
  if (!hall) return;

  if (!confirm(`Are you sure you want to delete exam hall '${hall.name}'?`)) {
    return;
  }

  showError("");
  showSuccess("");

  try {
    const res = await Auth.fetchWithAuth(`/api/exam-halls/${id}`, {
      method: "DELETE",
    });
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || "Failed to delete hall");
    }
    showSuccess("Exam hall deleted successfully!");
    await fetchHalls();
  } catch (err) {
    showError(err.message);
  }
}

function showError(msg) {
  const el = document.getElementById("hall-error");
  if (!msg) {
    el.style.display = "none";
    el.textContent = "";
  } else {
    el.style.display = "block";
    el.textContent = msg;
  }
}

function showSuccess(msg) {
  const el = document.getElementById("hall-success");
  if (!msg) {
    el.style.display = "none";
    el.textContent = "";
  } else {
    el.style.display = "block";
    el.textContent = msg;
  }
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
