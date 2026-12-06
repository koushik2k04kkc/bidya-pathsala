/**
 * Grade Forecaster & What-If GPA Simulator Frontend Logic
 */

let currentStudentID = null;
let currentSession = "2026";
let currentUserRole = null;
let forecastChartInstance = null;
let currentForecastData = null;
let debounceTimer = null;
let latestTargetPercentage = null;

// Initialize on page load
document.addEventListener("DOMContentLoaded", async () => {
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }

  currentUserRole = user.role;

  // Setup UI based on role
  const pickerContainer = document.getElementById("student-picker-container");
  const studentBadge = document.getElementById("student-info-badge");

  if (currentUserRole === "teacher" || currentUserRole === "admin") {
    pickerContainer.style.display = "block";
    setupStudentPicker();
  } else {
    // Student role: directly load own forecast
    pickerContainer.style.display = "none";
    studentBadge.style.display = "inline-flex";
    document.getElementById("student-info-text").textContent = `${user.name} (My Standing)`;
    loadForecast(null, currentSession);
  }

  // Session selector change
  const sessionSelect = document.getElementById("session-select");
  sessionSelect.addEventListener("change", (e) => {
    currentSession = e.target.value;
    loadForecast(currentStudentID, currentSession);
  });

  // Refresh button
  document.getElementById("btn-refresh").addEventListener("click", () => {
    loadForecast(currentStudentID, currentSession);
  });

  // Reset scenarios button
  document.getElementById("btn-reset-scenarios").addEventListener("click", () => {
    resetScenarios();
  });

  // Target GPA Form
  document.getElementById("target-form").addEventListener("submit", (e) => {
    e.preventDefault();
    calculateTargetGPA();
  });

  // Apply Target Marks to Simulator button
  document.getElementById("btn-apply-target").addEventListener("click", () => {
    applyTargetMarks();
  });
});

// Setup searchable dropdown for teacher/admin
function setupStudentPicker() {
  const searchInput = document.getElementById("student-search-input");
  const dropdown = document.getElementById("student-dropdown");
  let searchDebounce = null;

  function selectStudent(s) {
    currentStudentID = s.id;
    searchInput.value = `${s.name} (Roll: ${s.roll_number})`;
    dropdown.style.display = "none";

    const badge = document.getElementById("student-info-badge");
    badge.style.display = "inline-flex";
    document.getElementById("student-info-text").textContent = `${s.name} (${s.class_name || "Class"} - Roll ${s.roll_number})`;

    loadForecast(currentStudentID, currentSession);
  }

  async function fetchStudents(q = "", autoSelectFirst = false) {
    try {
      const res = await Auth.fetchWithAuth(`/api/forecast/students?search=${encodeURIComponent(q)}`);
      if (!res.ok) return;
      const data = await res.json();
      const students = data.students || [];
      renderDropdown(students);

      if (autoSelectFirst && !currentStudentID && students.length > 0) {
        selectStudent(students[0]);
      }
    } catch {
      // Ignore background fetch error
    }
  }

  function renderDropdown(students) {
    dropdown.innerHTML = "";
    if (students.length === 0) {
      dropdown.innerHTML = `<li class="student-dropdown-item" style="color: var(--text-muted); cursor: default;">No students found</li>`;
      dropdown.style.display = "block";
      return;
    }

    students.forEach((s) => {
      const li = document.createElement("li");
      li.className = "student-dropdown-item";
      li.innerHTML = `<span><strong>${escapeHTML(s.name)}</strong> (Roll: ${escapeHTML(s.roll_number)})</span>
                      <span style="color: var(--text-muted); font-size: 0.75rem;">${escapeHTML(s.class_name || "")}</span>`;
      li.addEventListener("click", () => {
        selectStudent(s);
      });
      dropdown.appendChild(li);
    });
    dropdown.style.display = "block";
  }

  searchInput.addEventListener("focus", () => {
    fetchStudents(searchInput.value.trim(), false);
  });

  searchInput.addEventListener("input", (e) => {
    clearTimeout(searchDebounce);
    searchDebounce = setTimeout(() => {
      fetchStudents(e.target.value.trim(), false);
    }, 250);
  });

  document.addEventListener("click", (e) => {
    if (!searchInput.contains(e.target) && !dropdown.contains(e.target)) {
      dropdown.style.display = "none";
    }
  });

  // Pre-load initial students and auto-select first student
  fetchStudents("", true);
}

