import React, { useEffect, useMemo, useRef, useState } from 'react'
import {
  Activity, Archive, ArrowDown, ArrowUp, Bot, Check, ChevronRight, CircleHelp,
  Building2, CalendarRange, Download, Eye, FileText, Receipt, Share2, WalletCards,
  Database, FileLock2, FileSpreadsheet, FolderOpen, GitBranch, LoaderCircle,
  CheckCheck, KeyRound, LockKeyhole, MessageCircle, Mic, MoreHorizontal, Paperclip, Plus,
  RefreshCw, Search, Send, Smile,
  Settings2, ShieldCheck, Sparkles, Trash2, Upload, Users, Workflow, X
} from 'lucide-react'
import {
  ChooseCSV, ChooseWorkspace, Connect, ExportAudit, GetCapabilities, GetFlow,
  GetMessages, GetStatus, ListChats, ResetSession, RunBatch, SaveCapabilities,
  GetAccounts, ConnectAccount, ResetAccountSession, SetAccountEnabled, CheckForUpdate, SetAccountPermission, GetAccountAudit, GetHomeAccount, SetHomeAccount, ListChatsAccount, GetMessagesAccount, SendMessageAccount,
  SaveFlow, SendMessage, SendAttachmentAccount, SetChatHuman, StartFlow, TestFlow, GetAIStatus, ConfigureAI, ConfigureGroq, TestAI, SuggestAIReply, PreviewCommercialAI,
  GetControlPanel, LoginControlPanel, DisconnectControlPanel, OpenControlPanel
  , ExportOperationalPDF, FinanceDashboard, GetReceiptPreview, ListAdvances,
  ListReceipts, ListStatementWeeks, ShareOperationalPDF, ChooseCashPDFs, ImportCashPDFs
} from '../wailsjs/go/main/App'
import { EventsOn } from '../wailsjs/runtime/runtime'
import { normalizeCapabilities } from './capabilities'
import AssistantOps,{BitzSettings} from './AssistantOps'
import Bills from './Bills'
import Learning from './Learning'

const nav = [
  ['conversations', 'Conversas', MessageCircle],
  ['contacts', 'Base e notificações', Users],
  ['operations', 'Operação financeira', WalletCards],
  ['assistant', 'Gestão Assistente', Building2],
  ['learning', 'Aprendizado', Sparkles],
  ['bitz', 'Integração Bitz', KeyRound],
  ['flow', 'Flow Builder', GitBranch],
  ['capabilities', 'Central de recursos', Settings2],
  ['activity', 'Atividade', Activity],
]

const emptyStatus = { authenticated: false, sessionSaved: false, text: 'Carregando...', profile: 'default', version: '' }

export default function App() {
  const [page, setPage] = useState('conversations')
  const [status, setStatus] = useState(emptyStatus)
  const [qr, setQR] = useState({ accountId: 'operacao', qr: '' })
  const [accounts, setAccounts] = useState([])
  const [busy, setBusy] = useState('')
  const [toast, setToast] = useState(null)
  const [activities, setActivities] = useState([])

  const notify = (message, tone = 'success') => {
    setToast({ message, tone }); setTimeout(() => setToast(null), 4200)
  }
  const run = async (name, action, success) => {
    setBusy(name)
    try { const value = await action(); if (success) notify(success); return value }
    catch (e) { notify(String(e), 'error'); throw e }
    finally { setBusy('') }
  }
  const refreshStatus = async () => setStatus(await GetStatus())

  useEffect(() => {
    refreshStatus(); GetAccounts().then(setAccounts).catch(()=>{})
    const offStatus = EventsOn('session:status', setStatus)
    const offAccounts = EventsOn('accounts:changed', setAccounts)
    const offQR = EventsOn('pairing:qr', value => setQR(typeof value === 'string' ? { accountId: 'operacao', qr: value } : value))
    const offActivity = EventsOn('activity', item => setActivities(old => [item, ...old].slice(0, 150)))
    return () => { offStatus(); offAccounts(); offQR(); offActivity() }
  }, [])

  const connect = () => run('connect', Connect).catch(() => {})
  const reset = async () => {
    if (!window.confirm('Remover a sessão local e gerar um novo QR Code? O histórico será preservado.')) return
    await run('reset', ResetSession, 'Sessão local removida')
    setQR({ accountId: 'operacao', qr: '' }); connect()
  }

  const active = nav.find(x => x[0] === page)
  return <div className="shell">
    <aside className="sidebar">
      <div className="brand"><div className="brand-mark"><MessageCircle/><ShieldCheck/></div><div><strong>TINO</strong><span>Comunicação inteligente</span></div></div>
      <nav>{nav.map(([id, label, Icon]) => <button key={id} className={page === id ? 'active' : ''} onClick={() => setPage(id)}><Icon/><span>{label}</span>{page === id && <ChevronRight className="nav-chevron"/>}</button>)}</nav>
      <div className="sidebar-foot"><div className="privacy"><FileLock2/><div><b>Dados protegidos</b><span>Armazenados neste computador</span></div></div><span className="version">Tino {status.version}</span><button className="ghost" disabled={busy==='update'} onClick={async()=>{setBusy('update');try{notify(await CheckForUpdate())}catch(e){notify(String(e),'error')}finally{setBusy('')}}}>{busy==='update'?<LoaderCircle className="spin"/>:<RefreshCw/>}Buscar atualização</button></div>
    </aside>
    <main>
      <header className="topbar"><div><span className="eyebrow">CENTRAL DE COMUNICAÇÃO</span><h1>{active?.[1]}</h1></div><div className="top-actions"><button className="icon-button" title="Ajuda"><CircleHelp/></button><StatusPill status={status}/></div></header>
      <div className="content">
        {status.botText && <div className="info-strip"><Bot/><span>{status.botText}</span></div>}
        {page === 'conversations' && <Conversations status={status} qr={qr} busy={busy} connect={connect} reset={reset} refreshStatus={refreshStatus} notify={notify} accounts={accounts}/>}
        {page === 'contacts' && <Contacts busy={busy} run={run} notify={notify}/>}
        {page === 'operations' && <OperationsPage notify={notify}/>}
        {page === 'assistant' && <AssistantOps notify={notify}/>}
        {page === 'learning' && <Learning notify={notify}/>}
        {page === 'bitz' && <BitzSettings notify={notify}/>}
        {page === 'flow' && <FlowPage busy={busy} run={run} notify={notify}/>}
        {page === 'capabilities' && <Capabilities notify={notify} accounts={accounts} setAccounts={setAccounts} qr={qr}/> }
        {page === 'activity' && <ActivityPage items={activities}/>}
      </div>
    </main>
    {toast && <div className={`toast ${toast.tone}`}><span>{toast.tone === 'error' ? <X/> : <Check/>}</span>{toast.message}</div>}
  </div>
}

function StatusPill({ status }) {
  return <div className={`status-pill ${status.authenticated ? 'online' : status.sessionSaved ? 'warning' : ''}`}><span className="dot"/><div><b>{status.text}</b><small>Perfil {status.profile}</small></div></div>
}

