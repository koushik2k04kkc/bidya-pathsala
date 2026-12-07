/**
 * Exam Seating Plan Generator Client Logic
 */

let currentUser = null;
let currentPlanData = null; // { plan, stats, halls }
let activeHallIndex = 0;
let availableExams = [];
let availableClasses = [];
let availableHalls = [];

document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  currentUser = user;

  if (user.role === "student") {
    document.getElementById("student-view-card").style.display = "block";
    await setupStudentView();
  } else {
    // Teacher or Admin
    document.getElementById("seating-generator-card").style.display = "block";
    if (user.role === "admin") {
      document.getElementById("admin-hall-nav").style.display = "block";
    }
    await setupAdminView();
  }
});

// --- Student View Logic ---
async function setupStudentView() {
  const select = document.getElementById("student-exam-select");
  try {
    const res = await Auth.fetchWithAuth("/api/seating-plan/lookups");
    if (res.ok) {
      const data = await res.json();
      const exams = data.exams || [];
      select.innerHTML = '<option value="">-- Select an Exam --</option>';
      exams.forEach((e) => {
        const opt = document.createElement("option");
        opt.value = e.id;
        opt.textContent = `${e.name} (${e.class_name || "General"} - ${e.session})`;
        select.appendChild(opt);
      });
      if (exams.length > 0) {
        // First try resolving the student's latest published seat across exams
        const autoRes = await Auth.fetchWithAuth("/api/seating-plan/mine");
        if (autoRes.ok) {
          const seatData = await autoRes.json();
          if (seatData.exam_id) select.value = String(seatData.exam_id);
          renderStudentSeatCard(seatData);
        } else {
          select.value = exams[0].id;
          await loadStudentSeat(exams[0].id);
        }
      }
    }
  } catch {
    // Ignore lookup fetch error
  }

  select.addEventListener("change", (e) => {
    if (e.target.value) {
      loadStudentSeat(e.target.value);
    } else {
      document.getElementById("student-seat-display").style.display = "none";
      document.getElementById("student-seat-empty").style.display = "none";
    }
  });
}

function renderStudentSeatCard(data) {
  const displayCard = document.getElementById("student-seat-display");
  const emptyCard = document.getElementById("student-seat-empty");
  emptyCard.style.display = "none";
  displayCard.style.display = "flex";

  document.getElementById("student-display-exam-name").textContent = data.exam_name || "Examination";
  document.getElementById("student-display-hall").textContent = data.hall_name || "Hall";
  document.getElementById("student-display-seat").textContent = `Seat ${data.seat_label}`;
  const secPart = data.section_name ? ` (${data.section_name})` : "";
  document.getElementById("student-display-meta").textContent =
    `Candidate: ${data.student_name || ""} | Roll: ${data.roll_number || "-"} | ${data.class_name || ""}${secPart}`;
}

async function loadStudentSeat(examID) {
  showError("");
  const displayCard = document.getElementById("student-seat-display");
  const emptyCard = document.getElementById("student-seat-empty");

  try {
    const res = await Auth.fetchWithAuth(`/api/seating-plan/mine?exam_id=${examID}`);
    if (res.status === 404) {
      const err = await res.json().catch(() => ({}));
      displayCard.style.display = "none";
      emptyCard.style.display = "block";
      emptyCard.querySelector("p").textContent = err.error || "No published seating plan for this exam.";
      return;
    }
    if (!res.ok) {
      throw new Error(`Failed to load seat (${res.status})`);
    }

    const data = await res.json();
    renderStudentSeatCard(data);
  } catch (err) {
    showError(err.message);
  }
}

