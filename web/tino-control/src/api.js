const base = (import.meta.env.VITE_API_URL || "https://tino-control-api.gadevs2020.workers.dev").replace(/\/$/, "");

export function savedToken() { return sessionStorage.getItem("tino-control-token") || ""; }
export function saveToken(token) { sessionStorage.setItem("tino-control-token", token.trim()); }
export function clearToken() { sessionStorage.removeItem("tino-control-token"); sessionStorage.removeItem("tino-control-role"); sessionStorage.removeItem("tino-control-user"); }

if (location.hash.startsWith("#token=")) {
  saveToken(decodeURIComponent(location.hash.slice(7)));
  history.replaceState(null, "", location.pathname + location.search);
}

async function request(path, options = {}) {
  const response = await fetch(base + path, {
    ...options,
    headers: { "content-type": "application/json", authorization: `Bearer ${savedToken()}`, ...(options.headers || {}) }
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
  return data;
}

export async function login(username, password) {
  const response = await fetch(base + "/api/auth/login", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ username, password })
  });
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
  saveToken(data.token); sessionStorage.setItem("tino-control-role", data.role || "dashboard"); sessionStorage.setItem("tino-control-user", data.username || "");
  return data;
}

export function loadDashboard() { return request("/api/dashboard"); }
export function sendCommand(contact, action, instanceId) {
  return request("/api/commands", { method: "POST", body: JSON.stringify({ instanceId, account: contact.account, contact: contact.contact, action }) });
}

export function loadGovernance() { return request("/api/governance"); }
export function governanceAction(room, action, consumption) {
  return request("/api/governance/action", { method: "POST", body: JSON.stringify({ room, action, consumption }) });
}
export function savedRole() {
  const stored = sessionStorage.getItem("tino-control-role");
  if (stored) return stored;
  try {
    const payload = JSON.parse(atob(savedToken().split(".")[0].replace(/-/g, "+").replace(/_/g, "/")));
    return payload.role || "";
  } catch { return ""; }
}

export function loadHousekeepers() { return request("/api/governance/housekeepers"); }
export function saveHousekeeper(name, pin) { return request("/api/governance/housekeepers", { method: "POST", body: JSON.stringify({ name, pin }) }); }
export function deleteHousekeeper(name) { return request("/api/governance/housekeepers", { method: "DELETE", body: JSON.stringify({ name }) }); }
export function resetGovernance() { return request("/api/governance/reset", { method: "POST", body: "{}" }); }
export function refreshScenario() { return request("/api/governance/refresh", { method: "POST", body: "{}" }); }
export function retryRelease(room) { return request("/api/governance/retry", { method: "POST", body: JSON.stringify({ room }) }); }