// Load current forecast from API
async function loadForecast(studentID, session) {
  showError("");

  if ((currentUserRole === "teacher" || currentUserRole === "admin") && !studentID) {
    showError("Please select a student from the dropdown above to view the GPA forecast.");
    return;
  }

  setLoading(true);

  let url = `/api/forecast?session=${encodeURIComponent(session)}`;
  if (studentID) {
    url += `&student_id=${studentID}`;
  }

  try {
    const res = await Auth.fetchWithAuth(url);
    if (!res.ok) {
      const errData = await res.json().catch(() => ({}));
      throw new Error(errData.error || `Failed to fetch forecast (${res.status})`);
    }

    const data = await res.json();
    currentForecastData = data;
    currentStudentID = data.student_id;

    if (!data.subjects || data.subjects.length === 0) {
      document.getElementById("forecast-content").style.display = "none";
      document.getElementById("forecast-empty").style.display = "block";
      setLoading(false);
      return;
    }

    document.getElementById("forecast-empty").style.display = "none";
    document.getElementById("forecast-content").style.display = "flex";

    renderMetrics(data.gpa, data.gpa, 0.0);
    renderSubjectsTable(data.subjects);
    renderChart(data.subjects);
  } catch (err) {
    showError(err.message);
    document.getElementById("forecast-content").style.display = "none";
    document.getElementById("forecast-empty").style.display = "none";
  } finally {
    setLoading(false);
  }
}

// Render Summary Metrics Cards
function renderMetrics(currentGPA, predictedGPA, diff) {
  document.getElementById("val-current-gpa").textContent = currentGPA.toFixed(2);
  document.getElementById("val-predicted-gpa").textContent = predictedGPA.toFixed(2);

  const diffBadge = document.getElementById("badge-diff");
  const roundedDiff = parseFloat(diff.toFixed(2));

  diffBadge.className = "diff-badge";
  if (roundedDiff > 0) {
    diffBadge.classList.add("diff-up");
    diffBadge.textContent = `▲ +${roundedDiff.toFixed(2)}`;
  } else if (roundedDiff < 0) {
    diffBadge.classList.add("diff-down");
    diffBadge.textContent = `▼ ${roundedDiff.toFixed(2)}`;
  } else {
    diffBadge.classList.add("diff-neutral");
    diffBadge.textContent = `0.00`;
  }
}

// Render Subjects Table
function renderSubjectsTable(subjects) {
  const tbody = document.getElementById("subjects-table-body");
  tbody.innerHTML = "";

  subjects.forEach((sub) => {
    const tr = document.createElement("tr");
    tr.id = `row-subject-${sub.subject_id}`;

    // Helper for exam cell — every exam cell accepts a predicted what-if score
    const renderExamCell = (examType) => {
      const detail = sub.exam_breakdown ? sub.exam_breakdown[examType] : null;
      const hasActual = detail && detail.has_data && !detail.is_expected;
      const actualBadge = hasActual
        ? `<div style="margin-bottom: 4px;"><span class="exam-pill">Actual: ${detail.percentage.toFixed(1)}%</span></div>`
        : "";
      const ph = hasActual ? `${detail.percentage.toFixed(0)}%` : "Predicted %";
      return `${actualBadge}<input 
                type="number" 
                class="mark-input" 
                min="0" 
                max="100" 
                step="0.5" 
                placeholder="${ph}" 
                data-subject-id="${sub.subject_id}" 
                data-exam-type="${examType}"
                aria-label="${escapeHTML(sub.subject_name)} ${examType} predicted mark"
              >`;
    };

    tr.innerHTML = `
      <td>
        <strong>${escapeHTML(sub.subject_name)}</strong>
        <div style="font-size: 0.75rem; color: var(--text-muted);">${escapeHTML(sub.subject_code || "")}</div>
      </td>
      <td>${renderExamCell("class_test")}</td>
      <td>${renderExamCell("term")}</td>
      <td>${renderExamCell("final")}</td>
      <td><span id="curr-pct-${sub.subject_id}">${sub.percentage.toFixed(1)}%</span></td>
      <td><strong id="pred-pct-${sub.subject_id}">${sub.percentage.toFixed(1)}%</strong></td>
      <td><span id="pred-grade-${sub.subject_id}" class="grade-badge ${getGradeClass(sub.grade)}">${sub.grade}</span></td>
      <td><span id="pred-gp-change-${sub.subject_id}" style="font-weight: 600; color: var(--text-muted);">0.00</span></td>
    `;

    tbody.appendChild(tr);
  });

  // Attach live debounced input listeners
  const inputs = tbody.querySelectorAll(".mark-input");
  inputs.forEach((input) => {
    input.addEventListener("input", () => {
      clearTimeout(debounceTimer);
      debounceTimer = setTimeout(triggerLiveSimulation, 300);
    });
  });
}

