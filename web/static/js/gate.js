/**
 * Smart Gate Check-In Client Controller
 * Manages html5-qrcode scanner, WebAudio sound effects, attendance check-in,
 * live summary counters, and real-time scan activity.
 */

let currentUser = null;
let html5QrCode = null;
let isScannerRunning = false;
let isScanPaused = false;
let audioCtx = null;
let availableCameras = [];
let currentCameraIndex = 0;
let resetTimer = null;
let todayRoster = [];
let scanHistory = [];

document.addEventListener("DOMContentLoaded", async () => {
  // 1. Verify User Session & Role
  const user = await Auth.verifyAuth();
  if (!user) {
    window.location.href = "/login";
    return;
  }
  currentUser = user;

  const rolePill = document.getElementById("role-pill");
  if (rolePill) {
    rolePill.textContent = `${user.name} (${user.role})`;
  }

  if (user.role !== "admin" && user.role !== "gate_staff") {
    alert("Access Denied: Only gate staff and administrators can access Smart Gate Check-In.");
    window.location.href = "/dashboard";
    return;
  }

  // 2. Check Secure Context (HTTPS or localhost)
  if (!window.isSecureContext && window.location.hostname !== "localhost" && window.location.hostname !== "127.0.0.1") {
    const warning = document.getElementById("insecure-context-warning");
    if (warning) warning.style.display = "flex";
  }

  // 3. Initialize Live Clock
  startClock();

  // 4. Setup Event Handlers
  setupEventListeners();

  // 5. Initial Data Load & Polling (every 15s)
  await loadLookups();
  await fetchTodaySummary();
  setInterval(fetchTodaySummary, 15000);
});

/* ==========================================================================
   Live Clock (Asia/Dhaka)
   ========================================================================== */
function startClock() {
  const clockEl = document.getElementById("gate-clock");
  function update() {
    if (clockEl) {
      const now = new Date();
      const timeStr = new Intl.DateTimeFormat("en-US", {
        timeZone: "Asia/Dhaka",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: true,
      }).format(now);
      clockEl.textContent = "Dhaka Time: " + timeStr;
    }
  }
  update();
  setInterval(update, 1000);
}

/* ==========================================================================
   WebAudio API Sound Effects (Zero External Asset Dependencies)
   ========================================================================== */
function getAudioContext() {
  if (!audioCtx) {
    const AudioContextClass = window.AudioContext || window.webkitAudioContext;
    if (AudioContextClass) {
      audioCtx = new AudioContextClass();
    }
  }
  if (audioCtx && audioCtx.state === "suspended") {
    audioCtx.resume();
  }
  return audioCtx;
}

function playSuccessBeep() {
  try {
    const ctx = getAudioContext();
    if (!ctx) return;
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();

    osc.type = "sine";
    osc.frequency.setValueAtTime(880, ctx.currentTime); // A5 note

    gain.gain.setValueAtTime(0.3, ctx.currentTime);
    gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.14);

    osc.connect(gain);
    gain.connect(ctx.destination);

    osc.start();
    osc.stop(ctx.currentTime + 0.14);
  } catch (e) {
    console.warn("Audio playback failed:", e);
  }
}

function playErrorBeep() {
  try {
    const ctx = getAudioContext();
    if (!ctx) return;

    // Double low tone beep (220 Hz)
    const now = ctx.currentTime;
    [0, 0.14].forEach((delay) => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();

      osc.type = "square";
      osc.frequency.setValueAtTime(220, now + delay);

      gain.gain.setValueAtTime(0.2, now + delay);
      gain.gain.exponentialRampToValueAtTime(0.001, now + delay + 0.1);

      osc.connect(gain);
      gain.connect(ctx.destination);

      osc.start(now + delay);
      osc.stop(now + delay + 0.1);
    });
  } catch (e) {
    console.warn("Audio playback failed:", e);
  }
}

/* ==========================================================================
   Event Listeners & Scanner Setup
   ========================================================================== */
