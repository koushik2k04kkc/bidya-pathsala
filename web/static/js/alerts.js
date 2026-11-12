/**
 * Parent Alert Engine Client Controller
 */

let currentUser = null;
let activeSettings = null;
let currentPage = 1;
const pageSize = 15;
let currentAlerts = [];
let chartInstance = null;
let searchDebounceTimer = null;

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  currentUser = user;

  if (user.role !== "admin") {
    const errBox = document.getElementById("page-alert-box");
    errBox.textContent = "Access Denied: Only administrators have permission to manage the Parent Alert Engine.";
    errBox.style.display = "block";
    document.getElementById("btn-trigger-run").style.display = "none";
    return;
  }

  setupEventListeners();
  await loadSettings();
  await loadStats();
  await loadAlerts();
});

function setupEventListeners() {
  // Trigger Run button & modal
  const btnTrigger = document.getElementById("btn-trigger-run");
  if (btnTrigger) {
    btnTrigger.addEventListener("click", () => {
      document.getElementById("modal-run-confirm").style.display = "flex";
    });
  }

  const btnConfirm = document.getElementById("btn-confirm-run");
  if (btnConfirm) {
    btnConfirm.addEventListener("click", executeAlertsRun);
  }

  // Filters
  const filterInputs = ["filter-type", "filter-status", "filter-channel", "filter-from", "filter-to"];
  filterInputs.forEach((id) => {
    const el = document.getElementById(id);
    if (el) {
      el.addEventListener("change", () => {
        currentPage = 1;
        loadAlerts();
      });
    }
  });

  const searchInput = document.getElementById("filter-search");
  if (searchInput) {
    searchInput.addEventListener("input", () => {
      clearTimeout(searchDebounceTimer);
      searchDebounceTimer = setTimeout(() => {
        renderAlertsTable();
      }, 250);
    });
  }

  // Pagination buttons
  const prevBtn = document.getElementById("btn-prev-page");
  if (prevBtn) {
    prevBtn.addEventListener("click", () => {
      if (currentPage > 1) {
        currentPage--;
        loadAlerts();
      }
    });
  }

  const nextBtn = document.getElementById("btn-next-page");
  if (nextBtn) {
    nextBtn.addEventListener("click", () => {
      currentPage++;
      loadAlerts();
    });
  }
}

// Load active settings from backend
async function loadSettings() {
  try {
    const res = await Auth.fetchWithAuth("/api/alerts/settings");
    if (!res.ok) return;
    const data = await res.json();
    activeSettings = data;

    const thresholdText = `${data.attendance_threshold_percent || 75}%`;
    const thresholdHeader = document.getElementById("header-threshold");
    if (thresholdHeader) thresholdHeader.textContent = thresholdText;

    if (data.effective_dry_run) {
      const banner = document.getElementById("dry-run-banner");
      if (banner) {
        banner.style.display = "flex";
        document.getElementById("banner-threshold").textContent = thresholdText;
        document.getElementById("banner-cron").textContent = `${data.alert_cron} (${data.timezone})`;
        document.getElementById("banner-grace").textContent = data.fee_overdue_grace_days ?? 0;
      }
    }
  } catch (err) {
    console.error("Failed to load alert settings:", err);
  }
}

// Load today and 30-day stats
async function loadStats() {
  try {
    const res = await Auth.fetchWithAuth("/api/alerts/stats");
    if (!res.ok) return;
    const stats = await res.json();

    document.getElementById("stat-total-today").textContent = stats.total_today ?? 0;
    document.getElementById("stat-sent-today").textContent = stats.sent_today ?? 0;
    document.getElementById("stat-failed-today").textContent = stats.failed_today ?? 0;
    document.getElementById("stat-skipped-today").textContent = stats.skipped_today ?? 0;

    renderChart(stats.by_type_30d || {});
  } catch (err) {
    console.error("Failed to load alert stats:", err);
  }
}

