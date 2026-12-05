(() => {
  "use strict";

  let pendingDeleteID = 0;

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const box = document.getElementById("bk-error-box");
    if (!box) return;
    if (!msg) {
      box.style.display = "none";
      box.textContent = "";
      return;
    }
    box.textContent = msg;
    box.style.display = "block";
  }

  function formatBytes(bytes) {
    const b = Number(bytes || 0);
    if (b === 0) return "0 B";
    if (b < 1024) return `${b} B`;
    if (b < 1024 * 1024) return `${(b / 1024).toFixed(1)} KB`;
    if (b < 1024 * 1024 * 1024) return `${(b / (1024 * 1024)).toFixed(2)} MB`;
    return `${(b / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    if (user.role !== "admin") {
      showError("Access Denied: Activity Backups is restricted to administrators.");
      document.getElementById("bk-header-actions").style.display = "none";
      return;
    }

    document.getElementById("bk-workspace").style.display = "block";
    document.getElementById("btn-bk-manual")?.addEventListener("click", () => runBackup("manual"));
    document.getElementById("btn-bk-uploads")?.addEventListener("click", () => runBackup("uploads"));
    document.getElementById("btn-bk-refresh")?.addEventListener("click", refreshAll);

    const closeDel = () => {
      pendingDeleteID = 0;
      document.getElementById("bk-del-modal")?.classList.remove("open");
    };
    document.getElementById("btn-bk-del-close")?.addEventListener("click", closeDel);
    document.getElementById("btn-bk-del-cancel")?.addEventListener("click", closeDel);
    document.getElementById("bk-del-modal")?.addEventListener("click", (e) => {
      if (e.target.id === "bk-del-modal") closeDel();
    });
    document.getElementById("btn-bk-del-confirm")?.addEventListener("click", confirmDelete);

    await refreshAll();
  });

  async function refreshAll() {
    await Promise.all([loadStatus(), loadList()]);
  }

  async function loadStatus() {
    try {
      const res = await Auth.fetchWithAuth("/api/backups/status");
      if (!res.ok) return;
      const st = await res.json();
      document.getElementById("bk-kpi-sched").textContent = st.backups_enabled ? `${st.backup_cron}` : "Disabled";
      document.getElementById("bk-kpi-tool").textContent = st.pg_dump_available ? "Available ✅" : "Missing ⚠️";
      document.getElementById("bk-kpi-count").textContent = st.total_backups ?? 0;
      document.getElementById("bk-kpi-last").textContent = st.last_backup ? st.last_backup.status.toUpperCase() : "None";
      document.getElementById("bk-kpi-disk").textContent = st.free_disk_bytes !== undefined ? formatBytes(st.free_disk_bytes) : "N/A";
      document.getElementById("bk-retention-note").textContent = `Retention: ${st.retention_days ?? 14}d (min ${st.keep_min ?? 3} kept)`;
    } catch (err) {
      console.warn("Backup status failed", err);
    }
  }

  async function loadList() {
    const tbody = document.getElementById("bk-tbody");
    if (!tbody) return;
    try {
      const res = await Auth.fetchWithAuth("/api/backups");
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Failed loading backup history.");
        return;
      }
      const list = Array.isArray(data.backups) ? data.backups : [];
      if (list.length === 0) {
        tbody.innerHTML = `<tr><td colspan="7" class="empty-state">No backups created yet. Click "Create DB Backup" above to start.</td></tr>`;
        return;
      }
      tbody.innerHTML = list.map((b) => {
        const badgeCls = b.status === "success" ? "badge-success" : b.status === "running" ? "badge-amber" : "badge-danger";
        const shortHash = b.sha256 ? b.sha256.slice(0, 12) + "..." : "-";
        const isSuccess = b.status === "success";
        return `
          <tr>
            <td><strong>${esc(b.file_name)}</strong>${b.error_msg ? `<br><small style="color:var(--danger);">${esc(b.error_msg)}</small>` : ""}</td>
            <td><span class="badge badge-info">${esc(b.kind)}</span></td>
            <td>${formatBytes(b.size_bytes)}</td>
            <td><span class="bk-hash" title="${esc(b.sha256 || "")}">${esc(shortHash)}</span></td>
            <td><span class="badge ${badgeCls}">${esc(b.status)}</span></td>
            <td>${new Date(b.started_at).toLocaleString()}</td>
            <td style="text-align:right;white-space:nowrap;">
              ${isSuccess ? `<button type="button" class="btn btn-outline btn-sm" onclick="window._bkDownload(${b.id}, '${esc(b.file_name)}')">Download</button>` : ""}
              ${isSuccess ? `<button type="button" class="btn btn-outline btn-sm" onclick="window._bkVerify(${b.id})">Verify</button>` : ""}
              ${b.status !== "running" ? `<button type="button" class="btn btn-danger-outline btn-sm" onclick="window._bkAskDelete(${b.id}, '${esc(b.file_name)}')">Delete</button>` : ""}
            </td>
          </tr>
        `;
      }).join("");
    } catch (err) {
      tbody.innerHTML = `<tr><td colspan="7" class="empty-state" style="color:var(--danger);">Unable to load backups.</td></tr>`;
    }
  }

  async function runBackup(kind) {
    const manBtn = document.getElementById("btn-bk-manual");
    const upBtn = document.getElementById("btn-bk-uploads");
    const spin = document.getElementById(kind === "uploads" ? "bk-uploads-spin" : "bk-manual-spin");

    if (manBtn) manBtn.disabled = true;
    if (upBtn) upBtn.disabled = true;
    if (spin) spin.style.display = "inline-block";
    showError("");

    try {
      const res = await Auth.fetchWithAuth("/api/backups", {
        method: "POST",
        body: JSON.stringify({ kind }),
      });
      const data = await res.json();
      if (!res.ok) {
        UI.showToast(data.error || "Backup failed", "error");
        showError(data.error || "Backup failed");
      } else {
        UI.showToast(`Backup completed: ${data.backup.file_name}`, "success");
      }
      await refreshAll();
    } catch (err) {
      UI.showToast("Network error running backup", "error");
    } finally {
      if (manBtn) manBtn.disabled = false;
      if (upBtn) upBtn.disabled = false;
      if (spin) spin.style.display = "none";
    }
  }

  window._bkDownload = async (id, fileName) => {
    try {
      const res = await Auth.fetchWithAuth(`/api/backups/${id}/download`);
      if (!res.ok) {
        const d = await res.json().catch(() => ({}));
        UI.showToast(d.error || "Download failed", "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = fileName || `backup-${id}`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      UI.showToast("Backup download started", "success");
    } catch (err) {
      UI.showToast("Error downloading backup", "error");
    }
  };

  window._bkVerify = async (id) => {
    try {
      const res = await Auth.fetchWithAuth(`/api/backups/verify/${id}`, { method: "POST" });
      const d = await res.json();
      if (!res.ok) {
        UI.showToast(d.error || "Verification failed", "error");
        return;
      }
      if (d.verified) {
        UI.showToast(`Checksum OK (${d.actual_sha256.slice(0, 12)}...)`, "success");
      } else {
        UI.showToast("WARNING: SHA256 checksum mismatch!", "error");
      }
    } catch (err) {
      UI.showToast("Verification request failed", "error");
    }
  };

  window._bkAskDelete = (id, name) => {
    pendingDeleteID = id;
    document.getElementById("bk-del-text").textContent = `Delete backup archive "${name}"? This removes the local file and record.`;
    document.getElementById("bk-del-modal").classList.add("open");
  };

  async function confirmDelete() {
    if (!pendingDeleteID) return;
    try {
      const res = await Auth.fetchWithAuth(`/api/backups/${pendingDeleteID}`, { method: "DELETE" });
      const d = await res.json();
      if (!res.ok) {
        UI.showToast(d.error || "Delete failed", "error");
        return;
      }
      UI.showToast("Backup deleted", "success");
      document.getElementById("bk-del-modal").classList.remove("open");
      pendingDeleteID = 0;
      await refreshAll();
    } catch (err) {
      UI.showToast("Error deleting backup", "error");
    }
  }
})();
