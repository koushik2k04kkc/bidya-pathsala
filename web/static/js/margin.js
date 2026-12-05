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
const endDateInput = document.getElementById("endDateInput");
const checkBtn = document.getElementById("checkBtn");
const marginError = document.getElementById("marginError");
const resultCard = document.getElementById("resultCard");
const historyCard = document.getElementById("historyCard");
const historyBody = document.getElementById("historyBody");
const markCard = document.getElementById("markCard");
const markForm = document.getElementById("markForm");
const markDate = document.getElementById("markDate");
const markStatus = document.getElementById("markStatus");
const markMsg = document.getElementById("markMsg");

// 3-Layer Check-in Elements
const locBadge = document.getElementById("locBadge");
const wifiBadge = document.getElementById("wifiBadge");
const faceBadge = document.getElementById("faceBadge");
const verifyCheckpointBtn = document.getElementById("verifyCheckpointBtn");
const registerFaceBtn = document.getElementById("registerFaceBtn");
const faceCheckinBtn = document.getElementById("faceCheckinBtn");
const cameraWrap = document.getElementById("cameraWrap");
const faceVideo = document.getElementById("faceVideo");
const checkinMsg = document.getElementById("checkinMsg");

const FACE_MODEL_URL = "https://justadudewhohacks.github.io/face-api.js/models";

let isStaff = false;
let currentStudentId = 0;
let hasFaceRegistered = false;
let lastCoords = null;
let modelsLoaded = false;
let videoStream = null;

async function init() {
  const today = new Date();
  markDate.value = today.toISOString().split("T")[0];

  const defaultEnd = new Date(today);
  defaultEnd.setMonth(defaultEnd.getMonth() + 1);
  endDateInput.value = defaultEnd.toISOString().split("T")[0];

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

  studentPickerWrap.classList.add("hidden");
  fetchMargin();
}

async function fetchMargin() {
  marginError.textContent = "";
  const target = targetInput.value || 75;
  const endDate = endDateInput.value || "";
  const sid = isStaff ? studentSelect.value : "";

  const params = new URLSearchParams({ target });
  if (endDate) params.set("end_date", endDate);

  const url = sid
    ? `/api/attendance/margin/${sid}?${params.toString()}`
    : `/api/attendance/margin?${params.toString()}`;

  try {
    const res = await fetch(url, { headers: authHeaders() });
    const data = await res.json();
    if (!res.ok) {
      marginError.textContent = data.error || "Could not load attendance margin.";
      resultCard.classList.add("hidden");
      historyCard.classList.add("hidden");
      return;
    }
    renderResult(data);
  } catch (err) {
    marginError.textContent = "Network error while fetching margin.";
  }
}

function renderResult(data) {
  currentStudentId = data.student_id || 0;
  hasFaceRegistered = Boolean(data.has_face_registered);

  resultCard.classList.remove("hidden");
  document.getElementById("studentTitle").textContent = data.student_name || "Student";
  document.getElementById("studentRoll").textContent = `Roll: ${data.roll_number || "-"}`;
  document.getElementById("adviceText").textContent = data.advice || "";
  document.getElementById("currentPct").textContent = `${data.current_percent}%`;
  document.getElementById("attendedTotal").textContent = `${data.attended_count} / ${data.total_classes}`;
  document.getElementById("remainingDays").textContent = data.remaining_working_days ?? 0;

  const safeBunksEl = document.getElementById("futureSafeBunks");
  if (data.future_safe_bunks < 0) {
    safeBunksEl.textContent = "0 (Short)";
  } else {
    safeBunksEl.textContent = data.future_safe_bunks ?? data.can_bunk;
  }

  document.getElementById("mustAttend").textContent = data.future_must_attend ?? data.must_attend;

  const badge = document.getElementById("statusBadge");
  badge.className = `badge ${data.status || "no_data"}`;
  badge.textContent = (data.status || "no_data").replace("_", " ").toUpperCase();

  renderHistory(data.history || []);
}