function setupEventListeners() {
  const btnStart = document.getElementById("btn-start-scanner");
  const btnStop = document.getElementById("btn-stop-scanner");
  const btnSwitch = document.getElementById("btn-switch-camera");
  const btnManual = document.getElementById("btn-manual-submit");
  const manualInput = document.getElementById("manual-token-input");

  if (btnStart) btnStart.addEventListener("click", startScanner);
  if (btnStop) btnStop.addEventListener("click", stopScanner);
  if (btnSwitch) btnSwitch.addEventListener("click", switchCamera);

  if (btnManual && manualInput) {
    btnManual.addEventListener("click", () => {
      const val = manualInput.value.trim();
      if (val) {
        processCheckIn(val);
        manualInput.value = "";
      }
    });
    manualInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const val = manualInput.value.trim();
        if (val) {
          processCheckIn(val);
          manualInput.value = "";
        }
      }
    });
  }

  // Toggle Roster Accordion
  const toggleHeader = document.getElementById("toggle-roster-header");
  const rosterContent = document.getElementById("roster-content");
  const toggleIcon = document.getElementById("toggle-roster-icon");
  if (toggleHeader && rosterContent) {
    toggleHeader.addEventListener("click", () => {
      const isHidden = rosterContent.style.display === "none";
      rosterContent.style.display = isHidden ? "block" : "none";
      if (toggleIcon) toggleIcon.textContent = isHidden ? "▲" : "▼";
    });
  }

  // Roster Filters
  const filterClass = document.getElementById("roster-filter-class");
  const filterStatus = document.getElementById("roster-filter-status");
  const rosterSearch = document.getElementById("roster-search");
  if (filterClass) filterClass.addEventListener("change", renderRosterTable);
  if (filterStatus) filterStatus.addEventListener("change", renderRosterTable);
  if (rosterSearch) rosterSearch.addEventListener("input", renderRosterTable);
}

/* ==========================================================================
   html5-qrcode Scanner Controller
   ========================================================================== */
async function startScanner() {
  getAudioContext(); // warm up audio context

  const cameraError = document.getElementById("camera-error-box");
  const errorText = document.getElementById("camera-error-text");
  const placeholder = document.getElementById("camera-idle-placeholder");
  const laser = document.getElementById("scan-laser");
  const statusText = document.getElementById("camera-status-text");
  const btnStart = document.getElementById("btn-start-scanner");
  const btnStop = document.getElementById("btn-stop-scanner");
  const btnSwitch = document.getElementById("btn-switch-camera");

  if (cameraError) cameraError.style.display = "none";

  try {
    if (!html5QrCode) {
      html5QrCode = new Html5Qrcode("reader");
    }

    // Enumerate devices
    try {
      availableCameras = await Html5Qrcode.getCameras();
    } catch (e) {
      console.warn("Could not enumerate cameras:", e);
    }

    if (availableCameras && availableCameras.length > 1 && btnSwitch) {
      btnSwitch.style.display = "inline-flex";
    }

    const config = {
      fps: 15,
      qrbox: { width: 250, height: 250 },
      aspectRatio: 1.333333,
    };

    // Prefer environment facing camera
    const cameraSetting = availableCameras && availableCameras.length > 0
      ? availableCameras[currentCameraIndex].id
      : { facingMode: "environment" };

    await html5QrCode.start(
      cameraSetting,
      config,
      (decodedText) => {
        onQRCodeScanned(decodedText);
      },
      (error) => {
        // Scanning frame dropped / no QR found; normal behavior
      }
    );

    isScannerRunning = true;
    if (placeholder) placeholder.style.display = "none";
    if (laser) laser.style.display = "block";
    if (statusText) statusText.textContent = "Scanning active...";
    if (btnStart) btnStart.style.display = "none";
    if (btnStop) btnStop.style.display = "inline-flex";
  } catch (err) {
    console.error("Failed to start QR camera scanner:", err);
    isScannerRunning = false;
    if (cameraError && errorText) {
      cameraError.style.display = "flex";
      errorText.textContent = "Camera access error: " + (err.message || "Please check camera permissions in your browser.");
    }
  }
}

async function stopScanner() {
  if (html5QrCode && isScannerRunning) {
    try {
      await html5QrCode.stop();
    } catch (e) {
      console.warn("Error stopping scanner:", e);
    }
    isScannerRunning = false;
  }

  const placeholder = document.getElementById("camera-idle-placeholder");
  const laser = document.getElementById("scan-laser");
  const statusText = document.getElementById("camera-status-text");
  const btnStart = document.getElementById("btn-start-scanner");
  const btnStop = document.getElementById("btn-stop-scanner");

  if (placeholder) placeholder.style.display = "block";
  if (laser) laser.style.display = "none";
  if (statusText) statusText.textContent = "Camera idle";
  if (btnStart) btnStart.style.display = "inline-flex";
  if (btnStop) btnStop.style.display = "none";
}

async function switchCamera() {
  if (availableCameras.length <= 1) return;
  currentCameraIndex = (currentCameraIndex + 1) % availableCameras.length;
  if (isScannerRunning) {
    await stopScanner();
    await startScanner();
  }
}

