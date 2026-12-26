const JSON_HEADERS = { "content-type": "application/json; charset=utf-8", "cache-control": "no-store" };
const ACTIONS = new Set(["pause", "resume", "takeover", "restart_quote", "complete", "room_assume", "room_done", "governance_reset", "panel_refresh", "room_release"]);
const allowedAction = (value) => ACTIONS.has(value);
const encoder = new TextEncoder();

function json(data, status = 200) {
  return new Response(JSON.stringify(data), { status, headers: JSON_HEADERS });
}

function cors(response, request, env) {
  const origin = request.headers.get("origin") || "";
  const allowed = origin && (origin === env.DASHBOARD_ORIGIN || /^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(origin));
  if (!allowed) return response;
  const headers = new Headers(response.headers);
  headers.set("access-control-allow-origin", origin);
  headers.set("access-control-allow-headers", "authorization,content-type");
  headers.set("access-control-allow-methods", "GET,POST,DELETE,OPTIONS");
  headers.set("vary", "Origin");
  return new Response(response.body, { status: response.status, headers });
}

function bearer(request) {
  const value = request.headers.get("authorization") || "";
  return value.startsWith("Bearer ") ? value.slice(7) : "";
}

function constantTimeEqual(left, right) {
  if (!left || !right || left.length !== right.length) return false;
  let value = 0;
  for (let i = 0; i < left.length; i++) value |= left.charCodeAt(i) ^ right.charCodeAt(i);
  return value === 0;
}

async function body(request) {
  const length = Number(request.headers.get("content-length") || 0);
  if (length > 1_000_000) throw new Error("payload muito grande");
  return request.json();
}

function clean(value, max = 500) {
  return String(value || "").trim().slice(0, max);
}

function cleanHealth(value) {
  const signal = (item = {}) => ({
    state: ["ok", "warning", "error", "unknown"].includes(item.state) ? item.state : "unknown",
    label: clean(item.label, 80), detail: clean(item.detail, 300), checkedAt: clean(item.checkedAt, 40)
  });
  const count = (item) => Math.max(0, Math.min(100000, Math.trunc(Number(item) || 0)));
  value = value && typeof value === "object" ? value : {};
  return {
    whatsapp: signal(value.whatsapp), omnibees: signal(value.omnibees), bitz: signal(value.bitz),
    stalledContacts: count(value.stalledContacts), awaitingApproval: count(value.awaitingApproval),
    pendingProofs: count(value.pendingProofs), backupCount: count(value.backupCount),
    actionErrors: count(value.actionErrors), lastBackup: clean(value.lastBackup, 40)
  };
}

async function snapshotHash(data) {
  const supplied = clean(data.snapshotHash, 64).toLowerCase();
  if (/^[a-f0-9]{64}$/.test(supplied)) return supplied;
  const payload = JSON.stringify([clean(data.version, 40), data.contacts, data.failures, cleanHealth(data.health)]);
  return Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(payload))), byte => byte.toString(16).padStart(2, "0")).join("");
}

function syncPlan(current, hash, now) {
  const changed = !current || current.snapshot_hash !== hash;
  const lastSeen = current ? Date.parse(current.last_seen) : NaN;
  const heartbeat = !current || changed || !Number.isFinite(lastSeen) || lastSeen <= Date.parse(now) - 60_000;
  return { changed, heartbeat };
}

function requireToken(request, token) {
  return constantTimeEqual(bearer(request), token);
}

function base64url(bytes) {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/=/g, "").replace(/\+/g, "-").replace(/\//g, "_");
}

function unbase64url(value) {
  const normalized = value.replace(/-/g, "+").replace(/_/g, "/");
  const binary = atob(normalized + "=".repeat((4 - normalized.length % 4) % 4));
  return Uint8Array.from(binary, character => character.charCodeAt(0));
}

async function sessionKey(secret) {
  return crypto.subtle.importKey("raw", encoder.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, ["sign", "verify"]);
}