// --- Admin & Teacher Generator View Logic ---
async function setupAdminView() {
  await Promise.all([fetchLookups(), fetchHalls()]);

  // Exam change updates candidate count and capacity check
  document.getElementById("select-exam").addEventListener("change", (e) => {
    updateCapacityMetrics();
    checkExistingPlanForExam(e.target.value);
  });

  // Generator form submission
  document.getElementById("generator-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    await generateSeatingPlan(false);
  });

  // Regenerate button (forces different seed and replace=true)
  document.getElementById("btn-regenerate").addEventListener("click", async () => {
    document.getElementById("input-seed").value = Math.floor(Math.random() * 900000) + 100000;
    await generateSeatingPlan(true);
  });

  // Load existing plan button
  document.getElementById("btn-load-existing").addEventListener("click", async () => {
    const examID = document.getElementById("select-exam").value;
    if (examID) {
      await loadExistingPlan(examID);
    }
  });

  // Plan actions
  document.getElementById("btn-publish-plan").addEventListener("click", publishPlan);
  document.getElementById("btn-delete-plan").addEventListener("click", deletePlan);
  document.getElementById("btn-export-csv").addEventListener("click", exportCSV);
  document.getElementById("btn-print-hall").addEventListener("click", () => printHall(false));
  document.getElementById("btn-print-all").addEventListener("click", () => printHall(true));

  // Search filter inside seat grid
  document.getElementById("seat-search-input").addEventListener("input", (e) => {
    filterSeats(e.target.value.trim().toLowerCase());
  });
}

async function fetchLookups() {
  try {
    const res = await Auth.fetchWithAuth("/api/seating-plan/lookups");
    if (!res.ok) return;
    const data = await res.json();
    availableExams = data.exams || [];
    availableClasses = data.classes || [];

    const examSelect = document.getElementById("select-exam");
    examSelect.innerHTML = '<option value="">-- Choose Exam --</option>';

    availableExams.forEach((e) => {
      const opt = document.createElement("option");
      opt.value = e.id;
      opt.dataset.classId = e.class_id;
      opt.textContent = `${e.name} (${e.class_name || "General"} - ${e.session})`;
      examSelect.appendChild(opt);
    });

    if (availableExams.length > 0) {
      examSelect.value = availableExams[0].id;
      updateCapacityMetrics();
      checkExistingPlanForExam(availableExams[0].id);
    }
  } catch (err) {
    showError("Failed to fetch exam lookups: " + err.message);
  }
}

async function fetchHalls() {
  const container = document.getElementById("halls-checkbox-container");
  container.innerHTML = "";
  try {
    const res = await Auth.fetchWithAuth("/api/exam-halls");
    if (!res.ok) return;
    const data = await res.json();
    availableHalls = (data.halls || []).filter((h) => h.is_active);

    if (availableHalls.length === 0) {
      container.innerHTML = '<span style="color: var(--text-muted); font-size: 0.8125rem;">No active exam halls. Please add halls in Manage Exam Halls.</span>';
      return;
    }

    availableHalls.forEach((h) => {
      const label = document.createElement("label");
      label.className = "hall-checkbox-item";
      label.innerHTML = `
        <span style="display: flex; align-items: center; gap: 0.5rem;">
          <input type="checkbox" name="hall_id" value="${h.id}" data-capacity="${h.capacity}" checked>
          <strong>${escapeHTML(h.name)}</strong>
        </span>
        <span style="color: var(--text-muted);">${h.capacity} seats (${h.rows}&times;${h.columns})</span>
      `;
      label.querySelector("input").addEventListener("change", updateCapacityMetrics);
      container.appendChild(label);
    });

    updateCapacityMetrics();
  } catch (err) {
    showError("Failed to fetch exam halls: " + err.message);
  }
}

function getCandidateCountForSelectedExam() {
  const examSelect = document.getElementById("select-exam");
  const selectedOpt = examSelect.options[examSelect.selectedIndex];
  if (!selectedOpt || !selectedOpt.dataset.classId) return 0;
  const classID = parseInt(selectedOpt.dataset.classId, 10);
  const found = availableClasses.find((c) => c.id === classID);
  return found ? found.student_count : 0;
}