function onQRCodeScanned(decodedText) {
  if (isScanPaused) return;

  // 2-second pause between scans to prevent duplicate camera reads
  isScanPaused = true;
  setTimeout(() => {
    isScanPaused = false;
  }, 2000);

  processCheckIn(decodedText);
}

/* ==========================================================================
   Check-In API Call & Result Display
   ========================================================================== */
async function processCheckIn(token) {
  const tokenClean = (token || "").trim();
  if (!tokenClean) return;

  try {
    const res = await Auth.fetchWithAuth("/api/attendance/scan", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token: tokenClean }),
    });

    const data = await res.json();

    if (res.ok) {
      handleCheckInSuccess(data);
    } else {
      handleCheckInError(res.status, data);
    }
  } catch (err) {
    console.error("Scan attendance request failed:", err);
    handleCheckInError(500, {
      result: "network_error",
      error: "Unable to contact server. Please verify your connection.",
    });
  }
}

function handleCheckInSuccess(data) {
  playSuccessBeep();

  const isLate = data.status === "late";
  const isAlready = data.result === "already_checked_in";
  const stateClass = isAlready ? "state-present" : (isLate ? "state-late" : "state-present");

  const badgeText = isAlready
    ? "ALREADY CHECKED IN"
    : (isLate ? "LATE ARRIVAL" : "CHECKED IN (ON TIME)");
  const badgeClass = isAlready
    ? "badge-already"
    : (isLate ? "badge-late" : "badge-present");

  let timeFormatted = "";
  if (data.check_in_time) {
    const d = new Date(data.check_in_time);
    timeFormatted = new Intl.DateTimeFormat("en-US", {
      timeZone: "Asia/Dhaka",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: true,
    }).format(d);
  }

  showResultCard({
    stateClass: stateClass,
    badgeText: badgeText,
    badgeClass: badgeClass,
    studentName: (data.student && data.student.name) || "Student",
    studentMeta: formatStudentMeta(data.student),
    photo: (data.student && data.student.photo) || "",
    studentID: data.student ? data.student.id : 0,
    timestamp: timeFormatted ? `Arrived at ${timeFormatted} (Asia/Dhaka)` : "",
    message: data.message || "Attendance recorded successfully.",
  });

  // Record into live history
  addToScanHistory({
    time: timeFormatted || new Date().toLocaleTimeString(),
    name: (data.student && data.student.name) || "Student",
    roll: (data.student && data.student.roll) || "-",
    classSec: formatStudentMeta(data.student),
    statusBadge: badgeText,
    badgeClass: badgeClass,
    message: data.message || "Attendance recorded",
  });

  // Trigger metrics refresh
  fetchTodaySummary();
}

function handleCheckInError(status, data) {
  playErrorBeep();

  let errorBadge = "ERROR";
  let errorMsg = data.error || data.message || "An error occurred during gate scan.";

  switch (data.result) {
    case "gate_closed":
      errorBadge = "GATE CLOSED";
      const closedNotice = document.getElementById("gate-closed-warning");
      const closedMsg = document.getElementById("gate-closed-message");
      if (closedNotice && closedMsg) {
        closedNotice.style.display = "flex";
        closedMsg.innerHTML = `🚫 <strong>Gate Closed:</strong> ${errorMsg}`;
      }
      break;
    case "invalid_token":
      errorBadge = "INVALID QR";
      break;
    case "revoked_card":
      errorBadge = "CARD REVOKED";
      break;
    case "inactive_student":
      errorBadge = "INACTIVE STUDENT";
      break;
    case "student_not_found":
      errorBadge = "NOT FOUND";
      break;
    default:
      if (status === 429) {
        errorBadge = "RATE LIMITED";
        errorMsg = "Scanning too fast. Please wait a moment.";
      }
  }

  showResultCard({
    stateClass: "state-error",
    badgeText: errorBadge,
    badgeClass: "badge-error",
    studentName: "Scan Denied",
    studentMeta: `Code: ${status} | Result: ${data.result || "error"}`,
    photo: "",
    timestamp: "",
    message: errorMsg,
  });

  // Record in history table
  addToScanHistory({
    time: new Date().toLocaleTimeString(),
    name: "Unverified Scan",
    roll: "-",
    classSec: "-",
    statusBadge: errorBadge,
    badgeClass: "badge-error",
    message: errorMsg,
  });
}

function formatStudentMeta(student) {
  if (!student) return "";
  const parts = [];
  if (student.roll) parts.push(`Roll: ${student.roll}`);
  const cls = student.class_name || student.class;
  if (cls) {
    if (student.section) {
      parts.push(`Class: ${cls} (${student.section})`);
    } else {
      parts.push(`Class: ${cls}`);
    }
  }
  return parts.join(" • ");
}