async function signSession(secret, username, role, lifetimeSeconds) {
  const payload = base64url(encoder.encode(JSON.stringify({ sub: username, role, exp: Math.floor(Date.now() / 1000) + lifetimeSeconds })));
  const signature = await crypto.subtle.sign("HMAC", await sessionKey(secret), encoder.encode(payload));
  return `${payload}.${base64url(new Uint8Array(signature))}`;
}

async function verifySession(secret, token, role) {
  try {
    const [payload, signature, extra] = token.split(".");
    if (!payload || !signature || extra) return null;
    const valid = await crypto.subtle.verify("HMAC", await sessionKey(secret), unbase64url(signature), encoder.encode(payload));
    if (!valid) return null;
    const session = JSON.parse(new TextDecoder().decode(unbase64url(payload)));
    return session.role === role && session.exp > Math.floor(Date.now() / 1000) ? session : null;
  } catch {
    return null;
  }
}

async function authorizeBridge(request, env) {
  return requireToken(request, env.BRIDGE_TOKEN) || Boolean(await verifySession(env.SESSION_SECRET, bearer(request), "bridge"));
}

async function authorizeDashboard(request, env) {
  return verifySession(env.SESSION_SECRET, bearer(request), "dashboard");
}

async function login(request, env) {
  const data = await body(request);
  const username = clean(data.username, 100), password = String(data.password || "").slice(0, 200);
  const address = request.headers.get("cf-connecting-ip") || request.headers.get("x-forwarded-for") || "unknown";
  const attemptID = base64url(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(address))));
  const windowStart = Math.floor(Date.now() / 900000) * 900000;
  const attempt = await env.DB.prepare("SELECT attempts FROM auth_attempts WHERE id=? AND window_start=?").bind(attemptID, windowStart).first();
  if ((attempt?.attempts || 0) >= 8) return json({ error: "muitas tentativas; aguarde 15 minutos" }, 429);
  await env.DB.prepare("INSERT INTO auth_attempts(id,window_start,attempts) VALUES(?,?,1) ON CONFLICT(id) DO UPDATE SET window_start=excluded.window_start,attempts=CASE WHEN auth_attempts.window_start=excluded.window_start THEN auth_attempts.attempts+1 ELSE 1 END").bind(attemptID, windowStart).run();
  if (!constantTimeEqual(username, env.DASHBOARD_USERNAME) || !constantTimeEqual(password, env.DASHBOARD_PASSWORD)) {
    const pinHash = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(username.toLowerCase() + ":" + password))), byte => byte.toString(16).padStart(2, "0")).join("");
    const housekeeper = await env.DB.prepare("SELECT instance_id,name FROM housekeepers WHERE lower(name)=lower(?) AND pin_hash=? ORDER BY updated_at DESC LIMIT 1").bind(username, pinHash).first();
    if (!housekeeper) return json({ error: "usuário ou senha inválidos" }, 401);
    await env.DB.prepare("DELETE FROM auth_attempts WHERE id=?").bind(attemptID).run();
    return json({ token: await signSession(env.SESSION_SECRET, housekeeper.name, "camareira", 12 * 3600), username: housekeeper.name, role: "camareira", instanceId: housekeeper.instance_id, expiresIn: 12 * 3600 });
  }
  await env.DB.prepare("DELETE FROM auth_attempts WHERE id=?").bind(attemptID).run();
  const role = data.purpose === "bridge" ? "bridge" : "dashboard";
  const lifetime = role === "bridge" ? 90 * 86400 : 12 * 3600;
  return json({ token: await signSession(env.SESSION_SECRET, username, role, lifetime), username, role, expiresIn: lifetime });
}

