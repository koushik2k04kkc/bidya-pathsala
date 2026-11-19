/**
 * Student Profile Transcript Button Widget
 * Automatically attaches an official "Generate Transcript" action button
 * whenever #profile-actions[data-student-id] is present on a page.
 */

(function () {
  function attachTranscriptButton(container) {
    if (!container || container.dataset.transcriptAttached === "true") {
      return;
    }

    const studentId = container.getAttribute("data-student-id");
    if (!studentId) return;

    container.dataset.transcriptAttached = "true";

    const button = document.createElement("button");
    button.type = "button";
    button.className = "btn btn-outline btn-transcript-action";
    button.style.display = "inline-flex";
    button.style.alignItems = "center";
    button.style.gap = "0.4rem";
    button.style.cursor = "pointer";
    button.innerHTML = "<span>📜</span> <span>Official Transcript</span>";

    button.addEventListener("click", async () => {
      const originalText = button.innerHTML;
      button.disabled = true;
      button.innerHTML = "<span>⏳</span> <span>Generating...</span>";

      try {
        let res;
        if (window.Auth && typeof window.Auth.fetchWithAuth === "function") {
          res = await window.Auth.fetchWithAuth(`/api/transcripts/${encodeURIComponent(studentId)}`);
        } else {
          res = await fetch(`/api/transcripts/${encodeURIComponent(studentId)}`);
        }

        if (!res.ok) {
          const errData = await res.json().catch(() => ({}));
          alert(errData.error || "Failed to generate official transcript");
          return;
        }

        const blob = await res.blob();
        const blobUrl = URL.createObjectURL(blob);
        window.open(blobUrl, "_blank");
      } catch (err) {
        console.error("Transcript widget error:", err);
        alert("Network error generating transcript");
      } finally {
        button.disabled = false;
        button.innerHTML = originalText;
      }
    });

    container.appendChild(button);
  }

  function init() {
    const existing = document.querySelector("#profile-actions[data-student-id]");
    if (existing) {
      attachTranscriptButton(existing);
    }

    // Observe dynamically mounted profile action containers
    const observer = new MutationObserver((mutations) => {
      for (const m of mutations) {
        for (const node of m.addedNodes) {
          if (node.nodeType === Node.ELEMENT_NODE) {
            if (node.matches && node.matches("#profile-actions[data-student-id]")) {
              attachTranscriptButton(node);
            } else if (node.querySelector) {
              const nested = node.querySelector("#profile-actions[data-student-id]");
              if (nested) attachTranscriptButton(nested);
            }
          }
        }
      }
    });

    observer.observe(document.body, { childList: true, subtree: true });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
