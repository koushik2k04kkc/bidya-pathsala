(() => {
  "use strict";

  const root = document.getElementById("sim-root");
  if (!root) return;
  const ref = root.getAttribute("data-ref") || "";

  const walletForm = document.getElementById("sim-wallet-form");
  const otpForm = document.getElementById("sim-otp-form");
  const doneBox = document.getElementById("sim-done-box");
  const alertBox = document.getElementById("sim-alert");
  const statusEl = document.getElementById("sim-status-val");
  const maskedEl = document.getElementById("sim-masked-phone");
  const doneText = document.getElementById("sim-done-text");
  const returnLink = document.getElementById("sim-return-link");

  function showAlert(msg, kind) {
    if (!alertBox) return;
    if (!msg) {
      alertBox.style.display = "none";
      alertBox.textContent = "";
      return;
    }
    alertBox.className = "alert-box " + (kind === "success" ? "alert-success" : kind === "info" ? "alert-info" : "alert-error");
    alertBox.textContent = msg;
    alertBox.style.display = "block";
  }

  function showStep(step, redirectURL, message, statusVal) {
    if (statusEl && statusVal) statusEl.textContent = statusVal;
    if (walletForm) walletForm.style.display = step === "wallet" ? "flex" : "none";
    if (otpForm) otpForm.style.display = step === "otp" ? "flex" : "none";
    if (doneBox) doneBox.style.display = step === "done" ? "flex" : "none";
    if (doneText && message) doneText.textContent = message;
    if (returnLink && redirectURL) returnLink.setAttribute("href", redirectURL);
  }

  if (walletForm) {
    walletForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      showAlert("");
      const phoneInput = document.getElementById("sim-phone-input");
      const phone = phoneInput ? phoneInput.value.trim() : "";
      const btn = document.getElementById("btn-sim-wallet");
      if (btn) btn.disabled = true;

      try {
        const res = await fetch(`/api/pay-sim/${encodeURIComponent(ref)}/wallet`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ phone }),
        });
        const data = await res.json();
        if (!res.ok) {
          showAlert(data.error || "Invalid wallet number.", "error");
          return;
        }
        if (maskedEl) maskedEl.textContent = data.payer_phone_masked || "";
        showAlert(data.message || "Demo wallet accepted.", "info");
        showStep(data.step || "otp", data.redirect_url, data.message, data.status);
      } catch (_) {
        showAlert("Network error communicating with demo gateway.", "error");
      } finally {
        if (btn) btn.disabled = false;
      }
    });
  }

  if (otpForm) {
    otpForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      showAlert("");
      const otpInput = document.getElementById("sim-otp-input");
      const otp = otpInput ? otpInput.value.trim() : "";
      const btn = document.getElementById("btn-sim-otp");
      if (btn) btn.disabled = true;

      try {
        const res = await fetch(`/api/pay-sim/${encodeURIComponent(ref)}/otp`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ otp }),
        });
        const data = await res.json();
        if (!res.ok) {
          showAlert(data.error || "OTP verification failed.", "error");
          return;
        }
        const kind = data.status === "success" ? "success" : data.status === "pending" ? "info" : "error";
        showAlert(data.message || "Processed.", kind);
        showStep(data.step || "done", data.redirect_url, data.message, data.status);
        if (data.redirect_url && data.step === "done") {
          setTimeout(() => {
            window.location.href = data.redirect_url;
          }, 900);
        }
      } catch (_) {
        showAlert("Network error verifying demo OTP.", "error");
      } finally {
        if (btn) btn.disabled = false;
      }
    });
  }

  async function doCancel() {
    showAlert("");
    try {
      const res = await fetch(`/api/pay-sim/${encodeURIComponent(ref)}/cancel`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
      });
      const data = await res.json();
      if (!res.ok) {
        showAlert(data.error || "Unable to cancel payment.", "error");
        return;
      }
      showAlert(data.message || "Cancelled.", "info");
      showStep("done", data.redirect_url, data.message, data.status);
      if (data.redirect_url) {
        setTimeout(() => {
          window.location.href = data.redirect_url;
        }, 700);
      }
    } catch (_) {
      showAlert("Network error cancelling payment.", "error");
    }
  }

  document.getElementById("btn-sim-cancel-1")?.addEventListener("click", doCancel);
  document.getElementById("btn-sim-cancel-2")?.addEventListener("click", doCancel);
})();
