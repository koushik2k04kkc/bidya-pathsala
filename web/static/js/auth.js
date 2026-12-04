/**
 * Bidya Pathsala Authentication & API Client Helpers
 */

const AUTH_TOKEN_KEY = "bidya_auth_token";
const AUTH_USER_KEY = "bidya_auth_user";

// Retrieve JWT token from localStorage
function getToken() {
  return localStorage.getItem(AUTH_TOKEN_KEY);
}

// Persist JWT token to localStorage
function setToken(token) {
  if (token) {
    localStorage.setItem(AUTH_TOKEN_KEY, token);
  } else {
    localStorage.removeItem(AUTH_TOKEN_KEY);
  }
}

// Retrieve stored user object
function getUser() {
  const userStr = localStorage.getItem(AUTH_USER_KEY);
  if (!userStr) return null;
  try {
    return JSON.parse(userStr);
  } catch {
    return null;
  }
}

// Persist user object
function setUser(user) {
  if (user) {
    localStorage.setItem(AUTH_USER_KEY, JSON.stringify(user));
  } else {
    localStorage.removeItem(AUTH_USER_KEY);
  }
}

// Clear credentials and redirect to login
function logout() {
  localStorage.removeItem(AUTH_TOKEN_KEY);
  localStorage.removeItem(AUTH_USER_KEY);
  window.location.href = "/login";
}

// Authenticated fetch wrapper that attaches Authorization header and redirects on 401
async function fetchWithAuth(url, options = {}) {
  const token = getToken();
  const headers = new Headers(options.headers || {});

  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  // Ensure JSON content type if sending body
  if (options.body && typeof options.body === "string" && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(url, {
    ...options,
    headers,
  });

  if (response.status === 401) {
    // Unauthorized or expired token: clear credentials and redirect to login
    setToken(null);
    setUser(null);
    if (!window.location.pathname.startsWith("/login")) {
      window.location.href = "/login";
    }
  }

  return response;
}

// Login via POST /api/auth/login
async function login(email, password) {
  const response = await fetch("/api/auth/login", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ email, password }),
  });

  const data = await response.json();
  if (!response.ok) {
    throw new Error(data.error || "Login failed. Please check your credentials.");
  }

  setToken(data.token);
  setUser(data.user);
  return data;
}

// Verify current session with backend GET /api/auth/me
async function verifyAuth() {
  const token = getToken();
  if (!token) return null;

  try {
    const res = await fetchWithAuth("/api/auth/me");
    if (!res.ok) {
      return null;
    }
    const data = await res.json();
    setUser(data.user);
    return data.user;
  } catch {
    return null;
  }
}

// Export to global scope
window.Auth = {
  getToken,
  setToken,
  getUser,
  setUser,
  logout,
  fetchWithAuth,
  login,
  verifyAuth,
};

// Global UI Helpers (Toast Notifications)
window.UI = {
  showToast(message, type = "info") {
    let container = document.getElementById("global-toast-container");
    if (!container) {
      container = document.createElement("div");
      container.id = "global-toast-container";
      container.className = "global-toast-container";
      document.body.appendChild(container);
    }
    const toast = document.createElement("div");
    toast.className = `global-toast toast-${type}`;
    toast.textContent = message;
    container.appendChild(toast);
    setTimeout(() => {
      toast.style.opacity = "0";
      toast.style.transition = "opacity 0.25s ease";
      setTimeout(() => {
        if (toast.parentElement) container.removeChild(toast);
      }, 260);
    }, 3200);
  },
};