// Render small Doughnut chart for alert types
function renderChart(byType) {
  const canvas = document.getElementById("alert-type-chart");
  if (!canvas) return;

  const labels = ["Low Attendance", "Overdue Fee", "Campus Arrival"];
  const counts = [
    byType.low_attendance || 0,
    byType.overdue_fee || 0,
    byType.arrival || 0,
  ];

  const total = counts.reduce((a, b) => a + b, 0);
  const legendDiv = document.getElementById("chart-legend");
  if (legendDiv) {
    legendDiv.innerHTML = `
      <div style="display:flex; justify-content:space-between; margin-bottom: 0.25rem;">
        <span>🔴 Low Attendance:</span> <strong>${counts[0]}</strong>
      </div>
      <div style="display:flex; justify-content:space-between; margin-bottom: 0.25rem;">
        <span>🟡 Overdue Fees:</span> <strong>${counts[1]}</strong>
      </div>
      <div style="display:flex; justify-content:space-between;">
        <span>🔵 Campus Arrival:</span> <strong>${counts[2]}</strong>
      </div>
    `;
  }

  if (chartInstance) {
    chartInstance.destroy();
  }

  chartInstance = new Chart(canvas, {
    type: "doughnut",
    data: {
      labels,
      datasets: [
        {
          data: total === 0 ? [1] : counts,
          backgroundColor: total === 0 ? ["#e2e8f0"] : ["#ef4444", "#f59e0b", "#6366f1"],
          borderWidth: 2,
          hoverOffset: 4,
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: true,
      plugins: {
        legend: { display: false },
        tooltip: {
          enabled: total > 0,
        },
      },
      cutout: "68%",
    },
  });
}

// Fetch paginated alert logs
async function loadAlerts() {
  const type = document.getElementById("filter-type").value;
  const status = document.getElementById("filter-status").value;
  const channel = document.getElementById("filter-channel").value;
  const from = document.getElementById("filter-from").value;
  const to = document.getElementById("filter-to").value;

  const params = new URLSearchParams({
    page: currentPage,
    limit: pageSize,
  });
  if (type) params.append("type", type);
  if (status) params.append("status", status);
  if (channel) params.append("channel", channel);
  if (from) params.append("from", from);
  if (to) params.append("to", to);

  try {
    const res = await Auth.fetchWithAuth(`/api/alerts?${params.toString()}`);
    if (!res.ok) {
      showToast("Failed to fetch notification logs", "error");
      return;
    }
    const data = await res.json();
    currentAlerts = data.alerts || [];
    const total = data.total || 0;

    document.getElementById("table-total-count").textContent = `${total} total alert${total === 1 ? "" : "s"}`;
    updatePaginationControls(total);
    renderAlertsTable();
  } catch (err) {
    console.error("Error fetching alerts:", err);
    showToast("Error loading alerts", "error");
  }
}

// Filter and render table rows
function renderAlertsTable() {
  const tbody = document.getElementById("alerts-tbody");
  const emptyState = document.getElementById("alerts-empty");
  const searchInput = document.getElementById("filter-search");
  const query = (searchInput?.value || "").toLowerCase().trim();

  let filtered = currentAlerts;
  if (query) {
    filtered = filtered.filter((a) => {
      const name = (a.student_name || "").toLowerCase();
      const roll = (a.roll_number || "").toLowerCase();
      const recip = (a.recipient || "").toLowerCase();
      const cls = (a.class_name || "").toLowerCase();
      return name.includes(query) || roll.includes(query) || recip.includes(query) || cls.includes(query);
    });
  }

  tbody.innerHTML = "";

  if (filtered.length === 0) {
    emptyState.style.display = "block";
    return;
  }
  emptyState.style.display = "none";

  filtered.forEach((a) => {
    const tr = document.createElement("tr");

    // Format time in Dhaka locale
    const dt = new Date(a.created_at);
    const timeFormatted = dt.toLocaleString("en-GB", {
      day: "2-digit",
      month: "short",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });

    // Type badge class
    let typeClass = "badge-type-attendance";
    let typeLabel = "Attendance";
    if (a.type === "overdue_fee") {
      typeClass = "badge-type-fee";
      typeLabel = "Overdue Fee";
    } else if (a.type === "arrival") {
      typeClass = "badge-type-arrival";
      typeLabel = "Arrival";
    }

    // Status badge class
    let statusClass = "badge-status-sent";
    if (a.status === "failed") statusClass = "badge-status-failed";
    if (a.status === "skipped") statusClass = "badge-status-skipped";
    if (a.status === "pending") statusClass = "badge-status-pending";

    // Channel icon
    const channelIcon = a.channel === "email" ? "✉️ Email" : "💬 SMS";

    // Error tooltip title
    const errorTooltip = a.error_msg ? `title="Reason: ${escapeHtml(a.error_msg)}"` : "";

    tr.innerHTML = `
      <td style="white-space: nowrap; color: var(--text-muted); font-size: 0.8125rem;">${timeFormatted}</td>
      <td>
        <strong>${escapeHtml(a.student_name || "Student #" + a.student_id)}</strong>
        <div style="font-size: 0.75rem; color: var(--text-muted);">Roll: ${escapeHtml(a.roll_number || "-")}</div>
      </td>
      <td>${escapeHtml(a.class_name || "-")}</td>
      <td><span class="badge ${typeClass}">${typeLabel}</span></td>
      <td><span class="channel-pill">${channelIcon}</span></td>
      <td style="max-width: 170px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;" title="${escapeHtml(a.recipient)}">
        ${escapeHtml(a.recipient || "-")}
      </td>
      <td>
        <span class="badge ${statusClass}" ${errorTooltip} style="cursor: ${a.error_msg ? "help" : "default"};">
          ${escapeHtml(a.status)} ${a.error_msg ? "ℹ️" : ""}
        </span>
      </td>
      <td style="text-align: center; color: var(--text-muted);">${a.attempts}</td>
      <td style="text-align: right; white-space: nowrap;">
        <button type="button" class="btn-action" onclick="viewAlertMessage(${a.id})">View</button>
        ${(a.status === "failed" || a.status === "skipped") ? `<button type="button" class="btn-action btn-action-primary" style="margin-left: 0.25rem;" onclick="resendAlert(${a.id})">Resend</button>` : ""}
      </td>
    `;
    tbody.appendChild(tr);
  });
}

// Update Pagination button states and info
function updatePaginationControls(total) {
  const start = total === 0 ? 0 : (currentPage - 1) * pageSize + 1;
  const end = Math.min(currentPage * pageSize, total);
  document.getElementById("pagination-info").textContent = `Showing ${start}-${end} of ${total}`;
  document.getElementById("page-indicator").textContent = `Page ${currentPage}`;

  const prevBtn = document.getElementById("btn-prev-page");
  const nextBtn = document.getElementById("btn-next-page");

  prevBtn.disabled = currentPage <= 1;
  nextBtn.disabled = end >= total;
}

// Open Message View modal
function viewAlertMessage(alertId) {
  const a = currentAlerts.find((item) => item.id === alertId);
  if (!a) return;

  document.getElementById("modal-msg-recipient").textContent = a.recipient || "(None)";
  document.getElementById("modal-msg-channel").textContent = a.channel.toUpperCase();
  document.getElementById("modal-msg-subject").textContent = a.subject || "(No Subject)";
  document.getElementById("modal-msg-status").textContent = a.status.toUpperCase();
  document.getElementById("modal-msg-time").textContent = a.sent_at ? new Date(a.sent_at).toLocaleString() : new Date(a.created_at).toLocaleString();
  document.getElementById("modal-msg-body").textContent = a.message;

  const errContainer = document.getElementById("modal-error-container");
  if (a.error_msg) {
    document.getElementById("modal-msg-error").textContent = a.error_msg;
    errContainer.style.display = "block";
  } else {
    errContainer.style.display = "none";
  }

  const resendBtn = document.getElementById("modal-btn-resend");
  if (a.status === "failed" || a.status === "skipped") {
    resendBtn.style.display = "inline-block";
    resendBtn.onclick = () => {
      closeMessageModal();
      resendAlert(a.id);
    };
  } else {
    resendBtn.style.display = "none";
  }

  document.getElementById("modal-message-view").style.display = "flex";
}

function closeMessageModal() {
  document.getElementById("modal-message-view").style.display = "none";
}

function closeRunConfirmModal() {
  document.getElementById("modal-run-confirm").style.display = "none";
}

// Execute manual RunAll check
async function executeAlertsRun() {
  const btn = document.getElementById("btn-confirm-run");
  const origText = btn.innerHTML;
  btn.disabled = true;
  btn.innerHTML = `<span class="spinner"></span> Running...`;

  try {
    const res = await Auth.fetchWithAuth("/api/alerts/run", { method: "POST" });
    const data = await res.json();

    if (res.status === 429) {
      showToast(data.error || `Rate limit: wait ${data.retry_sec || 30}s`, "error");
      closeRunConfirmModal();
      return;
    }

    if (!res.ok) {
      showToast(data.error || "Failed to execute alert check", "error");
      closeRunConfirmModal();
      return;
    }

    const s = data.summary || {};
    showToast(
      `Check complete: ${s.created ?? 0} created, ${s.sent ?? 0} sent, ${s.failed ?? 0} failed, ${s.skipped ?? 0} skipped, ${s.duplicates_prevented ?? 0} duplicate(s) prevented.`,
      "success",
      5000
    );

    closeRunConfirmModal();
    currentPage = 1;
    await loadStats();
    await loadAlerts();
  } catch (err) {
    console.error("Manual alert run error:", err);
    showToast("Network error running alert check", "error");
    closeRunConfirmModal();
  } finally {
    btn.disabled = false;
    btn.innerHTML = origText;
  }
}

// Resend a failed or skipped alert
async function resendAlert(alertId) {
  try {
    const res = await Auth.fetchWithAuth(`/api/alerts/resend/${alertId}`, {
      method: "POST",
    });
    const data = await res.json();
    if (!res.ok) {
      showToast(data.error || "Failed to resend alert", "error");
      return;
    }
    showToast("Alert re-queued and processed successfully", "success");
    await loadStats();
    await loadAlerts();
  } catch (err) {
    console.error("Resend error:", err);
    showToast("Network error while resending alert", "error");
  }
}

// Toast helper
function showToast(message, type = "info", duration = 4000) {
  const container = document.getElementById("toast-container");
  if (!container) return;

  const toast = document.createElement("div");
  toast.className = `toast toast-${type}`;
  toast.innerHTML = `<span>${escapeHtml(message)}</span>`;
  container.appendChild(toast);

  setTimeout(() => {
    toast.style.opacity = "0";
    toast.style.transition = "opacity 0.3s";
    setTimeout(() => toast.remove(), 300);
  }, duration);
}

function escapeHtml(str) {
  if (!str) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#039;");
}

// Global modal triggers
window.viewAlertMessage = viewAlertMessage;
window.resendAlert = resendAlert;
window.closeMessageModal = closeMessageModal;
window.closeRunConfirmModal = closeRunConfirmModal;
