const authHeaders = () => {
  const token = localStorage.getItem("bidya_auth_token") || "";
  return {
    "Content-Type": "application/json",
    Authorization: `Bearer ${token}`,
  };
};

const CATEGORY_LABELS = {
  vacation: "Vacation / Holiday",
  final_exam: "Final / Midterm",
  class_test: "Class Test",
  quiz: "Quiz",
  assignment: "Assignment",
  event: "School Event",
};

const DONE_STORAGE_KEY = "bidya_calendar_done_items";
let doneSet = new Set(JSON.parse(localStorage.getItem(DONE_STORAGE_KEY) || "[]"));

let currentYear = new Date().getFullYear();
let currentMonth = new Date().getMonth() + 1; // 1-12
let activeCategory = "all";
let selectedDate = formatDate(new Date());
let monthEvents = [];
let heavyDays = {};
let isStaff = false;

const daysGrid = document.getElementById("daysGrid");
const monthLabel = document.getElementById("monthLabel");
const selectedDayTitle = document.getElementById("selectedDayTitle");
const dayEventsList = document.getElementById("dayEventsList");
const heavyDayWarning = document.getElementById("heavyDayWarning");
const upcomingList = document.getElementById("upcomingList");
const countdownText = document.getElementById("countdownText");
const countdownPill = document.getElementById("countdownPill");
const openAddBtn = document.getElementById("openAddBtn");
const eventModal = document.getElementById("eventModal");
const eventForm = document.getElementById("eventForm");

