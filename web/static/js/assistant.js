(() => {
  "use strict";

  const ALLOWED_LINKS = new Set([
    "/fees",
    "/margin",
    "/forecast",
    "/calendar",
    "/achievements",
    "/feedback",
    "/merit",
    "/transcripts",
    "/peer-tutor",
    "/dashboard",
    "/analytics",
  ]);

  let chatHistory = [];
  let maxInputChars = 500;
  let dailyLimit = 30;
  let lastFailedPrompt = "";
  let pendingAttachment = null; // { kind, file_name, image_data_url, document_text }

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clearChildren(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function appendMultilineSafeText(parent, text) {
    const lines = String(text || "").split("\n");
    lines.forEach((line, idx) => {
      if (idx > 0) parent.appendChild(document.createElement("br"));
      parent.appendChild(document.createTextNode(line));
    });
  }

  function showError(msg, canRetry = false) {
    const box = document.getElementById("chat-error-box");
    const txt = document.getElementById("chat-error-text");
    const retryBtn = document.getElementById("btn-chat-retry");
    if (!box || !txt) return;
    if (!msg) {
      box.style.display = "none";
      txt.textContent = "";
      return;
    }
    txt.textContent = msg;
    if (retryBtn) retryBtn.style.display = canRetry ? "inline-flex" : "none";
    box.style.display = "flex";
  }

  function setAttachment(att) {
    pendingAttachment = att || null;
    const bar = document.getElementById("chat-attach-preview");
    const lbl = document.getElementById("chat-attach-label");
    if (!bar || !lbl) return;
    if (!pendingAttachment) {
      bar.style.display = "none";
      lbl.textContent = "";
      const fi = document.getElementById("chat-file-input");
      if (fi) fi.value = "";
      return;
    }
    const icon = pendingAttachment.kind === "image" ? "🖼️" : "📄";
    lbl.textContent = `${icon} Attached: ${pendingAttachment.file_name}`;
    bar.style.display = "flex";
  }

  function addBubble(role, text, suggestions = [], imagePreviewURL = "") {
    const box = document.getElementById("chat-messages");
    if (!box) return;

    const row = el("div", `chat-bubble-row ${role === "user" ? "user" : "assistant"}`);
    const bubble = el("div", `chat-bubble ${role === "user" ? "user" : "assistant"}`);
    if (imagePreviewURL && imagePreviewURL.startsWith("data:image/")) {
      const img = document.createElement("img");
      img.src = imagePreviewURL;
      img.alt = "Attached image";
      img.style.maxWidth = "220px";
      img.style.maxHeight = "180px";
      img.style.borderRadius = "8px";
      img.style.display = "block";
      img.style.marginBottom = "0.5rem";
      bubble.appendChild(img);
    }
    appendMultilineSafeText(bubble, text);

    if (role !== "user" && Array.isArray(suggestions) && suggestions.length) {
      const sugWrap = el("div", "chat-suggestions");
      suggestions.forEach((s) => {
        if (!s || !ALLOWED_LINKS.has(s.href)) return;
        const a = el("a", "btn btn-outline btn-sm", s.label || s.href);
        a.setAttribute("href", s.href);
        sugWrap.appendChild(a);
      });
      if (sugWrap.childNodes.length > 0) {
        bubble.appendChild(sugWrap);
      }
    }

    row.appendChild(bubble);
    box.appendChild(row);
    box.scrollTop = box.scrollHeight;
  }

  document.addEventListener("DOMContentLoaded", async () => {
    const user = await Auth.verifyAuth();
    if (!user) {
      window.location.href = "/login";
      return;
    }
    if (user.role === "gate_staff") {
      showError("Access Denied: AI Assistant is not enabled for gate_staff accounts.");
      document.getElementById("chat-header-meta").style.display = "none";
      return;
    }

    document.getElementById("chat-workspace").style.display = "flex";
    const input = document.getElementById("chat-input");
    input?.addEventListener("input", () => {
      document.getElementById("chat-char-count").textContent = `${input.value.length} / ${maxInputChars}`;
    });

    const fileInput = document.getElementById("chat-file-input");
    document.getElementById("btn-chat-attach")?.addEventListener("click", () => fileInput?.click());
    document.getElementById("btn-chat-clear-attach")?.addEventListener("click", () => setAttachment(null));
    fileInput?.addEventListener("change", async () => {
      const file = fileInput.files ? fileInput.files[0] : null;
      if (!file) return;
      showError("");
      try {
        const fd = new FormData();
        fd.append("file", file);
        const token = typeof Auth !== "undefined" && Auth.getToken ? Auth.getToken() : "";
        const res = await fetch("/api/chat/parse-file", {
          method: "POST",
          headers: token ? { Authorization: `Bearer ${token}` } : {},
          body: fd,
        });
        const parsed = await res.json();
        if (!res.ok) {
          showError(parsed.error || "Unable to read attached file.");
          fileInput.value = "";
          return;
        }
        setAttachment(parsed);
      } catch (_) {
        showError("Failed uploading file for assistant.");
      }
    });

    document.getElementById("chat-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const val = input.value.trim();
      if (!val && !pendingAttachment) return;
      const promptText = val || `Please analyze this ${pendingAttachment?.kind === "image" ? "image" : "document"} (${pendingAttachment?.file_name || ""}).`;
      input.value = "";
      document.getElementById("chat-char-count").textContent = `0 / ${maxInputChars}`;
      await sendPrompt(promptText, true);
    });

    document.getElementById("btn-chat-retry")?.addEventListener("click", async () => {
      if (lastFailedPrompt) {
        await sendPrompt(lastFailedPrompt, false);
      }
    });

    document.getElementById("btn-chat-clear")?.addEventListener("click", () => {
      chatHistory = [];
      lastFailedPrompt = "";
      setAttachment(null);
      showError("");
      clearChildren(document.getElementById("chat-messages"));
      addBubble("assistant", "Chat cleared! Ask any question or attach an image/document.", []);
    });

    await loadStatus();
    addBubble("assistant", `Hello ${user.name || ""}! How can I help you with বিদ্যা পাঠশালা today?`, []);
  });

  async function loadStatus() {
    try {
      const res = await Auth.fetchWithAuth("/api/chat/status");
      const st = await res.json();
      if (!res.ok) {
        showError(st.error || "Unable to fetch assistant status.");
        return;
      }
      maxInputChars = st.max_input_chars || 500;
      dailyLimit = st.daily_limit || 30;
      const input = document.getElementById("chat-input");
      if (input) input.maxLength = maxInputChars;

      const modeBadge = document.getElementById("chat-mode-badge");
      if (modeBadge) {
        modeBadge.textContent = st.mode === "ai" ? `AI Mode (${st.model})` : "Basic Mode (No API Key)";
        modeBadge.className = st.mode === "ai" ? "badge badge-success" : "badge badge-warning";
      }
      const remBadge = document.getElementById("chat-remaining-badge");
      if (remBadge) {
        remBadge.textContent = `Remaining: ${st.remaining_today} / ${dailyLimit}`;
      }

      const chips = document.getElementById("chat-starter-chips");
      clearChildren(chips);
      (st.starter_chips || []).forEach((label) => {
        const btn = el("button", "chat-chip-btn", label);
        btn.type = "button";
        btn.addEventListener("click", () => sendPrompt(label, true));
        chips.appendChild(btn);
      });

      if (!st.enabled) {
        showError("The AI Assistant is currently disabled by your administrator.");
        document.getElementById("btn-chat-send").disabled = true;
      }
    } catch (_) {
      showError("Network error contacting assistant status endpoint.");
    }
  }

  async function sendPrompt(text, appendUser) {
    showError("");
    const att = pendingAttachment;
    if (appendUser) {
      const label = att && att.kind === "document" ? `📄 ${att.file_name}\n${text}` : text;
      addBubble("user", label, [], att ? att.image_data_url || "" : "");
    }
    setAttachment(null);

    const typing = document.getElementById("chat-typing");
    const sendBtn = document.getElementById("btn-chat-send");
    if (typing) typing.style.display = "block";
    if (sendBtn) sendBtn.disabled = true;

    try {
      const payload = {
        message: text,
        history: chatHistory,
      };
      if (att?.image_data_url) payload.image_data_url = att.image_data_url;
      if (att?.document_name) payload.document_name = att.document_name;
      if (att?.document_text) payload.document_text = att.document_text;

      const res = await Auth.fetchWithAuth("/api/chat", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (typing) typing.style.display = "none";
      if (sendBtn) sendBtn.disabled = false;

      if (!res.ok) {
        lastFailedPrompt = text;
        showError(data.error || "Assistant request failed.", true);
        return;
      }

      lastFailedPrompt = "";
      chatHistory.push({ role: "user", content: text });
      chatHistory.push({ role: "assistant", content: data.reply });
      if (chatHistory.length > 10) {
        chatHistory = chatHistory.slice(chatHistory.length - 10);
      }

      addBubble("assistant", data.reply, data.suggestions || []);

      const remBadge = document.getElementById("chat-remaining-badge");
      if (remBadge && data.remaining_today !== undefined) {
        remBadge.textContent = `Remaining: ${data.remaining_today} / ${dailyLimit}`;
      }
      const modeBadge = document.getElementById("chat-mode-badge");
      if (modeBadge && data.mode === "basic") {
        modeBadge.textContent = "Basic Mode";
        modeBadge.className = "badge badge-warning";
      }
    } catch (_) {
      if (typing) typing.style.display = "none";
      if (sendBtn) sendBtn.disabled = false;
      lastFailedPrompt = text;
      showError("Network failure sending message.", true);
    }
  }
})();
