import React,{useState,useEffect} from 'react'
import {BookOpen,ShieldCheck,RefreshCw,Plus,Search} from 'lucide-react'
import {LearningData,SaveLearning,ReviewLesson,AnalyzeHistory} from '../wailsjs/go/main/App'
import './learning.css'

const labels={pending:'Para revisar',approved:'Aprovadas',removed:'Excluída'}
const blank={ID:0,Question:'',Answer:'',Topic:'Manual',Status:'pending',Changed:0}

export default function Learning({notify}){
 const [data,setData]=useState(null),[busy,setBusy]=useState(false),[error,setError]=useState('')
 const [tab,setTab]=useState('pending'),[draft,setDraft]=useState(null),[filter,setFilter]=useState('')
 async function run(fn){
  setBusy(true);setError('')
  try{
   const note=await fn()
   const fresh=await LearningData()
   setData(fresh);setDraft(null)
   if(note)notify(note)
  }catch(e){setError(String(e))}
  finally{setBusy(false)}
 }
 const load=()=>run(async()=>{})
 useEffect(()=>{load()},[])
 const items=data?.Items||[]
 function review(action){
  if(action==='approved'&&!window.confirm('Conferiu a resposta e removeu nomes e informações pessoais? Ao aprovar, este texto poderá ser enviado aos hóspedes.'))return
  if(action==='removed'&&!window.confirm('Excluir esta pergunta e resposta da central? O histórico original do WhatsApp continua intacto.'))return
  run(async()=>{await ReviewLesson(data.Account,draft,action);setTab(action==='approved'?'approved':'pending');return 'Base atualizada'})
 }
 return <div className="learn">
  <div className="learn-head"><div><h2>Central de Aprendizado</h2><p>Conta Comercial · {data?.Config?.Observe?'Observação ativa':'Observação pausada'} · {data?.Config?.Use?'Respostas em uso':'Uso automático desligado'}</p></div>
   <button className="secondary" disabled={busy} onClick={load}><RefreshCw size={15}/> Atualizar</button>
   <button className="primary" disabled={!data||busy} onClick={()=>{setDraft({...blank});setTab('pending')}}><Plus size={16}/> Nova resposta</button></div>
  {error&&<p className="learn-error" role="alert">{error}</p>}
  {busy&&<p role="status">Processando dados locais…</p>}
  {data&&<>
  <div className="learn-tabs">{[['pending','Para revisar'],['approved','Aprovadas'],['sources','Conversas e histórico'],['audit','Registro']].map(([id,name])=><button key={id} disabled={busy} className={tab===id?'current':''} onClick={()=>{setTab(id);setDraft(null);setFilter('')}}>{name} {labels[id]?items.filter(x=>x.Status===id).length:''}</button>)}</div>
  {tab==='sources'?<Sources data={data} run={run} busy={busy} finish={()=>setTab('pending')}/>:tab==='audit'?<section className="panel"><h3>Últimas 100 decisões</h3><p>Identificação pela conta do Windows.</p>{(data.Actions||[]).map((x,i)=><div className="learn-log" key={i}>#{x.ID} · {labels[x.Action]} · {x.Actor} · {new Date(x.At*1000).toLocaleString('pt-BR')}</div>)}{!data.Actions?.length&&<p>Nenhuma decisão registrada.</p>}</section>:
  <div className="learn-grid"><section className="panel">
  <label className="learn-filter"><Search size={16}/><input placeholder="Buscar por assunto ou pergunta" value={filter} onChange={e=>setFilter(e.target.value)}/></label>
  {!items.some(x=>x.Status===tab)&&<><h3>Nenhuma resposta nesta lista</h3><p>Selecione conversas autorizadas para analisar o histórico ou cadastre uma resposta manualmente.</p><button className="secondary" onClick={()=>{setTab('sources');setDraft(null)}}>Configurar conversas</button></>}
  {items.filter(x=>x.Status===tab&&(x.Topic+x.Question).toLowerCase().includes(filter.toLowerCase())).map(x=><button className={'learn-row '+(draft?.ID===x.ID?'chosen':'')} key={x.ID} onClick={()=>setDraft({...x})}><small>{x.Topic} · #{x.ID}</small><b>{x.Question}</b></button>)}
  </section>
  <section className="panel"><BookOpen color="#0f766e" size={23}/>
  {draft?<><h3>{draft.ID?'Revisar resposta':'Nova resposta'}</h3><p>Retire nomes e detalhes individuais. Use informações gerais, sem números, preços, condições comerciais ou links.</p>
  <label>Pergunta<textarea rows="3" maxLength={420} value={draft.Question} onChange={e=>setDraft({...draft,Question:e.target.value})}/></label>
  <label>Resposta ao hóspede<textarea rows="5" maxLength={420} value={draft.Answer} onChange={e=>setDraft({...draft,Answer:e.target.value})}/></label>
  {draft.Reviewer&&<p>Última revisão por {draft.Reviewer}</p>}
  <div className="learn-buttons"><button disabled={busy} className="primary" onClick={()=>review('approved')}>Salvar e aprovar</button><button disabled={busy} className="secondary" onClick={()=>review('pending')}>{draft.Status==='approved'?'Retirar de uso':'Salvar rascunho'}</button>{!!draft.ID&&<button className="secondary" disabled={busy} onClick={()=>review('removed')}>Excluir</button>}</div></>:<><h3>Selecione uma pergunta</h3><p>Só respostas aprovadas podem ser usadas. Em Conversas e histórico, ative o uso quando a base estiver pronta.</p></>}
  </section></div>}
  </>}
 </div>
}
export function Sources({data,run,busy,finish}){
 const cfg=data.Config
 const [observe,setObserve]=useState(cfg.Observe),[use,setUse]=useState(cfg.Use),[ids,setIds]=useState(cfg.Chats||[])
 const [days,setDays]=useState(30),[search,setSearch]=useState('')
 const dirty=observe!==cfg.Observe||use!==cfg.Use||JSON.stringify([...ids].sort())!==JSON.stringify([...(cfg.Chats||[])].sort())
 function save(){
 if((ids.length||use)&&!window.confirm('Confirma que pode usar as conversas selecionadas para aprendizado e que revisou as opções de uso?'))return
 run(async()=>{await SaveLearning(data.Account,observe,use,ids);return 'Preferências salvas'})
 }
 function analyze(){
 if(!window.confirm('Analisar os últimos '+days+' dias das '+ids.length+' conversas autorizadas? Serão criadas sugestões locais para revisão.'))return
 run(async()=>{const n=await AnalyzeHistory(data.Account,days);finish();return n+' novas sugestões para revisar'})
 }
 return <div className="learn-grid"><section className="panel">
 <h3>Conversas autorizadas · {ids.length}</h3><p>Selecione apenas atendimentos comerciais com autorização. Grupos e operadores identificados ficam de fora.</p>
 <input placeholder="Buscar contato" value={search} onChange={e=>setSearch(e.target.value)}/>
 <div className="learn-scroll">{(data.Contacts||[]).filter(c=>(c.Name+c.JID).toLowerCase().includes(search.toLowerCase())).map(c=><label key={c.JID}><input type="checkbox" checked={ids.includes(c.JID)} onChange={e=>setIds(e.target.checked?[...ids,c.JID]:ids.filter(x=>x!==c.JID))}/>{c.Name||'Contato'} · {c.JID.split('@')[0]}</label>)}</div>
 {!data.Contacts?.length&&<p>Nenhum atendimento elegível sincronizado.</p>}
 <button className="secondary" onClick={()=>setIds([])}>Limpar seleção</button>
 </section><section className="panel"><ShieldCheck color="#0f766e"/><h3>Aprendizado supervisionado</h3>
 <label><input type="checkbox" checked={observe} onChange={e=>setObserve(e.target.checked)}/> Observar novas respostas da recepção</label>
 <label><input type="checkbox" checked={use} onChange={e=>setUse(e.target.checked)}/> Usar respostas aprovadas no atendimento automático</label>
 <p>O histórico fica no computador. Para perguntas parecidas, a IA recebe termos filtrados e escolhe uma resposta. O texto aprovado é enviado sem alterações.</p>
 <button className="primary" disabled={busy||!dirty||(observe&&!ids.length)} onClick={save}>Salvar preferências</button>
 <hr/><h3>Análise retroativa</h3><p>Usa apenas mensagens de texto sincronizadas. Sugestões pendentes expiram em 90 dias. Remover uma conversa da seleção não apaga respostas já salvas.</p>
 <div className="learn-buttons"><select value={days} onChange={e=>setDays(Number(e.target.value))}>{[7,30,60,90].map(n=><option key={n} value={n}>{n} dias</option>)}</select><button disabled={dirty||!ids.length||busy} className="primary" onClick={analyze}>Analisar histórico</button></div>
 {dirty&&<p>Salve as preferências antes de analisar.</p>}
 </section></div>
}