function formatDate(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function saveDoneSet() {
  localStorage.setItem(DONE_STORAGE_KEY, JSON.stringify([...doneSet]));
}

async function checkRole() {
  try {
    const res = await fetch("/api/auth/me", { headers: authHeaders() });
    if (res.ok) {
      const data = await res.json();
      const role = data.role || (data.user && data.user.role) || "";
      if (role === "admin" || role === "teacher") {
        isStaff = true;
        openAddBtn.classList.remove("hidden");
      }
    }
  } catch (_) {}
}

async function loadCalendar() {
  const url = `/api/calendar/events?year=${currentYear}&month=${currentMonth}&category=${encodeURIComponent(activeCategory)}`;
  try {
    const res = await fetch(url, { headers: authHeaders() });
    if (!res.ok) return;
    const data = await res.json();
    monthEvents = data.events || [];
    heavyDays = data.heavy_days || {};
    renderGrid();
    renderDayDetails(selectedDate);
    renderUpcoming();
    renderCountdown();
  } catch (err) {
    console.error("Failed to load calendar", err);
  }
}

function renderGrid() {
  const monthNames = [
    "January", "February", "March", "April", "May", "June",
    "July", "August", "September", "October", "November", "December"
  ];
  monthLabel.textContent = `${monthNames[currentMonth - 1]} ${currentYear}`;
  daysGrid.innerHTML = "";

  const firstDay = new Date(currentYear, currentMonth - 1, 1).getDay();
  const daysInMonth = new Date(currentYear, currentMonth, 0).getDate();
  const todayStr = formatDate(new Date());

  // Group events by date
  const byDate = {};
  monthEvents.forEach((ev) => {
    if (!byDate[ev.date]) byDate[ev.date] = [];
    byDate[ev.date].push(ev);
  });

  // Leading empty cells
  for (let i = 0; i < firstDay; i++) {
    const empty = document.createElement("div");
    empty.className = "day-cell other-month";
    daysGrid.appendChild(empty);
  }

  for (let day = 1; day <= daysInMonth; day++) {
    const dateStr = `${currentYear}-${String(currentMonth).padStart(2, "0")}-${String(day).padStart(2, "0")}`;
    const cell = document.createElement("div");
    cell.className = "day-cell";
    if (dateStr === todayStr) cell.classList.add("today");
    if (dateStr === selectedDate) cell.classList.add("selected");

    const top = document.createElement("div");
    top.className = "day-top";
    top.innerHTML = `<span>${day}</span>${heavyDays[dateStr] ? `<span class="heavy-badge" title="Heavy workload day">⚠️ ${heavyDays[dateStr]}</span>` : ""}`;
    cell.appendChild(top);

    const evs = byDate[dateStr] || [];
    evs.slice(0, 3).forEach((ev) => {
      const chip = document.createElement("div");
      chip.className = `chip cat-${ev.category}`;
      if (doneSet.has(ev.id)) chip.classList.add("done");
      chip.textContent = ev.title;
      chip.title = `${CATEGORY_LABELS[ev.category] || ev.category}: ${ev.title}`;
      cell.appendChild(chip);
    });

    if (evs.length > 3) {
      const more = document.createElement("div");
      more.style.fontSize = "0.7rem";
      more.style.color = "#64748b";
      more.textContent = `+${evs.length - 3} more`;
      cell.appendChild(more);
    }

    cell.addEventListener("click", () => {
      selectedDate = dateStr;
      renderGrid();
      renderDayDetails(dateStr);
    });

    daysGrid.appendChild(cell);
  }
}

function renderDayDetails(dateStr) {
  selectedDayTitle.textContent = `Events on ${dateStr}`;
  const evs = monthEvents.filter((e) => e.date === dateStr);

  if (heavyDays[dateStr]) {
    heavyDayWarning.classList.remove("hidden");
  } else {
    heavyDayWarning.classList.add("hidden");
  }

  if (evs.length === 0) {
    dayEventsList.innerHTML = `<p class="empty-text">No events scheduled for this date.</p>`;
    return;
  }

  dayEventsList.innerHTML = "";
  evs.forEach((ev) => {
    const isDone = doneSet.has(ev.id);
    const div = document.createElement("div");
    div.className = `event-item ${isDone ? "done-item" : ""}`;

    const canTrack = ev.category !== "vacation";
    div.innerHTML = `
      <div class="ev-header">
        <div class="ev-title">${escapeHtml(ev.title)}</div>
        <span class="badge cat-${ev.category}">${CATEGORY_LABELS[ev.category] || ev.category}</span>
      </div>
      ${ev.description ? `<div class="ev-meta">${escapeHtml(ev.description)}</div>` : ""}
      <div class="ev-actions">
        ${canTrack ? `<label style="font-size:0.8rem;cursor:pointer;display:flex;align-items:center;gap:4px;">
          <input type="checkbox" ${isDone ? "checked" : ""} data-toggle-done="${ev.id}" /> Prepared / Done
        </label>` : ""}
        ${isStaff && ev.editable ? `
          <button class="btn btn-sm" data-edit="${ev.raw_id}">Edit</button>
          <button class="btn btn-sm btn-danger" data-del="${ev.raw_id}">Delete</button>
        ` : ""}
      </div>
    `;

    const chk = div.querySelector(`[data-toggle-done="${ev.id}"]`);
    if (chk) {
      chk.addEventListener("change", () => {
        if (chk.checked) doneSet.add(ev.id);
        else doneSet.delete(ev.id);
        saveDoneSet();
        renderGrid();
        renderDayDetails(dateStr);
      });
    }

    const editBtn = div.querySelector(`[data-edit="${ev.raw_id}"]`);
    if (editBtn) {
      editBtn.addEventListener("click", () => openModal(ev));
    }

    const delBtn = div.querySelector(`[data-del="${ev.raw_id}"]`);
    if (delBtn) {
      delBtn.addEventListener("click", () => deleteEvent(ev.raw_id));
    }

    dayEventsList.appendChild(div);
  });
}

function renderUpcoming() {
  const todayStr = formatDate(new Date());
  const upcoming = monthEvents.filter((e) => e.date >= todayStr).slice(0, 5);
  if (upcoming.length === 0) {
    upcomingList.innerHTML = `<p class="empty-text">No upcoming events in this month.</p>`;
    return;
  }
  upcomingList.innerHTML = upcoming
    .map((ev) => {
      const diff = dayDiff(todayStr, ev.date);
      const label = diff === 0 ? "Today" : diff === 1 ? "Tomorrow" : `In ${diff} days`;
      return `
        <div class="event-item" style="cursor:pointer;" data-jump="${ev.date}">
          <div class="ev-header">
            <span class="ev-title">${escapeHtml(ev.title)}</span>
            <span class="badge cat-${ev.category}">${label}</span>
          </div>
          <div class="ev-meta">${ev.date} &bull; ${CATEGORY_LABELS[ev.category] || ev.category}</div>
        </div>
      `;
    })
    .join("");

  upcomingList.querySelectorAll("[data-jump]").forEach((el) => {
    el.addEventListener("click", () => {
      selectedDate = el.getAttribute("data-jump");
      renderGrid();
      renderDayDetails(selectedDate);
    });
  });
}

function renderCountdown() {
  const todayStr = formatDate(new Date());
  const nextAcademic = monthEvents.find(
    (e) => e.date >= todayStr && e.category !== "vacation" && !doneSet.has(e.id)
  );
  if (!nextAcademic) {
    countdownText.textContent = "All clear! No pending exams or deadlines this month.";
    countdownPill.textContent = "Relax";
    return;
  }
  const diff = dayDiff(todayStr, nextAcademic.date);
  countdownText.textContent = `Next Up: ${nextAcademic.title} (${CATEGORY_LABELS[nextAcademic.category]}) on ${nextAcademic.date}`;
  countdownPill.textContent = diff === 0 ? "TODAY" : diff === 1 ? "TOMORROW" : `${diff} DAYS LEFT`;
}

function dayDiff(fromStr, toStr) {
  const a = new Date(fromStr + "T00:00:00");
  const b = new Date(toStr + "T00:00:00");
  return Math.round((b - a) / (1000 * 60 * 60 * 24));
}

function openModal(ev = null) {
  document.getElementById("formError").textContent = "";
  if (ev) {
    document.getElementById("modalTitle").textContent = "Edit Academic Event";
    document.getElementById("editEventId").value = ev.raw_id;
    document.getElementById("evTitle").value = ev.title;
    document.getElementById("evCategory").value = ev.category;
    document.getElementById("evDate").value = ev.date;
    document.getElementById("evDesc").value = ev.description || "";
  } else {
    document.getElementById("modalTitle").textContent = "Add Academic Event";
    document.getElementById("editEventId").value = "";
    eventForm.reset();
    document.getElementById("evDate").value = selectedDate || formatDate(new Date());
  }
  eventModal.classList.remove("hidden");
}

async function deleteEvent(id) {
  if (!confirm("Delete this event?")) return;
  const res = await fetch(`/api/calendar/events/${id}`, {
    method: "DELETE",
    headers: authHeaders(),
  });
  if (res.ok) loadCalendar();
}

eventForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  const editId = document.getElementById("editEventId").value;
  const payload = {
    title: document.getElementById("evTitle").value.trim(),
    category: document.getElementById("evCategory").value,
    date: document.getElementById("evDate").value,
    description: document.getElementById("evDesc").value.trim(),
  };

  const url = editId ? `/api/calendar/events/${editId}` : "/api/calendar/events";
  const method = editId ? "PUT" : "POST";

  const res = await fetch(url, {
    method,
    headers: authHeaders(),
    body: JSON.stringify(payload),
  });
  const data = await res.json();
  if (!res.ok) {
    document.getElementById("formError").textContent = data.error || "Failed to save event";
    return;
  }
  eventModal.classList.add("hidden");
  loadCalendar();
});

