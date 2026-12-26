import React, { useEffect, useMemo, useState } from "react";
import { createRoot } from "react-dom/client";
import { Activity, AlertTriangle, BedDouble, Bot, Building2, CheckCircle2, ChevronLeft, ChevronRight, CirclePause, CirclePlay, Clock3, CloudCog, LogOut, MessageCircle, RefreshCw, RotateCcw, Search, ShieldCheck, Siren, UserRoundCheck, UsersRound, X } from "lucide-react";
import { clearToken, deleteHousekeeper, governanceAction, loadDashboard, loadGovernance, loadHousekeepers, login, refreshScenario, resetGovernance, retryRelease, savedRole, savedToken, saveHousekeeper, sendCommand } from "./api.js";
import { isOnline, stageLabel, stages } from "./stages.js";
import { healthAlerts } from "./health.js";
import { pageSlice } from "./pagination.js";
import "./styles.css";
import "./auth.css";

const fmt = (value) => value ? new Date(value).toLocaleString("pt-BR") : "—";
const phone = (value) => value ? `+${String(value).replace(/\D/g, "")}` : "Sem telefone";

function Login({ onReady }) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function submit(event) {
    event.preventDefault(); setError(""); setBusy(true);
    try { const data = await login(username, password); if (data.role !== "camareira") await loadDashboard(); onReady(); } catch (err) { clearToken(); setError(err.message); } finally { setBusy(false); }
  }
  return <main className="login-shell"><section className="login-card"><Brand/><div className="login-copy"><span className="eyebrow">CENTRAL COMERCIAL</span><h1>Controle o atendimento sem perder o contexto.</h1><p>Entre com sua conta para visualizar o funil e operar o Tino de qualquer computador.</p></div><form onSubmit={submit}><label>Usuário<input autoComplete="username" value={username} onChange={e=>setUsername(e.target.value)} autoFocus required/></label><label>Senha<input type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} required/></label>{error&&<div className="error-line"><AlertTriangle/>{error}</div>}<button className="primary" type="submit" disabled={busy}><ShieldCheck/>{busy?"Entrando…":"Entrar com segurança"}</button></form></section></main>;
}

function Brand() { return <div className="brand"><span className="brand-mark"><Bot/></span><div><b>TINO</b><small>Inteligência comercial</small></div></div>; }

const FRIGOBAR = [
  ["Água mineral sem gás", 3], ["Água mineral com gás", 1], ["Refrigerante sortido", 3],
  ["Baton de chocolate", 3], ["Cerveja longneck", 3], ["Todinho", 2],
  ["Pipoca doce", 1], ["Amendoim", 1], ["Biscoito", 3],
];
// Cores da legenda do PDF de quartos (rooms.Status.RGB).
const ROOM_COLORS = {
  "saida-entrada": { bg: "rgb(255,170,170)", label: "Sai e entra hoje" },
  checkin: { bg: "rgb(255,245,0)", label: "Entrada hoje" },
  limpeza: { bg: "rgb(100,5,85)", label: "Limpar" },
  "cinza-sujo": { bg: "rgb(150,150,150)", label: "Limpar" },
  done: { bg: "rgb(70,175,80)", label: "Pronto" },
};

