(() => {
  "use strict";

  let currentUser = null;
  let scanner = null;
  let isCamRunning = false;
  let camLock = false;
  let latestIssuedPassID = 0;
  let latestIssuedToken = "";

  function esc(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function showError(msg) {
    const box = document.getElementById("vis-error-box");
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

    if (user.role !== "admin" && user.role !== "gate_staff") {
      showError("Access Denied: Visitor Gate Pass is restricted to administrators and gate staff.");
      document.getElementById("vis-header-actions").style.display = "none";
      return;
    }

    document.getElementById("vis-workspace").style.display = "block";
    if (user.role === "admin") {
      const csvBtn = document.getElementById("btn-vis-export-csv");
      if (csvBtn) {
        csvBtn.style.display = "inline-flex";
        csvBtn.addEventListener("click", exportCSV);
      }
    }

    setupListeners();
    await Promise.all([loadLookups(), refreshAll()]);
  });

  function setupListeners() {
    document.querySelectorAll("[data-vis-tab]").forEach((btn) => {
      btn.addEventListener("click", () => switchTab(btn.getAttribute("data-vis-tab")));
    });

    document.getElementById("vis-host-type")?.addEventListener("change", syncHostInputs);
    document.getElementById("vis-issue-form")?.addEventListener("submit", handleIssuePass);
    document.getElementById("btn-vis-refresh")?.addEventListener("click", refreshAll);

    document.getElementById("btn-vis-preview-pdf")?.addEventListener("click", () => {
      if (latestIssuedPassID) openPDF(latestIssuedPassID);
    });
    document.getElementById("btn-vis-copy-token")?.addEventListener("click", () => {
      if (latestIssuedToken && navigator.clipboard) {
        navigator.clipboard.writeText(latestIssuedToken).then(() => UI.showToast("Visitor token copied", "success"));
      }
    });

    document.getElementById("btn-vis-cam-start")?.addEventListener("click", startCamera);
    document.getElementById("btn-vis-cam-stop")?.addEventListener("click", stopCamera);
    document.getElementById("btn-vis-scan-submit")?.addEventListener("click", submitManualScan);
    document.getElementById("vis-scan-input")?.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        submitManualScan();
      }
    });

    ["vis-hist-search", "vis-hist-status", "vis-hist-from", "vis-hist-to"].forEach((id) => {
      const el = document.getElementById(id);
      if (el) el.addEventListener(id === "vis-hist-search" ? "input" : "change", loadHistory);
    });

    const closeModal = () => document.getElementById("vis-detail-modal")?.classList.remove("open");
    document.getElementById("btn-vis-detail-close")?.addEventListener("click", closeModal);
    document.getElementById("btn-vis-detail-close-ft")?.addEventListener("click", closeModal);
    document.getElementById("vis-detail-modal")?.addEventListener("click", (e) => {
      if (e.target.id === "vis-detail-modal") closeModal();
    });
  }

  function switchTab(tab) {
    ["issue", "scan", "inside", "history"].forEach((t) => {
      const sec = document.getElementById(`vis-tab-${t}`);
      if (sec) sec.style.display = t === tab ? (t === "issue" || t === "scan" ? "grid" : "block") : "none";
    });
    document.querySelectorAll("[data-vis-tab]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-vis-tab") === tab);
    });
    if (tab !== "scan" && isCamRunning) stopCamera();
    if (tab === "inside") loadInside();
    if (tab === "history") loadHistory();
  }

  function syncHostInputs() {
    const ht = document.getElementById("vis-host-type")?.value || "office";
    document.getElementById("vis-host-teacher-group").style.display = ht === "teacher" ? "block" : "none";
    document.getElementById("vis-host-student-group").style.display = ht === "student" ? "block" : "none";
    document.getElementById("vis-host-note-group").style.display = ht === "office" ? "block" : "none";
  }

  async function loadLookups() {
    try {
      const res = await Auth.fetchWithAuth("/api/visitors/lookups");
      if (!res.ok) return;
      const data = await res.json();
      const tSel = document.getElementById("vis-host-teacher");
      if (tSel) {
        tSel.innerHTML = `<option value="">Select Teacher</option>` +
          (data.teachers || []).map((t) => `<option value="${t.id}">${esc(t.label)}</option>`).join("");
      }
      const sSel = document.getElementById("vis-host-student");
      if (sSel) {
        sSel.innerHTML = `<option value="">Select Student</option>` +
          (data.students || []).map((s) => `<option value="${s.id}">${esc(s.label)}</option>`).join("");
      }
      const vh = document.getElementById("vis-valid-hours");
      if (vh && data.default_valid_hours) vh.value = data.default_valid_hours;
    } catch (err) {
      console.warn("Visitor lookups failed", err);
    }
  }

  async function refreshAll() {
    await Promise.all([loadToday(), loadInside(), loadHistory()]);
  }

  async function loadToday() {
    try {
      const res = await Auth.fetchWithAuth("/api/visitors/today");
      if (!res.ok) return;
      const d = await res.json();
      document.getElementById("vis-kpi-issued").textContent = d.issued_today ?? 0;
      document.getElementById("vis-kpi-in").textContent = d.checked_in_today ?? 0;
      document.getElementById("vis-kpi-inside").textContent = d.currently_inside ?? 0;
      document.getElementById("vis-kpi-overstay").textContent = d.overstay_count ?? 0;
      document.getElementById("vis-kpi-denied").textContent = d.denied_today ?? 0;
    } catch (err) {
      console.warn("Visitor summary failed", err);
    }
  }

  async function handleIssuePass(e) {
    e.preventDefault();
    const hostType = document.getElementById("vis-host-type").value;
    const payload = {
      name: document.getElementById("vis-name").value.trim(),
      phone: document.getElementById("vis-phone").value.trim(),
      id_type: document.getElementById("vis-id-type").value,
      id_number: document.getElementById("vis-id-number").value.trim(),
      organization: document.getElementById("vis-org").value.trim(),
      valid_hours: Number(document.getElementById("vis-valid-hours").value) || 8,
      host_type: hostType,
      host_note: document.getElementById("vis-host-note").value.trim(),
      purpose: document.getElementById("vis-purpose").value.trim(),
    };
    if (hostType === "teacher") payload.host_teacher_id = Number(document.getElementById("vis-host-teacher").value) || null;
    if (hostType === "student") payload.host_student_id = Number(document.getElementById("vis-host-student").value) || null;

    try {
      const res = await Auth.fetchWithAuth("/api/visitors/passes", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        UI.showToast(data.error || "Failed issuing pass", "error");
        return;
      }
      UI.showToast(`Issued pass ${data.pass.pass_number}`, "success");
      await showIssuedPreview(data.pass);
      document.getElementById("vis-id-number").value = "";
      await refreshAll();
    } catch (err) {
      UI.showToast("Network error issuing pass", "error");
    }
  }

  async function showIssuedPreview(pass) {
    latestIssuedPassID = pass.id;
    latestIssuedToken = pass.token || "";
    document.getElementById("vis-issued-empty").style.display = "none";
    document.getElementById("vis-issued-preview").style.display = "block";
    document.getElementById("vis-preview-number").textContent = `${pass.pass_number} (v${pass.version})`;
    document.getElementById("vis-preview-name").textContent = pass.visitor_name;
    document.getElementById("vis-preview-meta").innerHTML = `
      Phone: ${esc(pass.visitor_phone)}${pass.id_number_masked ? ` &bull; ID: ${esc(pass.id_number_masked)}` : ""}<br>
      Host: ${esc(pass.host_display)}<br>
      Valid Until: ${new Date(pass.valid_until).toLocaleString()}
    `;
    document.getElementById("vis-preview-token").textContent = pass.token || "-";

    try {
      const qrRes = await Auth.fetchWithAuth(`/api/visitors/passes/${pass.id}/qr?format=png`);
      if (qrRes.ok) {
        const blob = await qrRes.blob();
        const img = document.getElementById("vis-preview-qr");
        if (img.dataset.url) URL.revokeObjectURL(img.dataset.url);
        const objUrl = URL.createObjectURL(blob);
        img.dataset.url = objUrl;
        img.src = objUrl;
      }
    } catch (err) {
      console.warn("QR preview failed", err);
    }
  }

  function submitManualScan() {
    const inp = document.getElementById("vis-scan-input");
    const val = (inp?.value || "").trim();
    if (!val) return;
    inp.value = "";
    performScan(val);
  }

  async function performScan(token) {
    if (camLock) return;
    camLock = true;
    try {
      const res = await Auth.fetchWithAuth("/api/visitors/scan", {
        method: "POST",
        body: JSON.stringify({ token }),
      });
      const data = await res.json();
      renderScanResult(res.ok, data);
      await refreshAll();
    } catch (err) {
      renderScanResult(false, { action: "denied", message: "Network error during scan" });
    } finally {
      setTimeout(() => { camLock = false; }, 800);
    }
  }

  function renderScanResult(ok, data) {
    const card = document.getElementById("vis-scan-result-card");
    const title = document.getElementById("vis-scan-title");
    const detail = document.getElementById("vis-scan-detail");
    if (!card) return;

    card.className = "vis-scan-result";
    if (data.action === "check_in" || data.action === "check_out") {
      card.classList.add(data.pass && data.pass.overstay ? "vis-state-amber" : "vis-state-green");
      title.textContent = data.action === "check_in" ? "✅ Visitor Checked In" : "👋 Visitor Checked Out";
    } else if (data.action === "cooldown") {
      card.classList.add("vis-state-amber");
      title.textContent = "⏳ Scan Cooldown Active";
    } else {
      card.classList.add("vis-state-red");
      title.textContent = "🚫 Entry / Scan Denied";
    }

    const p = data.pass;
    detail.innerHTML = `
      <div>${esc(data.message || "")}</div>
      ${p ? `<div style="margin-top:0.5rem;"><strong>${esc(p.visitor_name)}</strong> (${esc(p.pass_number)}) &bull; Host: ${esc(p.host_display)}${p.overstay ? ` &bull; <span class="badge badge-danger">Overstay +${p.overstay_minutes}m</span>` : ""}</div>` : ""}
    `;
  }

  async function startCamera() {
    if (typeof Html5Qrcode === "undefined") {
      UI.showToast("Camera library failed to load", "error");
      return;
    }
    try {
      scanner = new Html5Qrcode("vis-reader");
      await scanner.start(
        { facingMode: "environment" },
        { fps: 10, qrbox: 210 },
        (decoded) => performScan(decoded),
        () => {}
      );
      isCamRunning = true;
      document.getElementById("vis-cam-idle").style.display = "none";
      document.getElementById("btn-vis-cam-start").style.display = "none";
      document.getElementById("btn-vis-cam-stop").style.display = "inline-flex";
    } catch (err) {
      UI.showToast("Camera access unavailable; use manual input", "warning");
    }
  }

  async function stopCamera() {
    if (scanner && isCamRunning) {
      try {
        await scanner.stop();
        scanner.clear();
      } catch (e) {}
    }
    isCamRunning = false;
    document.getElementById("vis-cam-idle").style.display = "block";
    document.getElementById("btn-vis-cam-start").style.display = "inline-flex";
    document.getElementById("btn-vis-cam-stop").style.display = "none";
  }

  async function loadInside() {
    const tbody = document.getElementById("vis-inside-tbody");
    const badge = document.getElementById("vis-inside-badge");
    if (!tbody) return;
    try {
      const res = await Auth.fetchWithAuth("/api/visitors/inside");
      const data = await res.json();
      const list = Array.isArray(data.inside) ? data.inside : [];
      if (badge) badge.textContent = `${list.length} Inside`;
      if (list.length === 0) {
        tbody.innerHTML = `<tr><td colspan="8" class="empty-state">No visitors are currently checked in.</td></tr>`;
        return;
      }
      tbody.innerHTML = list.map((p) => `
        <tr>
          <td><strong>${esc(p.pass_number)}</strong></td>
          <td>${esc(p.visitor_name)}<br><small style="color:var(--text-muted);">${esc(p.visitor_phone)}</small></td>
          <td>${esc(p.host_display)}</td>
          <td>${esc(p.purpose)}</td>
          <td>${p.checked_in_at ? new Date(p.checked_in_at).toLocaleTimeString() : "-"}</td>
          <td>${new Date(p.valid_until).toLocaleTimeString()}</td>
          <td>${p.overstay ? `<span class="badge badge-danger">Overstay (+${p.overstay_minutes}m)</span>` : `<span class="badge badge-success">On Time</span>`}</td>
          <td style="text-align:right;white-space:nowrap;">
            <button type="button" class="btn btn-outline btn-sm" onclick="window._visView(${p.id})">View</button>
            <button type="button" class="btn btn-outline btn-sm" onclick="window._visPDF(${p.id})">PDF</button>
          </td>
        </tr>
      `).join("");
    } catch (err) {
      tbody.innerHTML = `<tr><td colspan="8" class="empty-state" style="color:var(--danger);">Unable to load active visitors.</td></tr>`;
    }
  }

  async function loadHistory() {
    const tbody = document.getElementById("vis-hist-tbody");
    if (!tbody) return;
    const params = new URLSearchParams();
    const s = document.getElementById("vis-hist-search")?.value.trim();
    const st = document.getElementById("vis-hist-status")?.value;
    const from = document.getElementById("vis-hist-from")?.value;
    const to = document.getElementById("vis-hist-to")?.value;
    if (s) params.set("search", s);
    if (st) params.set("status", st);
    if (from) params.set("from", from);
    if (to) params.set("to", to);

    try {
      const res = await Auth.fetchWithAuth(`/api/visitors/passes?${params.toString()}`);
      const data = await res.json();
      const list = Array.isArray(data.passes) ? data.passes : [];
      if (list.length === 0) {
        tbody.innerHTML = `<tr><td colspan="7" class="empty-state">No visitor passes match your filters.</td></tr>`;
        return;
      }
      tbody.innerHTML = list.map((p) => {
        const badgeCls = p.status === "checked_in" ? "badge-success"
          : p.status === "issued" ? "badge-info"
          : p.status === "checked_out" ? "badge-muted"
          : p.status === "expired" ? "badge-amber"
          : "badge-danger";
        const canMutate = p.status === "issued" || p.status === "checked_in";
        return `
          <tr>
            <td><strong>${esc(p.pass_number)}</strong><br><small style="color:var(--text-muted);">v${p.version}</small></td>
            <td><strong>${esc(p.visitor_name)}</strong><br><small style="color:var(--text-muted);">${esc(p.visitor_phone)}</small></td>
            <td>${esc(p.id_number_masked || "-")}</td>
            <td>${esc(p.host_display)}<br><small style="color:var(--text-muted);">${esc(p.purpose)}</small></td>
            <td><small>${new Date(p.valid_from).toLocaleString()} &rarr;<br>${new Date(p.valid_until).toLocaleString()}</small></td>
            <td>
              <span class="badge ${badgeCls}">${esc(p.status)}</span>
              ${p.overstay ? `<br><span class="badge badge-danger" style="margin-top:0.2rem;">Overstay +${p.overstay_minutes}m</span>` : ""}
            </td>
            <td style="text-align:right;white-space:nowrap;">
              <button type="button" class="btn btn-outline btn-sm" onclick="window._visView(${p.id})">Details</button>
              <button type="button" class="btn btn-outline btn-sm" onclick="window._visPDF(${p.id})">PDF</button>
              ${canMutate ? `<button type="button" class="btn btn-outline btn-sm" onclick="window._visRegen(${p.id})">Regen QR</button>` : ""}
              ${canMutate ? `<button type="button" class="btn btn-danger-outline btn-sm" onclick="window._visCancel(${p.id})">Cancel</button>` : ""}
            </td>
          </tr>
        `;
      }).join("");
    } catch (err) {
      tbody.innerHTML = `<tr><td colspan="7" class="empty-state" style="color:var(--danger);">Unable to load visitor history.</td></tr>`;
    }
  }

  async function openPDF(id) {
    try {
      const res = await Auth.fetchWithAuth(`/api/visitors/passes/${id}/pdf`);
      if (!res.ok) {
        UI.showToast("Failed opening pass PDF", "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      window.open(url, "_blank");
    } catch (err) {
      UI.showToast("Error loading PDF", "error");
    }
  }

  window._visPDF = openPDF;
  window._visRegen = async (id) => {
    const res = await Auth.fetchWithAuth(`/api/visitors/passes/${id}/regenerate`, { method: "POST" });
    const d = await res.json();
    if (!res.ok) {
      UI.showToast(d.error || "Failed regenerating pass", "error");
      return;
    }
    UI.showToast(`Regenerated ${d.pass.pass_number} (v${d.pass.version})`, "success");
    await showIssuedPreview(d.pass);
    await refreshAll();
  };
  window._visCancel = async (id) => {
    const res = await Auth.fetchWithAuth(`/api/visitors/passes/${id}/cancel`, { method: "POST" });
    const d = await res.json();
    if (!res.ok) {
      UI.showToast(d.error || "Failed cancelling pass", "error");
      return;
    }
    UI.showToast("Visitor pass cancelled", "success");
    await refreshAll();
  };
  window._visView = async (id) => {
    const res = await Auth.fetchWithAuth(`/api/visitors/passes/${id}`);
    const d = await res.json();
    if (!res.ok) {
      UI.showToast(d.error || "Failed loading details", "error");
      return;
    }
    const p = d.pass;
    const logs = Array.isArray(d.logs) ? d.logs : [];
    document.getElementById("vis-detail-title").textContent = `Pass ${p.pass_number}`;
    document.getElementById("vis-detail-body").innerHTML = `
      <div style="display:grid;grid-template-columns:130px 1fr;gap:0.4rem;font-size:0.88rem;margin-bottom:1rem;">
        <strong>Visitor:</strong><span>${esc(p.visitor_name)} (${esc(p.visitor_phone)})</span>
        <strong>ID Proof:</strong><span>${esc(p.id_type || "-")} / ${esc(p.id_number_masked || "-")}</span>
        <strong>Host:</strong><span>${esc(p.host_display)}</span>
        <strong>Purpose:</strong><span>${esc(p.purpose)}</span>
        <strong>Status:</strong><span>${esc(p.status)} (v${p.version})</span>
        <strong>Token:</strong><span class="vis-token-code">${esc(p.token || "-")}</span>
      </div>
      <strong style="font-size:0.82rem;">Scan Audit Log</strong>
      <ul class="activity-list" style="margin-top:0.5rem;">
        ${logs.length === 0 ? `<li class="activity-item">No gate scan attempts yet.</li>` : logs.map((l) => `
          <li class="activity-item"><span><strong>${esc(l.action)}</strong> &mdash; ${esc(l.note)}</span><small>${new Date(l.at).toLocaleString()}</small></li>
        `).join("")}
      </ul>
    `;
    document.getElementById("vis-detail-modal").classList.add("open");
  };

  async function exportCSV() {
    const params = new URLSearchParams();
    const st = document.getElementById("vis-hist-status")?.value;
    const s = document.getElementById("vis-hist-search")?.value.trim();
    if (st) params.set("status", st);
    if (s) params.set("search", s);
    try {
      const res = await Auth.fetchWithAuth(`/api/visitors/export.csv?${params.toString()}`);
      if (!res.ok) {
        UI.showToast("Failed exporting visitor CSV", "error");
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "visitor-passes.csv";
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
      UI.showToast("Visitor CSV exported", "success");
    } catch (err) {
      UI.showToast("Error exporting CSV", "error");
    }
  }
})();