function updateCapacityMetrics() {
  const candidateCount = getCandidateCountForSelectedExam();
  document.getElementById("exam-student-count-hint").innerHTML = `Eligible candidates: <strong>${candidateCount}</strong>`;

  let totalSelectedCap = 0;
  const checkboxes = document.querySelectorAll('input[name="hall_id"]:checked');
  checkboxes.forEach((cb) => {
    totalSelectedCap += parseInt(cb.dataset.capacity, 10) || 0;
  });

  const indicatorBox = document.getElementById("capacity-indicator-box");
  const capacityText = document.getElementById("capacity-text");
  const statusBadge = document.getElementById("capacity-status-badge");

  capacityText.textContent = `Eligible Candidates: ${candidateCount} | Selected Hall Capacity: ${totalSelectedCap}`;

  if (totalSelectedCap >= candidateCount && candidateCount > 0) {
    indicatorBox.className = "capacity-indicator capacity-sufficient";
    statusBadge.textContent = "Sufficient Capacity";
  } else if (candidateCount === 0) {
    indicatorBox.className = "capacity-indicator capacity-sufficient";
    statusBadge.textContent = "Ready";
  } else {
    indicatorBox.className = "capacity-indicator capacity-insufficient";
    statusBadge.textContent = `Deficit: ${candidateCount - totalSelectedCap} Seats Needed`;
  }
}

async function checkExistingPlanForExam(examID) {
  if (!examID) return;
  const btnLoad = document.getElementById("btn-load-existing");
  const btnRegen = document.getElementById("btn-regenerate");
  btnLoad.style.display = "none";
  btnRegen.style.display = "none";

  try {
    const res = await Auth.fetchWithAuth(`/api/seating-plan?exam_id=${examID}`);
    if (res.ok) {
      btnLoad.style.display = "inline-flex";
      btnRegen.style.display = "inline-flex";
    }
  } catch {
    // Ignore
  }
}

async function loadExistingPlan(examID) {
  showError("");
  showSuccess("");
  try {
    const res = await Auth.fetchWithAuth(`/api/seating-plan?exam_id=${examID}`);
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || "No existing seating plan found");
    }
    const data = await res.json();
    currentPlanData = data;
    renderPlanResult();
    showSuccess("Loaded existing seating plan.");
  } catch (err) {
    showError(err.message);
  }
}

async function generateSeatingPlan(replace = false) {
  showError("");
  showSuccess("");

  const examID = parseInt(document.getElementById("select-exam").value, 10);
  if (!examID) {
    showError("Please select a target examination.");
    return;
  }

  const hallIDs = [];
  document.querySelectorAll('input[name="hall_id"]:checked').forEach((cb) => {
    hallIDs.push(parseInt(cb.value, 10));
  });

  if (hallIDs.length === 0) {
    showError("Please select at least one exam hall.");
    return;
  }

  const seedInput = document.getElementById("input-seed").value;
  const seed = seedInput ? parseInt(seedInput, 10) : 0;
  const strategy = document.getElementById("select-strategy").value;

  const payload = {
    exam_id: examID,
    hall_ids: hallIDs,
    seed: seed,
    strategy: strategy,
    replace: replace,
  };

  try {
    const res = await Auth.fetchWithAuth("/api/seating-plan", {
      method: "POST",
      body: JSON.stringify(payload),
    });

    if (res.status === 409) {
      if (confirm("A seating plan already exists for this exam. Do you want to replace it?")) {
        await generateSeatingPlan(true);
      }
      return;
    }

    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || `Generation failed (${res.status})`);
    }

    const data = await res.json();
    currentPlanData = data;
    renderPlanResult();
    showSuccess("Seating plan generated successfully!");

    document.getElementById("btn-regenerate").style.display = "inline-flex";
    document.getElementById("btn-load-existing").style.display = "inline-flex";
  } catch (err) {
    showError(err.message);
  }
}

