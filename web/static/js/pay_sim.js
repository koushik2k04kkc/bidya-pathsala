(() => {
  "use strict";

  const root = document.getElementById("sim-root");
  if (!root) return;
  const ref = root.getAttribute("data-ref") || "";
  const methodLabel = (root.getAttribute("data-method") || "").toLowerCase();
  const initialStep = root.getAttribute("data-step") || "wallet";

  const walletForm = document.getElementById("sim-wallet-form");
  const otpForm = document.getElementById("sim-otp-form");
  const doneBox = document.getElementById("sim-done-box");
  const alertBox = document.getElementById("sim-alert");
  const statusEl = document.getElementById("sim-status-val");
  const maskedEl = document.getElementById("sim-masked-phone");
  const doneText = document.getElementById("sim-done-text");
  const returnLink = document.getElementById("sim-return-link");

  function applyGatewayBrand() {
    root.classList.remove("brand-bkash", "brand-nagad", "brand-card");
    const titleEl = document.getElementById("gw-title");
    const pillEl = document.getElementById("gw-brand-pill");
    const phoneLabel = document.getElementById("gw-phone-label");

    if (methodLabel.includes("nagad")) {
      root.classList.add("brand-nagad");
      if (titleEl) titleEl.textContent = "Nagad Payment Checkout";
      if (pillEl) pillEl.textContent = "Nagad (Demo)";
      if (phoneLabel) phoneLabel.textContent = "Your Nagad Account Number";
    } else if (methodLabel.includes("card")) {
      root.classList.add("brand-card");
      if (titleEl) titleEl.textContent = "Card Payment Gateway";
      if (pillEl) pillEl.textContent = "Card (Demo)";
      if (phoneLabel) phoneLabel.textContent = "Card / Account Reference Number";
    } else {
      root.classList.add("brand-bkash");
      if (titleEl) titleEl.textContent = "bKash Payment Checkout";
      if (pillEl) pillEl.textContent = "bKash (Demo)";
      if (phoneLabel) phoneLabel.textContent = "Your bKash Account Number";
    }
  }

  function syncStepper(step) {
    document.getElementById("gw-step-1")?.classList.toggle("active", step === "wallet");
    document.getElementById("gw-step-2")?.classList.toggle("active", step === "otp");
    document.getElementById("gw-step-3")?.classList.toggle("active", step === "done");
  }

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
    syncStepper(step);
    if (statusEl && statusVal) statusEl.textContent = statusVal;
    if (walletForm) walletForm.style.display = step === "wallet" ? "flex" : "none";
    if (otpForm) otpForm.style.display = step === "otp" ? "flex" : "none";
    if (doneBox) doneBox.style.display = step === "done" ? "flex" : "none";
    if (doneText && message) doneText.textContent = message;
    if (returnLink && redirectURL) returnLink.setAttribute("href", redirectURL);
  }

  applyGatewayBrand();
  syncStepper(initialStep);

  document.getElementById("btn-fill-demo-wallet")?.addEventListener("click", () => {
    const inp = document.getElementById("sim-phone-input");
    if (inp) inp.value = "01712345678";
  });

  document.getElementById("btn-fill-demo-otp")?.addEventListener("click", () => {
    const inp = document.getElementById("sim-otp-input");
    if (inp) inp.value = "123456";
  });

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
        showAlert(data.message || "Demo wallet accepted. Please enter verification OTP.", "info");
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
          }, 1000);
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
