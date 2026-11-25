/**
 * Student Profile QR Integration Widget
 * Self-contained script that attaches to #profile-actions[data-student-id]
 * if present on student_profile.html without modifying shared files.
 */

(function () {
  async function initQRWidget() {
    const profileActions = document.getElementById("profile-actions");
    if (!profileActions) {
      return; // Element not found; silently do nothing
    }

    const studentID = profileActions.getAttribute("data-student-id");
    if (!studentID) {
      return; // No student ID attribute; silently do nothing
    }

    let currentUser = null;
    if (typeof Auth !== "undefined" && Auth.getUser) {
      currentUser = Auth.getUser();
      if (!currentUser && Auth.verifyAuth) {
        currentUser = await Auth.verifyAuth();
      }
    }

    // 1. Append Download ID Card Button
    const btnDownload = document.createElement("button");
    btnDownload.type = "button";
    btnDownload.id = "btn-gate-profile-download-card";
    btnDownload.className = "btn btn-outline";
    btnDownload.style.display = "inline-flex";
    btnDownload.style.alignItems = "center";
    btnDownload.style.gap = "0.35rem";
    btnDownload.innerHTML = "<span>🪪 Download ID Card</span>";

    btnDownload.addEventListener("click", async () => {
      try {
        btnDownload.disabled = true;
        btnDownload.textContent = "Downloading...";
        const res = await Auth.fetchWithAuth(`/api/gate/card/${studentID}`);
        if (!res.ok) {
          const err = await res.json().catch(() => ({}));
          alert(err.error || "Failed to download student ID card");
          return;
        }
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `student-card-${studentID}.pdf`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        setTimeout(() => URL.revokeObjectURL(url), 3000);
      } catch (e) {
        console.error("ID card download failed:", e);
        alert("Error downloading ID card");
      } finally {
        btnDownload.disabled = false;
        btnDownload.innerHTML = "<span>🪪 Download ID Card</span>";
      }
    });

    profileActions.appendChild(btnDownload);

    // 2. If Current User is Admin, also Append Regenerate QR Button
    if (currentUser && currentUser.role === "admin") {
      const btnRegen = document.createElement("button");
      btnRegen.type = "button";
      btnRegen.id = "btn-gate-profile-regen-qr";
      btnRegen.className = "btn btn-danger";
      btnRegen.style.display = "inline-flex";
      btnRegen.style.alignItems = "center";
      btnRegen.style.gap = "0.35rem";
      btnRegen.innerHTML = "<span>🔄 Regenerate QR</span>";

      btnRegen.addEventListener("click", async () => {
        const confirmed = window.confirm(
          "WARNING: Regenerating this QR pass will instantly invalidate the student's previously printed physical ID card and mobile QR pass. Proceed?"
        );
        if (!confirmed) return;

        try {
          btnRegen.disabled = true;
          btnRegen.textContent = "Regenerating...";
          const res = await Auth.fetchWithAuth(`/api/gate/qr/${studentID}/regenerate`, {
            method: "POST",
          });
          if (!res.ok) {
            const err = await res.json().catch(() => ({}));
            alert(err.error || "Failed to regenerate QR code");
            return;
          }
          const data = await res.json();
          alert(`QR Code regenerated successfully! Active Card Version: ${data.version}.`);
        } catch (e) {
          console.error("QR regeneration failed:", e);
          alert("Error regenerating QR pass");
        } finally {
          btnRegen.disabled = false;
          btnRegen.innerHTML = "<span>🔄 Regenerate QR</span>";
        }
      });

      profileActions.appendChild(btnRegen);
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initQRWidget);
  } else {
    initQRWidget();
  }
})();