function renderPlanResult() {
  if (!currentPlanData || !currentPlanData.plan) return;

  const plan = currentPlanData.plan;
  const stats = currentPlanData.stats || {};
  const halls = currentPlanData.halls || [];

  const resultsSection = document.getElementById("plan-results-section");
  resultsSection.style.display = "flex";

  // Title and Badges
  const examName = plan.exam ? plan.exam.name : `Exam #${plan.exam_id}`;
  document.getElementById("plan-exam-title").textContent = `Seating Plan: ${examName}`;

  const statusBadge = document.getElementById("plan-status-badge");
  statusBadge.textContent = plan.status === "published" ? "Published" : "Draft (Generated)";
  statusBadge.className = plan.status === "published" ? "badge-tag badge-koushik" : "badge-tag";

  document.getElementById("plan-seed-badge").textContent = `Seed: ${plan.seed}`;

  // Publish button state
  const publishBtn = document.getElementById("btn-publish-plan");
  if (plan.status === "published") {
    publishBtn.textContent = "✅ Published to Students";
    publishBtn.disabled = true;
    publishBtn.classList.replace("btn-success", "btn-secondary");
  } else {
    publishBtn.textContent = "📢 Publish to Students";
    publishBtn.disabled = false;
    publishBtn.classList.replace("btn-secondary", "btn-success");
  }

  // Stats
  let totalCandidates = 0;
  halls.forEach((h) => {
    totalCandidates += h.assigned_count;
  });
  document.getElementById("stat-total-students").textContent = stats.total_students || totalCandidates;
  document.getElementById("stat-halls-used").textContent = stats.halls_used || halls.length;

  const violationsEl = document.getElementById("stat-violations");
  const violations = stats.violations_remaining || 0;
  violationsEl.textContent = violations;
  violationsEl.style.color = violations > 0 ? "#dc2626" : "#16a34a";

  document.getElementById("stat-status").textContent = plan.status === "published" ? "Live" : "Draft";

  // Warning Banner
  const warningBanner = document.getElementById("plan-warning-banner");
  const warningText = document.getElementById("plan-warning-text");
  if (stats.warnings && stats.warnings.length > 0) {
    warningBanner.style.display = "flex";
    warningText.textContent = stats.warnings.join(" | ");
  } else if (stats.adjacency_unavoidable) {
    warningBanner.style.display = "flex";
    warningText.textContent = "Single class present: adjacent same-class seating is unavoidable.";
  } else {
    warningBanner.style.display = "none";
  }

  // Render Class Legend
  renderLegend(halls);

  // Render Hall Tabs and active grid
  activeHallIndex = 0;
  renderHallTabs(halls);
  renderActiveHallGrid(halls[0]);

  // Scroll smoothly to results
  resultsSection.scrollIntoView({ behavior: "smooth" });
}

function renderLegend(halls) {
  const legendContainer = document.getElementById("class-legend-container");
  legendContainer.innerHTML = "";

  const classMap = new Map();
  halls.forEach((h) => {
    (h.students || []).forEach((st) => {
      if (st.class_id) {
        classMap.set(st.class_id, st.class_name || `Class ${st.class_id}`);
      }
    });
  });

  classMap.forEach((className, classID) => {
    const item = document.createElement("div");
    item.className = "legend-item";
    const colorClass = getClassColorToken(classID);
    item.innerHTML = `
      <div class="legend-color-box ${colorClass}"></div>
      <span>${escapeHTML(className)}</span>
    `;
    legendContainer.appendChild(item);
  });
}

function getClassColorToken(classID) {
  const mod = (classID % 5) + 1;
  return `color-class-${mod}`;
}

function getClassBorderToken(classID) {
  const mod = (classID % 5) + 1;
  return `border-class-${mod}`;
}

function renderHallTabs(halls) {
  const tabsContainer = document.getElementById("hall-tabs-container");
  tabsContainer.innerHTML = "";

  halls.forEach((h, index) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `hall-tab-btn ${index === activeHallIndex ? "active" : ""}`;
    btn.textContent = `${h.hall_name} (${h.assigned_count}/${h.capacity})`;
    btn.addEventListener("click", () => {
      activeHallIndex = index;
      document.querySelectorAll(".hall-tab-btn").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      renderActiveHallGrid(halls[index]);
    });
    tabsContainer.appendChild(btn);
  });
}