document.getElementById("exportIcsBtn").addEventListener("click", async () => {
  const url = `/api/calendar/export.ics?year=${currentYear}&month=${currentMonth}&category=${encodeURIComponent(activeCategory)}`;
  const res = await fetch(url, { headers: authHeaders() });
  if (!res.ok) return alert("Failed to export calendar.");
  const blob = await res.blob();
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = `bidya-pathsala-${currentYear}-${currentMonth}.ics`;
  link.click();
});

document.getElementById("prevMonthBtn").addEventListener("click", () => {
  currentMonth--;
  if (currentMonth < 1) { currentMonth = 12; currentYear--; }
  loadCalendar();
});
document.getElementById("nextMonthBtn").addEventListener("click", () => {
  currentMonth++;
  if (currentMonth > 12) { currentMonth = 1; currentYear++; }
  loadCalendar();
});
document.getElementById("todayBtn").addEventListener("click", () => {
  const now = new Date();
  currentYear = now.getFullYear();
  currentMonth = now.getMonth() + 1;
  selectedDate = formatDate(now);
  loadCalendar();
});

openAddBtn.addEventListener("click", () => openModal());
document.getElementById("closeModalBtn").addEventListener("click", () => eventModal.classList.add("hidden"));

document.querySelectorAll(".filter-btn").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".filter-btn").forEach((b) => b.classList.remove("active"));
    btn.classList.add("active");
    activeCategory = btn.getAttribute("data-cat");
    loadCalendar();
  });
});

function escapeHtml(str) {
  return String(str).replace(/[&<>"']/g, (m) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  }[m]));
}

(async function init() {
  await checkRole();
  await loadCalendar();
})();