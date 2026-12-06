(() => {
  "use strict";

  const STORAGE_KEY = "bp_lang";
  const originals = new WeakMap();
  const placeholderOriginals = new WeakMap();

  const BN_DICT = {
    // Topbar & Navigation
    "Dashboard": "ড্যাশবোর্ড",
    "Directory": "ডিরেক্টরি",
    "Academics": "একাডেমিক্স",
    "Attendance & Gate": "উপস্থিতি ও গেট",
    "Campus": "ক্যাম্পাস",
    "Quick Jump": "দ্রুত খুঁজুন",
    "Logout": "লগআউট",
    "Account": "অ্যাকাউন্ট",
    "Overview & Directory": "ওভারভিউ ও ডিরেক্টরি",
    "Academics & Exams": "একাডেমিক্স ও পরীক্ষা",
    "Attendance & Campus": "উপস্থিতি ও ক্যাম্পাস",

    // Core Modules
    "Students": "শিক্ষার্থী",
    "Enrollment, profiles & guardians": "ভর্তি, প্রোফাইল ও অভিভাবক",
    "Teachers": "শিক্ষকবৃন্দ",
    "Faculty directory & subjects": "শিক্ষক তালিকা ও বিষয়",
    "Exams & Results": "পরীক্ষা ও ফলাফল",
    "Marks entry & 5.0 GPA grading": "নম্বর এন্ট্রি ও ৫.০ জিপিএ",
    "Term exams, class tests, marks entry, and GPA calculations on a 5.0 scale.": "টার্ম পরীক্ষা, ক্লাস টেস্ট, নম্বর এন্ট্রি ও ৫.০ স্কেলে জিপিএ হিসাব।",
    "Fee Management": "ফি ব্যবস্থাপনা",
    "Tuition billing, online payment & receipts": "টিউশন বিল, অনলাইন পেমেন্ট ও রসিদ",
    "Monthly tuition billing, simulated online payment, verified receipts, and overdue tracking.": "মাসিক টিউশন বিল, অনলাইন পেমেন্ট, ভেরিফাইড রসিদ ও বকেয়া ট্র্যাকিং।",

    // Modules & Descriptions
    "Grade Forecaster": "গ্রেড পূর্বাভাস",
    "Study Streaks & Badges": "স্টাডি স্ট্রিক ও ব্যাজ",
    "Feedback Box": "মতামত বাক্স",
    "Anonymous Feedback Box": "বেনামী মতামত বাক্স",
    "AI Assistant": "এআই অ্যাসিস্ট্যান্ট",
    "Merit List": "মেধা তালিকা",
    "Result Analytics": "ফলাফল বিশ্লেষণ",
    "Peer Tutor": "পিয়ার টিউটর",
    "Visitor Pass": "ভিজিটর পাস",
    "Backups": "ব্যাকআপ",
    "Yearly Report": "বার্ষিক প্রতিবেদন",
    "Parent Alert Engine": "অভিভাবক সতর্কতা ইঞ্জিন",
    "Academic Calendar": "একাডেমিক ক্যালেন্ডার",
    "Smart Gate Check-In": "স্মার্ট গেট চেক-ইন",
    "Attendance Margin Tracker": "উপস্থিতি মার্জিন ট্র্যাকার",
    "Seating Plan": "আসন বিন্যাস",
    "Transcripts": "ট্রান্সক্রিপ্ট",
    "Question Vault": "প্রশ্ন ব্যাংক",
    "Smart Proxy Engine": "স্মার্ট প্রক্সি ইঞ্জিন",
    "Clubs & Events Hub": "ক্লাব ও ইভেন্ট",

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

    // Buttons & Common UI
    "Open Results →": "ফলাফল দেখুন →",
    "Open Students →": "শিক্ষার্থী দেখুন →",
    "Open Teachers →": "শিক্ষক দেখুন →",
    "Open Fees →": "ফি দেখুন →",
    "Reset": "রিসেট",
    "Cancel": "বাতিল",
    "Delete": "মুছুন",
    "Save Exam": "পরীক্ষা সংরক্ষণ",
    "Save Marks": "নম্বর সংরক্ষণ",
    "Create Exam": "নতুন পরীক্ষা",
    "➕ Create Exam": "➕ নতুন পরীক্ষা",
    "📝 Enter Marks": "📝 নম্বর এন্ট্রি",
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
    "Recorded Marks": "সংরক্ষিত নম্বর",
    "Pass Rate": "পাসের হার",
    "Average GPA (5.0)": "গড় জিপিএ (৫.০)",
    "Exams": "পরীক্ষা",
    "Send": "পাঠান",
    "Clear Chat": "চ্যাট মুছুন",
    "Retry": "আবার চেষ্টা করুন",
    "Search student or roll...": "শিক্ষার্থীর নাম বা রোল খুঁজুন...",
    "Search modules (e.g. Gate, Proxy, Alerts, Merit)...": "মডিউল খুঁজুন (যেমন: গেট, ফি, ফলাফল, চ্যাটবট)...",
  };

  function getLang() {
    const v = localStorage.getItem(STORAGE_KEY);
    return v === "bn" ? "bn" : "en";
  }

  function translateTextNode(node, lang) {
    if (!originals.has(node)) {
      originals.set(node, node.nodeValue);
    }
    const orig = originals.get(node);
    const trimmed = orig.trim();
    if (!trimmed) return;

    if (lang === "en") {
      if (node.nodeValue !== orig) node.nodeValue = orig;
      return;
    }
    const bn = BN_DICT[trimmed];
    if (bn) {
      node.nodeValue = orig.replace(trimmed, bn);
    }
  }

  function translateTree(root, lang) {
    if (!root) return;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    let n;
    while ((n = walker.nextNode())) {
      const parentTag = n.parentElement?.tagName;
      if (parentTag === "SCRIPT" || parentTag === "STYLE") continue;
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
  });
})();