function showResultCard(opts) {
  const card = document.getElementById("result-display-card");
  const nameEl = document.getElementById("res-student-name");
  const metaEl = document.getElementById("res-student-meta");
  const badgeEl = document.getElementById("res-status-badge");
  const timeEl = document.getElementById("res-timestamp");
  const msgEl = document.getElementById("res-message");
  const photoImg = document.getElementById("res-photo-img");
  const photoPlaceholder = document.getElementById("res-photo-placeholder");
  const timerEl = document.getElementById("result-timer");

  if (!card) return;

  // Clear existing auto-reset timer
  if (resetTimer) clearTimeout(resetTimer);

  // Set card classes
  card.className = "scan-result-card " + (opts.stateClass || "state-idle");

  if (nameEl) nameEl.textContent = opts.studentName || "";
  if (metaEl) metaEl.textContent = opts.studentMeta || "";

  if (badgeEl) {
    badgeEl.textContent = opts.badgeText || "";
    badgeEl.className = "result-badge " + (opts.badgeClass || "");
    badgeEl.style.display = opts.badgeText ? "inline-flex" : "none";
  }

  if (timeEl) timeEl.textContent = opts.timestamp || "";
  if (msgEl) msgEl.textContent = opts.message || "";

  // Handle Photo
  if (photoImg && photoPlaceholder) {
    if (opts.studentID && opts.photo) {
      photoImg.src = `/api/gate/photo/${opts.studentID}`;
      photoImg.style.display = "block";
      photoPlaceholder.style.display = "none";
      photoImg.onerror = () => {
        photoImg.style.display = "none";
        photoPlaceholder.style.display = "block";
      };
    } else {
      photoImg.style.display = "none";
      photoPlaceholder.style.display = "block";
    }
  }

  if (timerEl) timerEl.textContent = "Displaying scan result";

  // Auto-reset / fade back to idle after 2.5 seconds
  resetTimer = setTimeout(() => {
    resetResultCard();
  }, 2500);
}

function resetResultCard() {
  const card = document.getElementById("result-display-card");
  const nameEl = document.getElementById("res-student-name");
  const metaEl = document.getElementById("res-student-meta");
  const badgeEl = document.getElementById("res-status-badge");
  const timeEl = document.getElementById("res-timestamp");
  const msgEl = document.getElementById("res-message");
  const photoImg = document.getElementById("res-photo-img");
  const photoPlaceholder = document.getElementById("res-photo-placeholder");
  const timerEl = document.getElementById("result-timer");

  if (card) card.className = "scan-result-card state-idle";
  if (nameEl) nameEl.textContent = "Ready for Scan";
  if (metaEl) metaEl.textContent = "Hold student QR card up to the camera or use barcode scanner.";
  if (badgeEl) badgeEl.style.display = "none";
  if (timeEl) timeEl.textContent = "";
  if (msgEl) msgEl.textContent = "";
  if (photoImg) photoImg.style.display = "none";
  if (photoPlaceholder) photoPlaceholder.style.display = "block";
  if (timerEl) timerEl.textContent = "Ready for scan";
}

/* ==========================================================================
   Activity History (Last 10 Scans)
   ========================================================================== */
function addToScanHistory(item) {
  scanHistory.unshift(item);
  if (scanHistory.length > 10) {
    scanHistory.pop();
  }
  renderScanHistory();
}

function renderScanHistory() {
  const tbody = document.getElementById("scan-history-tbody");
  if (!tbody) return;

  if (scanHistory.length === 0) {
    tbody.innerHTML = `<tr><td colspan="6" style="text-align: center; color: var(--text-muted); padding: 2rem;">No scans recorded yet today.</td></tr>`;
    return;
  }

  tbody.innerHTML = scanHistory.map((s) => `
    <tr>
      <td style="font-family: monospace; font-size: 0.8125rem;">${escapeHTML(s.time)}</td>
      <td style="font-weight: 600;">${escapeHTML(s.name)}</td>
      <td><span class="gate-badge-pill" style="font-size: 0.75rem;">${escapeHTML(s.roll)}</span></td>
      <td style="color: var(--text-muted); font-size: 0.8125rem;">${escapeHTML(s.classSec)}</td>
      <td><span class="result-badge ${escapeHTML(s.badgeClass)}" style="font-size: 0.75rem; padding: 0.2rem 0.5rem; margin: 0;">${escapeHTML(s.statusBadge)}</span></td>
      <td style="color: var(--text-muted); font-size: 0.8125rem;">${escapeHTML(s.message)}</td>
    </tr>
  `).join("");
}