function Conversations({ status, qr: qrEvent, busy, connect, reset, refreshStatus, notify, accounts }) {
  const qr = qrEvent?.accountId === 'operacao' ? qrEvent.qr : ''
  if (!status.authenticated) return <div className="pairing-grid">
    <section className="hero-card"><div className="hero-icon"><MessageCircle/></div><span className="section-kicker">PRIMEIRO ACESSO</span><h2>Conecte seu WhatsApp</h2><p>Vincule sua conta com segurança. Depois da autenticação, suas conversas aparecem neste mesmo espaço.</p>
      <div className="steps">{['Clique em conectar', 'Abra o WhatsApp no celular', 'Acesse Dispositivos conectados', 'Escaneie o código ao lado'].map((x,i)=><div className="step" key={x}><span>{i+1}</span><p>{x}</p></div>)}</div>
      <button className="primary large" disabled={!!busy} onClick={connect}>{busy === 'connect' ? <LoaderCircle className="spin"/> : <Sparkles/>}Conectar e exibir QR Code</button>
      <div className="button-row"><button className="secondary" onClick={reset}><RefreshCw/>Gerar novo QR</button><button className="ghost" onClick={refreshStatus}>Atualizar estado</button></div>
    </section>
    <section className="qr-card"><div className="card-head"><div><span className="section-kicker">PAREAMENTO SEGURO</span><h3>QR Code de conexão</h3></div><span className="secure-badge"><LockKeyhole/>Local</span></div>
      <div className={`qr-stage ${qr ? 'ready' : ''}`}>{qr ? <img src={qr} alt="QR Code de pareamento"/> : <div className="qr-empty"><div className="scan-frame"><MessageCircle/></div><b>Seu código aparecerá aqui</b><span>Ele será renovado automaticamente quando necessário.</span></div>}</div>
      <div className="info-strip"><ShieldCheck/><span>O Tino não solicita sua senha e mantém a sessão somente neste computador.</span></div>
    </section>
  </div>
  return <ChatWorkspace notify={notify} accounts={accounts}/>
}

export function ChatWorkspace({ notify, accounts }) {
  const comercialReady = accounts?.find(a=>a.id==='comercial')?.authenticated
  const [accountId,setAccountId]=useState(null)
  const [homeAccount,setHomeAccount]=useState('')
  useEffect(()=>{GetHomeAccount().then(setHomeAccount).catch(()=>{})},[])
  const account = accountId || homeAccount || (comercialReady ? 'comercial' : 'operacao')
  const accountRef=useRef(account); accountRef.current=account
  const [search,setSearch]=useState(''),[filter,setFilter]=useState('all'),[chats,setChats]=useState([]),[selected,setSelected]=useState(null),[messages,setMessages]=useState([]),[text,setText]=useState(''),[sending,setSending]=useState(false),[suggesting,setSuggesting]=useState(false),[typing,setTyping]=useState(false),[live,setLive]=useState(true),[loading,setLoading]=useState(true),[loadError,setLoadError]=useState('')
  const scrollRef=useRef(null),stickRef=useRef(true),selectedRef=useRef(null),refreshSeq=useRef(0)
  selectedRef.current=selected
  const refresh=async(markRead=false)=>{
    const seq=++refreshSeq.current
    try{
      const fresh=await ListChatsAccount(accountRef.current,search)||[]
      if(seq!==refreshSeq.current)return
      setChats(fresh)
      const current=selectedRef.current
      if(current){
        const updated=fresh.find(c=>c.JID===current.JID)||current
        setSelected(updated)
        const next=await GetMessagesAccount(accountRef.current,current.JID)||[]
        if(seq===refreshSeq.current)setMessages(next)
      }
      setLive(true)
      setLoadError('')
    }catch(e){setLive(false);setLoadError(String(e));if(markRead)notify(String(e),'error')}
    finally{setLoading(false)}
  }
  useEffect(()=>{setSelected(null);selectedRef.current=null;setMessages([]);refresh()},[account])
  useEffect(()=>{refresh();const offChanged=EventsOn('chats:changed',evt=>{if(!evt?.accountId||evt.accountId===accountRef.current)refresh()});const offPresence=EventsOn('chats:presence',evt=>{if(evt?.jid===selectedRef.current?.JID)setTyping(evt.state==='composing')});const timer=setInterval(()=>refresh(),15000);return()=>{offChanged();offPresence();clearInterval(timer)}},[search])
  useEffect(()=>{const el=scrollRef.current;if(!el)return;if(stickRef.current||messages.at(-1)?.FromMe)requestAnimationFrame(()=>el.scrollTo({top:el.scrollHeight,behavior:'smooth'}))},[messages])
  const open=async c=>{setSelected(c);selectedRef.current=c;stickRef.current=true;try{setMessages(await GetMessagesAccount(accountRef.current,c.JID)||[]);setChats(await ListChatsAccount(accountRef.current,search)||[])}catch(e){notify(String(e),'error')}}
  const send=async()=>{if(!selected||!text.trim())return;const body=text.trim();setSending(true);try{await SendMessageAccount(accountRef.current,selected.JID,body);setText('');stickRef.current=true;await refresh()}catch(e){notify(String(e),'error')}finally{setSending(false)}}
  const changeOwner=async human=>{
    if(!selected||sending)return
    if(!human&&!window.confirm('Liberar esta conversa para a IA? O orçamento em andamento será encerrado. A IA poderá responder às próximas mensagens se o comercial estiver ativo.'))return
    setSending(true)
    try{
      await SetChatHuman(accountRef.current,selected.JID,human)
      await refresh()
      notify(human?'Atendimento automático pausado nesta conversa':'Conversa liberada para novas mensagens')
    }catch(e){notify(String(e),'error')}finally{setSending(false)}
  }
  const attach=async()=>{if(!selected||sending)return;setSending(true);try{await SendAttachmentAccount(accountRef.current,selected.JID,text.trim());setText('');stickRef.current=true;await refresh()}catch(e){if(String(e))notify(String(e),'error')}finally{setSending(false)}}
  const suggest=async()=>{if(!selected||suggesting)return;const target=selected.JID;const original=text;setSuggesting(true);try{const draft=await SuggestAIReply(target);if(selectedRef.current?.JID===target)setText(current=>current===original?draft:current)}catch(e){notify(String(e),'error')}finally{setSuggesting(false)}}
  const onKeyDown=e=>{if(e.key==='Enter'&&!e.shiftKey){e.preventDefault();send()}}
  const visible=chats.filter(c=>filter==='unread'?c.Unread>0:filter==='groups'?c.JID.endsWith('@g.us'):true)
  const unreadTotal=chats.reduce((sum,c)=>sum+c.Unread,0)
  return <div className="wa-workspace">
    <section className="wa-sidebar">
      <header className="wa-list-head"><div><span className="wa-title">Conversas</span><small>{chats.length} atendimentos</small></div><div className="wa-head-actions"><button title="Atualizar conversas" onClick={()=>refresh(true)}><RefreshCw/></button><button title="Mais opções"><MoreHorizontal/></button></div></header>
      <div className="wa-search"><Search/><input value={search} onChange={e=>setSearch(e.target.value)} placeholder="Buscar ou iniciar nova conversa"/></div>
      <div className="wa-filters"><button className={account==='comercial'?'active':''} onClick={()=>setAccountId('comercial')}>Comercial</button><button className={account==='operacao'?'active':''} onClick={()=>setAccountId('operacao')}>Operação</button></div>
      <div className="wa-filters"><button className={filter==='all'?'active':''} onClick={()=>setFilter('all')}>Todas</button><button className={filter==='unread'?'active':''} onClick={()=>setFilter('unread')}>Não lidas {unreadTotal>0&&<span>{unreadTotal}</span>}</button><button className={filter==='groups'?'active':''} onClick={()=>setFilter('groups')}>Grupos</button></div>
      <div className="wa-conversation-list">{loading&&<div className="wa-list-state" role="status"><LoaderCircle className="spin"/><span>Carregando conversas…</span></div>}{!loading&&loadError&&!chats.length&&<div className="wa-list-state error" role="alert"><X/><b>Não foi possível sincronizar</b><button onClick={()=>{setLoading(true);refresh(true)}}>Tentar novamente</button></div>}{visible.map(c=><button key={c.JID} className={selected?.JID===c.JID?'selected':''} onClick={()=>open(c)}><ChatAvatar chat={c}/><span className="wa-conversation-copy"><span className="wa-row-top"><b>{displayChatName(c)}</b><time>{chatTime(c.LastAt)}</time></span><span className="wa-row-bottom"><small>{c.Ownership&&<strong className="chat-owner" data-state={c.Ownership}>{c.Ownership} · </strong>}{c.LastMessage||'Sem mensagens de texto'}</small>{c.Unread>0&&<span className="wa-unread">{c.Unread}</span>}</span></span></button>)}{!loading&&!loadError&&!visible.length&&<Empty icon={MessageCircle} title="Nenhuma conversa encontrada" text="Tente outro filtro ou aguarde a sincronização."/>}</div>
    </section>
    <section className="wa-chat">{selected?<>
      <header className="wa-chat-head"><ChatAvatar chat={selected}/><div className="wa-chat-identity"><b>{displayChatName(selected)}</b><small className={typing?'typing':''}>{typing?'digitando…':selected.JID.endsWith('@g.us')?'grupo do WhatsApp':selected.Ownership||'mensagens sincronizadas em tempo real'}</small></div>{selected.Ownership&&<div className="owner-actions">
        <button disabled={sending||selected.Ownership==='Atendimento humano'} onClick={()=>changeOwner(true)}>Assumir atendimento</button>
        <button disabled={sending||!['Atendimento humano','Aguardando recepção','Protegido por histórico'].includes(selected.Ownership)} onClick={()=>changeOwner(false)}>Liberar para IA</button>
      </div>}<span className={`wa-live ${live?'online':''}`}><i/>{live?'Ao vivo':'Reconectando'}</span><button className="wa-icon" title="Buscar nesta conversa"><Search/></button><button className="wa-icon" title="Mais opções"><MoreHorizontal/></button></header>
      <div className="wa-message-scroll" ref={scrollRef} onScroll={e=>{const el=e.currentTarget;stickRef.current=el.scrollHeight-el.scrollTop-el.clientHeight<90}}>{messages.length>0&&<div className="wa-day"><span>{messageDay(messages[0].Timestamp)}</span></div>}{messages.map((m,i)=><React.Fragment key={m.ID}>{i>0&&dayKey(messages[i-1].Timestamp)!==dayKey(m.Timestamp)&&<div className="wa-day"><span>{messageDay(m.Timestamp)}</span></div>}<div className={`wa-bubble ${m.FromMe?'mine':'theirs'}`}><MessageMedia message={m}/>{m.Text&&<p>{m.Text}</p>}<span className="wa-meta"><time>{messageTime(m.Timestamp)}</time>{m.FromMe&&<CheckCheck/>}</span></div></React.Fragment>)}{typing&&<div className="wa-typing"><i/><i/><i/></div>}</div>
      <footer className="wa-composer"><button title="Sugerir resposta com IA - revise antes de enviar" aria-label="Sugerir resposta com IA" onClick={suggest} disabled={suggesting||sending||selected.JID.endsWith('@g.us')}>{suggesting?<LoaderCircle className="spin"/>:<Sparkles/>}</button><button title="Emoji"><Smile/></button><button title="Anexar imagem ou arquivo" aria-label="Anexar imagem ou arquivo" onClick={attach} disabled={sending}><Paperclip/></button><textarea rows="1" value={text} onChange={e=>setText(e.target.value)} onKeyDown={onKeyDown} placeholder="Digite uma mensagem"/><button className={text.trim()?'send':'mic'} title={text.trim()?'Enviar':'Mensagem de voz'} onClick={text.trim()?send:undefined} disabled={sending}>{sending?<LoaderCircle className="spin"/>:text.trim()?<Send/>:<Mic/>}</button></footer>
    </>:<div className="wa-chat-empty"><div className="wa-empty-orbit"><MessageCircle/></div><h2>Tino Conversas</h2><p>Envie e receba mensagens sem precisar atualizar a tela.</p><span className={`wa-live ${live?'online':''}`}><i/>{live?'Sincronização em tempo real ativa':'Reconectando eventos'}</span></div>}</section>
  </div>
}