function renderActiveHallGrid(hall) {
  const gridContainer = document.getElementById("hall-grid-container");
  gridContainer.innerHTML = "";
  if (!hall) return;

  const cols = hall.columns;
  gridContainer.style.gridTemplateColumns = `repeat(${cols}, minmax(120px, 1fr))`;

  const grid = hall.grid || [];
  grid.forEach((rowCells) => {
    rowCells.forEach((cell) => {
      const cellEl = document.createElement("div");
      cellEl.className = `seat-cell ${cell.is_occupied ? "" : "unoccupied"}`;
      cellEl.dataset.roll = (cell.roll_number || "").toLowerCase();
      cellEl.dataset.name = (cell.student_name || "").toLowerCase();

      if (cell.is_occupied) {
        const borderClass = getClassBorderToken(cell.class_id);
        const colorClass = getClassColorToken(cell.class_id);
        cellEl.classList.add(borderClass);

        cellEl.innerHTML = `
          <div class="seat-label">${cell.seat_label}</div>
          <div class="seat-roll">${escapeHTML(cell.roll_number)}</div>
          <div class="seat-name" title="${escapeHTML(cell.student_name)}">${escapeHTML(cell.student_name)}</div>
          <div><span class="seat-class-badge ${colorClass}">${escapeHTML(cell.class_name || "")}</span></div>
        `;

        cellEl.addEventListener("click", () => {
          alert(`Seat: ${cell.seat_label}\nHall: ${hall.hall_name}\nCandidate: ${cell.student_name}\nRoll: ${cell.roll_number}\nClass: ${cell.class_name || "N/A"}`);
        });
      } else {
        cellEl.innerHTML = `
          <div class="seat-label">${cell.seat_label}</div>
          <div style="font-size: 0.75rem; color: var(--text-muted); margin-top: 10px;">Empty</div>
        `;
      }

      gridContainer.appendChild(cellEl);
    });
  });
}

function filterSeats(query) {
  const cells = document.querySelectorAll(".seat-cell");
  cells.forEach((cell) => {
    if (!query) {
      cell.classList.remove("highlight-match");
      return;
    }
    const roll = cell.dataset.roll || "";
    const name = cell.dataset.name || "";
    if (roll.includes(query) || name.includes(query)) {
      cell.classList.add("highlight-match");
    } else {
      cell.classList.remove("highlight-match");
    }
  });
}

async function publishPlan() {
  if (!currentPlanData || !currentPlanData.plan) return;
  const planID = currentPlanData.plan.id;

  try {
    const res = await Auth.fetchWithAuth(`/api/seating-plan/${planID}/publish`, {
      method: "POST",
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || "Failed to publish plan");
    }
    showSuccess("Seating plan published successfully! Students can now view their assigned seats.");
    currentPlanData.plan.status = "published";
    renderPlanResult();
  } catch (err) {
    showError(err.message);
  }
}