function Housekeeping({ onLogout }) {
  const [data, setData] = useState(null), [error, setError] = useState(""), [busy, setBusy] = useState(0), [notice, setNotice] = useState(null);
  const [tab, setTab] = useState("pending"), [consuming, setConsuming] = useState(null), [counts, setCounts] = useState({});
  const [installPrompt, setInstallPrompt] = useState(null);
  useEffect(() => {
    const handler = (e) => { e.preventDefault(); setInstallPrompt(e); };
    window.addEventListener("beforeinstallprompt", handler);
    return () => window.removeEventListener("beforeinstallprompt", handler);
  }, []);
  async function refresh() { try { const next = await loadGovernance(); setData(next); setError(""); return next; } catch (err) { if (/401|autorizado/i.test(err.message)) onLogout(); else setError(err.message); return null; } }
  useEffect(() => { refresh(); const timer = setInterval(refresh, 10000); return () => clearInterval(timer); }, []);
  async function waitRelease(room) {
    for (let i = 0; i < 18; i++) {
      await new Promise(r => setTimeout(r, 5000));
      const next = await refresh();
      const item = next?.queue?.find(q => q.room === room);
      if (item?.release_status === "released") { setNotice({ kind: "ok", text: `Pronto! Quarto ${room} liberado no sistema.` }); return; }
      if (item?.release_status === "notified") { setNotice({ kind: "ok", text: `Pronto! Avisamos no grupo que o quarto ${room} está limpo.` }); return; }
      if (item?.release_status?.startsWith("failed")) { setNotice({ kind: "bad", text: `Quarto ${room} está limpo, mas o aviso não foi pro grupo. Toque em "Tentar de novo" ou avise a recepção.` }); return; }
    }
    setNotice({ kind: "wait", text: `Quarto ${room} marcado como limpo. A liberação no sistema pode demorar mais um pouco.` });
  }
  async function act(room, action, consumption) {
    setBusy(room); setNotice(null);
    try {
      await governanceAction(room, action, consumption);
      await refresh();
      if (action === "room_assume") setNotice({ kind: "ok", text: `Quarto ${room} é seu. Bom trabalho!` });
      if (action === "room_done") { setTab("done"); setNotice({ kind: "wait", text: `Quarto ${room} limpo. Liberando no sistema, aguarde…` }); waitRelease(room); }
    } catch (err) { setNotice({ kind: "bad", text: "Não deu certo. Toque de novo ou avise a recepção." }); }
    finally { setBusy(0); }
  }
  async function retry(room) {
    setBusy(room);
    setNotice({ kind: "wait", text: `Tentando liberar o quarto ${room} no sistema, aguarde…` });
    try { await retryRelease(room); waitRelease(room); }
    catch (err) { setNotice({ kind: "bad", text: "Não deu certo. Toque de novo ou avise a recepção." }); }
    finally { setBusy(0); }
  }
  const queue = data?.queue || [];
  const pending = queue.filter(item => item.state !== "done");
  const done = queue.filter(item => item.state === "done");
  const shown = tab === "pending" ? [...pending.filter(i => i.by_name === data?.me), ...pending.filter(i => i.by_name !== data?.me)] : done;
  const big = { fontSize: 20, padding: "16px 20px", minHeight: 60, width: "100%" };
  const card = (item) => {
    const color = item.state === "done" ? ROOM_COLORS.done : (ROOM_COLORS[item.kind] || ROOM_COLORS.limpeza);
    return <article className="lead-card" key={item.room} style={{ flexDirection: "column", alignItems: "stretch", gap: 12, borderLeft: `14px solid ${color.bg}` }}>
    <div><span className="avatar" style={{ fontSize: 22, width: 56, height: 56, background: color.bg, color: item.kind === "checkin" && item.state !== "done" ? "#081b2e" : "#fff" }}>{item.room}</span>
      <div><b style={{ fontSize: 22 }}>Quarto {item.room}</b>
      <small style={{ fontSize: 16 }}>{item.state === "done" ? "Pronto" : color.label}{item.state === "assumed" ? ` · ${item.by_name === data?.me ? "com você" : item.by_name + " está limpando"}` : ""}</small></div></div>
    {item.state === "pending" && <button className="primary" style={big} disabled={busy === item.room} onClick={() => act(item.room, "room_assume")}>{busy === item.room ? "Aguarde…" : "Vou limpar este"}</button>}
    {item.state === "assumed" && item.by_name === data?.me && <button className="primary" style={big} disabled={busy === item.room} onClick={() => { setCounts({}); setConsuming(item.room); }}>{busy === item.room ? "Aguarde…" : "Terminei, está limpo"}</button>}
    {item.state === "done" && item.release_status === "released" && <small style={{ fontSize: 18 }}>Limpo por {item.by_name} · liberado no sistema</small>}
    {item.state === "done" && item.release_status === "notified" && <small style={{ fontSize: 18 }}>Limpo por {item.by_name} · avisado no grupo</small>}
    {item.state === "done" && !item.release_status && <small style={{ fontSize: 18 }}>Limpo por {item.by_name} · liberando…</small>}
    {item.state === "done" && item.release_status && item.release_status !== "released" && item.release_status !== "notified" && <>
      <small style={{ fontSize: 18 }}>Limpo por {item.by_name} · aviso ainda não foi pro grupo</small>
      <button className="primary" style={big} disabled={busy === item.room} onClick={() => retry(item.room)}>{busy === item.room ? "Tentando… aguarde" : "Tentar de novo"}</button></>}
  </article>;
  };
  const noticeStyle = { fontSize: 20, lineHeight: 1.4, padding: "16px 18px", borderRadius: 12, fontWeight: 600,
    background: notice?.kind === "ok" ? "#14532d" : notice?.kind === "bad" ? "#7f1d1d" : "#713f12", color: "#fff" };
  const swapBtn = (active) => ({ flex: 1, fontSize: 20, fontWeight: 700, minHeight: 64, borderRadius: 14, border: "2px solid #1e3a52",
    background: active ? "#0ea5a4" : "#0b2438", color: "#fff" });
  const consumptionList = FRIGOBAR.map(([item]) => ({ item, qty: counts[item] || 0 })).filter(i => i.qty > 0);
  return <main className="login-shell"><section className="login-card" style={{maxWidth:720,width:"100%"}}><Brand/>
    <div className="login-copy"><span className="eyebrow">GOVERNANÇA</span><h1>Olá, {data?.me || ""}</h1>
    <p style={{ fontSize: 18 }}>{pending.length} para limpar · {done.length} prontos hoje</p></div>
    {installPrompt && <button className="primary" style={big} onClick={async () => { installPrompt.prompt(); await installPrompt.userChoice; setInstallPrompt(null); }}>Instalar o aplicativo no celular</button>}
    {notice && <div style={noticeStyle}>{notice.text}</div>}
    <div style={{ display: "flex", gap: 10 }}>
      <button style={swapBtn(tab === "pending")} onClick={() => setTab("pending")}>Para limpar ({pending.length})</button>
      <button style={swapBtn(tab === "done")} onClick={() => setTab("done")}>Prontos ({done.length})</button>
    </div>
    <button className="primary" style={big} disabled={busy === -1} onClick={async () => { setBusy(-1); setNotice({ kind: "wait", text: "Atualizando a lista de quartos, aguarde…" }); try { await refreshScenario(); setTimeout(async () => { await refresh(); setNotice({ kind: "ok", text: "Lista atualizada." }); }, 20000); } catch (err) { setNotice({ kind: "bad", text: "Não deu certo. Toque de novo ou avise a recepção." }); } finally { setBusy(0); } }}>{busy === -1 ? "Atualizando… aguarde" : "Atualizar lista de quartos"}</button>
    {error && <div className="error-line"><AlertTriangle/>{error}</div>}
    {!data ? <p style={{ fontSize: 18 }}>Carregando…</p> : shown.length === 0 ? <p style={{ fontSize: 18 }}>{tab === "pending" ? "Nenhum quarto para limpar agora. 🎉" : "Nenhum quarto pronto ainda."}</p> : <div className="stack">{shown.map(card)}</div>}
    <button className="logout" style={{ fontSize: 18, padding: 14 }} onClick={onLogout}><LogOut/>Sair</button></section>
    {consuming && <div style={{ position: "fixed", inset: 0, background: "rgba(4,16,28,.82)", zIndex: 50, overflowY: "auto", padding: 14 }}>
      <section className="login-card" style={{ maxWidth: 640, margin: "0 auto", width: "100%" }}>
        <div className="login-copy"><span className="eyebrow">FRIGOBAR · QUARTO {consuming}</span>
        <h1>O que foi consumido?</h1><p style={{ fontSize: 18 }}>Toque no + do que o hóspede consumiu. Se não consumiu nada, é só confirmar.</p></div>
        <div className="stack">{FRIGOBAR.map(([item, max]) => <div key={item} style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <span style={{ flex: 1, fontSize: 19 }}>{item}<small style={{ display: "block", opacity: .7 }}>no frigobar: {max}</small></span>
          <button aria-label={"Menos " + item} style={{ width: 56, height: 56, fontSize: 28, borderRadius: 14 }} disabled={!counts[item]} onClick={() => setCounts(c => ({ ...c, [item]: Math.max(0, (c[item] || 0) - 1) }))}>−</button>
          <b style={{ fontSize: 24, minWidth: 34, textAlign: "center" }}>{counts[item] || 0}</b>
          <button aria-label={"Mais " + item} style={{ width: 56, height: 56, fontSize: 28, borderRadius: 14 }} disabled={(counts[item] || 0) >= max} onClick={() => setCounts(c => ({ ...c, [item]: Math.min(max, (c[item] || 0) + 1) }))}>+</button>
        </div>)}</div>
        <button className="primary" style={big} disabled={busy === consuming} onClick={async () => { const room = consuming; setConsuming(null); await act(room, "room_done", consumptionList); }}>
          {consumptionList.length ? `Confirmar limpo e consumação (${consumptionList.reduce((s, i) => s + i.qty, 0)} itens)` : "Confirmar limpo, sem consumação"}</button>
        <button className="logout" style={{ fontSize: 18, padding: 14 }} onClick={() => setConsuming(null)}>Voltar</button>
      </section></div>}
  </main>;
}

