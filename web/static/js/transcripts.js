/**
 * Transcripts & Certificates Management UI Controller
 */

(function () {
  let selectedStudent = null;
  let activeRevokeDocId = null;
  let activeBlobUrl = null;

  document.addEventListener("DOMContentLoaded", async () => {
    // 1. Verify User Session
    let user = Auth.getUser();
    if (!user) {
      user = await Auth.verifyAuth();
    }
    if (!user) {
      window.location.href = "/login";
      return;
    }

    const rolePill = document.getElementById("role-pill");
    if (rolePill) {
      rolePill.textContent = "Role: " + user.role.toUpperCase();
    }

    initQRVerifier();

    // 2. View Switching Based on Role
    const adminView = document.getElementById("admin-view");
    const studentView = document.getElementById("student-view");
    const restrictedView = document.getElementById("restricted-view");

    if (user.role === "admin") {
      if (adminView) adminView.style.display = "block";
      initAdminView();
    } else if (user.role === "student") {
      if (studentView) studentView.style.display = "block";
      initStudentView();
    } else {
      if (restrictedView) restrictedView.style.display = "block";
    }
  });

  /* -------------------------------------------------------------
   * Admin View Controller
   * ------------------------------------------------------------- */
  function initAdminView() {
    const searchInput = document.getElementById("student-search-input");
    const searchResults = document.getElementById("student-search-results");
    const sessionInput = document.getElementById("transcript-session-input");

    const btnTranscript = document.getElementById("btn-gen-transcript");
    const btnTestimonial = document.getElementById("btn-gen-testimonial");
    const btnBonafide = document.getElementById("btn-gen-bonafide");

    // Student Search with Debounce
    let debounceTimer = null;
    searchInput.addEventListener("input", (e) => {
      clearTimeout(debounceTimer);
      const query = e.target.value.trim();
      if (query.length < 1) {
        searchResults.style.display = "none";
        searchResults.innerHTML = "";
        return;
      }

      debounceTimer = setTimeout(async () => {
        try {
          const res = await Auth.fetchWithAuth(`/api/transcripts/students?q=${encodeURIComponent(query)}`);
          if (!res.ok) return;
          const data = await res.json();
          renderSearchResults(data.students || []);
        } catch (err) {
          console.error("Search failed:", err);
        }
      }, 250);
    });

    // Close search dropdown on click outside
    document.addEventListener("click", (e) => {
      if (!searchInput.contains(e.target) && !searchResults.contains(e.target)) {
        searchResults.style.display = "none";
      }
    });

    function renderSearchResults(students) {
      searchResults.innerHTML = "";
      if (students.length === 0) {
        searchResults.innerHTML = `<div style="padding: 0.75rem 1rem; color: #94a3b8; font-size: 0.85rem;">No students found</div>`;
        searchResults.style.display = "block";
        return;
      }

      students.forEach((s) => {
        const item = document.createElement("div");
        item.className = "search-item";
        item.innerHTML = `
          <div class="search-item-name">${escapeHTML(s.name || "Student #" + s.id)}</div>
          <div class="search-item-meta">Roll: ${escapeHTML(s.roll_number || "-")} &bull; Class: ${escapeHTML(s.class_name || "-")} (${escapeHTML(s.section_name || "-")})</div>
        `;
        item.addEventListener("click", () => {
          selectStudent(s);
          searchResults.style.display = "none";
          searchInput.value = s.name || s.roll_number;
        });
        searchResults.appendChild(item);
      });
      searchResults.style.display = "block";
    }

    function selectStudent(student) {
      selectedStudent = student;
      const box = document.getElementById("selected-student-box");
      document.getElementById("sel-student-name").textContent = student.name || "Student #" + student.id;
      document.getElementById("sel-student-roll").textContent = "Roll: " + (student.roll_number || "N/A");
      document.getElementById("sel-student-class").textContent = `${student.class_name || "-"} (${student.section_name || "-"})`;
      document.getElementById("sel-student-id").textContent = student.id;
      box.style.display = "block";

      btnTranscript.disabled = false;
      btnTestimonial.disabled = false;
      btnBonafide.disabled = false;
    }

    // Document Generation Buttons
    btnTranscript.addEventListener("click", async () => {
      if (!selectedStudent) return;
      const session = sessionInput.value.trim() || "2026";
      await fetchAndPreviewDocument(
        `/api/transcripts/${selectedStudent.id}?session=${encodeURIComponent(session)}`,
        `transcript-${selectedStudent.roll_number || selectedStudent.id}-${session}.pdf`
      );
    });

    btnTestimonial.addEventListener("click", async () => {
      if (!selectedStudent) return;
      await fetchAndPreviewDocument(
        `/api/certificates/testimonial/${selectedStudent.id}`,
        `testimonial-${selectedStudent.roll_number || selectedStudent.id}.pdf`
      );
    });

    btnBonafide.addEventListener("click", async () => {
      if (!selectedStudent) return;
      await fetchAndPreviewDocument(
        `/api/certificates/bonafide/${selectedStudent.id}`,
        `bonafide-${selectedStudent.roll_number || selectedStudent.id}.pdf`
      );
    });

    // Audit Logs and Filters
    const typeFilter = document.getElementById("filter-doc-type");
    const statusFilter = document.getElementById("filter-doc-status");
    const btnRefresh = document.getElementById("btn-refresh-logs");

    typeFilter.addEventListener("change", () => loadDocuments());
    statusFilter.addEventListener("change", () => loadDocuments());
    btnRefresh.addEventListener("click", () => loadDocuments());

    // Revocation Modal Elements
    const modal = document.getElementById("revoke-modal");
    const btnCancelRevoke = document.getElementById("btn-cancel-revoke");
    const btnConfirmRevoke = document.getElementById("btn-confirm-revoke");
    const reasonInput = document.getElementById("revoke-reason-input");

    btnCancelRevoke.addEventListener("click", () => {
      modal.classList.remove("active");
    });

    btnConfirmRevoke.addEventListener("click", async () => {
      if (!activeRevokeDocId) return;
      const reason = reasonInput.value.trim();
      try {
        const res = await Auth.fetchWithAuth(`/api/transcripts/revoke/${activeRevokeDocId}`, {
          method: "POST",
          body: JSON.stringify({ reason }),
        });
        const data = await res.json();
        if (!res.ok) {
          alert(data.error || "Failed to revoke document");
          return;
        }
        modal.classList.remove("active");
        loadDocuments();
      } catch (err) {
        console.error("Revoke error:", err);
        alert("Network error revoking document");
      }
    });

    // Initial audit log load
    loadDocuments();
  }

  /* -------------------------------------------------------------
   * Student View Controller
   * ------------------------------------------------------------- */
  function initStudentView() {
    const btnView = document.getElementById("btn-student-view-transcript");
    const sessionInput = document.getElementById("student-session-input");
    const pdfFrame = document.getElementById("student-pdf-frame");
    const pdfPlaceholder = document.getElementById("student-pdf-placeholder");

    btnView.addEventListener("click", async () => {
      const session = sessionInput.value.trim() || "2026";
      btnView.disabled = true;
      btnView.textContent = "Loading...";

      try {
        const res = await Auth.fetchWithAuth(`/api/transcripts/pdf?session=${encodeURIComponent(session)}`);
        if (!res.ok) {
          const errData = await res.json().catch(() => ({}));
          alert(errData.error || "Unable to retrieve your transcript records");
          btnView.disabled = false;
          btnView.textContent = "👁️ View & Download Transcript";
          return;
        }

        const blob = await res.blob();
        if (activeBlobUrl) {
          URL.revokeObjectURL(activeBlobUrl);
        }
        activeBlobUrl = URL.createObjectURL(blob);
        pdfFrame.src = activeBlobUrl;
        pdfFrame.style.display = "block";
        pdfPlaceholder.style.display = "none";
      } catch (err) {
        console.error("Student transcript fetch failed:", err);
        alert("Error loading transcript");
      } finally {
        btnView.disabled = false;
        btnView.textContent = "👁️ View & Download Transcript";
      }
    });
  }

  /* -------------------------------------------------------------
   * Shared PDF Preview Loader
   * ------------------------------------------------------------- */
  async function fetchAndPreviewDocument(url, filename) {
    const pdfFrame = document.getElementById("pdf-frame");
    const pdfPlaceholder = document.getElementById("pdf-placeholder");
    const previewActions = document.getElementById("preview-actions");
    const btnNewTab = document.getElementById("btn-preview-newtab");
    const btnDownload = document.getElementById("btn-preview-download");

    try {
      const res = await Auth.fetchWithAuth(url);
      if (!res.ok) {
        const err = await res.json().catch(() => ({}));
        alert(err.error || "Failed to generate document");
        return;
      }

      const blob = await res.blob();
      if (activeBlobUrl) {
        URL.revokeObjectURL(activeBlobUrl);
      }
      activeBlobUrl = URL.createObjectURL(blob);

      pdfFrame.src = activeBlobUrl;
      pdfFrame.style.display = "block";
      pdfPlaceholder.style.display = "none";

      btnNewTab.href = activeBlobUrl;
      btnDownload.href = activeBlobUrl;
      btnDownload.download = filename;
      previewActions.style.display = "flex";

      // Refresh documents table to show newly issued cert
      loadDocuments();
    } catch (err) {
      console.error("Failed to load PDF:", err);
      alert("Network error loading PDF document");
    }
  }

  /* -------------------------------------------------------------
   * Audit Logs Loader
   * ------------------------------------------------------------- */
  async function loadDocuments(page = 1) {
    const tableBody = document.getElementById("documents-table-body");
    if (!tableBody) return;

    const type = document.getElementById("filter-doc-type").value;
    const status = document.getElementById("filter-doc-status").value;

    try {
      let queryUrl = `/api/transcripts/documents?page=${page}&page_size=20`;
      if (type) queryUrl += `&type=${encodeURIComponent(type)}`;
      if (status) queryUrl += `&status=${encodeURIComponent(status)}`;

      const res = await Auth.fetchWithAuth(queryUrl);
      if (!res.ok) return;

      const data = await res.json();
      renderDocumentRows(data.documents || []);
    } catch (err) {
      console.error("Failed to load documents log:", err);
    }
  }

  function renderDocumentRows(docs) {
    const tableBody = document.getElementById("documents-table-body");
    tableBody.innerHTML = "";

    if (docs.length === 0) {
      tableBody.innerHTML = `<tr><td colspan="6" style="text-align: center; color: #94a3b8; padding: 2rem;">No issued documents matching filters.</td></tr>`;
      return;
    }

    docs.forEach((doc) => {
      const tr = document.createElement("tr");

      let typeBadgeClass = "badge-transcript";
      if (doc.type === "testimonial") typeBadgeClass = "badge-testimonial";
      if (doc.type === "bonafide") typeBadgeClass = "badge-bonafide";

      const statusBadge = doc.status === "valid"
        ? `<span class="badge badge-valid">VALID</span>`
        : `<span class="badge badge-revoked">REVOKED</span>`;

      const studentName = doc.student && doc.student.user ? doc.student.user.name : "Student #" + doc.student_id;
      const dateFormatted = doc.issued_at ? new Date(doc.issued_at).toLocaleDateString() : "-";

      tr.innerHTML = `
        <td><strong style="color: #1e3a8a;">${escapeHTML(doc.cert_number)}</strong></td>
        <td><span class="badge ${typeBadgeClass}">${escapeHTML(doc.type)}</span></td>
        <td>${escapeHTML(studentName)}</td>
        <td>${dateFormatted}</td>
        <td>${statusBadge}</td>
        <td>
          <div style="display: flex; gap: 0.5rem;">
            <a href="/verify/${encodeURIComponent(doc.cert_number)}" target="_blank" class="btn-action btn-action-secondary" style="padding: 0.25rem 0.5rem; font-size: 0.75rem;">🔍 Verify</a>
            ${doc.status === "valid" ? `<button class="btn-revoke-trigger btn-action" style="background: #fee2e2; color: #991b1b; padding: 0.25rem 0.5rem; font-size: 0.75rem;" data-id="${doc.id}" data-cert="${escapeHTML(doc.cert_number)}">Revoke</button>` : ""}
          </div>
        </td>
      `;

      const revokeBtn = tr.querySelector(".btn-revoke-trigger");
      if (revokeBtn) {
        revokeBtn.addEventListener("click", () => {
          activeRevokeDocId = doc.id;
          document.getElementById("revoke-modal-cert").textContent = doc.cert_number;
          document.getElementById("revoke-reason-input").value = "";
          document.getElementById("revoke-modal").classList.add("active");
        });
      }

      tableBody.appendChild(tr);
    });
  }

  function escapeHTML(str) {
    if (!str) return "";
    return str
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#039;");
  }

  /* -------------------------------------------------------------
   * Built-In QR & Certificate Number Verifier
   * ------------------------------------------------------------- */
  function extractCertNumber(raw) {
    const val = (raw || "").trim();
    if (!val) return "";
    // Support full URL like https://.../verify/VP-TR-2026-000001
    const match = val.match(/\/verify\/([^/?#\s]+)/i);
    if (match && match[1]) {
      return decodeURIComponent(match[1]).trim();
    }
    return val;
  }

  function initQRVerifier() {
    const inputEl = document.getElementById("tr-verify-input");
    const btnVerify = document.getElementById("btn-tr-verify-now");
    const btnCam = document.getElementById("btn-tr-cam-toggle");
    const btnStop = document.getElementById("btn-tr-cam-stop");
    const fileInput = document.getElementById("tr-qr-file-input");
    const readerWrap = document.getElementById("tr-qr-reader-wrap");

    if (!inputEl || !btnVerify) return;

    let qrScanner = null;

    const stopCamera = async () => {
      if (qrScanner) {
        try {
          await qrScanner.stop();
          await qrScanner.clear();
        } catch (_) {}
        qrScanner = null;
      }
      if (readerWrap) readerWrap.style.display = "none";
    };

    btnVerify.addEventListener("click", () => {
      const cert = extractCertNumber(inputEl.value);
      if (!cert) {
        renderVerifyResult({ error: "Please enter a Certificate Number or scan a QR code first." }, 400, "");
        return;
      }
      inputEl.value = cert;
      verifyCertificate(cert);
    });

    inputEl.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        btnVerify.click();
      }
    });

    btnCam?.addEventListener("click", async () => {
      if (typeof Html5Qrcode === "undefined") {
        renderVerifyResult({ error: "QR scanner library failed to load. Please check internet connection or enter the Certificate # manually." }, 500, "");
        return;
      }
      if (qrScanner) {
        await stopCamera();
        return;
      }
      readerWrap.style.display = "block";
      qrScanner = new Html5Qrcode("tr-qr-reader");
      try {
        await qrScanner.start(
          { facingMode: "environment" },
          { fps: 10, qrbox: { width: 220, height: 220 } },
          async (decodedText) => {
            const cert = extractCertNumber(decodedText);
            inputEl.value = cert || decodedText;
            await stopCamera();
            if (cert) verifyCertificate(cert);
          },
          () => {}
        );
      } catch (err) {
        await stopCamera();
        renderVerifyResult({ error: "Camera access denied or unavailable. You can upload a QR image screenshot instead." }, 400, "");
      }
    });

    btnStop?.addEventListener("click", stopCamera);

    fileInput?.addEventListener("change", async (e) => {
      const file = e.target.files?.[0];
      if (!file) return;
      if (typeof Html5Qrcode === "undefined") {
        renderVerifyResult({ error: "QR image decoder library not available." }, 500, "");
        return;
      }
      await stopCamera();
      try {
        const tempScanner = new Html5Qrcode("tr-qr-hidden-scan");
        const decodedText = await tempScanner.scanFile(file, true);
        tempScanner.clear();
        const cert = extractCertNumber(decodedText);
        inputEl.value = cert || decodedText;
        if (cert) {
          verifyCertificate(cert);
        } else {
          renderVerifyResult({ error: "Could not read a valid Certificate ID from this QR code." }, 400, "");
        }
      } catch (_) {
        renderVerifyResult({ error: "No valid QR code detected in the uploaded image. Make sure the QR code is clear and cropped closely." }, 400, "");
      } finally {
        fileInput.value = "";
      }
    });
  }

  async function verifyCertificate(certNumber) {
    const resBox = document.getElementById("tr-verify-result");
    if (!resBox) return;
    resBox.style.display = "block";
    resBox.innerHTML = `<div style="padding: 0.75rem; color: #475569;">Checking institutional records for <strong>${escapeHTML(certNumber)}</strong>...</div>`;

    try {
      const res = await fetch(`/api/verify/${encodeURIComponent(certNumber)}`);
      const data = await res.json().catch(() => ({}));
      renderVerifyResult(data, res.status, certNumber);
    } catch (_) {
      renderVerifyResult({ error: "Network error verifying certificate." }, 500, certNumber);
    }
  }

  function renderVerifyResult(data, status, certNumber) {
    const resBox = document.getElementById("tr-verify-result");
    if (!resBox) return;
    resBox.style.display = "block";

    if (status === 404) {
      resBox.innerHTML = `
        <div style="padding: 1rem; border-radius: 8px; border: 2px solid #dc2626; background: #fef2f2; color: #991b1b;">
          <div style="font-size: 1rem; font-weight: 800;">❌ FAKE OR UNRECOGNIZED CERTIFICATE</div>
          <p style="margin: 0.35rem 0 0; font-size: 0.88rem;">
            No official document matching <strong>${escapeHTML(certNumber)}</strong> exists in বিদ্যা পাঠশালা records.
          </p>
        </div>
      `;
      return;
    }

    if (status >= 400 || data.error) {
      resBox.innerHTML = `
        <div style="padding: 0.85rem 1rem; border-radius: 8px; border: 1px solid #f59e0b; background: #fffbeb; color: #92400e; font-size: 0.88rem;">
          ${escapeHTML(data.error || "Unable to verify certificate.")}
        </div>
      `;
      return;
    }

    const issueStr = data.issue_date ? new Date(data.issue_date).toLocaleDateString() : "-";
    const gpaText = (data.gpa !== undefined && data.gpa !== null)
      ? `${Number(data.gpa).toFixed(2)} / 5.00${data.grade ? " (" + escapeHTML(data.grade) + ")" : ""}`
      : "N/A (Not Applicable)";
    const integrityText = data.data_matches
      ? "✅ Snapshot Hash Matches Live Database Records"
      : "⚠️ Academic Records Modified After Issuance";

    if (data.status === "valid" && data.data_matches) {
      resBox.innerHTML = `
        <div style="padding: 1rem; border-radius: 8px; border: 2px solid #16a34a; background: #f0fdf4; color: #166534;">
          <div style="display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 0.5rem;">
            <strong style="font-size: 1.02rem;">✅ AUTHENTIC &amp; VERIFIED CERTIFICATE</strong>
            <a href="/verify/${encodeURIComponent(data.cert_number)}" target="_blank" class="btn-action btn-action-primary" style="width: auto; padding: 0.35rem 0.75rem; font-size: 0.8rem;">Open Official Page &rarr;</a>
          </div>
          <div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: 0.5rem; margin-top: 0.65rem; font-size: 0.86rem; color: #0f172a;">
            <div><strong>Cert #:</strong> ${escapeHTML(data.cert_number)}</div>
            <div><strong>Type:</strong> ${escapeHTML((data.type || "").toUpperCase())}</div>
            <div><strong>Student:</strong> ${escapeHTML(data.student_name || "-")}</div>
            <div><strong>Class &amp; Roll:</strong> ${escapeHTML(data.class || "-")}${data.roll_number ? " (Roll " + escapeHTML(data.roll_number) + ")" : ""}</div>
            <div><strong>Verified GPA:</strong> <span style="color: #15803d; font-weight: 800;">${gpaText}</span></div>
            <div><strong>Issued:</strong> ${escapeHTML(issueStr)}${data.session ? " • Session " + escapeHTML(data.session) : ""}</div>
            <div style="grid-column: 1 / -1;"><strong>Integrity:</strong> ${integrityText}</div>
          </div>
        </div>
      `;
    } else if (data.status === "revoked") {
      resBox.innerHTML = `
        <div style="padding: 1rem; border-radius: 8px; border: 2px solid #dc2626; background: #fef2f2; color: #991b1b;">
          <div style="display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 0.5rem;">
            <strong style="font-size: 1.02rem;">⚠️ REVOKED / INVALID CERTIFICATE</strong>
            <a href="/verify/${encodeURIComponent(data.cert_number)}" target="_blank" class="btn-action btn-action-secondary" style="width: auto; padding: 0.35rem 0.75rem; font-size: 0.8rem;">View Details &rarr;</a>
          </div>
          <p style="margin: 0.45rem 0 0; font-size: 0.88rem;">
            <strong>${escapeHTML(data.cert_number)}</strong> (${escapeHTML(data.student_name || "-")}, ${escapeHTML(data.type || "-")}, GPA: ${gpaText}) was officially revoked.
            ${data.revoke_reason ? `Reason: ${escapeHTML(data.revoke_reason)}` : ""}
          </p>
        </div>
      `;
    } else {
      resBox.innerHTML = `
        <div style="padding: 1rem; border-radius: 8px; border: 2px solid #d97706; background: #fffbeb; color: #92400e;">
          <strong style="font-size: 1rem;">⚠️ VALID RECORD (RECORDS UPDATED)</strong>
          <p style="margin: 0.4rem 0 0; font-size: 0.88rem;">
            ${escapeHTML(data.cert_number)} — ${escapeHTML(data.student_name || "-")} (${escapeHTML(data.type || "-")}), Snapshot GPA: <strong>${gpaText}</strong>. ${integrityText}
          </p>
        </div>
      `;
    }
  }
})();
