(() => {
  "use strict";

  const STORAGE_KEY = "bp_lang";
  const originals = new WeakMap();
  const placeholderOriginals = new WeakMap();
  let observer = null;
  let isApplying = false;

  const BN_DIGITS = ["০", "১", "২", "৩", "৪", "৫", "৬", "৭", "৮", "৯"];

  const BN_DICT = {
    // Brand & Shell
    "Bidya Pathsala": "বিদ্যা পাঠশালা",
    "Welcome to বিদ্যা পাঠশালা": "বিদ্যা পাঠশালা-য় স্বাগতম",
    "SMART CAMPUS": "স্মার্ট ক্যাম্পাস",
    "© 2026 Bidya Pathsala. All rights reserved. Smart School Management Platform.": "© ২০২৬ বিদ্যা পাঠশালা। সর্বস্বত্ব সংরক্ষিত। স্মার্ট স্কুল ম্যানেজমেন্ট প্ল্যাটফর্ম।",
    "© 2026 বিদ্যা পাঠশালা. All rights reserved. Smart School Management Platform.": "© ২০২৬ বিদ্যা পাঠশালা। সর্বস্বত্ব সংরক্ষিত। স্মার্ট স্কুল ম্যানেজমেন্ট প্ল্যাটফর্ম।",
    "⭐ Core Smart Features": "⭐ মূল ও গুরুত্বপূর্ণ স্মার্ট ফিচারসমূহ",
    "Highlighted": "হাইলাইটেড",
    "Featured": "বিশেষ",
    "🤖 AI Assistant": "🤖 এআই অ্যাসিস্ট্যান্ট",
    "📢 Notice Board": "📢 নোটিশ বোর্ড",
    "📅 Academic Calendar": "📅 একাডেমিক ক্যালেন্ডার",
    "🚪 Gate QR Scanner": "🚪 গেট কিউআর স্ক্যানার",
    "📸 Face Verification Attendance": "📸 ফেস ভেরিফিকেশন উপস্থিতি",
    "📝 Homework & Assignments": "📝 হোমওয়ার্ক ও অ্যাসাইনমেন্ট",
    "Ask questions, analyze images & documents in English or Bangla with AI Vision.": "এআই ভিশনের মাধ্যমে ইংরেজি বা বাংলায় প্রশ্ন করুন, ছবি ও ডকুমেন্ট বিশ্লেষণ করুন।",
    "Official school announcements, pinned notices, and student/staff read receipts.": "অফিশিয়াল স্কুল নোটিশ, পিন করা ঘোষণা এবং শিক্ষার্থী/শিক্ষকদের রিড রিসিট।",
    "View exams, holidays, and school events in one schedule with calendar export.": "একই সময়সূচীতে পরীক্ষা, ছুটি ও স্কুলের ইভেন্ট দেখুন এবং ক্যালেন্ডার এক্সপোর্ট করুন।",
    "Scan student QR ID cards at the school gate for instant attendance and alerts.": "তাৎক্ষণিক উপস্থিতি ও অ্যালার্টের জন্য স্কুল গেটে শিক্ষার্থীর কিউআর আইডি কার্ড স্ক্যান করুন।",
    "Register student faces, verify live check-ins, and monitor 75% attendance margin.": "শিক্ষার্থীদের মুখ নিবন্ধন করুন, লাইভ চেক-ইন যাচাই করুন এবং ৭৫% উপস্থিতি মার্জিন দেখুন।",
    "Assign class homework with images, track submissions, and grade in dual views.": "ছবিসহ ক্লাস হোমওয়ার্ক দিন, জমা ট্র্যাক করুন এবং ডুয়াল ভিউতে মূল্যায়ন করুন।",
    "Face Attendance": "ফেস উপস্থিতি",
    "Homework": "হোমওয়ার্ক",
    "AI Assistant": "এআই অ্যাসিস্ট্যান্ট",
    "Notice Board": "নোটিশ বোর্ড",
    "Academic Calendar": "একাডেমিক ক্যালেন্ডার",
    "Scanner": "স্ক্যানার",
    "ID Cards & QR": "আইডি কার্ড ও কিউআর",

    // Topbar & Navigation
    "Dashboard": "ড্যাশবোর্ড",
    "Dashboard Overview": "ড্যাশবোর্ড ওভারভিউ",
    "Directory": "ডিরেক্টরি",
    "Academics": "একাডেমিক্স",
    "Attendance": "উপস্থিতি",
    "Attendance & Gate": "উপস্থিতি ও গেট",
    "Campus": "ক্যাম্পাস",
    "Overview": "ওভারভিউ",
    "Quick Jump": "দ্রুত খুঁজুন",
    "Ctrl K": "Ctrl K",
    "Logout": "লগআউট",
    "Account": "অ্যাকাউন্ট",
    "Overview & Directory": "ওভারভিউ ও ডিরেক্টরি",
    "Academics & Exams": "একাডেমিক্স ও পরীক্ষা",
    "Attendance & Campus": "উপস্থিতি ও ক্যাম্পাস",
    "No matching module found.": "কোনো মডিউল পাওয়া যায়নি।",

    // Core Modules
    "Students": "শিক্ষার্থী",
    "Students Directory": "শিক্ষার্থী ডিরেক্টরি",
    "🎒 Student Directory": "🎒 শিক্ষার্থী ডিরেক্টরি",
    "🎒 Student Management": "🎒 শিক্ষার্থী ব্যবস্থাপনা",
    "Enrollment, profiles & guardians": "ভর্তি, প্রোফাইল ও অভিভাবক",
    "Manage student enrollment, profiles, class/section allocation, and guardian contacts.": "শিক্ষার্থী ভর্তি, প্রোফাইল, শ্রেণি/শাখা এবং অভিভাবকের তথ্য পরিচালনা করুন।",
    "Teachers": "শিক্ষকবৃন্দ",
    "Teachers Directory": "শিক্ষক ডিরেক্টরি",
    "👨‍🏫 Teacher Management": "👨‍🏫 শিক্ষক ব্যবস্থাপনা",
    "Faculty directory & subjects": "শিক্ষক তালিকা ও বিষয়",
    "Browse teacher profiles, qualifications, and subject-class assignments.": "শিক্ষকদের প্রোফাইল, যোগ্যতা ও বিষয় বণ্টন দেখুন।",
    "Exams & Results": "পরীক্ষা ও ফলাফল",
    "📝 Exams & Results": "📝 পরীক্ষা ও ফলাফল",
    "Marks entry & 5.0 GPA grading": "নম্বর এন্ট্রি ও ৫.০ জিপিএ",
    "Term exams, class tests, marks entry, and GPA calculations on a 5.0 scale.": "টার্ম পরীক্ষা, ক্লাস টেস্ট, নম্বর এন্ট্রি ও ৫.০ স্কেলে জিপিএ হিসাব।",
    "Fee Management": "ফি ব্যবস্থাপনা",
    "💳 Fee Management": "💳 ফি ব্যবস্থাপনা",
    "Tuition billing, online payment & receipts": "টিউশন বিল, অনলাইন পেমেন্ট ও রসিদ",
    "Monthly tuition billing, simulated online payment, verified receipts, and overdue tracking.": "মাসিক টিউশন বিল, অনলাইন পেমেন্ট, ভেরিফাইড রসিদ ও বকেয়া ট্র্যাকিং।",

    // Other Modules & Cards
    "Grade Forecaster": "গ্রেড পূর্বাভাস",
    "Exam Seating Planner": "পরীক্ষার আসন বিন্যাস",
    "Exam Halls Setup": "পরীক্ষার হল সেটআপ",
    "Seating Plan": "আসন বিন্যাস",
    "Exam Halls": "পরীক্ষার হল",
    "Transcripts": "ট্রান্সক্রিপ্ট",
    "Transcripts & Certificates": "ট্রান্সক্রিপ্ট ও সনদ",
    "Question Vault": "প্রশ্ন ব্যাংক",
    "Question Bank Vault": "প্রশ্ন ব্যাংক ভল্ট",
    "Doubt Board": "সন্দেহ সমাধান বোর্ড",
    "Doubt Desk": "শিক্ষক সন্দেহ ডেস্ক",
    "Merit List": "মেধা তালিকা",
    "Result Analytics": "ফলাফল বিশ্লেষণ",
    "Peer Tutor": "পিয়ার টিউটর",
    "Study Streaks & Badges": "স্টাডি স্ট্রিক ও ব্যাজ",
    "Study Tracker": "স্টাডি ট্র্যাকার",
    "Study & Exam Tracker": "স্টাডি ও পরীক্ষা ট্র্যাকার",
    "Smart Library": "স্মার্ট লাইব্রেরি",
    "My Library": "আমার লাইব্রেরি",
    "Smart Canteen": "স্মার্ট ক্যান্টিন",
    "Gate Scanner": "গেট স্ক্যানার",
    "Gate QR Scanner": "গেট কিউআর স্ক্যানার",
    "ID Cards": "আইডি কার্ড",
    "ID Cards & QR Passes": "আইডি কার্ড ও কিউআর পাস",
    "Attendance Margin Tracker": "উপস্থিতি মার্জিন ট্র্যাকার",
    "Visitor Pass": "ভিজিটর পাস",
    "Academic Calendar": "একাডেমিক ক্যালেন্ডার",
    "Parent Alert Engine": "অভিভাবক সতর্কতা ইঞ্জিন",
    "Smart Proxy Engine": "স্মার্ট প্রক্সি ইঞ্জিন",
    "Clubs & Events Hub": "ক্লাব ও ইভেন্ট হাব",
    "Yearly Report": "বার্ষিক প্রতিবেদন",
    "Backups": "ব্যাকআপ",
    "Feedback Box": "মতামত বাক্স",
    "Anonymous Feedback Box": "বেনামী মতামত বাক্স",
    "AI Assistant": "এআই অ্যাসিস্ট্যান্ট",
    "🤖 AI Assistant": "🤖 এআই অ্যাসিস্ট্যান্ট",
    "Notice Board": "নোটিশ বোর্ড",
    "📢 Notice Board": "📢 নোটিশ বোর্ড",
    "Official announcements & read receipts": "অফিসিয়াল নোটিশ ও রিড রিসিপ্ট",
    "Lost & Found": "হারানো ও প্রাপ্তি",
    "🔎 Lost & Found": "🔎 হারানো ও প্রাপ্তি",
    "Report items & auto-match desk": "হারানো-পাওয়া রিপোর্ট ও অটো-ম্যাচ ডেস্ক",
    "Homework & Assignments": "হোমওয়ার্ক ও অ্যাসাইনমেন্ট",
    "Homework & Assignment Tracker": "হোমওয়ার্ক ও অ্যাসাইনমেন্ট ট্র্যাকার",
    "📝 Homework & Assignment Tracker": "📝 হোমওয়ার্ক ও অ্যাসাইনমেন্ট ট্র্যাকার",
    "👨‍🏫 Teacher / System View": "👨‍🏫 শিক্ষক / সিস্টেম ভিউ",
    "🎒 Student View": "🎒 শিক্ষার্থী ভিউ",
    "➕ Assign Homework": "➕ হোমওয়ার্ক দিন",
    "Homework": "হোমওয়ার্ক",
    "Assignment": "অ্যাসাইনমেন্ট",
    "Submissions": "জমাদান",
    "Submitted": "জমা দেওয়া হয়েছে",
    "Graded": "মূল্যায়িত",
    "Overdue": "সময়োত্তীর্ণ",
    "Pending": "বাকি",

    // Dashboard KPIs & Badges
    "Active": "সক্রিয়",
    "Coming Soon": "শীঘ্রই আসছে",
    "Total Students": "মোট শিক্ষার্থী",
    "Total Teachers": "মোট শিক্ষক",
    "Classes": "শ্রেণি",
    "Due Fees": "বকেয়া ফি",
    "Today's Attendance": "আজকের উপস্থিতি",
    "School Overview": "স্কুল ওভারভিউ",
    "Quick Actions": "দ্রুত অ্যাকশন",
    "Recent Activity": "সাম্প্রতিক কার্যক্রম",
    "Modules": "মডিউলসমূহ",

    // Exams & Results Page + Modals
    "Exams": "পরীক্ষা",
    "Recorded Marks": "সংরক্ষিত নম্বর",
    "Pass Rate": "পাসের হার",
    "Average GPA (5.0)": "গড় জিপিএ (৫.০)",
    "All Classes": "সকল শ্রেণি",
    "All Exams": "সকল পরীক্ষা",
    "All Subjects": "সকল বিষয়",
    "All Sections": "সকল শাখা",
    "Student": "শিক্ষার্থী",
    "Roll": "রোল",
    "Exam": "পরীক্ষা",
    "Subject": "বিষয়",
    "Marks": "নম্বর",
    "Grade": "গ্রেড",
    "GPA (5.0)": "জিপিএ (৫.০)",
    "Actions": "অ্যাকশন",
    "Loading exam results...": "পরীক্ষার ফলাফল লোড হচ্ছে...",
    "No exam result records found.": "কোনো পরীক্ষার ফলাফল পাওয়া যায়নি।",
    "Failed to load exam results.": "পরীক্ষার ফলাফল লোড করা যায়নি।",
    "Create Exam": "নতুন পরীক্ষা তৈরি",
    "➕ Create Exam": "➕ নতুন পরীক্ষা",
    "📝 Enter Marks": "📝 নম্বর এন্ট্রি",
    "Enter / Update Marks (5.0 Scale)": "নম্বর এন্ট্রি / আপডেট (৫.০ স্কেল)",
    "Exam Name": "পরীক্ষার নাম",
    "Type": "ধরন",
    "Class": "শ্রেণি",
    "Session": "সেশন",
    "Start Date": "শুরুর তারিখ",
    "End Date": "শেষের তারিখ",
    "Term Exam": "টার্ম পরীক্ষা",
    "Class Test": "ক্লাস টেস্ট",
    "Final Exam": "চূড়ান্ত পরীক্ষা",
    "Marks Obtained": "প্রাপ্ত নম্বর",
    "Full Marks": "পূর্ণ নম্বর",
    "Calculated Grade (5.0 Scale):": "হিসাবকৃত গ্রেড (৫.০ স্কেল):",
    "Save Exam": "পরীক্ষা সংরক্ষণ",
    "Save Marks": "নম্বর সংরক্ষণ",

    // Common Buttons & Links
    "Open Results →": "ফলাফল দেখুন →",
    "Open Students →": "শিক্ষার্থী দেখুন →",
    "Open Teachers →": "শিক্ষক দেখুন →",
    "Open Fees →": "ফি দেখুন →",
    "Reset": "রিসেট",
    "Cancel": "বাতিল",
    "Delete": "মুছুন",
    "Send": "পাঠান",
    "Clear Chat": "চ্যাট মুছুন",
    "Retry": "আবার চেষ্টা করুন",
    "Loading...": "লোড হচ্ছে...",

    // Placeholders
    "Search student or roll...": "শিক্ষার্থীর নাম বা রোল খুঁজুন...",
    "Search modules (e.g. Gate, Proxy, Alerts, Merit)...": "মডিউল খুঁজুন (যেমন: গেট, ফি, ফলাফল, চ্যাটবট)...",
    "e.g. Half-Yearly Exam 2026": "যেমন: অর্ধ-বার্ষিক পরীক্ষা ২০২৬",
    "Ask about attendance, fees due, next exam, or streak...": "উপস্থিতি, ফি, পরীক্ষা বা স্ট্রিক সম্পর্কে জিজ্ঞেস করুন...",
  };

  function toBanglaDigits(str) {
    return str.replace(/\d/g, (d) => BN_DIGITS[Number(d)]);
  }

  function translateTextToBangla(raw) {
    const trimmed = raw.trim();
    if (!trimmed) return raw;

    if (BN_DICT[trimmed]) {
      return raw.replace(trimmed, BN_DICT[trimmed]);
    }

    // Handle "Open <Module> →"
    if (trimmed.startsWith("Open ") && trimmed.endsWith("→")) {
      const mid = trimmed.slice(5, -1).trim();
      const bnMid = BN_DICT[mid] || mid;
      return raw.replace(trimmed, `${bnMid} খুলুন →`);
    }

    // Handle user pill "System Administrator (admin)" etc.
    let updated = trimmed
      .replace("System Administrator", "সিস্টেম অ্যাডমিনিস্ট্রেটর")
      .replace("(admin)", "(অ্যাডমিন)")
      .replace("(teacher)", "(শিক্ষক)")
      .replace("(student)", "(শিক্ষার্থী)")
      .replace("(gate_staff)", "(গেট স্টাফ)");

    // Convert remaining pure numeric/percentage/GPA displays & dates cleanly
    if (/^[\d.,%৳\s/():+-]+$/.test(updated) || updated !== trimmed) {
      updated = toBanglaDigits(updated);
      return raw.replace(trimmed, updated);
    }

    // Translate Roll prefix or Grade preview e.g. "A+ (5.00)"
    if (/^[A-F][+-]?\s*\(\d+(\.\d+)?\)$/.test(trimmed)) {
      return raw.replace(trimmed, toBanglaDigits(trimmed));
    }

    return raw;
  }

  function getLang() {
    const v = localStorage.getItem(STORAGE_KEY);
    return v === "bn" ? "bn" : "en";
  }

  function translateTextNode(node, lang) {
    if (!originals.has(node)) {
      originals.set(node, node.nodeValue);
    }
    const orig = originals.get(node);
    if (!orig || !orig.trim()) return;

    if (lang === "en") {
      if (node.nodeValue !== orig) node.nodeValue = orig;
      return;
    }

    const next = translateTextToBangla(orig);
    if (node.nodeValue !== next) {
      node.nodeValue = next;
    }
  }

  function shouldSkipElement(el) {
    if (!el) return true;
    const tag = el.tagName;
    if (tag === "SCRIPT" || tag === "STYLE" || tag === "TEXTAREA" || tag === "INPUT" || tag === "CODE" || tag === "PRE") {
      return true;
    }
    // Keep dynamic database entity names in student/teacher table cells intact while translating structural UI
    return false;
  }

  function translateTree(root, lang) {
    if (!root) return;
    isApplying = true;
    try {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
      let n;
      while ((n = walker.nextNode())) {
        if (shouldSkipElement(n.parentElement)) continue;
        // For <option>, only translate static filter/type labels in BN_DICT (not dynamic student/class DB names)
        if (n.parentElement?.tagName === "OPTION") {
          if (!originals.has(n)) originals.set(n, n.nodeValue);
          const orig = originals.get(n);
          const tr = orig.trim();
          if (lang === "en") {
            if (n.nodeValue !== orig) n.nodeValue = orig;
          } else if (BN_DICT[tr]) {
            n.nodeValue = orig.replace(tr, BN_DICT[tr]);
          }
          continue;
        }
        translateTextNode(n, lang);
      }

      root.querySelectorAll("input[placeholder], textarea[placeholder]").forEach((inp) => {
        if (!placeholderOriginals.has(inp)) {
          placeholderOriginals.set(inp, inp.getAttribute("placeholder") || "");
        }
        const origPh = placeholderOriginals.get(inp);
        if (lang === "en") {
          inp.setAttribute("placeholder", origPh);
        } else if (BN_DICT[origPh]) {
          inp.setAttribute("placeholder", BN_DICT[origPh]);
        }
      });
    } finally {
      isApplying = false;
    }
  }

  function syncToggleButton(lang) {
    const btn = document.getElementById("btn-lang-toggle");
    if (!btn) return;
    btn.textContent = lang === "bn" ? "EN" : "বাংলা";
    btn.title = lang === "bn" ? "Switch to English" : "বাংলায় পরিবর্তন করুন";
    btn.setAttribute("data-lang", lang);
  }

  function applyLanguage(lang) {
    document.documentElement.setAttribute("lang", lang);
    syncToggleButton(lang);
    translateTree(document.body, lang);
    window.dispatchEvent(new CustomEvent("bp:langchange", { detail: { lang } }));
  }

  function containsBangla(str) {
    return /[\u0980-\u09FF]/.test(str || "");
  }

  function startObserver() {
    if (observer || !document.body) return;
    observer = new MutationObserver((mutations) => {
      if (isApplying || getLang() !== "bn") return;
      mutations.forEach((m) => {
        if (m.type === "characterData" && m.target.nodeType === Node.TEXT_NODE) {
          if (!originals.has(m.target) || !containsBangla(m.target.nodeValue)) {
            originals.set(m.target, m.target.nodeValue);
          }
          translateTree(m.target.parentElement, "bn");
        } else if (m.type === "childList") {
          m.addedNodes.forEach((node) => {
            if (node.nodeType === Node.ELEMENT_NODE) {
              translateTree(node, "bn");
            } else if (node.nodeType === Node.TEXT_NODE && node.parentElement) {
              if (!originals.has(node) || !containsBangla(node.nodeValue)) {
                originals.set(node, node.nodeValue);
              }
              translateTree(node.parentElement, "bn");
            }
          });
        }
      });
    });
    observer.observe(document.body, { childList: true, subtree: true, characterData: true });
  }

  window.BPI18n = {
    getLang,
    setLang(lang) {
      const next = lang === "bn" ? "bn" : "en";
      localStorage.setItem(STORAGE_KEY, next);
      applyLanguage(next);
    },
    t(enText) {
      return getLang() === "bn" ? (BN_DICT[enText] || enText) : enText;
    },
  };

  document.addEventListener("DOMContentLoaded", () => {
    const btn = document.getElementById("btn-lang-toggle");
    if (btn) {
      btn.addEventListener("click", () => {
        const next = getLang() === "bn" ? "en" : "bn";
        window.BPI18n.setLang(next);
      });
    }
    applyLanguage(getLang());
    startObserver();
  });
})();
