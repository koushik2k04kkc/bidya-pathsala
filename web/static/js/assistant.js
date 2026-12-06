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

  function addBubble(role, text, suggestions = []) {
    const box = document.getElementById("chat-messages");
    if (!box) return;

    const row = el("div", `chat-bubble-row ${role === "user" ? "user" : "assistant"}`);
    const bubble = el("div", `chat-bubble ${role === "user" ? "user" : "assistant"}`);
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

    document.getElementById("chat-form")?.addEventListener("submit", async (e) => {
      e.preventDefault();
      const val = input.value.trim();
      if (!val) return;
      input.value = "";
      document.getElementById("chat-char-count").textContent = `0 / ${maxInputChars}`;
      await sendPrompt(val, true);
    });

    document.getElementById("btn-chat-retry")?.addEventListener("click", async () => {
      if (lastFailedPrompt) {
        await sendPrompt(lastFailedPrompt, false);
      }
    });

    document.getElementById("btn-chat-clear")?.addEventListener("click", () => {
      chatHistory = [];
      lastFailedPrompt = "";
      showError("");
      clearChildren(document.getElementById("chat-messages"));
      addBubble("assistant", "Chat cleared! Ask any question about your Vidya Pathsala records.", []);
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
    if (appendUser) {
      addBubble("user", text, []);
    }

    const typing = document.getElementById("chat-typing");
    const sendBtn = document.getElementById("btn-chat-send");
    if (typing) typing.style.display = "block";
    if (sendBtn) sendBtn.disabled = true;

    try {
      const res = await Auth.fetchWithAuth("/api/chat", {
        method: "POST",
        body: JSON.stringify({
          message: text,
          history: chatHistory,
        }),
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
