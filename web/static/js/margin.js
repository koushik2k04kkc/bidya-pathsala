const authHeaders = () => {
  const token = localStorage.getItem("bidya_auth_token") || "";
  return {
    "Content-Type": "application/json",
    Authorization: `Bearer ${token}`,
  };
};

const studentSelect = document.getElementById("studentSelect");
const studentPickerWrap = document.getElementById("studentPickerWrap");
const targetInput = document.getElementById("targetInput");
const checkBtn = document.getElementById("checkBtn");
const marginError = document.getElementById("marginError");
const resultCard = document.getElementById("resultCard");
const markCard = document.getElementById("markCard");
const markForm = document.getElementById("markForm");
const markDate = document.getElementById("markDate");
const markStatus = document.getElementById("markStatus");
const markMsg = document.getElementById("markMsg");

let isStaff = false;

async function init() {
  markDate.value = new Date().toISOString().split("T")[0];

  // Try loading student picker (works for admin & teacher)
  try {
    const res = await fetch("/api/attendance/margin/students", { headers: authHeaders() });
    if (res.ok) {
      const data = await res.json();
      isStaff = true;
      markCard.classList.remove("hidden");
      studentSelect.innerHTML = "";
      (data.students || []).forEach((s) => {
        const opt = document.createElement("option");
        opt.value = s.id;
        opt.textContent = `${s.name} (Roll: ${s.roll_number})`;
        studentSelect.appendChild(opt);
      });
      if (studentSelect.value) {
        fetchMargin();
      }
      return;
    }
  } catch (_) {}

  // Fallback for logged-in student
  studentPickerWrap.classList.add("hidden");
  fetchMargin();
}

async function fetchMargin() {
  marginError.textContent = "";
  const target = targetInput.value || 75;
  const sid = isStaff ? studentSelect.value : "";

  const url = sid
    ? `/api/attendance/margin/${sid}?target=${encodeURIComponent(target)}`
    : `/api/attendance/margin?target=${encodeURIComponent(target)}`;

  try {
    const res = await fetch(url, { headers: authHeaders() });
    const data = await res.json();
    if (!res.ok) {
      marginError.textContent = data.error || "Could not load attendance margin.";
      resultCard.classList.add("hidden");
      return;
    }
    renderResult(data);
  } catch (err) {
    marginError.textContent = "Network error while fetching margin.";
  }
}

function renderResult(data) {
  resultCard.classList.remove("hidden");
  document.getElementById("studentTitle").textContent = data.student_name || "Student";
  document.getElementById("studentRoll").textContent = `Roll: ${data.roll_number || "-"}`;
  document.getElementById("adviceText").textContent = data.advice || "";
  document.getElementById("currentPct").textContent = `${data.current_percent}%`;
  document.getElementById("attendedTotal").textContent = `${data.attended_count} / ${data.total_classes}`;
  document.getElementById("canBunk").textContent = data.can_bunk;
  document.getElementById("mustAttend").textContent = data.must_attend;

  const badge = document.getElementById("statusBadge");
  badge.className = `badge ${data.status || "no_data"}`;
  badge.textContent = (data.status || "no_data").replace("_", " ").toUpperCase();
}

markForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  markMsg.textContent = "";
  markMsg.className = "msg";

  const sid = Number(studentSelect.value);
  if (!sid) {
    markMsg.textContent = "Select a student first.";
    markMsg.classList.add("error");
    return;
  }

  try {
    const res = await fetch("/api/attendance/mark", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify({
        student_id: sid,
        date: markDate.value,
        status: markStatus.value,
      }),
    });
    const data = await res.json();
    if (!res.ok) {
      markMsg.textContent = data.error || "Failed to save attendance.";
      markMsg.classList.add("error");
      return;
    }
    markMsg.textContent = "Attendance saved!";
    markMsg.classList.add("success");
    fetchMargin();
  } catch (err) {
    markMsg.textContent = "Network error while saving attendance.";
    markMsg.classList.add("error");
  }
});

checkBtn.addEventListener("click", fetchMargin);
studentSelect.addEventListener("change", fetchMargin);

init();