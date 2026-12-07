(() => {
  "use strict";

  let currentUser = null;
  let studentFees = [];
  let adminClasses = [];
  let adminFeesPage = 1;
  let summaryChart = null;

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function formatBDT(n) {
    return "৳" + Number(n || 0).toFixed(2);
  }

  function showError(msg) {
    const box = document.getElementById("fee-error-box");
    if (!box) return;
    if (!msg) {
      box.style.display = "none";
      box.textContent = "";
      return;
    }
    box.textContent = msg;
    box.style.display = "block";
  }

  function toast(msg, kind = "info") {
    if (window.UI && typeof window.UI.showToast === "function") {
      window.UI.showToast(msg, kind);
    }
  }

  function badgeClassForStatus(st) {
    if (st === "paid" || st === "success" || st === "valid") return "badge badge-success";
    if (st === "partial" || st === "pending" || st === "initiated") return "badge badge-warning";
    if (st === "due" || st === "failed" || st === "void" || st === "expired") return "badge badge-danger";
    return "badge badge-muted";
  }

  function clearChildren(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  async function downloadWithAuth(url, filename) {
    try {
      const res = await Auth.fetchWithAuth(url);
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        showError(err.error || "Download failed.");
        return;
      }
      const blob = await res.blob();
      const obj = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = obj;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(obj);
    } catch (_) {
      showError("Network error during file download.");
    }
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    currentUser = user;

    const rootMode = document.getElementById("fee-page-root")?.getAttribute("data-payment-mode");
    const demoBadge = document.getElementById("fee-demo-badge");
    if (demoBadge && (rootMode === "simulated" || !rootMode)) {
      demoBadge.style.display = "inline-flex";
    }

    if (user.role !== "student" && user.role !== "admin") {
      showError("Access Denied: Fee Management is available to students and administrators only.");
      return;
    }

    document.getElementById("btn-fee-refresh")?.addEventListener("click", () => {
      if (user.role === "student") loadStudentWorkspace();
      else loadAdminWorkspace();
    });

    if (user.role === "student") {
      document.getElementById("fee-student-view").style.display = "flex";
      wireStudentListeners();
      await loadStudentWorkspace();
      await checkReturningPaymentBanner();
    } else {
      document.getElementById("fee-admin-view").style.display = "block";
      wireAdminListeners();
      await loadAdminWorkspace();
    }
  });

  // --- STUDENT LOGIC ---

  function wireStudentListeners() {
    document.getElementById("btn-st-open-pay")?.addEventListener("click", () => {
      const selected = getSelectedFeeRows();
      if (!selected.length) return;
      const total = selected.reduce((sum, f) => sum + Number(f.outstanding || 0), 0);
      document.getElementById("modal-pay-count").textContent = String(selected.length);
      document.getElementById("modal-pay-total").textContent = formatBDT(total);
      document.getElementById("modal-fee-pay").style.display = "flex";
    });
    const closeModal = () => {
      document.getElementById("modal-fee-pay").style.display = "none";
    };
    document.getElementById("btn-close-pay-modal")?.addEventListener("click", closeModal);
    document.getElementById("btn-cancel-pay-modal")?.addEventListener("click", closeModal);
    document.getElementById("btn-confirm-pay-modal")?.addEventListener("click", initiateStudentCheckout);

    document.querySelectorAll(".fee-method-card").forEach((card) => {
      card.addEventListener("click", () => {
        const m = card.getAttribute("data-method");
        const sel = document.getElementById("modal-pay-method");
        if (sel && m) sel.value = m;
        document.querySelectorAll(".fee-method-card").forEach((c) => {
          c.classList.toggle("active", c === card);
        });
      });
    });
  }

  function getSelectedFeeRows() {
    const boxes = document.querySelectorAll("#st-fees-tbody input[type='checkbox']:checked");
    const ids = new Set(Array.from(boxes).map((b) => Number(b.value)));
    return studentFees.filter((f) => ids.has(f.id));
  }

  function syncSelectedTotals() {
    const selected = getSelectedFeeRows();
    const total = selected.reduce((sum, f) => sum + Number(f.outstanding || 0), 0);
    document.getElementById("st-selected-count").textContent = String(selected.length);
    document.getElementById("st-selected-total").textContent = formatBDT(total);
    const btn = document.getElementById("btn-st-open-pay");
    if (btn) btn.disabled = selected.length === 0;
  }

  async function checkReturningPaymentBanner() {
    const params = new URLSearchParams(window.location.search);
    const ref = params.get("payment");
    if (!ref) return;
    const banner = document.getElementById("fee-sim-return-banner");
    if (!banner) return;

    try {
      const res = await Auth.fetchWithAuth(`/api/payments/${encodeURIComponent(ref)}`);
      const data = await res.json();
      if (!res.ok || !data.payment) return;
      const p = data.payment;
      clearChildren(banner);

      if (p.status === "success") {
        banner.className = "alert-box alert-success";
        const msg = el("span", "", `Payment ${p.payment_ref} succeeded (${formatBDT(p.amount)}). Receipt ${data.receipt_number || ""} issued. `);
        banner.appendChild(msg);
        if (data.receipt_number) {
          const pdfBtn = el("button", "btn btn-outline btn-sm", "Download Receipt PDF");
          pdfBtn.type = "button";
          pdfBtn.style.marginRight = "0.5rem";
          pdfBtn.addEventListener("click", () => downloadWithAuth(`/api/receipts/${encodeURIComponent(data.receipt_number)}/pdf`, `receipt-${data.receipt_number}.pdf`));
          banner.appendChild(pdfBtn);

          const vLink = el("a", "btn btn-outline btn-sm", "Public Verify");
          vLink.href = `/verify-receipt/${encodeURIComponent(data.receipt_number)}`;
          vLink.target = "_blank";
          banner.appendChild(vLink);
        }
      } else {
        banner.className = p.status === "pending" ? "alert-box alert-info" : "alert-box alert-error";
        banner.appendChild(el("span", "", `Payment ${p.payment_ref} status: ${p.status}. ${p.failure_reason || ""}`));
      }
      banner.style.display = "block";
    } catch (_) {}
  }

  async function loadStudentWorkspace() {
    showError("");
    try {
      const [feeRes, payRes, recRes] = await Promise.all([
        Auth.fetchWithAuth("/api/fees/mine"),
        Auth.fetchWithAuth("/api/payments/mine"),
        Auth.fetchWithAuth("/api/receipts/mine"),
      ]);
      const feeData = await feeRes.json();
      if (!feeRes.ok) {
        showError(feeData.error || "Failed loading student fees.");
        return;
      }

      if (feeData.payment_mode === "simulated") {
        document.getElementById("fee-demo-badge").style.display = "inline-flex";
      }
      if (feeData.student) {
        const clsName = feeData.student.class?.name || "";
        document.getElementById("st-student-meta").textContent = `Roll ${feeData.student.roll_number || ""} • ${clsName}`;
      }

      studentFees = feeData.fees || [];
      let totalPaid = 0;
      let overdueCount = 0;
      studentFees.forEach((f) => {
        totalPaid += Number(f.paid_amount || 0);
        if (f.is_overdue) overdueCount++;
      });
      document.getElementById("st-kpi-due").textContent = formatBDT(feeData.total_due || 0);
      document.getElementById("st-kpi-paid").textContent = formatBDT(totalPaid);
      document.getElementById("st-kpi-overdue").textContent = String(overdueCount);

      renderStudentFeesTable(studentFees);
      syncSelectedTotals();

      if (payRes.ok) {
        const pd = await payRes.json();
        renderStudentPaymentsTable(pd.payments || []);
      }
      if (recRes.ok) {
        const rd = await recRes.json();
        renderStudentReceiptsTable(rd.receipts || []);
      }
    } catch (_) {
      showError("Network error while loading fee ledger.");
    }
  }

  function renderStudentFeesTable(rows) {
    const tbody = document.getElementById("st-fees-tbody");
    clearChildren(tbody);
    if (!rows.length) {
      const tr = el("tr");
      const td = el("td", "empty-state", "No fee invoices assigned yet.");
      td.colSpan = 7;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }

    rows.forEach((f) => {
      const tr = el("tr");
      const tdCheck = el("td");
      if (f.status !== "paid" && Number(f.outstanding) > 0) {
        const cb = el("input");
        cb.type = "checkbox";
        cb.value = String(f.id);
        cb.addEventListener("change", syncSelectedTotals);
        tdCheck.appendChild(cb);
      } else {
        tdCheck.textContent = "-";
      }
      tr.appendChild(tdCheck);
      tr.appendChild(el("td", "", f.month_label));
      tr.appendChild(el("td", "", formatBDT(f.amount)));
      tr.appendChild(el("td", "", formatBDT(f.paid_amount)));
      tr.appendChild(el("td", "", formatBDT(f.outstanding)));
      tr.appendChild(el("td", "", f.due_date ? String(f.due_date).slice(0, 10) : "-"));
      const tdSt = el("td");
      tdSt.appendChild(el("span", badgeClassForStatus(f.status), f.is_overdue && f.status !== "paid" ? `${f.status} (overdue)` : f.status));
      tr.appendChild(tdSt);
      tbody.appendChild(tr);
    });
  }

  function renderStudentPaymentsTable(rows) {
    const tbody = document.getElementById("st-payments-tbody");
    clearChildren(tbody);
    if (!rows.length) {
      const tr = el("tr");
      const td = el("td", "text-muted", "No payment attempts yet.");
      td.colSpan = 5;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    rows.forEach((p) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", p.payment_ref));
      tr.appendChild(el("td", "", `${p.method} (${p.mode})`));
      tr.appendChild(el("td", "", formatBDT(p.amount)));
      const tdS = el("td");
      tdS.appendChild(el("span", badgeClassForStatus(p.status), p.status));
      tr.appendChild(tdS);
      tr.appendChild(el("td", "", p.created_at ? new Date(p.created_at).toLocaleDateString() : "-"));
      tbody.appendChild(tr);
    });
  }

  function renderStudentReceiptsTable(rows) {
    const tbody = document.getElementById("st-receipts-tbody");
    clearChildren(tbody);
    if (!rows.length) {
      const tr = el("tr");
      const td = el("td", "text-muted", "No receipts issued yet.");
      td.colSpan = 4;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    rows.forEach((r) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", r.receipt_number));
      tr.appendChild(el("td", "", formatBDT(r.amount)));
      const tdS = el("td");
      tdS.appendChild(el("span", badgeClassForStatus(r.status), r.status));
      tr.appendChild(tdS);
      const tdAct = el("td");
      tdAct.style.display = "flex";
      tdAct.style.gap = "0.4rem";
      const pdfBtn = el("button", "btn btn-outline btn-sm", "PDF");
      pdfBtn.type = "button";
      pdfBtn.addEventListener("click", () => downloadWithAuth(`/api/receipts/${encodeURIComponent(r.receipt_number)}/pdf`, `receipt-${r.receipt_number}.pdf`));
      const verLink = el("a", "btn btn-outline btn-sm", "Verify");
      verLink.href = `/verify-receipt/${encodeURIComponent(r.receipt_number)}`;
      verLink.target = "_blank";
      tdAct.appendChild(pdfBtn);
      tdAct.appendChild(verLink);
      tr.appendChild(tdAct);
      tbody.appendChild(tr);
    });
  }

  async function initiateStudentCheckout() {
    const selected = getSelectedFeeRows();
    if (!selected.length) return;
    const method = document.getElementById("modal-pay-method").value;
    const btn = document.getElementById("btn-confirm-pay-modal");
    btn.disabled = true;
    showError("");

    try {
      const res = await Auth.fetchWithAuth("/api/payments", {
        method: "POST",
        body: JSON.stringify({
          fee_ids: selected.map((f) => f.id),
          method,
        }),
      });
      const data = await res.json();
      if (!res.ok) {
        document.getElementById("modal-fee-pay").style.display = "none";
        showError(data.error || "Unable to initiate online checkout.");
        return;
      }
      window.location.href = data.checkout_url;
    } catch (_) {
      showError("Network error while starting payment checkout.");
    } finally {
      btn.disabled = false;
    }
  }

  // --- ADMIN LOGIC ---

  function wireAdminListeners() {
    document.querySelectorAll("[data-fee-tab]").forEach((btn) => {
      btn.addEventListener("click", () => {
        document.querySelectorAll("[data-fee-tab]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        const target = btn.getAttribute("data-fee-tab");
        ["overview", "ledger", "generate", "structures", "payments"].forEach((t) => {
          const pane = document.getElementById(`fee-tab-${t}`);
          if (pane) pane.style.display = t === target ? (t === "ledger" || t === "generate" ? "block" : "flex") : "none";
        });
      });
    });

    const curYear = new Date().getFullYear();
    const sumYearEl = document.getElementById("adm-summary-year");
    if (sumYearEl) sumYearEl.value = String(curYear);
    const genMonthEl = document.getElementById("gen-month");
    if (genMonthEl) genMonthEl.value = String(new Date().getMonth() + 1);
    const genYearEl = document.getElementById("gen-year");
    if (genYearEl) genYearEl.value = String(curYear);

    document.getElementById("btn-adm-load-summary")?.addEventListener("click", loadAdminSummary);
    document.getElementById("btn-adm-filter-fees")?.addEventListener("click", () => {
      adminFeesPage = 1;
      loadAdminFees();
    });
    document.getElementById("btn-adm-fees-prev")?.addEventListener("click", () => {
      if (adminFeesPage > 1) {
        adminFeesPage--;
        loadAdminFees();
      }
    });
    document.getElementById("btn-adm-fees-next")?.addEventListener("click", () => {
      adminFeesPage++;
      loadAdminFees();
    });
    document.getElementById("btn-adm-export-csv")?.addEventListener("click", () => {
      const qs = buildAdminFeeQuery();
      downloadWithAuth(`/api/fees/export.csv?${qs}`, "fees-export.csv");
    });

    document.getElementById("adm-filter-class")?.addEventListener("change", () => {
      populateSectionOptions("adm-filter-class", "adm-filter-section", "All Sections");
    });
    document.getElementById("gen-class-id")?.addEventListener("change", () => {
      populateSectionOptions("gen-class-id", "gen-section-id", "All Sections");
    });

    document.getElementById("adm-generate-form")?.addEventListener("submit", submitGenerateFees);
    document.getElementById("adm-structure-form")?.addEventListener("submit", submitFeeStructure);
    document.getElementById("adm-cash-form")?.addEventListener("submit", submitCashPayment);
    document.getElementById("adm-void-form")?.addEventListener("submit", submitVoidReceipt);
    document.getElementById("btn-adm-filter-payments")?.addEventListener("click", loadAdminPayments);
  }

  async function loadAdminWorkspace() {
    await loadAdminStructures();
    await loadAdminSummary();
    await loadAdminFees();
    await loadAdminPayments();
  }

  function populateSectionOptions(classSelectID, sectionSelectID, defaultText) {
    const cid = Number(document.getElementById(classSelectID)?.value || 0);
    const secSel = document.getElementById(sectionSelectID);
    if (!secSel) return;
    clearChildren(secSel);
    secSel.appendChild(el("option", "", defaultText)).value = "";
    const cls = adminClasses.find((c) => c.id === cid);
    if (cls && cls.sections) {
      cls.sections.forEach((s) => {
        const opt = el("option", "", s.name);
        opt.value = String(s.id);
        secSel.appendChild(opt);
      });
    }
  }

  async function loadAdminStructures() {
    try {
      const res = await Auth.fetchWithAuth("/api/fee-structures");
      const data = await res.json();
      if (!res.ok) return;
      adminClasses = data.classes || [];

      ["adm-filter-class", "gen-class-id", "fs-class-id"].forEach((id) => {
        const sel = document.getElementById(id);
        if (!sel) return;
        const prev = sel.value;
        clearChildren(sel);
        if (id === "adm-filter-class") {
          const allOpt = el("option", "", "All Classes");
          allOpt.value = "";
          sel.appendChild(allOpt);
        }
        adminClasses.forEach((c) => {
          const opt = el("option", "", c.name);
          opt.value = String(c.id);
          sel.appendChild(opt);
        });
        if (prev) sel.value = prev;
      });
      populateSectionOptions("adm-filter-class", "adm-filter-section", "All Sections");
      populateSectionOptions("gen-class-id", "gen-section-id", "All Sections");

      const tbody = document.getElementById("adm-structures-tbody");
      clearChildren(tbody);
      const structs = data.structures || [];
      if (!structs.length) {
        const tr = el("tr");
        const td = el("td", "text-muted", "No class fee structures configured yet.");
        td.colSpan = 4;
        tr.appendChild(td);
        tbody.appendChild(tr);
        return;
      }
      structs.forEach((fs) => {
        const tr = el("tr");
        tr.appendChild(el("td", "", fs.class?.name || `Class #${fs.class_id}`));
        tr.appendChild(el("td", "", formatBDT(fs.monthly_amount)));
        tr.appendChild(el("td", "", `Day ${fs.due_day}`));
        const tdSt = el("td");
        tdSt.appendChild(el("span", fs.is_active ? "badge badge-success" : "badge badge-muted", fs.is_active ? "Active" : "Inactive"));
        tr.appendChild(tdSt);
        tbody.appendChild(tr);
      });
    } catch (_) {}
  }

  async function loadAdminSummary() {
    const year = document.getElementById("adm-summary-year")?.value || new Date().getFullYear();
    try {
      const res = await Auth.fetchWithAuth(`/api/fees/summary?year=${encodeURIComponent(year)}`);
      const data = await res.json();
      if (!res.ok) return;

      document.getElementById("adm-kpi-billed").textContent = formatBDT(data.total_billed);
      document.getElementById("adm-kpi-collected").textContent = formatBDT(data.total_collected);
      document.getElementById("adm-kpi-due").textContent = formatBDT(data.total_due);
      document.getElementById("adm-kpi-rate").textContent = `${Number(data.collection_rate || 0).toFixed(2)}%`;

      renderSummaryChart(data.monthly || []);
    } catch (_) {}
  }

  function renderSummaryChart(monthly) {
    if (typeof Chart === "undefined") return;
    if (summaryChart) {
      summaryChart.destroy();
      summaryChart = null;
    }
    const cs = getComputedStyle(document.documentElement);
    const primary = cs.getPropertyValue("--primary").trim() || "#2563eb";
    const success = cs.getPropertyValue("--success").trim() || "#16a34a";
    const textCol = cs.getPropertyValue("--text-secondary").trim() || "#64748b";
    const gridCol = cs.getPropertyValue("--border").trim() || "#e2e8f0";

    const ctx = document.getElementById("fee-summary-chart")?.getContext("2d");
    if (!ctx) return;
    summaryChart = new Chart(ctx, {
      type: "bar",
      data: {
        labels: monthly.map((m) => m.label),
        datasets: [
          { label: "Billed (৳)", data: monthly.map((m) => m.billed), backgroundColor: primary, borderRadius: 5 },
          { label: "Collected (৳)", data: monthly.map((m) => m.collected), backgroundColor: success, borderRadius: 5 },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        scales: {
          x: { ticks: { color: textCol }, grid: { display: false } },
          y: { beginAtZero: true, ticks: { color: textCol }, grid: { color: gridCol } },
        },
      },
    });
  }

  function buildAdminFeeQuery() {
    const p = new URLSearchParams();
    const cid = document.getElementById("adm-filter-class")?.value;
    const sid = document.getElementById("adm-filter-section")?.value;
    const m = document.getElementById("adm-filter-month")?.value;
    const y = document.getElementById("adm-filter-year")?.value;
    const st = document.getElementById("adm-filter-status")?.value;
    const q = document.getElementById("adm-filter-q")?.value;
    if (cid) p.set("class_id", cid);
    if (sid) p.set("section_id", sid);
    if (m) p.set("month", m);
    if (y) p.set("year", y);
    if (st) p.set("status", st);
    if (q) p.set("q", q);
    p.set("page", String(adminFeesPage));
    p.set("limit", "20");
    return p.toString();
  }

  async function loadAdminFees() {
    try {
      const res = await Auth.fetchWithAuth(`/api/fees?${buildAdminFeeQuery()}`);
      const data = await res.json();
      if (!res.ok) return;

      const rows = data.items || [];
      const tbody = document.getElementById("adm-fees-tbody");
      clearChildren(tbody);
      document.getElementById("adm-fees-page-info").textContent = `Page ${data.page} • Total ${data.total} invoice(s)`;
      document.getElementById("btn-adm-fees-prev").disabled = data.page <= 1;
      document.getElementById("btn-adm-fees-next").disabled = data.page * data.limit >= data.total;

      if (!rows.length) {
        const tr = el("tr");
        const td = el("td", "empty-state", "No matching fee records.");
        td.colSpan = 9;
        tr.appendChild(td);
        tbody.appendChild(tr);
        return;
      }
      rows.forEach((f) => {
        const tr = el("tr");
        tr.appendChild(el("td", "", `#${f.id}`));
        tr.appendChild(el("td", "", `${f.student_name || ""} (${f.roll_number || ""})`));
        tr.appendChild(el("td", "", f.class_name || ""));
        tr.appendChild(el("td", "", f.month_label));
        tr.appendChild(el("td", "", formatBDT(f.amount)));
        tr.appendChild(el("td", "", formatBDT(f.paid_amount)));
        tr.appendChild(el("td", "", formatBDT(f.outstanding)));
        const tdSt = el("td");
        tdSt.appendChild(el("span", badgeClassForStatus(f.status), f.status));
        tr.appendChild(tdSt);
        const tdAct = el("td");
        if (f.status !== "paid") {
          const btn = el("button", "btn btn-outline btn-sm", "Cash Prefill");
          btn.type = "button";
          btn.addEventListener("click", () => {
            document.getElementById("cash-student-id").value = String(f.student_id);
            document.getElementById("cash-fee-ids").value = String(f.id);
            document.getElementById("cash-amount").value = String(f.outstanding);
            document.querySelector('[data-fee-tab="payments"]')?.click();
          });
          tdAct.appendChild(btn);
        } else {
          tdAct.textContent = "-";
        }
        tr.appendChild(tdAct);
        tbody.appendChild(tr);
      });
    } catch (_) {}
  }

  async function submitGenerateFees(e) {
    e.preventDefault();
    showError("");
    const box = document.getElementById("gen-result-box");
    const classID = Number(document.getElementById("gen-class-id").value);
    const secVal = document.getElementById("gen-section-id").value;
    const sectionID = secVal ? Number(secVal) : 0;
    const month = Number(document.getElementById("gen-month").value);
    const year = Number(document.getElementById("gen-year").value);
    const mode = document.getElementById("gen-mode")?.value || "update_unpaid";

    try {
      const res = await Auth.fetchWithAuth("/api/fees/generate", {
        method: "POST",
        body: JSON.stringify({ class_id: classID, section_id: sectionID, month, year, mode }),
      });
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Failed generating monthly fees.");
        return;
      }
      box.className = "alert-box alert-success";
      box.textContent = `Created ${data.created_count} new, updated ${data.updated_count || 0} unpaid, skipped ${data.skipped_count} existing invoice(s) (Due ${data.due_date}).`;
      box.style.display = "block";
      await loadAdminFees();
      await loadAdminSummary();
    } catch (_) {
      showError("Network error generating monthly fees.");
    }
  }

  async function submitFeeStructure(e) {
    e.preventDefault();
    showError("");
    const classID = Number(document.getElementById("fs-class-id").value);
    const monthlyAmount = Number(document.getElementById("fs-amount").value);
    const dueDay = Number(document.getElementById("fs-due-day").value);
    const isActive = document.getElementById("fs-active").value === "true";

    try {
      const res = await Auth.fetchWithAuth("/api/fee-structures", {
        method: "PUT",
        body: JSON.stringify({ class_id: classID, monthly_amount: monthlyAmount, due_day: dueDay, is_active: isActive }),
      });
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Failed saving fee structure.");
        return;
      }
      toast("Fee structure saved", "success");
      await loadAdminStructures();
    } catch (_) {
      showError("Network error saving fee structure.");
    }
  }

  async function submitCashPayment(e) {
    e.preventDefault();
    showError("");
    const studentID = Number(document.getElementById("cash-student-id").value);
    const feeIDs = document.getElementById("cash-fee-ids").value
      .split(",")
      .map((s) => Number(s.trim()))
      .filter((n) => n > 0);
    const amount = Number(document.getElementById("cash-amount").value || 0);
    const note = document.getElementById("cash-note").value.trim();

    try {
      const res = await Auth.fetchWithAuth("/api/payments/cash", {
        method: "POST",
        body: JSON.stringify({ student_id: studentID, fee_ids: feeIDs, amount, note }),
      });
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Cash payment recording failed.");
        return;
      }
      toast(`Issued receipt ${data.receipt?.receipt_number || ""}`, "success");
      await loadAdminWorkspace();
    } catch (_) {
      showError("Network error recording cash payment.");
    }
  }

  async function submitVoidReceipt(e) {
    e.preventDefault();
    showError("");
    const num = document.getElementById("void-receipt-number").value.trim();
    const reason = document.getElementById("void-reason").value.trim();
    try {
      const res = await Auth.fetchWithAuth(`/api/receipts/${encodeURIComponent(num)}/void`, {
        method: "POST",
        body: JSON.stringify({ reason }),
      });
      const data = await res.json();
      if (!res.ok) {
        showError(data.error || "Void failed.");
        return;
      }
      toast(`Receipt ${num} voided and fee reversed`, "success");
      await loadAdminWorkspace();
    } catch (_) {
      showError("Network error voiding receipt.");
    }
  }

  async function loadAdminPayments() {
    const p = new URLSearchParams();
    const st = document.getElementById("adm-pay-status")?.value;
    const m = document.getElementById("adm-pay-method")?.value;
    const q = document.getElementById("adm-pay-q")?.value;
    if (st) p.set("status", st);
    if (m) p.set("method", m);
    if (q) p.set("q", q);
    p.set("limit", "30");

    try {
      const res = await Auth.fetchWithAuth(`/api/payments?${p.toString()}`);
      const data = await res.json();
      if (!res.ok) return;

      const tbody = document.getElementById("adm-payments-tbody");
      clearChildren(tbody);
      const rows = data.items || [];
      if (!rows.length) {
        const tr = el("tr");
        const td = el("td", "text-muted", "No payment records found.");
        td.colSpan = 6;
        tr.appendChild(td);
        tbody.appendChild(tr);
        return;
      }
      rows.forEach((pay) => {
        const tr = el("tr");
        tr.appendChild(el("td", "", pay.payment_ref));
        const stName = pay.student?.user?.name ? `${pay.student.user.name} (${pay.student.roll_number || ""})` : `Student #${pay.student_id}`;
        tr.appendChild(el("td", "", stName));
        tr.appendChild(el("td", "", `${pay.method} (${pay.mode})`));
        tr.appendChild(el("td", "", formatBDT(pay.amount)));
        const tdS = el("td");
        tdS.appendChild(el("span", badgeClassForStatus(pay.status), pay.status));
        tr.appendChild(tdS);
        const tdAct = el("td");
        if (pay.status === "success") {
          const detailBtn = el("button", "btn btn-outline btn-sm", "Fetch Receipt");
          detailBtn.type = "button";
          detailBtn.addEventListener("click", async () => {
            const dRes = await Auth.fetchWithAuth(`/api/payments/${encodeURIComponent(pay.payment_ref)}`);
            const dJson = await dRes.json();
            if (dRes.ok && dJson.receipt_number) {
              document.getElementById("void-receipt-number").value = dJson.receipt_number;
              await downloadWithAuth(`/api/receipts/${encodeURIComponent(dJson.receipt_number)}/pdf`, `receipt-${dJson.receipt_number}.pdf`);
            }
          });
          tdAct.appendChild(detailBtn);
        } else {
          tdAct.textContent = pay.failure_reason || "-";
        }
        tr.appendChild(tdAct);
        tbody.appendChild(tr);
      });
    } catch (_) {}
  }
})();