function App() {
  const [authenticated, setAuthenticated] = useState(Boolean(savedToken()));
  const [data, setData] = useState(null), [error, setError] = useState(""), [selected, setSelected] = useState(null), [tab, setTab] = useState("pipeline"), [search, setSearch] = useState(""), [busy, setBusy] = useState("");
  async function refresh() { try { setData(await loadDashboard()); setError(""); } catch (err) { if (/401|autorizado/i.test(err.message)) { clearToken(); setAuthenticated(false); } else setError(err.message); } }
  useEffect(()=>{ if (!authenticated || savedRole() === "camareira") return; refresh(); const timer=setInterval(refresh,5000); return()=>clearInterval(timer); },[authenticated]);
  const contacts = useMemo(()=> (data?.contacts||[]).filter(item=>!search||item.contact.includes(search)||stageLabel(item.stage).toLowerCase().includes(search.toLowerCase())),[data,search]);
  async function command(item, action) { if (action==="restart_quote"&&!confirm("Reiniciar o orçamento deste contato? Os dados do orçamento atual serão descartados.")) return; if(action==="complete"&&!confirm("Encerrar este atendimento e excluir o contato da fila/KDS? Uma nova mensagem poderá iniciar outro atendimento.")) return; setBusy(action); try { await sendCommand(item,action,data.instance.id); await refresh(); if(action==="complete") setSelected(null); } catch(err){setError(err.message)} finally{setBusy("")} }
  if (!authenticated) return <Login onReady={()=>setAuthenticated(true)}/>;
  if (savedRole() === "camareira") return <Housekeeping onLogout={()=>{clearToken();setAuthenticated(false)}}/>;
  const online = isOnline(data?.instance?.last_seen);
  const titles = { pipeline: "Operação comercial", health: "Saúde operacional", failures: "Falhas das integrações", activity: "Histórico de comandos", governance: "Governança das camareiras" };
  return <div className="app-shell"><aside><Brand/><nav><button className={tab==="pipeline"?"active":""} onClick={()=>setTab("pipeline")}><Building2/>Funil comercial</button><button className={tab==="health"?"active":""} onClick={()=>setTab("health")}><Activity/>Saúde operacional</button><button className={tab==="failures"?"active":""} onClick={()=>setTab("failures")}><AlertTriangle/>Falhas <em>{data?.failures?.length||0}</em></button><button className={tab==="activity"?"active":""} onClick={()=>setTab("activity")}><Clock3/>Comandos</button><button className={tab==="governance"?"active":""} onClick={()=>setTab("governance")}><BedDouble/>Governança</button></nav><div className="aside-foot"><div className={`machine ${online?"online":"offline"}`}><i/><div><b>{online?"Tino online":"Tino offline"}</b><small>{data?.instance?fmt(data.instance.last_seen):"Sem sincronização"}</small></div></div><button className="logout" onClick={()=>{clearToken();setAuthenticated(false)}}><LogOut/>Sair</button></div></aside><main className="workspace"><header><div><span className="eyebrow">HOTEL PARAÍSO TROPICAL</span><h1>{titles[tab]}</h1></div><div className="header-actions">{tab==="pipeline"&&<label className="search"><Search/><input placeholder="Buscar contato ou etapa" value={search} onChange={e=>setSearch(e.target.value)}/></label>}<button className="icon-button" onClick={refresh} aria-label="Atualizar"><RefreshCw/></button></div></header>{error&&<div className="banner error"><AlertTriangle/><span>{error}</span><button onClick={()=>setError("")}><X/></button></div>}{!data?<div className="loading"><RefreshCw/>Sincronizando operação…</div>:tab==="pipeline"?<Pipeline contacts={contacts} onSelect={setSelected}/>:tab==="health"?<HealthPanel instance={data.instance} online={online}/>:tab==="failures"?<Failures items={data.failures}/>:tab==="governance"?<GovernanceAdmin/>:<Commands items={data.commands}/>}</main>{selected&&<Detail item={selected} onClose={()=>setSelected(null)} onCommand={command} busy={busy}/>}</div>;
}