function MessageMedia({message:m}){if(!m.MediaType)return null;if(m.MediaDataURL&&['image','sticker'].includes(m.MediaType))return <img className="wa-media-image" src={m.MediaDataURL} alt={m.FileName||'Imagem recebida'}/>;if(m.MediaDataURL&&m.MediaType==='video')return <video className="wa-media-video" src={m.MediaDataURL} controls/>;if(m.MediaDataURL&&m.MediaType==='audio')return <audio className="wa-media-audio" src={m.MediaDataURL} controls/>;return <a className="wa-media-file" href={m.MediaDataURL||undefined} download={m.FileName||'anexo'}><FileText/><span><b>{m.FileName||'Anexo'}</b><small>{m.MediaDataURL?'Clique para abrir ou salvar':'Arquivo ainda não baixado'}</small></span>{m.MediaDataURL&&<Download/>}</a>}

function displayChatName(chat){const value=(chat?.Name||chat?.JID||'Contato').replace(/@.+$/,'');return value}
function ChatAvatar({chat}){const name=displayChatName(chat),parts=name.trim().split(/\s+/),initials=parts.length>1?(parts[0][0]+parts.at(-1)[0]):name.slice(0,2);return <span className={`wa-avatar ${chat?.JID?.endsWith('@g.us')?'group':''}`}>{initials.toUpperCase()}</span>}
function messageTime(value){return new Date(value).toLocaleTimeString('pt-BR',{hour:'2-digit',minute:'2-digit'})}
function dayKey(value){return new Date(value).toLocaleDateString('sv-SE')}
function messageDay(value){const d=new Date(value),today=new Date(),yesterday=new Date();yesterday.setDate(today.getDate()-1);if(dayKey(d)===dayKey(today))return'Hoje';if(dayKey(d)===dayKey(yesterday))return'Ontem';return d.toLocaleDateString('pt-BR')}
function chatTime(value){const d=new Date(value),today=new Date();if(dayKey(d)===dayKey(today))return messageTime(value);return d.toLocaleDateString('pt-BR',{day:'2-digit',month:'2-digit'})}

function Contacts({ busy, run, notify }) {
  const [csv, setCSV] = useState(null), [message,setMessage]=useState(''), [consent,setConsent]=useState(false)
  const choose=async()=>{try{setCSV(await ChooseCSV())}catch(e){notify(String(e),'error')}}
  const send=()=>run('batch',()=>RunBatch({Path:csv?.Path||'',Message:message,ConfirmConsent:consent}),'Processamento concluído').catch(()=>{})
  const exportData=async()=>{try{const dir=await run('audit',ExportAudit);notify(`Exportação salva em ${dir}`)}catch{}}
  return <div className="stack"><div className="page-intro"><div><span className="section-kicker">BASE DE CLIENTES</span><h2>Dados organizados, comunicação responsável</h2><p>Importe listas consentidas, revise o alcance e mantenha uma fotografia auditável da base.</p></div></div>
    <div className="two-cards"><section className="panel"><div className="panel-icon teal"><Upload/></div><h3>Notificações consentidas</h3><p>Selecione seu CSV. O Tino reconhece listas simples com a coluna telefone.</p><button className="dropzone" onClick={choose}><FileSpreadsheet/><span>{csv?<><b>{csv.FileName}</b><small>{csv.Total} contatos encontrados</small></>:<><b>Selecionar arquivo CSV</b><small>Clique para escolher no computador</small></>}</span></button>
      {csv&&<div className="stats-row"><div><b>{csv.Total}</b><span>Contatos</span></div><div><b>{csv.HasConsent?csv.Consented:'—'}</b><span>Consentidos no arquivo</span></div><div><b>{csv.PhoneField}</b><span>Coluna detectada</span></div></div>}
      <label className="field"><span>Mensagem da campanha</span><textarea value={message} onChange={e=>setMessage(e.target.value)} placeholder="Olá! Escreva aqui sua comunicação..."/></label><label className="check"><input type="checkbox" checked={consent} onChange={e=>setConsent(e.target.checked)}/><span>Confirmo que estes contatos autorizaram esta comunicação.</span></label><button className="primary wide" disabled={!csv||busy==='batch'} onClick={send}><Send/>Revisar e iniciar</button></section>
      <section className="panel audit-panel"><div className="panel-icon navy"><Database/></div><h3>Auditoria da base</h3><p>Gere arquivos JSON e CSV com os contatos sincronizados e participantes dos grupos.</p><div className="audit-visual"><Archive/><div><b>Exportação local</b><span>Nenhum dado é enviado para serviços externos.</span></div></div><button className="secondary wide" disabled={busy==='audit'} onClick={exportData}><Archive/>Exportar contatos e grupos</button></section></div></div>
}

