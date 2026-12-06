(() => {
  "use strict";

  let currentUser = null;
  let lookups = { classes: [], subjects: [], exams: [], students: [] };
  let searchTimer = null;

  function el(tag, className, text) {
    const n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }

  function clearNode(node) {
    while (node && node.firstChild) node.removeChild(node.firstChild);
  }

  function showToast(msg, isErr = false) {
    const t = document.getElementById("res-toast");
    if (!t) return;
    if (!msg) {
      t.style.display = "none";
      return;
    }
    t.className = isErr ? "alert-box alert-error" : "alert-box alert-info";
    t.textContent = msg;
    t.style.display = "block";
    setTimeout(() => {
      t.style.display = "none";
    }, 4000);
  }

  function calcScale50(obtained, full) {
    if (!full || full <= 0 || obtained < 0) return { grade: "F", gp: 0 };
    const pct = (obtained / full) * 100;
    if (pct >= 80) return { grade: "A+", gp: 5.0 };
    if (pct >= 70) return { grade: "A", gp: 4.0 };
    if (pct >= 60) return { grade: "A-", gp: 3.5 };
    if (pct >= 50) return { grade: "B", gp: 3.0 };
    if (pct >= 40) return { grade: "C", gp: 2.0 };
    if (pct >= 33) return { grade: "D", gp: 1.0 };
    return { grade: "F", gp: 0.0 };
  }

  function updateMarksPreview() {
    const obt = parseFloat(document.getElementById("mk-obtained")?.value || "0");
    const full = parseFloat(document.getElementById("mk-full")?.value || "100");
    const { grade, gp } = calcScale50(obt, full);
    const out = document.getElementById("mk-preview-grade");
    if (out) out.textContent = `${grade} (${gp.toFixed(2)})`;
  }

  function fillSelect(sel, items, defaultLabel, labelFn) {
    if (!sel) return;
    const prev = sel.value;
    clearNode(sel);
    if (defaultLabel !== null) {
      const opt = el("option", "", defaultLabel);
      opt.value = "";
      sel.appendChild(opt);
    }
    (items || []).forEach((it) => {
      const opt = el("option", "", labelFn(it));
      opt.value = String(it.id);
      sel.appendChild(opt);
    });
    if (prev) sel.value = prev;
  }

  async function loadLookups() {
    const res = await Auth.fetchWithAuth("/api/results/lookups");
    if (!res.ok) return;
    lookups = await res.json();

    fillSelect(document.getElementById("res-filter-class"), lookups.classes, "All Classes", (c) => c.name);
    fillSelect(document.getElementById("res-filter-exam"), lookups.exams, "All Exams", (e) => `${e.name} (${e.session})`);
    fillSelect(document.getElementById("res-filter-subject"), lookups.subjects, "All Subjects", (s) => s.name);

    fillSelect(document.getElementById("ex-class"), lookups.classes, null, (c) => c.name);
    fillSelect(document.getElementById("mk-exam"), lookups.exams, null, (e) => `${e.name} (${e.session})`);
    fillSelect(document.getElementById("mk-student"), lookups.students, null, (s) => `${s.name} (Roll ${s.roll_number})`);
    fillSelect(document.getElementById("mk-subject"), lookups.subjects, null, (s) => s.name);

    const exEl = document.getElementById("res-stat-exams");
    if (exEl) exEl.textContent = String((lookups.exams || []).length);
  }

  async function loadResults() {
    const params = new URLSearchParams();
    const cid = document.getElementById("res-filter-class")?.value || "";
    const eid = document.getElementById("res-filter-exam")?.value || "";
    const sid = document.getElementById("res-filter-subject")?.value || "";
    const q = document.getElementById("res-search")?.value?.trim() || "";
    if (cid) params.set("class_id", cid);
    if (eid) params.set("exam_id", eid);
    if (sid) params.set("subject_id", sid);
    if (q) params.set("search", q);

    const res = await Auth.fetchWithAuth(`/api/results?${params.toString()}`);
    const body = document.getElementById("res-table-body");
    if (!res.ok) {
      clearNode(body);
      const tr = el("tr");
      const td = el("td", "empty-state", "Failed to load exam results.");
      td.colSpan = 8;
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }

    const data = await res.json();
    const rows = data.results || [];

    const recEl = document.getElementById("res-stat-records");
    const passEl = document.getElementById("res-stat-pass");
    const gpaEl = document.getElementById("res-stat-gpa");
    if (recEl) recEl.textContent = String(rows.length);

    if (rows.length > 0) {
      let passed = 0;
      let sumGP = 0;
      rows.forEach((r) => {
        if (r.grade !== "F") passed++;
        sumGP += Number(r.grade_point || 0);
      });
      if (passEl) passEl.textContent = `${Math.round((passed / rows.length) * 100)}%`;
      if (gpaEl) gpaEl.textContent = (sumGP / rows.length).toFixed(2);
    } else {
      if (passEl) passEl.textContent = "0%";
      if (gpaEl) gpaEl.textContent = "0.00";
    }

    clearNode(body);
    if (rows.length === 0) {
      const tr = el("tr");
      const td = el("td", "empty-state", "No exam result records found.");
      td.colSpan = 8;
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }

    rows.forEach((rw) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", `${rw.student_name}${rw.class_name ? ` (${rw.class_name})` : ""}`));
      tr.appendChild(el("td", "", rw.roll_number));
      tr.appendChild(el("td", "", `${rw.exam_name} (${rw.session})`));
      tr.appendChild(el("td", "", rw.subject_name));
      tr.appendChild(el("td", "", `${rw.marks_obtained} / ${rw.full_marks} (${rw.percentage}%)`));

      const tdGrade = el("td");
      const badgeCls = rw.grade === "F" ? "badge badge-danger" : "badge badge-success";
      tdGrade.appendChild(el("span", badgeCls, rw.grade));
      tr.appendChild(tdGrade);

      tr.appendChild(el("td", "", Number(rw.grade_point || 0).toFixed(2)));

      if (currentUser?.role === "admin") {
        const tdAct = el("td");
        tdAct.style.textAlign = "right";
        const btnDel = el("button", "btn btn-outline btn-sm", "Delete");
        btnDel.type = "button";
        btnDel.addEventListener("click", async () => {
          const delRes = await Auth.fetchWithAuth(`/api/results/${rw.id}`, { method: "DELETE" });
          if (delRes.ok) {
            showToast("Result entry deleted.");
            await loadResults();
          } else {
            showToast("Failed deleting result entry.", true);
          }
        });
        tdAct.appendChild(btnDel);
        tr.appendChild(tdAct);
      }
      body.appendChild(tr);
    });
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    currentUser = user;

    if (user.role === "gate_staff") {
      const notice = document.getElementById("res-access-notice");
      notice.textContent = "Access Denied: Exams & Results is unavailable for gate_staff accounts.";
      notice.style.display = "block";
      document.getElementById("res-workspace").style.display = "none";
      return;
    }

    if (user.role === "admin" || user.role === "teacher") {
      document.getElementById("res-staff-actions").style.display = "flex";
    }
    if (user.role === "admin") {
      document.getElementById("res-th-actions").style.display = "table-cell";
    }
    if (user.role === "student") {
      document.getElementById("res-search").style.display = "none";
      document.getElementById("res-filter-class").style.display = "none";
    }

    ["res-filter-class", "res-filter-exam", "res-filter-subject"].forEach((id) => {
      document.getElementById(id)?.addEventListener("change", loadResults);
    });
    document.getElementById("res-search")?.addEventListener("input", () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(loadResults, 220);
    });
    document.getElementById("res-btn-reset")?.addEventListener("click", () => {
      document.getElementById("res-search").value = "";
      document.getElementById("res-filter-class").value = "";
      document.getElementById("res-filter-exam").value = "";
      document.getElementById("res-filter-subject").value = "";
      loadResults();
    });

    const exModal = document.getElementById("exam-modal-backdrop");
    const mkModal = document.getElementById("marks-modal-backdrop");
    document.getElementById("btn-open-exam-modal")?.addEventListener("click", () => exModal.classList.add("open"));
    document.getElementById("btn-close-exam-modal")?.addEventListener("click", () => exModal.classList.remove("open"));
    document.getElementById("btn-cancel-exam-modal")?.addEventListener("click", () => exModal.classList.remove("open"));

    document.getElementById("btn-open-marks-modal")?.addEventListener("click", () => {
      updateMarksPreview();
      mkModal.classList.add("open");
    });
    document.getElementById("btn-close-marks-modal")?.addEventListener("click", () => mkModal.classList.remove("open"));
    document.getElementById("btn-cancel-marks-modal")?.addEventListener("click", () => mkModal.classList.remove("open"));
    document.getElementById("mk-obtained")?.addEventListener("input", updateMarksPreview);
    document.getElementById("mk-full")?.addEventListener("input", updateMarksPreview);

    document.getElementById("exam-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const payload = {
        name: document.getElementById("ex-name").value.trim(),
        type: document.getElementById("ex-type").value,
        class_id: Number(document.getElementById("ex-class").value),
        session: document.getElementById("ex-session").value.trim(),
        start_date: document.getElementById("ex-start").value,
        end_date: document.getElementById("ex-end").value,
      };
      const res = await Auth.fetchWithAuth("/api/results/exams", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        showToast(data.error || "Failed creating exam.", true);
        return;
      }
      exModal.classList.remove("open");
      document.getElementById("exam-form").reset();
      document.getElementById("ex-session").value = "2026";
      showToast(`Exam "${data.exam?.name || payload.name}" created.`);
      await loadLookups();
    });

    document.getElementById("marks-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const payload = {
        exam_id: Number(document.getElementById("mk-exam").value),
        student_id: Number(document.getElementById("mk-student").value),
        subject_id: Number(document.getElementById("mk-subject").value),
        marks_obtained: Number(document.getElementById("mk-obtained").value),
        full_marks: Number(document.getElementById("mk-full").value),
      };
      const res = await Auth.fetchWithAuth("/api/results", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        showToast(data.error || "Failed saving marks.", true);
        return;
      }
      mkModal.classList.remove("open");
      showToast(`Marks saved: Grade ${data.result?.grade} (GPA ${Number(data.result?.grade_point || 0).toFixed(2)}).`);
      await loadResults();
    });

    await loadLookups();
    await loadResults();
  });
})();