function HealthPanel({instance,online}) {
  const health=instance?.health||{}, alerts=healthAlerts(health,online);
  return <div className="health-page"><section className="service-grid"><ServiceCard title="WhatsApp" icon={MessageCircle} signal={health.whatsapp}/><ServiceCard title="OmniBees" icon={CloudCog} signal={health.omnibees}/><ServiceCard title="Bitz" icon={BedDouble} signal={health.bitz}/><ServiceCard title="Sincronização" icon={RefreshCw} signal={{state:online?"ok":"error",label:online?"Atualizada":"Interrompida",detail:instance?`Último contato: ${fmt(instance.last_seen)}`:"Nenhuma sincronização"}}/></section><section className="health-metrics"><HealthMetric label="Atendimentos sem avanço" value={health.stalledContacts||0} detail="Há mais de 1 hora"/><HealthMetric label="Aguardando aprovação" value={health.awaitingApproval||0} detail="Inclui revisão manual"/><HealthMetric label="Comprovantes pendentes" value={health.pendingProofs||0} detail="Guardados localmente"/><HealthMetric label="Backups realizados" value={health.backupCount||0} detail={health.lastBackup?`Último: ${fmt(health.lastBackup)}`:"Nenhum backup"}/><HealthMetric label="Erros que exigem ação" value={health.actionErrors||0} detail="Últimas 24 horas" danger={health.actionErrors>0}/></section><section className="action-card"><div className="action-card-title"><span><Siren/></span><div><h2>Ações necessárias</h2><p>O que a operação precisa resolver agora.</p></div><b>{alerts.length}</b></div>{alerts.length?<ul>{alerts.map(item=><li key={item}><AlertTriangle/>{item}</li>)}</ul>:<div className="all-clear"><ShieldCheck/><div><b>Nenhuma ação urgente</b><small>Os sinais disponíveis estão normais.</small></div></div>}</section></div>
}
function ServiceCard({title,icon:Icon,signal={}}) { const state=signal.state||"unknown"; return <article className={`service-card ${state}`}><header><span><Icon/></span><em>{state==="ok"?"Normal":state==="warning"?"Atenção":state==="error"?"Erro":"Sem dados"}</em></header><h2>{title}</h2><b>{signal.label||"Aguardando informação"}</b><p>{signal.detail||"O Tino ainda não enviou este sinal."}</p>{signal.checkedAt&&<small>Última operação: {fmt(signal.checkedAt)}</small>}</article> }
function HealthMetric({label,value,detail,danger}) { return <article className={`health-metric ${danger?"danger":""}`}><b>{value}</b><span>{label}</span><small>{detail}</small></article> }