// Trigger Live Simulation on What-If Inputs
async function triggerLiveSimulation() {
  const inputs = document.querySelectorAll(".mark-input");
  const expectedList = [];

  inputs.forEach((input) => {
    const val = input.value.trim();
    if (val !== "") {
      const marks = parseFloat(val);
      if (!isNaN(marks)) {
        expectedList.push({
          subject_id: parseInt(input.dataset.subjectId, 10),
          exam_type: input.dataset.examType,
          marks: marks,
          full_marks: 100.0,
        });
      }
    }
  });

  try {
    const res = await Auth.fetchWithAuth("/api/forecast/simulate", {
      method: "POST",
      body: JSON.stringify({
        student_id: currentStudentID,
        session: currentSession,
        expected: expectedList,
      }),
    });

    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      showError(err.error || "Simulation error");
      return;
    }

    showError("");
    const simData = await res.json();

    // Update Summary Metrics
    renderMetrics(simData.current_gpa, simData.predicted_gpa, simData.difference);

    // Update Table Rows
    simData.subjects.forEach((sub) => {
      const predPctEl = document.getElementById(`pred-pct-${sub.subject_id}`);
      const predGradeEl = document.getElementById(`pred-grade-${sub.subject_id}`);
      const gpChangeEl = document.getElementById(`pred-gp-change-${sub.subject_id}`);

      if (predPctEl) predPctEl.textContent = `${sub.predicted_percentage.toFixed(1)}%`;
      if (predGradeEl) {
        predGradeEl.textContent = sub.predicted_grade;
        predGradeEl.className = `grade-badge ${getGradeClass(sub.predicted_grade)}`;
      }
      if (gpChangeEl) {
        const ch = sub.grade_point_change;
        if (ch > 0) {
          gpChangeEl.textContent = `+${ch.toFixed(2)}`;
          gpChangeEl.style.color = "#15803d";
        } else if (ch < 0) {
          gpChangeEl.textContent = `${ch.toFixed(2)}`;
          gpChangeEl.style.color = "#b91c1c";
        } else {
          gpChangeEl.textContent = `0.00`;
          gpChangeEl.style.color = "var(--text-muted)";
        }
      }
    });

    // Update Chart
    updateChartData(simData.subjects);
  } catch (err) {
    showError(err.message);
  }
}

// Reset all simulation scenarios
function resetScenarios() {
  const inputs = document.querySelectorAll(".mark-input");
  inputs.forEach((input) => {
    input.value = "";
  });
  if (currentForecastData) {
    renderMetrics(currentForecastData.gpa, currentForecastData.gpa, 0.0);
    renderSubjectsTable(currentForecastData.subjects);
    renderChart(currentForecastData.subjects);
  }
}

// Calculate Target GPA Requirements
async function calculateTargetGPA() {
  const targetInput = document.getElementById("input-target-gpa");
  const targetGPA = parseFloat(targetInput.value);
  const statusBanner = document.getElementById("target-status");
  const tableWrapper = document.getElementById("target-details-table-wrapper");
  const applyBtn = document.getElementById("btn-apply-target");

  if (isNaN(targetGPA) || targetGPA < 0.0 || targetGPA > 5.0) {
    showError("Please enter a valid target GPA between 0.0 and 5.0.");
    return;
  }

  showError("");
  statusBanner.style.display = "none";
  tableWrapper.style.display = "none";
  applyBtn.style.display = "none";

  let url = `/api/forecast/target?target_gpa=${targetGPA}&session=${encodeURIComponent(currentSession)}`;
  if (currentStudentID) {
    url += `&student_id=${currentStudentID}`;
  }

  try {
    const res = await Auth.fetchWithAuth(url);
    const data = await res.json();

    if (!res.ok) {
      throw new Error(data.error || "Failed to calculate target requirements.");
    }

    statusBanner.style.display = "block";
    statusBanner.className = "target-status-banner";

    if (data.status === "already_reached") {
      statusBanner.classList.add("target-reached");
      statusBanner.innerHTML = `🎉 <strong>Already Achieved!</strong> ${escapeHTML(data.message)}`;
    } else if (data.status === "reachable") {
      statusBanner.classList.add("target-reachable");
      statusBanner.innerHTML = `🎯 <strong>Achievable:</strong> ${escapeHTML(data.message)}`;
      latestTargetPercentage = data.required_final_percentage;
      applyBtn.style.display = "inline-flex";
    } else {
      statusBanner.classList.add("target-unreachable");
      statusBanner.innerHTML = `⚠️ <strong>Unreachable:</strong> ${escapeHTML(data.message)}`;
    }

    if (data.subjects && data.subjects.length > 0) {
      renderTargetTable(data.subjects);
      tableWrapper.style.display = "block";
    }
  } catch (err) {
    showError(err.message);
  }
}