async function deletePlan() {
  if (!currentPlanData || !currentPlanData.plan) return;
  const planID = currentPlanData.plan.id;

  if (!confirm("Are you sure you want to delete this seating plan? This action cannot be undone.")) {
    return;
  }

  try {
    const res = await Auth.fetchWithAuth(`/api/seating-plan/${planID}`, {
      method: "DELETE",
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      throw new Error(err.error || "Failed to delete plan");
    }
    showSuccess("Seating plan deleted successfully.");
    document.getElementById("plan-results-section").style.display = "none";
    document.getElementById("btn-regenerate").style.display = "none";
    document.getElementById("btn-load-existing").style.display = "none";
    currentPlanData = null;
  } catch (err) {
    showError(err.message);
  }
}

function exportCSV() {
  if (!currentPlanData || !currentPlanData.plan) return;
  const planID = currentPlanData.plan.id;
  const token = localStorage.getItem("token") || "";

  // Trigger download via direct authenticated fetch
  fetch(`/api/seating-plan/${planID}/export.csv`, {
    headers: {
      Authorization: `Bearer ${token}`,
    },
  })
    .then((res) => {
      if (!res.ok) throw new Error("Failed to export CSV");
      return res.blob();
    })
    .then((blob) => {
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `seating_plan_${planID}.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
    })
    .catch((err) => showError(err.message));
}

function printHall(printAll = false) {
  if (!currentPlanData || !currentPlanData.plan) return;
  const hallsToPrint = printAll
    ? currentPlanData.halls || []
    : [currentPlanData.halls[activeHallIndex]];

  const printContainer = document.getElementById("print-container");
  printContainer.innerHTML = "";

  const examName = currentPlanData.plan.exam ? currentPlanData.plan.exam.name : "Examination";
  const session = currentPlanData.plan.exam ? currentPlanData.plan.exam.session : "2026";

  hallsToPrint.forEach((h) => {
    const hallPage = document.createElement("div");
    hallPage.className = "print-hall-page";

    // Door sheet summary
    const rollSummaryMap = new Map();
    (h.students || []).forEach((st) => {
      const cName = st.class_name || "General";
      if (!rollSummaryMap.has(cName)) {
        rollSummaryMap.set(cName, []);
      }
      rollSummaryMap.get(cName).push(st.roll_number);
    });

    let doorRolls = [];
    rollSummaryMap.forEach((rolls, cName) => {
      rolls.sort();
      const first = rolls[0];
      const last = rolls[rolls.length - 1];
      doorRolls.push(`<strong>${escapeHTML(cName)}:</strong> ${first} &mdash; ${last} (${rolls.length} students)`);
    });

    // Seat Grid HTML for print
    let gridRowsHtml = "";
    (h.grid || []).forEach((row) => {
      gridRowsHtml += "<tr>";
      row.forEach((cell) => {
        if (cell.is_occupied) {
          gridRowsHtml += `
            <td class="print-seat-cell">
              <div class="print-seat-label">${escapeHTML(cell.seat_label)}</div>
              <div class="print-seat-roll">${escapeHTML(cell.roll_number)}</div>
              <div class="print-seat-name">${escapeHTML(cell.student_name)}</div>
              <div class="print-seat-class">${escapeHTML(cell.class_name || "")}</div>
            </td>`;
        } else {
          gridRowsHtml += `<td class="print-seat-cell" style="color: #999;"><div class="print-seat-label">${escapeHTML(cell.seat_label)}</div><div>Empty</div></td>`;
        }
      });
      gridRowsHtml += "</tr>";
    });

    // Attendance List HTML
    let attRowsHtml = "";
    const sortedStudents = [...(h.students || [])].sort((a, b) => a.seat_label.localeCompare(b.seat_label));
    sortedStudents.forEach((st) => {
      attRowsHtml += `
        <tr>
          <td><strong>${escapeHTML(st.seat_label)}</strong></td>
          <td>${escapeHTML(st.roll_number)}</td>
          <td>${escapeHTML(st.student_name)}</td>
          <td>${escapeHTML(st.class_name || "")}</td>
          <td><div class="signature-line"></div></td>
        </tr>`;
    });

    hallPage.innerHTML = `
      <div class="print-header">
        <img src="/static/img/logo.png" alt="বিদ্যা পাঠশালা" style="height: 38px; margin-bottom: 4px;">
        <h1>বিদ্যা পাঠশালা &bull; Examination Seating Chart</h1>
        <p><strong>Hall:</strong> ${escapeHTML(h.hall_name)} | <strong>Exam:</strong> ${escapeHTML(examName)} | <strong>Session:</strong> ${session}</p>
      </div>

      <div class="door-sheet-box">
        <strong>DOOR NOTICE &bull; CANDIDATE RANGES:</strong><br>
        ${doorRolls.join(" | ")}
      </div>

      <div class="print-seat-grid-wrapper">
        <div style="text-align: center; font-size: 8pt; font-weight: bold; margin-bottom: 4px;">▲ FRONT OF HALL / BLACKBOARD ▲</div>
        <table class="print-seat-table">
          ${gridRowsHtml}
        </table>
      </div>

      <div style="page-break-before: auto; margin-top: 14px;">
        <h3 style="font-size: 11pt; margin: 0 0 6px;">Invigilator Attendance & Verification Sheet</h3>
        <table class="attendance-table">
          <thead>
            <tr>
              <th style="width: 12%;">Seat</th>
              <th style="width: 20%;">Roll No</th>
              <th style="width: 33%;">Student Name</th>
              <th style="width: 15%;">Class</th>
              <th style="width: 20%;">Candidate Signature</th>
            </tr>
          </thead>
          <tbody>
            ${attRowsHtml}
          </tbody>
        </table>
      </div>
    `;

    printContainer.appendChild(hallPage);
  });

  window.print();
}

function showError(msg) {
  const el = document.getElementById("seating-error");
  if (!msg) {
    el.style.display = "none";
    el.textContent = "";
  } else {
    el.style.display = "block";
    el.textContent = msg;
  }
}

function showSuccess(msg) {
  const el = document.getElementById("seating-success");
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