function Pipeline({contacts,onSelect}) { return <><section className="metrics"><Metric label="Atendimentos" value={contacts.length} icon={UsersRound}/><Metric label="Em orçamento" value={contacts.filter(x=>["collecting","quote_sent","suite_selected"].includes(x.stage)).length} icon={Bot}/><Metric label="Aguardando aprovação" value={contacts.filter(x=>x.stage==="awaiting_approval").length} icon={Clock3}/><Metric label="Aprovados" value={contacts.filter(x=>x.stage==="approved").length} icon={CheckCircle2}/></section><section className="board">{stages.map(([id,label])=><div className="column" key={id}><div className="column-head"><span>{label}</span><b>{contacts.filter(x=>x.stage===id).length}</b></div><div className="column-list">{contacts.filter(x=>x.stage===id).map(item=><button className="lead-card" key={item.account+item.contact} onClick={()=>onSelect(item)}><div><span className="avatar">{item.contact.slice(-2)}</span><div><b>{phone(item.contact)}</b><small>{item.rooms?`${item.rooms} quarto(s) · ${item.adults+item.children} hóspede(s)`:"Dados iniciais"}</small></div><ChevronRight/></div>{item.check_in&&<p>{item.check_in} → {item.check_out}</p>}<footer><span>{fmt(item.last_seen)}</span>{item.prereservation_code&&<em>#{item.prereservation_code}</em>}</footer></button>)}{!contacts.some(x=>x.stage===id)&&<div className="column-empty">Nenhum atendimento</div>}</div></div>)}</section></> }
function Metric({label,value,icon:Icon}) { return <article className="metric"><span><Icon/></span><div><b>{value}</b><small>{label}</small></div></article> }

function Detail({item,onClose,onCommand,busy}) { const selected=item.selected_categories||[]; return <div className="drawer-backdrop" onMouseDown={onClose}><aside className="drawer" onMouseDown={e=>e.stopPropagation()}><header><div><span className="eyebrow">ATENDIMENTO</span><h2>{phone(item.contact)}</h2><p><span className={`stage-dot ${item.stage}`}/>{stageLabel(item.stage)}</p></div><button onClick={onClose}><X/></button></header><section className="detail-actions"><button disabled={!!busy} onClick={()=>onCommand(item,item.paused?"resume":"pause")}>{item.paused?<CirclePlay/>:<CirclePause/>}{item.paused?"Retomar bot":"Pausar bot"}</button>{item.stage!=="human"&&<button disabled={!!busy} onClick={()=>onCommand(item,"takeover")}><UserRoundCheck/>Assumir</button>}<button className="danger" disabled={!!busy} onClick={()=>onCommand(item,"complete")}><CheckCircle2/>Encerrar e excluir da fila</button><button className="danger" disabled={!!busy} onClick={()=>onCommand(item,"restart_quote")}><RotateCcw/>Reiniciar</button></section><section className="detail-block"><h3>Dados coletados</h3><dl><div><dt>Período</dt><dd>{item.check_in?`${item.check_in} a ${item.check_out}`:"Ainda não informado"}</dd></div><div><dt>Ocupação</dt><dd>{item.rooms?`${item.rooms} quarto(s), ${item.adults} adulto(s), ${item.children} criança(s)`:"Ainda não informada"}</dd></div><div><dt>Última interação</dt><dd>{fmt(item.last_seen)}</dd></div><div><dt>Pré-reserva</dt><dd>{item.prereservation_code?`${item.prereservation_code} · ${item.prereservation_status}`:"Não criada"}</dd></div></dl></section><section className="detail-block"><h3>Suítes apresentadas</h3><div className="chips">{(item.categories||[]).length?item.categories.map(x=><span key={x}>{x}</span>):<small>Nenhuma categoria registrada.</small>}</div></section><section className="detail-block"><h3>Escolha do hóspede</h3><div className="chips selected">{selected.length?selected.map(x=><span key={x}>{x}</span>):<small>Aguardando escolha.</small>}</div></section><div className="security-note"><ShieldCheck/><span>Todo comando fica pendente até o Tino confirmar a execução.</span></div></aside></div> }

function Failures({items}) { const [requestedPage,setPage]=useState(1), result=pageSlice(items,requestedPage); return <section className="table-card"><div className="table-title"><div><h2>Falhas recentes</h2><p>Erros operacionais sincronizados pelo Tino.</p></div></div><table><thead><tr><th>Origem</th><th>Contato</th><th>Ocorrência</th><th>Data</th></tr></thead><tbody>{result.items.length?result.items.map(item=><tr key={`${item.source}-${item.source_id}`}><td><span className="source-tag">{item.source}</span></td><td>{phone(item.contact)}</td><td>{item.message}</td><td>{fmt(item.created_at)}</td></tr>):<tr><td colSpan="4" className="empty-cell">Nenhuma falha registrada.</td></tr>}</tbody></table>{items.length>20&&<footer className="pagination"><span>{items.length} falhas · Página {result.page} de {result.pages}</span><div><button disabled={result.page===1} onClick={()=>setPage(result.page-1)}><ChevronLeft/>Anterior</button><button disabled={result.page===result.pages} onClick={()=>setPage(result.page+1)}>Próxima<ChevronRight/></button></div></footer>}</section> }
function Commands({items}) { return <section className="table-card"><div className="table-title"><div><h2>Comandos do painel</h2><p>Auditoria das ações solicitadas e confirmadas.</p></div></div><table><thead><tr><th>Ação</th><th>Contato</th><th>Status</th><th>Solicitado</th><th>Retorno</th></tr></thead><tbody>{items.length?items.map(item=><tr key={item.id}><td>{item.action}</td><td>{phone(item.contact)}</td><td><span className={`command-status ${item.status}`}>{item.status}</span></td><td>{fmt(item.created_at)}</td><td>{item.message||"—"}</td></tr>):<tr><td colSpan="5" className="empty-cell">Nenhum comando enviado.</td></tr>}</tbody></table></section> }

createRoot(document.getElementById("root")).render(<React.StrictMode><App/></React.StrictMode>);

function GovernanceAdmin() {
  const [housekeepers, setHousekeepers] = useState([]), [queue, setQueue] = useState([]), [name, setName] = useState(""), [pin, setPin] = useState(""), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  async function refresh() {
    try { const [hk, gov] = await Promise.all([loadHousekeepers(), loadGovernance()]); setHousekeepers(hk.housekeepers || []); setQueue(gov.queue || []); setError(""); }
    catch (err) { setError(err.message); }
  }
  useEffect(() => { refresh(); const timer = setInterval(refresh, 10000); return () => clearInterval(timer); }, []);
  async function save(event) {
    event.preventDefault(); setBusy(true);
    try { await saveHousekeeper(name.trim(), pin.trim()); setName(""); setPin(""); await refresh(); }
    catch (err) { setError(err.message); } finally { setBusy(false); }
  }
  async function remove(item) { setBusy(true); try { await deleteHousekeeper(item.name); await refresh(); } catch (err) { setError(err.message); } finally { setBusy(false); } }
  return <section className="table-card"><div className="table-title"><div><h2>Camareiras</h2><p>Crie o acesso aqui: nome e PIN. Ela entra neste mesmo painel e cai direto na fila de limpeza.</p></div></div>
    {error && <div className="banner error"><AlertTriangle/><span>{error}</span></div>}
    <form onSubmit={save} style={{display:"flex",gap:8,flexWrap:"wrap",margin:"12px 0"}}>
      <input placeholder="Nome da camareira" value={name} onChange={e=>setName(e.target.value)} required/>
      <input placeholder="PIN (4+ dígitos)" inputMode="numeric" value={pin} onChange={e=>setPin(e.target.value)} required/>
      <button className="primary" type="submit" disabled={busy || !name.trim() || pin.trim().length < 4}>Salvar acesso</button>
    </form>
    <table><thead><tr><th>Nome</th><th>Atualizado</th><th></th></tr></thead><tbody>
      {housekeepers.length ? housekeepers.map(item => <tr key={item.name}><td>{item.name}</td><td>{fmt(item.updated_at)}</td><td><button className="logout" disabled={busy} onClick={() => remove(item)}>Remover</button></td></tr>) : <tr><td colSpan="3" className="empty-cell">Nenhuma camareira cadastrada.</td></tr>}
    </tbody></table>
    <div className="table-title"><div><h2>Fila de hoje</h2><p>{queue.filter(item => item.state !== "done").length} pendentes · {queue.filter(item => item.state === "done").length} limpos</p></div><button className="logout" disabled={busy} onClick={async () => { if (!confirm("Limpar a fila e todo o histórico de governança para testar do zero? As camareiras cadastradas ficam.")) return; setBusy(true); try { await resetGovernance(); await refresh(); } catch (err) { setError(err.message); } finally { setBusy(false); } }}>Limpar fila e histórico</button></div>
    <table><thead><tr><th>UH</th><th>Tipo</th><th>Estado</th></tr></thead><tbody>
      {queue.length ? queue.map(item => <tr key={item.room}><td>{item.room} {item.category}</td><td>{item.kind === "checkin" ? "Entrada hoje" : item.kind === "limpeza" ? "Limpeza" : "Cinza SUJO"}</td><td>{item.state === "done" ? `Limpo por ${item.by_name}${item.release_status === "released" ? " · liberado no Bitz" : item.release_status ? " · Bitz: " + item.release_status : ""}` : item.state === "assumed" ? `Com ${item.by_name}` : "Na fila"}</td></tr>) : <tr><td colSpan="3" className="empty-cell">Nenhum quarto na fila. A fila vem da leitura do painel UH pelo Tino do desktop.</td></tr>}
    </tbody></table></section>;
}

if ("serviceWorker" in navigator) { window.addEventListener("load", () => navigator.serviceWorker.register("/sw.js").catch(() => {})); }