/* ==========================================================================
   Today Summary Metrics & Roster
   ========================================================================== */
async function fetchTodaySummary() {
  try {
    const res = await Auth.fetchWithAuth("/api/gate/today");
    if (!res.ok) return;

    const data = await res.json();

    const statTotal = document.getElementById("stat-total");
    const statChecked = document.getElementById("stat-checked-in");
    const statOnTime = document.getElementById("stat-on-time");
    const statLate = document.getElementById("stat-late");
    const statNotArrived = document.getElementById("stat-not-arrived");

    if (statTotal) statTotal.textContent = data.total_enrolled || 0;
    if (statChecked) statChecked.textContent = data.checked_in || 0;
    if (statOnTime) statOnTime.textContent = data.on_time || 0;
    if (statLate) statLate.textContent = data.late || 0;
    if (statNotArrived) statNotArrived.textContent = data.not_arrived || 0;

    todayRoster = data.students || [];
    renderRosterTable();
  } catch (err) {
    console.warn("Failed to fetch today's gate summary:", err);
  }
}

async function loadLookups() {
  try {
    const res = await Auth.fetchWithAuth("/api/gate/lookups");
    if (!res.ok) return;
    const lookups = await res.json();

    const sel = document.getElementById("roster-filter-class");
    if (sel && Array.isArray(lookups)) {
      sel.innerHTML = `<option value="">All Classes & Sections</option>` +
        lookups.map((l) => `<option value="${l.class_id}_${l.section_id}">${escapeHTML(l.class_name)} (${escapeHTML(l.section_name)}) [${l.student_count}]</option>`).join("");
    }
  } catch (e) {
    // Non-admin may not have lookups; safe to ignore
  }
}

function renderRosterTable() {
  const tbody = document.getElementById("roster-tbody");
  if (!tbody) return;

  const filterClass = document.getElementById("roster-filter-class");
  const filterStatus = document.getElementById("roster-filter-status");
  const searchInput = document.getElementById("roster-search");

  let filtered = [...todayRoster];

  // Class & Section Filter
  if (filterClass && filterClass.value) {
    const [cID, sID] = filterClass.value.split("_");
    filtered = filtered.filter((s) => true); // In full list, class lookup applies
  }

  // Status Filter
  if (filterStatus && filterStatus.value) {
    const stVal = filterStatus.value;
    filtered = filtered.filter((s) => s.status === stVal);
  }

  // Search Filter
  if (searchInput && searchInput.value.trim()) {
    const q = searchInput.value.trim().toLowerCase();
    filtered = filtered.filter((s) =>
      (s.name && s.name.toLowerCase().includes(q)) ||
      (s.roll && s.roll.toLowerCase().includes(q))
    );
  }

  if (filtered.length === 0) {
    tbody.innerHTML = `<tr><td colspan="6" style="text-align: center; color: var(--text-muted); padding: 1.5rem;">No students match the selected filter.</td></tr>`;
    return;
  }

  tbody.innerHTML = filtered.map((s) => {
    let statusBadge = `<span class="result-badge" style="background: #94a3b8; color: white; font-size: 0.75rem; padding: 0.2rem 0.5rem; margin: 0;">NOT ARRIVED</span>`;
    if (s.status === "present") {
      statusBadge = `<span class="result-badge badge-present" style="font-size: 0.75rem; padding: 0.2rem 0.5rem; margin: 0;">PRESENT</span>`;
    } else if (s.status === "late") {
      statusBadge = `<span class="result-badge badge-late" style="font-size: 0.75rem; padding: 0.2rem 0.5rem; margin: 0;">LATE</span>`;
    }

    let timeStr = "-";
    if (s.check_in_time) {
      const d = new Date(s.check_in_time);
      timeStr = new Intl.DateTimeFormat("en-US", {
        timeZone: "Asia/Dhaka",
        hour: "2-digit",
        minute: "2-digit",
        hour12: true,
      }).format(d);
    }

    return `
      <tr>
        <td style="font-weight: 600;">${escapeHTML(s.roll || "-")}</td>
        <td>${escapeHTML(s.name || "Student")}</td>
        <td>${escapeHTML(s.class_name || "-")}</td>
        <td>${escapeHTML(s.section || "-")}</td>
        <td style="font-family: monospace; font-size: 0.8125rem;">${escapeHTML(timeStr)}</td>
        <td>${statusBadge}</td>
      </tr>
    `;
  }).join("");
}

/* ==========================================================================
   Utilities
   ========================================================================== */
function escapeHTML(str) {
  if (!str) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#039;");
}