function OperationsPage({ notify }) {
  const today=()=>new Date().toLocaleDateString('sv-SE'), month=()=>today().slice(0,7)
  const [tab,setTab]=useState('dashboard'),[from,setFrom]=useState(month()+'-01'),[to,setTo]=useState(today()),[employee,setEmployee]=useState(''),[target,setTarget]=useState('')
  const [finance,setFinance]=useState(null),[receipts,setReceipts]=useState([]),[advances,setAdvances]=useState([]),[weeks,setWeeks]=useState([]),[preview,setPreview]=useState(null),[loading,setLoading]=useState(false)
  const [cashPDFs,setCashPDFs]=useState([]),[importResult,setImportResult]=useState(null)
  const money=cents=>(Number(cents||0)/100).toLocaleString('pt-BR',{style:'currency',currency:'BRL'})
  const guard=async action=>{setLoading(true);try{return await action()}catch(e){notify(String(e),'error')}finally{setLoading(false)}}
  const loadDashboard=(start=from,end=to)=>guard(async()=>setFinance(await FinanceDashboard(start,end)))
  const loadReceipts=()=>guard(async()=>setReceipts(await ListReceipts(from,to)||[]))
  const loadAdvances=()=>guard(async()=>setAdvances(await ListAdvances(from.slice(0,7),employee)||[]))
  const loadWeeks=()=>guard(async()=>setWeeks(await ListStatementWeeks()||[]))
  useEffect(()=>{loadDashboard()},[])
  const preset=kind=>{const end=new Date(),start=new Date(end);if(kind==='week')start.setDate(end.getDate()-6);if(kind==='month')start.setDate(1);const f=start.toLocaleDateString('sv-SE'),t=end.toLocaleDateString('sv-SE');setFrom(f);setTo(t)}
  const exportPDF=kind=>guard(async()=>{const path=await ExportOperationalPDF(kind,kind==='ADVANCES'?from.slice(0,7):from,to,employee);if(path)notify(`PDF salvo em ${path}`)})
  const share=kind=>{if(!target)return notify('Informe o telefone com DDI ou JID do grupo','error');guard(async()=>{await ShareOperationalPDF({Kind:kind,Target:target,From:kind==='ADVANCES'?from.slice(0,7):from,To:to,Employee:employee});notify('PDF compartilhado pelo WhatsApp')})}
  const openReceipt=id=>guard(async()=>setPreview(await GetReceiptPreview(id)))
  const chooseCashPDFs=()=>guard(async()=>{const files=await ChooseCashPDFs();setCashPDFs(files||[]);setImportResult(null)})
  const importCashPDFs=()=>guard(async()=>{const ready=cashPDFs.filter(x=>x.Status==='READY');if(!ready.length)return notify('Nenhum PDF conciliado e inédito para importar','error');if(!window.confirm(`Importar ${ready.length} dias conciliados? Os arquivos em revisão serão ignorados.`))return;const result=await ImportCashPDFs(cashPDFs.map(x=>x.Path));setImportResult(result);notify(`${result.Imported} dias importados com sucesso`);if(result.Dates?.length){const dates=[...result.Dates].sort(),start=dates[0],end=dates[dates.length-1];setFrom(start);setTo(end);await loadDashboard(start,end);setTab('dashboard')}else await loadDashboard()})
  return <div className="stack operations"><div className="page-intro"><div><span className="section-kicker">GESTÃO OPERACIONAL</span><h2>Financeiro, documentos e auditoria</h2><p>Consulte os dados registrados pelo WhatsApp, gere PDFs e compartilhe relatórios sem sair do Tino.</p></div></div>
    <div className="segmented"><button className={tab==='bills'?'active':''} onClick={()=>setTab('bills')}>Boletos a pagar</button><button className={tab==='dashboard'?'active':''} onClick={()=>setTab('dashboard')}>Dashboard</button><button className={tab==='import'?'active':''} onClick={()=>setTab('import')}>Importar caixa</button><button className={tab==='pdfs'?'active':''} onClick={()=>setTab('pdfs')}>PDFs</button><button className={tab==='receipts'?'active':''} onClick={()=>{setTab('receipts');loadReceipts()}}>Comprovantes</button><button className={tab==='statements'?'active':''} onClick={()=>{setTab('statements');loadWeeks()}}>Extratos</button><button className={tab==='advances'?'active':''} onClick={()=>{setTab('advances');loadAdvances()}}>Vales</button></div>
    {(tab==='dashboard'||tab==='receipts'||tab==='pdfs')&&<section className="panel filter-bar"><label>Data inicial<input type="date" value={from} onChange={e=>setFrom(e.target.value)}/></label><label>Data final<input type="date" value={to} onChange={e=>setTo(e.target.value)}/></label><div className="preset-buttons"><button className="secondary" onClick={()=>{setFrom(today());setTo(today())}}>Hoje</button><button className="secondary" onClick={()=>preset('week')}>7 dias</button><button className="secondary" onClick={()=>preset('month')}>Mês</button></div>{tab==='dashboard'&&<button className="primary" onClick={loadDashboard}><RefreshCw/>Atualizar</button>}{tab==='receipts'&&<button className="primary" onClick={loadReceipts}><Search/>Consultar</button>}</section>}
    {loading&&<div className="loading-line"><LoaderCircle className="spin"/>Atualizando dados...</div>}
    {tab==='bills'&&<Bills notify={notify}/>}
    {tab==='import'&&<><section className="panel import-hero"><div><span className="section-kicker">IMPORTAÇÃO SEGURA</span><h3>Trazer relatórios diários para o caixa</h3><p>Selecione vários PDFs. O Tino confere a soma, impede datas duplicadas e separa divergências para revisão.</p></div><div className="button-row"><button className="secondary" onClick={chooseCashPDFs}><Upload/>Selecionar PDFs</button><button className="primary" disabled={!cashPDFs.some(x=>x.Status==='READY')} onClick={importCashPDFs}><Check/>Importar conciliados</button></div></section>{importResult&&<div className="info-strip"><Check/><span>{importResult.Imported} dias importados; {importResult.Skipped} arquivos preservados sem alteração.</span></div>}<DataTable headers={['Arquivo','Data','Inicial','Entradas','Saídas','Final','Validação']} empty="Nenhum relatório selecionado.">{cashPDFs.map((x,i)=><tr key={`${x.Path}-${i}`}><td><b>{x.FileName||x.Path}</b><small>{(x.Warnings||[]).join(' • ')}</small></td><td>{x.Date||'—'}</td><td>{money(x.OpeningCents)}</td><td>{money(x.EntryCents)}</td><td>{money(x.ExitCents)}</td><td>{money(x.FinalCents)}</td><td><span className={`tag ${x.Status==='READY'?'ready':x.Status==='IMPORTED'?'':'planned'}`}>{({READY:'Conciliado',REVIEW:'Revisar',IMPORTED:'Já importado',EXISTING:'Data existente',DUPLICATE:'Duplicado',ERROR:'Inválido'})[x.Status]||x.Status}</span></td></tr>)}</DataTable></>}
    {tab==='dashboard'&&finance&&<><div className="metric-grid"><Metric title="Fechamento em dinheiro" value={money(finance.BalanceCents)} tone="teal"/><Metric title="Entradas totais" value={money(finance.EntryCents)}/><Metric title="Saídas totais" value={money(finance.ExitCents)} tone="danger"/><Metric title="Abertura em dinheiro" value={money(finance.OpeningCents)}/></div><div className="two-cards"><section className="panel"><div className="section-title"><div><h3>Recebimentos por meio</h3><span>{finance.Label}</span></div></div><div className="channel-bars">{[['Dinheiro',finance.CashCents],['PIX',finance.PixCents],['Cartão',finance.CardCents]].map(([name,value])=><div key={name}><span>{name}</span><b>{money(value)}</b><i style={{width:`${finance.EntryCents?Math.max(4,value/finance.EntryCents*100):0}%`}}/></div>)}</div></section><section className="panel operational-summary"><h3>Volume operacional</h3><div><b>{finance.Days}</b><span>dias com caixa</span></div><div><b>{finance.Movements}</b><span>movimentos</span></div><div><b>{finance.Receipts}</b><span>comprovantes</span></div></section></div>
    <DataTable headers={['Data','Abertura em dinheiro','Dinheiro recebido','Saídas em dinheiro','Fechamento em dinheiro','Cartão','PIX','Entradas totais','Saídas totais']} empty="Nenhum caixa no período.">
      {(finance.Daily||[]).map(day=><tr key={day.Date}>
        <td>{day.Date.split('-').reverse().join('/')}</td>
        <td>{money(day.OpeningCents)}</td><td>{money(day.CashCents)}</td><td>{money(day.CashExitCents)}</td><td><b>{money(day.FinalCents)}</b></td>
        <td>{money(day.CardCents)}</td><td>{money(day.PixCents)}</td>
        <td>{money(day.EntryCents)}</td><td>{money(day.ExitCents)}</td>
      </tr>)}
    </DataTable>
    <small>Fechamento em dinheiro = abertura em dinheiro + dinheiro recebido − saídas em dinheiro. PIX e cartão ficam separados. </small>
    <h3>Despesas e estornos do período · {money(finance.ExitCents)}</h3>
    <DataTable headers={['Data','Descrição','Forma de pagamento','Valor']} empty="Nenhuma saída datada no período.">
      {(finance.Expenses||[]).map((x,i)=><tr key={i}><td>{x.Date.split('-').reverse().join('/')}</td><td>{x.Description}</td><td>{x.Method==='CARTAO'?'Cartão':x.Method}</td><td>{money(x.Cents)}</td></tr>)}
    </DataTable>
    {!!finance.Undated?.length&&<>
      <h3>Despesas sem data no Bitz · {money(finance.UndatedTotal)}</h3>
      <small>Importações anteriores sem data. Execute /caixa para incluir as despesas na folha de fechamento do respectivo caixa. Apenas as saídas em dinheiro reduzem o saldo em espécie.</small>
      <DataTable headers={['Caixa Bitz','Descrição','Forma de pagamento','Valor']}>
        {finance.Undated.map((x,i)=><tr key={i}><td>#{x.CashID}</td><td>{x.Description}</td><td>{x.Method==='CARTAO'?'Cartão':x.Method}</td><td>{money(x.Cents)}</td></tr>)}
      </DataTable>
    </>}</>}
    {tab==='pdfs'&&<><section className="panel share-panel"><div><span className="section-kicker">DESTINO WHATSAPP</span><h3>Compartilhar documento</h3><p>Use telefone com DDI ou JID de grupo.</p></div><input value={target} onChange={e=>setTarget(e.target.value)} placeholder="5573999999999 ou 123@g.us"/></section><div className="document-grid"><DocumentCard title="Situação dos quartos" text="Resumo visual atualizado dos 42 quartos." onDownload={()=>exportPDF('ROOMS')} onShare={()=>share('ROOMS')}/><DocumentCard title="Caixa por período" text={`${from} a ${to}, com movimentos e totais.`} onDownload={()=>exportPDF('CASH')} onShare={()=>share('CASH')}/><DocumentCard title="Vales do mês" text="Relatório mensal completo ou filtrado por funcionário." onDownload={()=>exportPDF('ADVANCES')} onShare={()=>share('ADVANCES')}/></div></>}
    {tab==='receipts'&&<DataTable headers={['ID','Data','Método','Descrição','Valor','Arquivo']} empty="Nenhum comprovante no período.">{receipts.map(x=><tr key={x.ID}><td>#{x.ID}</td><td>{x.Date}</td><td><span className="tag ready">{x.Method}</span></td><td>{x.Description}</td><td><b>{money(x.Cents)}</b></td><td><button className="secondary compact" disabled={!x.HasFile} onClick={()=>openReceipt(x.ID)}><Eye/>Visualizar</button></td></tr>)}</DataTable>}
    {tab==='statements'&&<DataTable headers={['Semana','Status','Arquivos','Gerado em','Responsável']} empty="Nenhuma semana de extratos registrada.">{weeks.map(x=><tr key={x.ID}><td><b>{x.Label}</b><small>{(x.Files||[]).map(f=>f.Name).join(' • ')}</small></td><td><span className="tag ready">{x.Status}</span></td><td>{x.FileCount}</td><td>{x.LastGeneratedAt||'—'}</td><td>{x.CreatedBy}</td></tr>)}</DataTable>}
    {tab==='advances'&&<><section className="panel filter-bar"><label>Mês<input type="month" value={from.slice(0,7)} onChange={e=>setFrom(e.target.value+'-01')}/></label><label>Funcionário<input value={employee} onChange={e=>setEmployee(e.target.value)} placeholder="Todos"/></label><button className="primary" onClick={loadAdvances}><Search/>Consultar</button><button className="secondary" onClick={()=>exportPDF('ADVANCES')}><Download/>Gerar PDF</button></section><DataTable headers={['Data','Funcionário','Observação','Valor','Caixa']} empty="Nenhum vale encontrado.">{advances.map(x=><tr key={x.ID}><td>{x.Date}</td><td><b>{x.Employee}</b></td><td>{x.Note||'—'}</td><td>{money(x.Cents)}</td><td>{x.DeductCash?'Descontado':'Não descontado'}</td></tr>)}</DataTable></>}
    {preview&&<div className="modal-backdrop" onClick={()=>setPreview(null)}><section className="receipt-modal" onClick={e=>e.stopPropagation()}><button className="modal-close" onClick={()=>setPreview(null)}><X/></button><span className="section-kicker">COMPROVANTE #{preview.receipt.ID}</span><h3>{preview.receipt.Description}</h3><p>{preview.receipt.Date} • {preview.receipt.Method} • {money(preview.receipt.Cents)}</p>{preview.dataURL?(preview.receipt.MediaType?.startsWith('image/')?<img src={preview.dataURL}/>:<iframe src={preview.dataURL} title="Comprovante PDF"/>):<Empty icon={Receipt} title="Original indisponível" text="Este lançamento não possui arquivo armazenado."/>}</section></div>}
  </div>
}

function Metric({title,value,tone=''}){return <section className={`metric-card ${tone}`}><span>{title}</span><b>{value}</b></section>}
function DocumentCard({title,text,onDownload,onShare}){return <section className="panel document-card"><div className="panel-icon"><FileText/></div><h3>{title}</h3><p>{text}</p><div className="button-row"><button className="secondary" onClick={onDownload}><Download/>Salvar PDF</button><button className="primary" onClick={onShare}><Share2/>WhatsApp</button></div></section>}
function DataTable({headers,empty,children}){const rows=React.Children.count(children);return <section className="panel table-panel">{rows?<div className="data-table-wrap"><table className="data-table"><thead><tr>{headers.map(x=><th key={x}>{x}</th>)}</tr></thead><tbody>{children}</tbody></table></div>:<Empty icon={Database} title={empty} text="Ajuste os filtros ou registre dados pelo WhatsApp."/>}</section>}

function FlowPage({ busy, run, notify }) {
  const [def,setDef]=useState({Rules:[],DefaultReply:''}),[test,setTest]=useState(''),[result,setResult]=useState('')
  useEffect(()=>{GetFlow().then(x=>setDef({Rules:x.Rules||[],DefaultReply:x.DefaultReply||''}))},[])
  const update=(i,k,v)=>setDef(d=>({...d,Rules:d.Rules.map((r,n)=>n===i?{...r,[k]:v}:r)}))
  const add=()=>setDef(d=>({...d,Rules:[...d.Rules,{Name:'Nova regra',Contains:'',Reply:'',CaseSensitive:false}]}))
  const remove=i=>setDef(d=>({...d,Rules:d.Rules.filter((_,n)=>n!==i)}))
  const move=(i,delta)=>setDef(d=>{const a=[...d.Rules],j=i+delta;if(j<0||j>=a.length)return d;[a[i],a[j]]=[a[j],a[i]];return {...d,Rules:a}})
  const simulate=async()=>setResult(await TestFlow(test,def))
  const save=()=>run('flow-save',()=>SaveFlow(def),'Fluxo salvo').catch(()=>{})
  const start=()=>run('flow-start',()=>StartFlow(def),'Atendimento automático ativado').catch(()=>{})
  return <div className="stack"><div className="page-intro"><div><span className="section-kicker">AUTOMAÇÃO VISUAL</span><h2>Desenhe o atendimento como uma conversa</h2><p>A primeira regra correspondente responde ao cliente. Reordene os caminhos conforme a prioridade.</p></div><div className="button-row"><button className="secondary" onClick={save}>Salvar alterações</button><button className="primary" onClick={start}><Bot/>Ativar atendimento</button></div></div>
    <div className="flow-layout"><section className="rules"><div className="section-title"><div><h3>Caminhos de resposta</h3><span>{def.Rules.length} regras configuradas</span></div><button className="secondary compact" onClick={add}><Plus/>Nova regra</button></div>{def.Rules.map((r,i)=><article className="rule-card" key={i}><div className="rule-order">{String(i+1).padStart(2,'0')}</div><div className="rule-fields"><input value={r.Name} onChange={e=>update(i,'Name',e.target.value)} aria-label="Nome da regra"/><label>Se a mensagem contém<input value={r.Contains} onChange={e=>update(i,'Contains',e.target.value)} placeholder="ex.: orçamento"/></label><label>Responder com<textarea value={r.Reply} onChange={e=>update(i,'Reply',e.target.value)} placeholder="Digite a resposta..."/></label></div><div className="rule-actions"><button onClick={()=>move(i,-1)}><ArrowUp/></button><button onClick={()=>move(i,1)}><ArrowDown/></button><button className="danger" onClick={()=>remove(i)}><Trash2/></button></div></article>)}</section>
      <aside className="flow-side"><section className="panel"><h3>Resposta padrão</h3><p>Usada quando nenhuma regra corresponde.</p><textarea value={def.DefaultReply} onChange={e=>setDef({...def,DefaultReply:e.target.value})}/></section><section className="panel simulator"><span className="section-kicker">SIMULADOR</span><h3>Teste antes de ativar</h3><textarea value={test} onChange={e=>setTest(e.target.value)} placeholder="Digite como se fosse o cliente..."/><button className="secondary wide" onClick={simulate}>Simular resposta</button>{result&&<div className="test-result"><Bot/><p>{result}</p></div>}</section></aside></div></div>
}

function Capabilities({ notify, accounts, setAccounts, qr }) {
  const [cfg,setCfg]=useState(null),[tab,setTab]=useState('modules'),[error,setError]=useState(''),[operator,setOperator]=useState('')
  useEffect(()=>{GetCapabilities().then(value=>setCfg(normalizeCapabilities(value))).catch(err=>setError(String(err)))},[])
  if(error)return <section className="panel error-state"><div className="panel-icon"><X/></div><h3>Não foi possível carregar os recursos</h3><p>{error}</p><button className="secondary" onClick={()=>{setError('');GetCapabilities().then(value=>setCfg(normalizeCapabilities(value))).catch(err=>setError(String(err)))}}><RefreshCw/>Tentar novamente</button></section>
  if(!cfg)return <div className="loading"><LoaderCircle className="spin"/></div>
  const save=async next=>{setCfg(next);try{await SaveCapabilities(next);notify('Configuração salva')}catch(e){notify(String(e),'error')}}
  const toggle=id=>{const mod=cfg.modules.find(m=>m.id===id);if(!mod?.available)return;save({...cfg,modules:cfg.modules.map(m=>m.id===id?{...m,enabled:!m.enabled}:m)})}
  const workspace=async()=>{try{const p=await ChooseWorkspace();if(p)setCfg({...cfg,workspaceRoot:p})}catch(e){notify(String(e),'error')}}
  const addOperator=()=>{const phone=operator.replace(/\D/g,'');if(!phone)return notify('Informe o telefone com DDI','error');if(cfg.operators.includes(phone))return notify('Este operador já está cadastrado','error');save({...cfg,operators:[...cfg.operators,phone]});setOperator('')}
  const removeOperator=phone=>save({...cfg,operators:cfg.operators.filter(x=>x!==phone)})
  return <div className="stack"><div className="page-intro"><div><span className="section-kicker">GOVERNANÇA</span><h2>Central de recursos e permissões</h2><p>Controle o que está ativo, quais perfis podem usar cada função e quais arquivos ficam dentro do escopo autorizado.</p></div></div>
    <div className="segmented"><button className={tab==='whatsapp'?'active':''} onClick={()=>setTab('whatsapp')}>Contas do WhatsApp</button><button className={tab==='ai'?'active':''} onClick={()=>setTab('ai')}>Inteligência Artificial</button><button className={tab==='panel'?'active':''} onClick={()=>setTab('panel')}>Painel web</button><button className={tab==='modules'?'active':''} onClick={()=>setTab('modules')}>Recursos</button><button className={tab==='operators'?'active':''} onClick={()=>setTab('operators')}>Operadores do WhatsApp</button><button className={tab==='roles'?'active':''} onClick={()=>setTab('roles')}>Perfis e privilégios</button><button className={tab==='files'?'active':''} onClick={()=>setTab('files')}>Arquivos</button></div>
    {tab==='whatsapp'&&<AccountsPanel notify={notify} accounts={accounts} setAccounts={setAccounts} qr={qr}/>}
    {tab==='ai'&&<AISettings notify={notify}/>}
    {tab==='panel'&&<ControlPanelSettings notify={notify}/>}
    {tab==='modules'&&<div className="module-groups">{['Tino','Plataforma','Assistente Paraíso'].map(cat=><section key={cat}><div className="section-title"><div><h3>{cat}</h3><span>{cat==='Assistente Paraíso'?'Operação integrada ao Tino':'Disponíveis nesta versão'}</span></div></div><div className="module-grid">{cfg.modules.filter(m=>m.category===cat).map(m=><article className={`module-card ${!m.available?'planned':''}`} key={m.id}><div className="module-top"><div className="panel-icon small"><Workflow/></div><span className={`tag ${m.available?'ready':'planned'}`}>{m.available?'Disponível':'Planejado'}</span></div><h4>{m.name}</h4><p>{m.description}</p><button className={`switch ${m.enabled?'on':''}`} disabled={!m.available} onClick={()=>toggle(m.id)} aria-label={`Ativar ${m.name}`}><span/></button></article>)}</div></section>)}</div>}
    {tab==='roles'&&<div className="role-grid">{cfg.roles.map(role=><section className="panel" key={role.id}><div className="role-title"><span className="avatar"><ShieldCheck/></span><div><h3>{role.name}</h3><p>{role.modules.length} recursos permitidos</p></div></div><div className="permission-list">{cfg.modules.filter(m=>m.available).map(m=><label key={m.id}><input type="checkbox" checked={role.modules.includes(m.id)} onChange={e=>{const roles=cfg.roles.map(r=>r.id!==role.id?r:{...r,modules:e.target.checked?[...r.modules,m.id]:r.modules.filter(x=>x!==m.id)});save({...cfg,roles})}}/><span>{m.name}</span></label>)}</div></section>)}</div>}
    {tab==='operators'&&<section className="panel file-access"><div className="panel-icon teal"><Users/></div><h3>Operadores autorizados</h3><p>Somente estes números, além da conversa da própria conta, podem executar comandos internos de quartos, caixa, relatórios, comprovantes, vales e backup.</p><div className="button-row"><input value={operator} onChange={e=>setOperator(e.target.value)} onKeyDown={e=>e.key==='Enter'&&addOperator()} placeholder="Ex.: 5573999999999"/><button className="primary" onClick={addOperator}><Plus/>Adicionar</button></div><div className="permission-list">{cfg.operators.length?cfg.operators.map(phone=><div className="role-title" key={phone}><span className="avatar"><ShieldCheck/></span><div><h3>+{phone}</h3><p>Operador de comandos internos</p></div><button className="danger" onClick={()=>removeOperator(phone)}><Trash2/></button></div>):<Empty icon={Users} title="Nenhum operador cadastrado" text="Cadastre ao menos um telefone com DDI para administrar pelo WhatsApp."/>}</div></section>}
    {tab==='files'&&<section className="panel file-access"><div className="panel-icon teal"><FolderOpen/></div><h3>Pasta autorizada</h3><p>O módulo de arquivos será limitado a esta raiz. Caminhos fora dela não entram no escopo do assistente.</p><div className="path-box"><FolderOpen/><span>{cfg.workspaceRoot||'Nenhuma pasta autorizada'}</span></div><button className="primary" onClick={workspace}>Escolher pasta</button><div className="info-strip"><ShieldCheck/><span>Esta seleção não concede acesso automático: cada operação futura ainda deverá validar o perfil e registrar auditoria.</span></div></section>}
  </div>
}

function AccountsPanel({ notify, accounts, setAccounts, qr }) {
  const [busy, setBusy] = useState('')
  const [homeAccount, setHomeAccountState] = useState('')
  useEffect(()=>{GetHomeAccount().then(setHomeAccountState).catch(()=>{})},[])
  const refresh = () => GetAccounts().then(setAccounts).catch(e => notify(String(e), 'error'))
  useEffect(() => { refresh() }, [])
  const act = async (name, action, success) => {
    setBusy(name)
    try { await action(); if (success) notify(success) }
    catch (e) { notify(String(e), 'error') }
    finally { setBusy(''); refresh() }
  }
  const permissionLabels = { atendimento: 'Atendimento', orcamento: 'Orçamento', criar_pre_reserva: 'Criar pré-reserva', aprovar: 'Aprovar', comandos: 'Comandos', financeiro: 'Financeiro', alertas_internos: 'Alertas internos', envio_proativo: 'Envio proativo', responder_desconhecido: 'Responder desconhecido' }
  return <div className="stack">
    <section className="panel"><div className="section-title"><div><h3>Dois números, um banco</h3><span>Comercial atende o hóspede; Operação cuida do interno. Os dois leem e escrevem no mesmo banco do hotel. Cada conta só processa o que a permissão dela permite, e mudar um toggle vale na hora, sem reiniciar. Aprovação continua no Comercial; a Operação recebe só a cópia informativa.</span></div></div>
      <div className="button-row"><span>Conversas na home do app:</span>
        {[['','Automático'],['comercial','Comercial'],['operacao','Operação']].map(([id,label])=><button key={id||'auto'} className={homeAccount===id?'primary':'secondary'} disabled={busy==='home'} onClick={async()=>{setBusy('home');try{await SetHomeAccount(id);setHomeAccountState(id);notify('Conta da home atualizada')}catch(e){notify(String(e),'error')}finally{setBusy('')}}}>{label}</button>)}
      </div>
      <p>É a conta cujas conversas aparecem ao abrir a tela de Conversas. Automático usa a Comercial quando pareada, senão a Operação. Dá pra trocar na hora pelo seletor da própria tela.</p>
    </section>
    <div className="module-grid">{accounts.map(account => <article className="module-card" key={account.id}>
      <div className="module-top"><div className="panel-icon small"><MessageCircle/></div><span className={`tag ${account.authenticated ? 'ready' : 'planned'}`}>{account.text}</span></div>
      <h4>{account.label}{account.phone ? ` · +${account.phone}` : ''}</h4>
      <p>{account.id === 'comercial' ? 'Número divulgado aos hóspedes: atendimento, orçamento e aprovação.' : 'Número interno: comandos, financeiro e alertas. Desconhecido recebe silêncio.'}</p>
      <div className="permission-list">{Object.entries(permissionLabels).map(([id, label]) => <label key={id}><input type="checkbox" checked={!!account.permissions?.[id]} onChange={e=>act('perm-'+account.id+'-'+id,()=>SetAccountPermission(account.id,id,e.target.checked),'Permissão atualizada: vale na hora')}/><span>{label}</span></label>)}</div>
      {qr?.accountId === account.id && qr.qr && !account.authenticated && <div className="qr-stage ready"><img src={qr.qr} alt={`QR Code da conta ${account.label}`}/></div>}
      <div className="button-row">
        <button className={`switch ${account.enabled ? 'on' : ''}`} aria-label={`Ligar conta ${account.label}`} onClick={() => act('toggle-' + account.id, () => SetAccountEnabled(account.id, !account.enabled))}><span/></button>
        <button className="primary" disabled={!account.enabled || !!busy} onClick={() => act('connect-' + account.id, () => ConnectAccount(account.id), `Conta ${account.label} autenticada`)}>{busy === 'connect-' + account.id ? <LoaderCircle className="spin"/> : <Sparkles/>}{account.sessionSaved ? 'Conectar' : 'Parear com QR'}</button>
        <button className="secondary" disabled={!!busy} onClick={() => { if (window.confirm(`Remover a sessão local da conta ${account.label}? O histórico será preservado.`)) act('reset-' + account.id, () => ResetAccountSession(account.id), 'Sessão removida') }}><RefreshCw/>Novo QR</button>
      </div>
    </article>)}</div>
    <AuditList notify={notify}/>
  </div>
}

function AuditList({ notify }) {
  const [items,setItems]=useState([])
  useEffect(()=>{GetAccountAudit().then(setItems).catch(()=>{})},[])
  if(!items.length) return null
  return <section className="panel"><div className="section-title"><div><h3>Auditoria de permissões</h3><span>Últimas mudanças de conta e permissão</span></div></div><div className="permission-list">{items.slice(0,20).map((x,i)=><div className="role-title" key={i}><span className="avatar"><ShieldCheck/></span><div><h3>{x.accountId} · {x.change}</h3><p>{x.at} · por {x.actor}</p></div></div>)}</div></section>
}

function ControlPanelSettings({notify}) {
  const [cfg,setCfg]=useState(null),[username,setUsername]=useState(''),[password,setPassword]=useState(''),[busy,setBusy]=useState(false)
  const load=()=>GetControlPanel().then(setCfg).catch(e=>notify(String(e),'error'))
  useEffect(()=>{load();const timer=setInterval(load,5000);return()=>clearInterval(timer)},[])
  if(!cfg)return <div className="loading"><LoaderCircle className="spin"/></div>
  const login=async()=>{setBusy(true);try{await LoginControlPanel(username,password);setPassword('');await load();notify('Tino conectado ao painel web')}catch(e){notify(String(e),'error')}finally{setBusy(false)}}
  const disconnect=async()=>{setBusy(true);try{await DisconnectControlPanel();await load();notify('Painel web desconectado')}catch(e){notify(String(e),'error')}finally{setBusy(false)}}
  const open=async()=>{try{await OpenControlPanel()}catch(e){notify(String(e),'error')}}
  return <section className="panel stack"><div className="section-title"><div><span className="section-kicker">CONTA TINO</span><h3>Painel comercial web</h3><span>Entre uma vez; endereços, instalação e sessão da ponte são configurados automaticamente.</span></div><span className={`tag ${cfg.Enabled?'ready':'planned'}`}>{cfg.Status||'Desativado'}</span></div>{cfg.Enabled?<><div className="info-strip"><ShieldCheck/><span>Conectado como <b>{cfg.Username||'proprietária'}</b>. O Tino sincroniza por HTTPS e mantém a sessão protegida pelo Windows.</span></div><div className="button-row"><button className="secondary" disabled={busy} onClick={disconnect}>Desconectar</button><button className="primary" disabled={busy} onClick={open}>Abrir painel</button></div></>:<><label className="field"><span>Usuário</span><input autoComplete="username" value={username} onChange={e=>setUsername(e.target.value)} placeholder="Seu usuário"/></label><label className="field"><span>Senha</span><input type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} placeholder="Sua senha" onKeyDown={e=>e.key==='Enter'&&login()}/></label><div className="info-strip"><ShieldCheck/><span>Nenhum token ou endereço precisa ser configurado. A senha não é salva no computador.</span></div><button className="primary" disabled={busy||!username||!password} onClick={login}>{busy?<LoaderCircle className="spin"/>:<ShieldCheck/>}Entrar e ativar</button></>}</section>
}

function ActivityPage({ items }) { return <div className="stack"><div className="page-intro"><div><span className="section-kicker">OBSERVABILIDADE</span><h2>Atividade do Tino</h2><p>Conexões, sincronizações, exportações e automações em uma linha do tempo legível.</p></div></div><section className="panel timeline">{items.length?items.map((x,i)=><div className={`timeline-item ${x.level}`} key={i}><span className="timeline-dot"/><div><b>{x.title}</b><p>{x.message}</p><time>{new Date(x.at).toLocaleString('pt-BR')}</time></div></div>):<Empty icon={Activity} title="Nenhuma atividade nesta sessão" text="Os eventos operacionais aparecerão aqui."/>}</section></div> }

function Empty({ icon:Icon,title,text }) { return <div className="empty"><Icon/><b>{title}</b><span>{text}</span></div> }

function AISettings({notify}) {
 const [status,setStatus]=useState(null),[endpoint,setEndpoint]=useState(''),[token,setToken]=useState(''),[groqKey,setGroqKey]=useState(''),[groqModel,setGroqModel]=useState('openai/gpt-oss-20b'),[groqEnabled,setGroqEnabled]=useState(false),[busy,setBusy]=useState(false),[message,setMessage]=useState('para 01'),[reply,setReply]=useState('');
 useEffect(()=>{let mounted=true;GetAIStatus().then(s=>{if(mounted){setStatus(s);setEndpoint(s.endpoint);setGroqModel(s.groqModel||'openai/gpt-oss-20b');setGroqEnabled(!!s.groqEnabled)}}).catch(e=>notify(String(e),'error'));const timer=setInterval(()=>GetAIStatus().then(s=>{if(mounted)setStatus(s)}).catch(()=>{}),5000);return()=>{mounted=false;clearInterval(timer)}},[]);
 const save=async()=>{setBusy(true);try{await ConfigureAI(endpoint,token);setToken('');setStatus(await GetAIStatus());notify('Conexão testada e IA ativada')}catch(e){notify(String(e),'error')}finally{setBusy(false)}};
 const saveGroq=async enabled=>{setBusy(true);try{await ConfigureGroq(enabled,groqModel,groqKey);setGroqKey('');setGroqEnabled(enabled);setStatus(await GetAIStatus());notify(enabled?'Groq testado e ativado':'Groq desativado')}catch(e){notify(String(e),'error')}finally{setBusy(false)}};
 const test=async()=>{setBusy(true);setReply('');try{setReply(await PreviewCommercialAI(message));setStatus(await GetAIStatus())}catch(e){notify(String(e),'error')}finally{setBusy(false)}};
 return <section className="panel stack">
  <h3>IA no atendimento</h3>
  <p>{status?.ready?'Conexão preparada - IA no atendimento':'Conecte ao menos um provedor de IA'}</p>
  <p>Cloudflare e Groq trabalham com fallback seguro. Preços, disponibilidade, termos, pagamento e aprovação continuam validados localmente.</p>
  <h4>Cloudflare AI</h4>
  <label className="field"><span>Endereço do serviço</span><input value={endpoint} onChange={e=>setEndpoint(e.target.value)} placeholder="https://seu-worker.workers.dev/reply"/></label>
  <label className="field"><span>Chave Cloudflare protegida pelo Windows</span><input type="password" autoComplete="off" value={token} onChange={e=>setToken(e.target.value)} placeholder={status?.endpoint?'Chave salva - deixe vazio para manter':'Chave de acesso do serviço'}/></label>
  <button className="primary" disabled={busy} onClick={save}>{busy?<LoaderCircle className="spin"/>:<ShieldCheck/>}Testar e ativar Cloudflare</button>
  <h4>Groq</h4>
  <label className="field"><span>Modelo Groq</span><input value={groqModel} onChange={e=>setGroqModel(e.target.value)} placeholder="openai/gpt-oss-20b"/></label>
  <label className="field"><span>Chave API Groq protegida pelo Windows</span><input type="password" autoComplete="off" value={groqKey} onChange={e=>setGroqKey(e.target.value)} placeholder={status?.groqKeySet?'Chave Groq salva - deixe vazio para manter':'gsk_...'}/></label>
  <div className="button-row">{groqEnabled&&<button className="secondary" disabled={busy} onClick={()=>saveGroq(false)}>Desativar Groq</button>}<button className="primary" disabled={busy} onClick={()=>saveGroq(true)}><KeyRound/>Testar e ativar Groq</button></div>
  <label className="field"><p>Interações Cloudflare nesta sessão: {status?.commercialCalls||0}</p><span>Teste a quantidade de quartos com uma frase</span><textarea value={message} onChange={e=>setMessage(e.target.value)}/></label>
  <button className="secondary" disabled={busy||!status?.ready} onClick={test}>Testar atendimento natural</button>
  {reply&&<div className="test-result"><Bot/><p>{reply}</p></div>}
 </section>
}
