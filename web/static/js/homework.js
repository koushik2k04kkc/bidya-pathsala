(() => {
  "use strict";

  let currentUser = null;
  let activeView = "student"; // "teacher" | "student"
  let lookups = { classes: [], subjects: [], students: [] };
  let activeSubmitAssignID = 0;
  let activeGradeAssign = null;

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
    const t = document.getElementById("hw-toast");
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

  function isSafeAttachmentURL(url) {
    return typeof url === "string" && (url.startsWith("/static/uploads/") || url.startsWith("https://") || url.startsWith("http://"));
  }

  function renderAttachmentBlock(url, label) {
    if (!isSafeAttachmentURL(url)) return null;
    const wrap = el("div");
    wrap.style.marginTop = "0.5rem";
    const isImg = /\.(png|jpe?g|webp)$/i.test(url);
    const link = el("a", "", "");
    link.href = url;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    if (isImg) {
      const img = document.createElement("img");
      img.src = url;
      img.alt = label || "Attachment";
      img.style.maxWidth = "100%";
      img.style.maxHeight = "140px";
      img.style.borderRadius = "6px";
      img.style.display = "block";
      img.style.marginBottom = "0.25rem";
      img.style.border = "1px solid var(--border, #e2e8f0)";
      link.appendChild(img);
    }
    link.appendChild(el("span", "text-muted", label || "View Attachment"));
    wrap.appendChild(link);
    return wrap;
  }

  async function uploadHomeworkImage(fileInputId) {
    const inp = document.getElementById(fileInputId);
    const file = inp && inp.files ? inp.files[0] : null;
    if (!file) return "";
    const fd = new FormData();
    fd.append("file", file);
    const token = typeof Auth !== "undefined" && Auth.getToken ? Auth.getToken() : "";
    const res = await fetch("/api/homework/upload", {
      method: "POST",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: fd,
    });
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || "Image upload failed");
    }
    return data.url || "";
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

  function switchView(view) {
    activeView = view;
    document.querySelectorAll(".hw-tab-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-view") === view);
    });
    const isStaff = currentUser && (currentUser.role === "admin" || currentUser.role === "teacher");
    document.getElementById("hw-panel-teacher").style.display = view === "teacher" && isStaff ? "block" : "none";
    document.getElementById("hw-panel-student").style.display = view === "student" ? "block" : "none";
    document.getElementById("hw-preview-student-wrap").style.display = view === "student" && isStaff ? "flex" : "none";
    document.getElementById("hw-filter-class").style.display = view === "teacher" && isStaff ? "block" : (isStaff ? "block" : "none");
    loadAssignments();
  }

  async function loadLookups() {
    const res = await Auth.fetchWithAuth("/api/homework/lookups");
    if (!res.ok) return;
    lookups = await res.json();

    fillSelect(document.getElementById("hw-filter-class"), lookups.classes, "All Classes", (c) => c.name);
    fillSelect(document.getElementById("hw-filter-subject"), lookups.subjects, "All Subjects", (s) => s.name);
    fillSelect(document.getElementById("hw-in-class"), lookups.classes, null, (c) => c.name);
    fillSelect(document.getElementById("hw-in-subject"), lookups.subjects, null, (s) => s.name);

    if (lookups.students && lookups.students.length > 0) {
      fillSelect(document.getElementById("hw-preview-student"), lookups.students, null, (s) => `${s.name} (Roll ${s.roll_number})`);
    }
  }

  async function loadAssignments() {
    const params = new URLSearchParams();
    const cid = document.getElementById("hw-filter-class")?.value || "";
    const sid = document.getElementById("hw-filter-subject")?.value || "";
    const typ = document.getElementById("hw-filter-type")?.value || "";
    if (cid) params.set("class_id", cid);
    if (sid) params.set("subject_id", sid);
    if (typ) params.set("type", typ);

    const isStaff = currentUser && (currentUser.role === "admin" || currentUser.role === "teacher");
    const previewSID = isStaff ? document.getElementById("hw-preview-student")?.value || "" : "";
    if (previewSID) params.set("preview_student_id", previewSID);

    const res = await Auth.fetchWithAuth(`/api/homework?${params.toString()}`);
    if (!res.ok) return;
    const data = await res.json();
    const list = data.assignments || [];

    updateKPIs(list);
    if (activeView === "teacher" && isStaff) {
      renderTeacherTable(list);
    } else {
      renderStudentGrid(list);
    }
  }

  function updateKPIs(list) {
    const totalEl = document.getElementById("hw-kpi-total");
    const subEl = document.getElementById("hw-kpi-sub");
    const gradEl = document.getElementById("hw-kpi-graded");
    const overEl = document.getElementById("hw-kpi-overdue");
    const kpi2Lbl = document.getElementById("hw-kpi2-label");
    const kpi3Lbl = document.getElementById("hw-kpi3-label");

    totalEl.textContent = String(list.length);
    let overdue = 0;
    if (activeView === "teacher") {
      kpi2Lbl.textContent = "Submissions";
      kpi3Lbl.textContent = "Graded";
      let subs = 0;
      let graded = 0;
      list.forEach((a) => {
        subs += Number(a.submitted_count || 0);
        graded += Number(a.graded_count || 0);
        if (a.is_overdue) overdue++;
      });
      subEl.textContent = String(subs);
      gradEl.textContent = String(graded);
    } else {
      kpi2Lbl.textContent = "Submitted";
      kpi3Lbl.textContent = "Graded";
      let mySub = 0;
      let myGraded = 0;
      list.forEach((a) => {
        if (a.my_status === "submitted" || a.my_status === "graded") mySub++;
        if (a.my_status === "graded") myGraded++;
        if (a.is_overdue && a.my_status === "pending") overdue++;
      });
      subEl.textContent = String(mySub);
      gradEl.textContent = String(myGraded);
    }
    overEl.textContent = String(overdue);
  }

  function renderTeacherTable(list) {
    const tbody = document.getElementById("hw-teacher-tbody");
    clearNode(tbody);
    if (list.length === 0) {
      const tr = el("tr");
      const td = el("td", "empty-state", "No homework or assignments created yet. Click \"Assign Homework\" to add one.");
      td.colSpan = 7;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }

    list.forEach((a) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", a.title));
      tr.appendChild(el("td", "", a.type === "assignment" ? "Assignment" : "Homework"));
      tr.appendChild(el("td", "", `${a.class_name} • ${a.subject_name}`));
      tr.appendChild(el("td", "", `${a.due_date}${a.is_overdue ? " (Overdue)" : ""}`));
      tr.appendChild(el("td", "", `${a.submitted_count} / ${a.class_student_count}`));
      tr.appendChild(el("td", "", String(a.graded_count)));

      const tdAct = el("td");
      tdAct.style.textAlign = "right";
      tdAct.style.display = "flex";
      tdAct.style.justifyContent = "flex-end";
      tdAct.style.gap = "0.4rem";

      const btnGrade = el("button", "btn btn-outline btn-sm", "Submissions");
      btnGrade.type = "button";
      btnGrade.addEventListener("click", () => openGradeModal(a));
      tdAct.appendChild(btnGrade);

      const btnDel = el("button", "btn btn-outline btn-sm", "Delete");
      btnDel.type = "button";
      btnDel.addEventListener("click", async () => {
        const delRes = await Auth.fetchWithAuth(`/api/homework/${a.id}`, { method: "DELETE" });
        if (delRes.ok) {
          showToast("Assignment deleted.");
          await loadAssignments();
        }
      });
      tdAct.appendChild(btnDel);

      tr.appendChild(tdAct);
      tbody.appendChild(tr);
    });
  }

  function renderStudentGrid(list) {
    const grid = document.getElementById("hw-student-grid");
    clearNode(grid);
    if (list.length === 0) {
      grid.appendChild(el("div", "card empty-state", "No homework or assignments found."));
      return;
    }

    list.forEach((a) => {
      const card = el("div", "hw-card");
      const top = el("div");

      const head = el("div", "hw-card-head");
      head.appendChild(el("h3", "hw-card-title", a.title));
      const status = a.my_status || "pending";
      const badgeCls = status === "graded" ? "badge badge-success" : status === "submitted" ? "badge badge-warning" : (a.is_overdue ? "badge badge-danger" : "badge badge-muted");
      const badgeLabel = status === "graded" ? "Graded" : status === "submitted" ? "Submitted" : (a.is_overdue ? "Overdue" : "Pending");
      head.appendChild(el("span", badgeCls, badgeLabel));
      top.appendChild(head);

      const meta = el("div", "hw-meta");
      meta.appendChild(el("span", "", `${a.class_name} • ${a.subject_name}`));
      meta.appendChild(el("span", "", `Due: ${a.due_date}`));
      meta.appendChild(el("span", "", `Max: ${a.max_marks}`));
      top.appendChild(meta);

      if (a.description) {
        const desc = el("p", "hw-desc", a.description);
        desc.style.marginTop = "0.55rem";
        top.appendChild(desc);
      }

      if (a.attachment_url) {
        const attNode = renderAttachmentBlock(a.attachment_url, "Question Image / Attachment");
        if (attNode) top.appendChild(attNode);
      }

      if (status === "submitted" || status === "graded") {
        const box = el("div", "hw-feedback-box");
        box.style.marginTop = "0.65rem";
        box.appendChild(el("div", "", `Your Submission: ${a.my_submission_text || "(Image / Attachment)"}`));
        if (a.my_attachment_url) {
          const myAtt = renderAttachmentBlock(a.my_attachment_url, "Your Uploaded Photo");
          if (myAtt) box.appendChild(myAtt);
        }
        if (status === "graded") {
          const scoreLine = el("div", "", `Marks: ${a.my_marks_awarded} / ${a.max_marks}${a.my_feedback ? ` — Feedback: ${a.my_feedback}` : ""}`);
          scoreLine.style.fontWeight = "600";
          scoreLine.style.marginTop = "0.3rem";
          box.appendChild(scoreLine);
        }
        top.appendChild(box);
      }

      card.appendChild(top);

      if (status !== "graded") {
        const btnSub = el("button", "btn btn-sm btn-primary", status === "submitted" ? "Update Submission" : "Submit Work");
        btnSub.type = "button";
        btnSub.addEventListener("click", () => {
          activeSubmitAssignID = a.id;
          document.getElementById("hw-submit-title").textContent = `Submit: ${a.title}`;
          document.getElementById("hw-sub-text").value = a.my_submission_text || "";
          document.getElementById("hw-sub-url").value = a.my_attachment_url || "";
          document.getElementById("hw-submit-modal").classList.add("open");
        });
        card.appendChild(btnSub);
      }

      grid.appendChild(card);
    });
  }

  async function openGradeModal(a) {
    activeGradeAssign = a;
    document.getElementById("hw-grade-title").textContent = `Submissions — ${a.title} (Max ${a.max_marks})`;
    const tbody = document.getElementById("hw-grade-tbody");
    clearNode(tbody);
    tbody.appendChild(el("tr", "", ""));
    document.getElementById("hw-grade-modal").classList.add("open");

    const res = await Auth.fetchWithAuth(`/api/homework/${a.id}/submissions`);
    clearNode(tbody);
    if (!res.ok) {
      const tr = el("tr");
      const td = el("td", "empty-state", "Failed loading submissions.");
      td.colSpan = 4;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }
    const data = await res.json();
    const rows = data.submissions || [];
    if (rows.length === 0) {
      const tr = el("tr");
      const td = el("td", "empty-state", "No students enrolled in this class.");
      td.colSpan = 4;
      tr.appendChild(td);
      tbody.appendChild(tr);
      return;
    }

    rows.forEach((rw) => {
      const tr = el("tr");
      tr.appendChild(el("td", "", `${rw.student_name} (${rw.roll_number})`));
      const stCls = rw.status === "graded" ? "badge badge-success" : rw.status === "submitted" ? "badge badge-warning" : "badge badge-muted";
      const tdSt = el("td");
      tdSt.appendChild(el("span", stCls, rw.status));
      tr.appendChild(tdSt);

      const tdSub = el("td");
      tdSub.appendChild(el("div", "", rw.submission_text || (rw.attachment_url ? "(Image / Attachment)" : "Not submitted yet")));
      if (rw.attachment_url) {
        const subAtt = renderAttachmentBlock(rw.attachment_url, "Submitted Photo / Link");
        if (subAtt) tdSub.appendChild(subAtt);
      }
      tr.appendChild(tdSub);

      const tdGrade = el("td");
      if (rw.submission_id > 0) {
        const wrap = el("div");
        wrap.style.display = "flex";
        wrap.style.gap = "0.35rem";
        wrap.style.flexWrap = "wrap";
        const inpM = el("input", "form-input");
        inpM.type = "number";
        inpM.min = "0";
        inpM.max = String(a.max_marks);
        inpM.step = "0.5";
        inpM.style.width = "76px";
        inpM.placeholder = "Marks";
        if (rw.marks_awarded !== undefined && rw.marks_awarded !== null) inpM.value = String(rw.marks_awarded);

        const inpF = el("input", "form-input");
        inpF.type = "text";
        inpF.style.width = "140px";
        inpF.placeholder = "Feedback";
        inpF.value = rw.teacher_feedback || "";

        const btnSave = el("button", "btn btn-sm btn-primary", "Grade");
        btnSave.type = "button";
        btnSave.addEventListener("click", async () => {
          const gRes = await Auth.fetchWithAuth(`/api/homework/submissions/${rw.submission_id}/grade`, {
            method: "POST",
            body: JSON.stringify({
              marks_awarded: Number(inpM.value),
              teacher_feedback: inpF.value.trim(),
            }),
          });
          if (gRes.ok) {
            showToast(`Graded ${rw.student_name}.`);
            await openGradeModal(a);
            await loadAssignments();
          } else {
            const errD = await gRes.json();
            showToast(errD.error || "Failed saving grade.", true);
          }
        });
        wrap.appendChild(inpM);
        wrap.appendChild(inpF);
        wrap.appendChild(btnSave);
        tdGrade.appendChild(wrap);
      } else {
        tdGrade.textContent = "-";
      }
      tr.appendChild(tdGrade);
      tbody.appendChild(tr);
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
      const n = document.getElementById("hw-access-notice");
      n.textContent = "Access Denied: Homework & Assignment Tracker is unavailable for gate_staff accounts.";
      n.style.display = "block";
      document.getElementById("hw-workspace").style.display = "none";
      return;
    }

    const isStaff = user.role === "admin" || user.role === "teacher";
    if (isStaff) {
      document.getElementById("hw-staff-actions").style.display = "block";
      document.getElementById("tab-teacher-view").style.display = "inline-flex";
    }

    document.querySelectorAll(".hw-tab-btn").forEach((btn) => {
      btn.addEventListener("click", () => switchView(btn.getAttribute("data-view")));
    });

    ["hw-filter-class", "hw-filter-subject", "hw-filter-type", "hw-preview-student"].forEach((id) => {
      document.getElementById(id)?.addEventListener("change", loadAssignments);
    });
    document.getElementById("hw-btn-reset")?.addEventListener("click", () => {
      document.getElementById("hw-filter-class").value = "";
      document.getElementById("hw-filter-subject").value = "";
      document.getElementById("hw-filter-type").value = "";
      loadAssignments();
    });

    const createModal = document.getElementById("hw-create-modal");
    document.getElementById("btn-open-hw-create")?.addEventListener("click", () => {
      const d = new Date(Date.now() + 3 * 86400000).toISOString().slice(0, 10);
      if (!document.getElementById("hw-in-due").value) document.getElementById("hw-in-due").value = d;
      createModal.classList.add("open");
    });
    document.getElementById("btn-close-hw-create")?.addEventListener("click", () => createModal.classList.remove("open"));
    document.getElementById("btn-cancel-hw-create")?.addEventListener("click", () => createModal.classList.remove("open"));

    const submitModal = document.getElementById("hw-submit-modal");
    document.getElementById("btn-close-hw-submit")?.addEventListener("click", () => submitModal.classList.remove("open"));
    document.getElementById("btn-cancel-hw-submit")?.addEventListener("click", () => submitModal.classList.remove("open"));
    document.getElementById("btn-close-hw-grade")?.addEventListener("click", () => document.getElementById("hw-grade-modal").classList.remove("open"));

    document.getElementById("hw-create-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      let attachmentURL = "";
      try {
        attachmentURL = await uploadHomeworkImage("hw-in-file");
      } catch (err) {
        showToast(err.message || "Image upload failed.", true);
        return;
      }
      const payload = {
        title: document.getElementById("hw-in-title").value.trim(),
        type: document.getElementById("hw-in-type").value,
        class_id: Number(document.getElementById("hw-in-class").value),
        subject_id: Number(document.getElementById("hw-in-subject").value),
        due_date: document.getElementById("hw-in-due").value,
        max_marks: Number(document.getElementById("hw-in-marks").value),
        description: document.getElementById("hw-in-desc").value.trim(),
        attachment_url: attachmentURL,
      };
      const res = await Auth.fetchWithAuth("/api/homework", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        showToast(data.error || "Failed creating assignment.", true);
        return;
      }
      createModal.classList.remove("open");
      document.getElementById("hw-create-form").reset();
      document.getElementById("hw-in-marks").value = "20";
      showToast(`Assigned "${data.assignment?.title || payload.title}".`);
      await loadAssignments();
    });

    document.getElementById("hw-submit-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      let uploadedURL = "";
      try {
        uploadedURL = await uploadHomeworkImage("hw-sub-file");
      } catch (err) {
        showToast(err.message || "Image upload failed.", true);
        return;
      }
      const urlVal = uploadedURL || document.getElementById("hw-sub-url").value.trim();
      const payload = {
        submission_text: document.getElementById("hw-sub-text").value.trim(),
        attachment_url: urlVal,
      };
      if (isStaff) {
        payload.student_id = Number(document.getElementById("hw-preview-student")?.value || 0);
      }
      const res = await Auth.fetchWithAuth(`/api/homework/${activeSubmitAssignID}/submit`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        showToast(data.error || "Failed submitting homework.", true);
        return;
      }
      submitModal.classList.remove("open");
      document.getElementById("hw-sub-file").value = "";
      showToast("Homework submitted successfully!");
      await loadAssignments();
    });

    await loadLookups();
    switchView(isStaff ? "teacher" : "student");
  });
})();