async function syncBridge(request, env) {
  if (!await authorizeBridge(request, env)) return json({ error: "não autorizado" }, 401);
  const data = await body(request);
  const instanceId = clean(data.instanceId, 100);
  if (!instanceId || !Array.isArray(data.contacts) || !Array.isArray(data.failures)) return json({ error: "snapshot inválido" }, 400);
  const now = new Date().toISOString();
  const hash = await snapshotHash(data);
  const health = cleanHealth(data.health);
  const current = await env.DB.prepare("SELECT version,last_seen,snapshot_hash FROM instances WHERE id=?").bind(instanceId).first();
  const plan = syncPlan(current, hash, now);
  const statements = [];
  if (!current) statements.push(env.DB.prepare("INSERT INTO instances(id,version,last_seen,snapshot_hash,health) VALUES(?,?,?,?,?)").bind(instanceId, clean(data.version, 40), now, hash, JSON.stringify(health)));
  else if (plan.heartbeat) statements.push(env.DB.prepare("UPDATE instances SET version=?,last_seen=?,snapshot_hash=?,health=? WHERE id=?").bind(clean(data.version, 40), now, hash, JSON.stringify(health), instanceId));
  if (plan.changed) {
    statements.push(env.DB.prepare("DELETE FROM contacts WHERE instance_id=?").bind(instanceId));
    for (const item of data.contacts.slice(0, 5000)) {
      const account = clean(item.Account, 150), contact = clean(item.Contact, 150), stage = clean(item.Stage, 40);
      if (!account || !contact || !stage) continue;
      statements.push(env.DB.prepare(`INSERT INTO contacts(instance_id,account,contact,stage,last_seen,check_in,check_out,paused,quote_active,awaiting_choice,adults,children,rooms,categories,selected_categories,prereservation_code,prereservation_status,updated_at)
        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
        .bind(instanceId, account, contact, stage, clean(item.LastSeen, 40), clean(item.CheckIn, 20), clean(item.CheckOut, 20), item.Paused ? 1 : 0, item.QuoteActive ? 1 : 0, item.AwaitingChoice ? 1 : 0, Number(item.Adults) || 0, Number(item.Children) || 0, Number(item.Rooms) || 0, JSON.stringify(item.Categories || []), JSON.stringify(item.SelectedCategories || []), clean(item.PreReservationCode, 100), clean(item.PreReservationStatus, 40), now));
    }
    for (const failure of data.failures.slice(0, 500)) {
      statements.push(env.DB.prepare("INSERT OR IGNORE INTO failures(instance_id,source,source_id,contact,message,created_at) VALUES(?,?,?,?,?,?)")
        .bind(instanceId, clean(failure.Source, 30), Number(failure.id) || 0, clean(failure.Contact, 150), clean(failure.Message, 1000), clean(failure.CreatedAt, 40) || now));
    }
  }
  if (plan.changed && data.governance && typeof data.governance === "object") {
    statements.push(env.DB.prepare("DELETE FROM governance_queue WHERE instance_id=?").bind(instanceId));
    for (const item of (Array.isArray(data.governance.queue) ? data.governance.queue : []).slice(0, 100)) {
      const room = Math.trunc(Number(item.room) || 0);
      if (!room) continue;
      statements.push(env.DB.prepare("INSERT INTO governance_queue(instance_id,room,category,kind,period,state,by_name,release_status,updated_at) VALUES(?,?,?,?,?,?,?,?,?)")
        .bind(instanceId, room, clean(item.category, 20), clean(item.kind, 30), clean(item.period, 80), clean(item.state, 20) || "pending", clean(item.by, 100), clean(item.release, 200), now));
    }
  }
  if (statements.length) await env.DB.batch(statements);
  const pending = await env.DB.prepare("SELECT id,account,contact,action,payload FROM commands WHERE instance_id=? AND status IN ('pending','delivered') ORDER BY created_at LIMIT 20").bind(instanceId).all();
  if (pending.results.length) {
    await env.DB.batch(pending.results.map((command) => env.DB.prepare("UPDATE commands SET status='delivered',updated_at=? WHERE id=? AND status='pending'").bind(now, command.id)));
  }
  return json({ commands: pending.results.map(({ id, account, contact, action, payload }) => ({ ID: id, Account: account, Contact: contact, Action: action, Payload: payload || "" })) });
}

async function ackCommand(request, env, id) {
  if (!await authorizeBridge(request, env)) return json({ error: "não autorizado" }, 401);
  const data = await body(request);
  const status = data.status === "executed" ? "executed" : "failed";
  const result = await env.DB.prepare("UPDATE commands SET status=?,message=?,updated_at=? WHERE id=? AND instance_id=? AND status IN ('pending','delivered')")
    .bind(status, clean(data.message, 500), new Date().toISOString(), id, clean(data.instanceId, 100)).run();
  return result.meta.changes ? json({ ok: true }) : json({ error: "comando não encontrado" }, 404);
}

async function dashboard(request, env) {
  if (!await authorizeDashboard(request, env)) return json({ error: "não autorizado" }, 401);
  const url = new URL(request.url), instance = clean(url.searchParams.get("instance"), 100);
  const selected = instance || (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected) return json({ instance: null, contacts: [], failures: [], commands: [] });
  const [machine, contacts, failures, commands] = await Promise.all([
    env.DB.prepare("SELECT id,version,last_seen,health FROM instances WHERE id=?").bind(selected).first(),
    env.DB.prepare("SELECT * FROM contacts WHERE instance_id=? ORDER BY updated_at DESC LIMIT 1000").bind(selected).all(),
    env.DB.prepare("SELECT * FROM failures WHERE instance_id=? ORDER BY created_at DESC LIMIT 200").bind(selected).all(),
    env.DB.prepare("SELECT * FROM commands WHERE instance_id=? ORDER BY created_at DESC LIMIT 100").bind(selected).all()
  ]);
  return json({ instance: machine ? { ...machine, health: cleanHealth(JSON.parse(machine.health || "{}")) } : null, contacts: contacts.results.map((item) => ({ ...item, categories: JSON.parse(item.categories), selected_categories: JSON.parse(item.selected_categories) })), failures: failures.results, commands: commands.results });
}

async function createCommand(request, env) {
  const session = await authorizeDashboard(request, env);
  if (!session) return json({ error: "não autorizado" }, 401);
  const data = await body(request), action = clean(data.action, 40);
  if (!allowedAction(action)) return json({ error: "ação inválida" }, 400);
  const instanceId = clean(data.instanceId, 100), account = clean(data.account, 150), contact = clean(data.contact, 150);
  if (!instanceId || !account || !contact) return json({ error: "atendimento incompleto" }, 400);
  const exists = await env.DB.prepare("SELECT 1 ok FROM contacts WHERE instance_id=? AND account=? AND contact=?").bind(instanceId, account, contact).first();
  if (!exists) return json({ error: "atendimento não encontrado" }, 404);
  const id = crypto.randomUUID(), now = new Date().toISOString();
  await env.DB.batch([
    env.DB.prepare("INSERT INTO commands(id,instance_id,account,contact,action,status,created_at,updated_at) VALUES(?,?,?,?,?,'pending',?,?)").bind(id, instanceId, account, contact, action, now, now),
    env.DB.prepare("INSERT INTO audit_log(instance_id,actor,action,account,contact,created_at) VALUES(?,?,?,?,?,?)").bind(instanceId, clean(session.sub, 200), action, account, contact, now)
  ]);
  return json({ id, status: "pending" }, 202);
}

async function governance(request, env) {
  const session = await verifySession(env.SESSION_SECRET, bearer(request), "camareira") || await authorizeDashboard(request, env);
  if (!session) return json({ error: "não autorizado" }, 401);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected) return json({ instanceId: null, queue: [], me: session.sub });
  const queue = await env.DB.prepare("SELECT room,category,kind,period,state,by_name,release_status FROM governance_queue WHERE instance_id=? ORDER BY CASE kind WHEN 'saida-entrada' THEN 0 WHEN 'checkin' THEN 1 WHEN 'limpeza' THEN 2 ELSE 3 END, room").bind(selected).all();
  return json({ instanceId: selected, me: session.sub, queue: queue.results });
}

async function governanceAction(request, env) {
  const session = await verifySession(env.SESSION_SECRET, bearer(request), "camareira");
  if (!session) return json({ error: "não autorizado" }, 401);
  const data = await body(request), action = clean(data.action, 40);
  if (action !== "room_assume" && action !== "room_done") return json({ error: "ação inválida" }, 400);
  const room = Math.trunc(Number(data.room) || 0);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected || !room) return json({ error: "quarto inválido" }, 400);
  const item = await env.DB.prepare("SELECT state,by_name FROM governance_queue WHERE instance_id=? AND room=?").bind(selected, room).first();
  if (!item) return json({ error: "quarto fora da fila" }, 404);
  if (item.state === "done") return json({ error: "quarto já concluído" }, 409);
  if (action === "room_assume" && item.state === "assumed" && item.by_name.toLowerCase() !== session.sub.toLowerCase()) return json({ error: `quarto já assumido por ${item.by_name}` }, 409);
  const consumption = Array.isArray(data.consumption) ? data.consumption.filter(i => i && Number(i.qty) > 0).slice(0, 30).map(i => ({ item: clean(i.item, 60), qty: Math.min(99, Math.trunc(Number(i.qty))) })) : [];
  const payload = action === "room_done" && consumption.length ? JSON.stringify({ consumption }) : null;
  const id = crypto.randomUUID(), now = new Date().toISOString();
  await env.DB.batch([
    env.DB.prepare("INSERT INTO commands(id,instance_id,account,contact,action,status,created_at,updated_at,payload) VALUES(?,?,?,?,?,'pending',?,?,?)").bind(id, selected, session.sub, String(room), action, now, now, payload),
    env.DB.prepare("INSERT INTO audit_log(instance_id,actor,action,account,contact,created_at) VALUES(?,?,?,?,?,?)").bind(selected, session.sub, action, session.sub, String(room), now),
    env.DB.prepare("UPDATE governance_queue SET state=?,by_name=?,updated_at=? WHERE instance_id=? AND room=?").bind(action === "room_done" ? "done" : "assumed", session.sub, now, selected, room)
  ]);
  return json({ id, status: "pending" }, 202);
}

async function adminHousekeepers(request, env) {
  const session = await authorizeDashboard(request, env);
  if (!session) return json({ error: "não autorizado" }, 401);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (request.method === "GET") {
    const rows = selected ? await env.DB.prepare("SELECT name,updated_at FROM housekeepers WHERE instance_id=? ORDER BY name").bind(selected).all() : { results: [] };
    return json({ instanceId: selected || null, housekeepers: rows.results });
  }
  const data = await body(request);
  const name = clean(data.name, 100);
  if (!selected || !name) return json({ error: "nome obrigatório" }, 400);
  if (request.method === "DELETE") {
    await env.DB.prepare("DELETE FROM housekeepers WHERE instance_id=? AND lower(name)=lower(?)").bind(selected, name).run();
    return json({ ok: true });
  }
  const pin = String(data.pin || "").trim();
  if (pin.length < 4) return json({ error: "PIN de pelo menos 4 dígitos" }, 400);
  const pinHash = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", encoder.encode(name.toLowerCase() + ":" + pin))), byte => byte.toString(16).padStart(2, "0")).join("");
  await env.DB.prepare("INSERT INTO housekeepers(instance_id,name,pin_hash,updated_at) VALUES(?,?,?,?) ON CONFLICT(instance_id,name) DO UPDATE SET pin_hash=excluded.pin_hash,updated_at=excluded.updated_at")
    .bind(selected, name, pinHash, new Date().toISOString()).run();
  return json({ ok: true, name });
}

async function governanceReset(request, env) {
  const session = await authorizeDashboard(request, env);
  if (!session) return json({ error: "não autorizado" }, 401);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected) return json({ error: "nenhuma instalação sincronizada" }, 404);
  const id = crypto.randomUUID(), now = new Date().toISOString();
  await env.DB.batch([
    env.DB.prepare("DELETE FROM governance_queue WHERE instance_id=?").bind(selected),
    env.DB.prepare("DELETE FROM commands WHERE instance_id=? AND action IN ('room_assume','room_done','governance_reset')").bind(selected),
    env.DB.prepare("DELETE FROM audit_log WHERE instance_id=? AND action IN ('room_assume','room_done','governance_reset')").bind(selected),
    env.DB.prepare("INSERT INTO commands(id,instance_id,account,contact,action,status,created_at,updated_at) VALUES(?,?,?,?,?,'pending',?,?)").bind(id, selected, session.sub, "governance", "governance_reset", now, now)
  ]);
  return json({ ok: true, id });
}

async function governanceRefresh(request, env) {
  const session = (await authorizeDashboard(request, env)) || (await verifySession(env.SESSION_SECRET, bearer(request), "camareira"));
  if (!session) return json({ error: "não autorizado" }, 401);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected) return json({ error: "nenhuma instalação sincronizada" }, 404);
  const recent = await env.DB.prepare("SELECT id FROM commands WHERE instance_id=? AND action='panel_refresh' AND status IN ('pending','delivered') LIMIT 1").bind(selected).first();
  if (recent) return json({ ok: true, id: recent.id, already: true });
  const id = crypto.randomUUID(), now = new Date().toISOString();
  await env.DB.prepare("INSERT INTO commands(id,instance_id,account,contact,action,status,created_at,updated_at) VALUES(?,?,?,?,?,'pending',?,?)").bind(id, selected, session.sub, "governance", "panel_refresh", now, now).run();
  return json({ ok: true, id });
}

async function governanceRetry(request, env) {
  const session = (await authorizeDashboard(request, env)) || (await verifySession(env.SESSION_SECRET, bearer(request), "camareira"));
  if (!session) return json({ error: "não autorizado" }, 401);
  const data = await body(request);
  const room = Math.trunc(Number(data.room) || 0);
  if (!room) return json({ error: "quarto inválido" }, 400);
  const selected = (await env.DB.prepare("SELECT id FROM instances ORDER BY last_seen DESC LIMIT 1").first())?.id;
  if (!selected) return json({ error: "nenhuma instalação sincronizada" }, 404);
  const recent = await env.DB.prepare("SELECT id FROM commands WHERE instance_id=? AND action='room_release' AND contact=? AND status IN ('pending','delivered') LIMIT 1").bind(selected, String(room)).first();
  if (recent) return json({ ok: true, id: recent.id, already: true });
  const id = crypto.randomUUID(), now = new Date().toISOString();
  await env.DB.prepare("INSERT INTO commands(id,instance_id,account,contact,action,status,created_at,updated_at) VALUES(?,?,?,?,?,'pending',?,?)").bind(id, selected, session.sub, String(room), "room_release", now, now).run();
  return json({ ok: true, id });
}

export { allowedAction, cleanHealth, constantTimeEqual, signSession, snapshotHash, syncPlan, verifySession };

export default {
  async fetch(request, env) {
    try {
      const url = new URL(request.url);
      if (request.method === "OPTIONS") return cors(new Response(null, { status: 204 }), request, env);
      let response;
      if (request.method === "GET" && url.pathname === "/api/health") response = json({ ok: true });
      else if (request.method === "POST" && url.pathname === "/api/auth/login") response = await login(request, env);
      else if (request.method === "POST" && url.pathname === "/api/bridge/sync") response = await syncBridge(request, env);
      const ack = url.pathname.match(/^\/api\/bridge\/commands\/([^/]+)\/ack$/);
      if (!response && request.method === "POST" && ack) response = await ackCommand(request, env, ack[1]);
      else if (!response && request.method === "GET" && url.pathname === "/api/dashboard") response = await dashboard(request, env);
      else if (!response && request.method === "POST" && url.pathname === "/api/commands") response = await createCommand(request, env);
      else if (!response && request.method === "GET" && url.pathname === "/api/governance") response = await governance(request, env);
      else if (!response && request.method === "POST" && url.pathname === "/api/governance/action") response = await governanceAction(request, env);
      else if (!response && request.method === "POST" && url.pathname === "/api/governance/retry") response = await governanceRetry(request, env);
      else if (!response && request.method === "POST" && url.pathname === "/api/governance/refresh") response = await governanceRefresh(request, env);
      else if (!response && request.method === "POST" && url.pathname === "/api/governance/reset") response = await governanceReset(request, env);
      else if (!response && url.pathname === "/api/governance/housekeepers" && ["GET", "POST", "DELETE"].includes(request.method)) response = await adminHousekeepers(request, env);
      return cors(response || json({ error: "rota não encontrada" }, 404), request, env);
    } catch (error) {
      return cors(json({ error: error instanceof Error ? error.message : "erro interno" }, 500), request, env);
    }
  }
};