function renderHistory(history) {
  historyCard.classList.remove("hidden");
  historyBody.innerHTML = "";

  if (!history.length) {
    historyBody.innerHTML = `<tr><td colspan="4" style="text-align:center;color:#64748b;">No previous attendance records found.</td></tr>`;
    return;
  }

  history.forEach((item) => {
    const statusClass =
      item.status === "present" ? "safe" : item.status === "late" ? "warning" : "danger";
    const methodLabel =
      item.source === "face" ? "📷 Face" : item.source === "qr" ? "📱 QR" : "✍️ Manual";

    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>${item.date}</td>
      <td>${item.day}</td>
      <td><span class="badge ${statusClass}">${item.status.toUpperCase()}</span></td>
      <td>${methodLabel}</td>
    `;
    historyBody.appendChild(tr);
  });
}

// --- 3-Layer Smart Check-in Logic ---

function setCheckinMsg(text, type = "") {
  checkinMsg.textContent = text;
  checkinMsg.className = `msg ${type}`;
}

function getBrowserLocation() {
  return new Promise((resolve, reject) => {
    if (!navigator.geolocation) {
      reject(new Error("Geolocation is not supported by this browser."));
      return;
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => resolve({ lat: pos.coords.latitude, lng: pos.coords.longitude }),
      (err) => reject(new Error(err.message || "Location permission denied.")),
      { enableHighAccuracy: true, timeout: 10000 }
    );
  });
}

async function ensureFaceModelsAndCamera() {
  if (!window.faceapi) {
    throw new Error("face-api.js is still loading. Wait a moment and try again.");
  }
  if (!modelsLoaded) {
    setCheckinMsg("Loading face recognition models...", "");
    await Promise.all([
      faceapi.nets.tinyFaceDetector.loadFromUri(FACE_MODEL_URL),
      faceapi.nets.faceLandmark68Net.loadFromUri(FACE_MODEL_URL),
      faceapi.nets.faceRecognitionNet.loadFromUri(FACE_MODEL_URL),
    ]);
    modelsLoaded = true;
  }
  if (!videoStream) {
    videoStream = await navigator.mediaDevices.getUserMedia({ video: true });
    faceVideo.srcObject = videoStream;
    cameraWrap.classList.remove("hidden");
  }
}

async function captureFaceDescriptor() {
  const detection = await faceapi
    .detectSingleFace(faceVideo, new faceapi.TinyFaceDetectorOptions())
    .withFaceLandmarks()
    .withFaceDescriptor();

  if (!detection) {
    throw new Error("No face detected. Please look directly at the camera.");
  }
  return Array.from(detection.descriptor);
}

verifyCheckpointBtn.addEventListener("click", async () => {
  setCheckinMsg("Checking school location and Wi-Fi...", "");
  try {
    const coords = await getBrowserLocation();
    lastCoords = coords;

    const res = await fetch("/api/attendance/verify-checkpoint", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify(coords),
    });
    const data = await res.json();
    if (!res.ok) {
      setCheckinMsg(data.error || "Checkpoint verification failed.", "error");
      return;
    }

    locBadge.className = `badge ${data.location_ok ? "safe" : "danger"}`;
    locBadge.textContent = data.location_ok
      ? `📍 Location: OK (${data.distance_meters}m)`
      : `📍 Location: Outside (${data.distance_meters}m)`;

    wifiBadge.className = `badge ${data.wifi_ok ? "safe" : "danger"}`;
    wifiBadge.textContent = data.wifi_ok
      ? `📶 School Wi-Fi: OK (${data.client_ip})`
      : `📶 School Wi-Fi: Blocked (${data.client_ip})`;

    if (!data.unlocked) {
      faceBadge.className = "badge danger";
      faceBadge.textContent = "📷 Facecam: Locked";
      setCheckinMsg("Pass both Location and School Wi-Fi checkpoints to unlock camera.", "error");
      return;
    }

    await ensureFaceModelsAndCamera();
    faceBadge.className = "badge safe";
    faceBadge.textContent = "📷 Facecam: Unlocked";
    registerFaceBtn.classList.remove("hidden");
    faceCheckinBtn.classList.remove("hidden");

    setCheckinMsg(
      hasFaceRegistered
        ? "Checkpoints passed! Click 'Scan Face & Check-in'."
        : "Checkpoints passed! First click 'Register Face', then 'Scan Face & Check-in'.",
      "success"
    );
  } catch (err) {
    setCheckinMsg(err.message || "Could not verify checkpoints.", "error");
  }
});

registerFaceBtn.addEventListener("click", async () => {
  setCheckinMsg("Capturing face for registration...", "");
  try {
    const descriptor = await captureFaceDescriptor();
    const res = await fetch("/api/attendance/face/register", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify({
        student_id: isStaff ? Number(studentSelect.value) : currentStudentId,
        descriptor,
      }),
    });
    const data = await res.json();
    if (!res.ok) {
      setCheckinMsg(data.error || "Face registration failed.", "error");
      return;
    }
    hasFaceRegistered = true;
    setCheckinMsg("Face registered! Now click 'Scan Face & Check-in'.", "success");
  } catch (err) {
    setCheckinMsg(err.message || "Face capture error.", "error");
  }
});

faceCheckinBtn.addEventListener("click", async () => {
  if (!lastCoords) {
    setCheckinMsg("Please verify Location & Wi-Fi first.", "error");
    return;
  }
  setCheckinMsg("Verifying face...", "");
  try {
    const descriptor = await captureFaceDescriptor();
    const res = await fetch("/api/attendance/face/checkin", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify({
        student_id: isStaff ? Number(studentSelect.value) : currentStudentId,
        descriptor,
        lat: lastCoords.lat,
        lng: lastCoords.lng,
      }),
    });
    const data = await res.json();
    if (!res.ok) {
      setCheckinMsg(data.error || "Face check-in failed.", "error");
      return;
    }
    setCheckinMsg(`Attendance marked Present! (Face match distance: ${data.face_distance})`, "success");
    fetchMargin();
  } catch (err) {
    setCheckinMsg(err.message || "Face check-in error.", "error");
  }
});

// --- Manual Quick Mark (Admin/Teacher) ---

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
endDateInput.addEventListener("change", fetchMargin);

init();