// Render Target Progress Table
function renderTargetTable(subjects) {
  const tbody = document.getElementById("target-table-body");
  tbody.innerHTML = "";

  subjects.forEach((sub) => {
    const tr = document.createElement("tr");
    const finalStatus = sub.has_final_exam
      ? `<span class="exam-pill" style="background: #e2e8f0;">Completed</span>`
      : `<strong style="color: var(--primary);">Needs Final Exam</strong>`;

    const reqFinal = sub.has_final_exam
      ? `<span style="color: var(--text-muted);">&mdash;</span>`
      : `<strong>${sub.required_final_percentage.toFixed(1)}%</strong>`;

    tr.innerHTML = `
      <td><strong>${escapeHTML(sub.subject_name)}</strong></td>
      <td>${sub.current_percentage.toFixed(1)}%</td>
      <td>${finalStatus}</td>
      <td>${reqFinal}</td>
      <td><span class="grade-badge ${getGradeClass(sub.projected_grade)}">${sub.projected_grade}</span></td>
      <td><strong>${sub.projected_grade_point.toFixed(2)}</strong></td>
    `;
    tbody.appendChild(tr);
  });
}

// Apply target required marks to simulator inputs
function applyTargetMarks() {
  if (latestTargetPercentage === null) return;

  const finalInputs = document.querySelectorAll('.mark-input[data-exam-type="final"]');
  finalInputs.forEach((input) => {
    input.value = Math.ceil(latestTargetPercentage);
  });

  triggerLiveSimulation();

  // Scroll smoothly up to simulator table
  const table = document.querySelector(".forecast-table");
  if (table) {
    table.scrollIntoView({ behavior: "smooth" });
  }
}

// Render or Update Chart.js Bar Chart
function renderChart(subjects) {
  const canvas = document.getElementById("forecastChart");
  if (!canvas) return;

  const labels = subjects.map((s) => s.subject_name);
  const currentGP = subjects.map((s) => s.grade_point);
  const predictedGP = subjects.map((s) => s.grade_point);

  if (forecastChartInstance) {
    forecastChartInstance.destroy();
  }

  const ctx = canvas.getContext("2d");
  forecastChartInstance = new Chart(ctx, {
    type: "bar",
    data: {
      labels: labels,
      datasets: [
        {
          label: "Current Grade Point",
          data: currentGP,
          backgroundColor: "rgba(59, 130, 246, 0.75)",
          borderColor: "rgba(59, 130, 246, 1)",
          borderWidth: 1,
          borderRadius: 4,
        },
        {
          label: "Predicted Grade Point (What-If)",
          data: predictedGP,
          backgroundColor: "rgba(16, 185, 129, 0.75)",
          borderColor: "rgba(16, 185, 129, 1)",
          borderWidth: 1,
          borderRadius: 4,
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      scales: {
        y: {
          min: 0,
          max: 5.0,
          ticks: {
            stepSize: 1.0,
          },
          title: {
            display: true,
            text: "Grade Point (Scale 5.0)",
          },
        },
        x: {
          grid: {
            display: false,
          },
        },
      },
      plugins: {
        legend: {
          position: "top",
        },
        tooltip: {
          callbacks: {
            label: (ctx) => `${ctx.dataset.label}: ${ctx.raw.toFixed(2)} GP`,
          },
        },
      },
    },
  });
}

function updateChartData(subjects) {
  if (!forecastChartInstance) return;

  const predictedGP = subjects.map((s) => s.predicted_grade_point);
  forecastChartInstance.data.datasets[1].data = predictedGP;
  forecastChartInstance.update();
}

// Helpers
function getGradeClass(grade) {
  switch (grade) {
    case "A+": return "grade-aplus";
    case "A":  return "grade-a";
    case "A-": return "grade-aminus";
    case "B":  return "grade-b";
    case "C":  return "grade-c";
    case "D":  return "grade-d";
    case "F":  return "grade-f";
    default:   return "grade-neutral";
  }
}

function showError(msg) {
  const errBox = document.getElementById("forecast-error");
  if (!msg) {
    errBox.style.display = "none";
    errBox.textContent = "";
  } else {
    errBox.textContent = msg;
    errBox.style.display = "block";
  }
}

function setLoading(isLoading) {
  const loader = document.getElementById("forecast-loading");
  if (loader) {
    loader.style.display = isLoading ? "block" : "none";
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
