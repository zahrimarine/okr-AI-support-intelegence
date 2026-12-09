import {renderDowntimeLog} from './downtime.js';
import {renderTrip} from './trip.js';
import {renderVoyage} from './voyage.js';
const $ = id => document.getElementById(id);
const state = {legs: [], providers: {}, provider: 'local', controller: null};
const fmt = (value, digits=1) => value == null ? '—' : value.toLocaleString('id-ID', {maximumFractionDigits:digits});
const time = (v, date=false) => new Intl.DateTimeFormat('id-ID',{timeZone:'Asia/Jakarta', ...(date ? {day:'numeric',month:'short',year:'numeric'} : {}),hour:'2-digit',minute:'2-digit'}).format(new Date(v));
let inspected=null, revision=0;
const selectedLeg=() => state.legs.find(x=>x.leg_id===$('leg').value);
const current=()=>inspected || selectedLeg();
function el(tag,text,cls) {const n=document.createElement(tag);if(text!=null)n.textContent=text;if(cls)n.className=cls;return n;}
function pair(label,value) {const n=el('div',null,'pair');n.append(el('span',label),el('strong',value));return n;}
const groups = {konsumsi:'Konsumsi aktual',histori_kapal:'Riwayat kapal',kapal_sejalur:'Kapal sejalur',aktivitas:'Aktivitas',cadangan:'Cadangan BBM',transaksi:'Transaksi BBM',kualitas_data:'Kualitas data'};
const labels = {wajar:'Wajar',perlu_ditinjau:'Perlu ditinjau',data_kurang:'Data kurang'};
async function api(path, opts={}) {
  const res=await fetch(path,opts);const data=await res.json();
  if(!res.ok)throw Error(data.error || 'Backend belum merespons.');return data;
}
let simulationRequest=null;
function resetSimulationAnswer() {
  simulationRequest?.abort();
  simulationRequest=null;
  $('simAnswer').replaceChildren();
  const p=state.providers[state.provider];
  $('simAnalyze').disabled=!p?.configured;
  $('simProvider').textContent=state.provider==='online'
    ? 'Online · Bukti leg dan ETA simulasi dikirim ke '+p.model+' saat Anda menilai ulang.'
    : 'Lokal · '+($('localModel').value || p?.model || 'Ollama');
  if(p?.hint)$('simProvider').textContent+=' '+p.hint;
}
function resetAI() {
  resetSimulationAnswer();
  state.controller?.abort();state.controller=null;
  $('answer').replaceChildren();$('connection').textContent='';
  const p=state.providers[state.provider];if(!p)return;
  $('modelChoice').hidden=state.provider!=='local';
  $('providerModel').textContent=state.provider==='online'?'Model · '+p.model:'';
  $('privacy').textContent=state.provider==='local'?'Bukti perjalanan dianalisis oleh Ollama di laptop ini.':'Saat analisis dijalankan, ringkasan bukti perjalanan dikirim ke provider online.';
  $('connection').textContent=p.hint || '';
  $('check').disabled=!p.configured;$('analyze').disabled=!p.configured;
}
async function modelRequest(analysis) {
  resetAI();const controller=new AbortController();state.controller=controller;
  const dest=analysis?$('answer'):$('connection');
  dest.textContent=analysis?'Model sedang menilai bukti perjalanan…':'Menunggu respons model…';
  $('check').disabled=true;$('analyze').disabled=true;
  try{
    const data=await api(analysis?'/api/analysis':'/api/connection',{method:'POST',headers:{'Content-Type':'application/json'},signal:controller.signal,body:JSON.stringify({provider:state.provider,leg:current().leg_id,log_item_id:current().daily_log_item_id,model:state.provider==='local'?$('localModel').value:''})});
    if(controller!==state.controller)return;
    if(!analysis){dest.textContent=data.message+' '+data.model;return;}
    const a=data.analysis, leg=current(), history=leg.history_comparison;
    const evidence={
      konsumsi:fmt(leg.consumption_l)+' L aktual, '+fmt(leg.expected_l)+' L ekspektasi',
      histori_kapal:coverage(history.own_vessel)+' · median '+fmt(history.own_vessel.median_ratio,2)+'×',
      kapal_sejalur:coverage(history.same_route_peers)+' · median '+fmt(history.same_route_peers.median_ratio,2)+'×',
      aktivitas:leg.load_state+' · downtime '+fmt(leg.downtime_h)+' jam',
      cadangan:fmt(leg.hours_to_reserve)+' jam ke cadangan · '+fmt(leg.eta_to_refuel_h)+' jam ke titik isi',
      transaksi:leg.po_count+' PO · '+leg.transfer_in_count+' transfer in · PO menunggu '+fmt(leg.po_pending_l)+' L · transfer masuk interval ini '+fmt(leg.transfer_in_l)+' L',
      kualitas_data:leg.data_issues.length+' catatan kualitas data'
    };
    const references=el('ul');for(const s of a.sinyal)references.append(el('li',groups[s]+' · '+evidence[s]));
    dest.replaceChildren(el('span',labels[a.status],'pill '+(a.status==='wajar'?'':'warn')),el('h3','Dasar prioritas pilihan model'),el('p',a.alasan),el('h3','Sinyal yang dirujuk'),references,el('h3','Saran untuk operator'),el('p',a.tindakan),el('p',data.leg+' · '+data.model,'small'));
  }catch(e){if(controller===state.controller)dest.textContent=e.message;}
  finally{if(controller===state.controller){state.controller=null;$('check').disabled=false;$('analyze').disabled=false;}}
}
function benchmarkBars(c) {
  const h=c.history_comparison;
  const rows=[['Interval ini',h.current_actual_to_expected,'Log '+c.log_id],['Median kapal sendiri',h.own_vessel.median_ratio,coverage(h.own_vessel)],['Median kapal sejalur',h.same_route_peers.median_ratio,coverage(h.same_route_peers)]];
  const maximum=Math.max(1,...rows.map(x=>x[1]||0));
  $('bars').replaceChildren(...rows.map(([label,value,detail],i)=>{
    const n=el('div',null,'barrow'),title=el('div',null,'barlabel'),rail=el('div',null,'rail'),fill=el('div',null,'fill '+(i===0?'actual':''));
    title.append(el('strong',label),el('span',value==null?'Data kurang':fmt(value,2)+'×'));fill.style.width=(100*(value||0)/maximum)+'%';rail.append(fill);n.append(title,rail,el('span',detail,'small'));return n;
  }));
  const sig=h.investigation_signal;
  const lowTarget=c.expected_l>0 && c.consumption_l!=null && c.consumption_l>=0 && c.consumption_l/c.expected_l<0.85;
  const highTarget=c.expected_l>0 && c.consumption_l/c.expected_l>1.15;
  const names={check_vessel_records_and_operation:'Telusuri kapal',check_shared_route_conditions:'Telusuri rute',review_mixed_evidence:'Bukti beragam',no_elevated_historical_signal:'Dalam ambang atas',insufficient_comparison:'Histori terbatas',check_current_data:'Periksa input'};
  $('signal').textContent=lowTarget?'Di bawah target':sig==='insufficient_comparison' && highTarget?'Di atas target · histori terbatas':names[sig]||'Data kurang';$('signal').className='pill '+(lowTarget?'warn':sig==='no_elevated_historical_signal'?'':sig==='insufficient_comparison'&&!highTarget?'neutral':'warn');
  $('history').replaceChildren();
  for(const [name,b] of [['Kapal sendiri',h.own_vessel],['Kapal sejalur',h.same_route_peers]]){
    $('history').append(el('h3',name+' · '+b.lookback_days+' hari'),el('p',coverage(b),'small'));
    if(b.median_ratio!=null)$('history').append(pair('P25 – P75',fmt(b.p25_ratio,2)+' – '+fmt(b.p75_ratio,2)+'×'),pair('Ambang atas',fmt(b.high_threshold_ratio,2)+'×'));
    const list=el('ul');for(const r of b.examples)list.append(el('li',r.log_id+' · '+time(r.as_of,true)+' WIB · '+fmt(r.consumption_lph)+' L/jam'));$('history').append(list);
  }
}
function coverage(b){return b.interval_count+' interval · '+b.leg_count+' leg · '+b.vessel_count+' kapal';}
function marginLabel(hours,eta){
  if(eta==null)return 'Margin belum tersedia';
  const margin=hours-eta;
  if(margin===0)return 'Tiba tepat saat mencapai cadangan';
  return fmt(Math.abs(margin),2)+' jam '+(margin>0?'sebelum':'setelah')+' mencapai cadangan';
}
function updateScenario(){
  resetSimulationAnswer();
  const leg=current(), eta=$('simEta').valueAsNumber;
  $('simValue').textContent=fmt(eta,2)+' jam';
  $('scenarioEta').textContent='ETA '+fmt(eta,2)+' jam';
  $('scenarioMargin').textContent=marginLabel(leg.hours_to_reserve,eta);
}
function renderSimulation(leg){
  const hours=leg.hours_to_reserve;
  $('simControls').hidden=hours==null;
  if(hours==null){$('simBasis').textContent='Lengkapi ROB dan laju konsumsi agar waktu ke cadangan dapat dihitung.';return;}
  $('simBasis').textContent='Dengan laju '+fmt(leg.consumption_lph)+' L/jam, BBM mencapai cadangan dalam '+fmt(hours,2)+' jam. PO menunggu '+fmt(leg.po_pending_l)+' L belum masuk ke saldo.';
  const eta=leg.eta_to_refuel_h;
  $('simEta').max=Math.ceil(Math.max(12,hours+4,(eta??0)+4));
  $('simEta').value=eta??hours;
  $('actualEta').textContent=eta==null?'ETA belum tercatat':'ETA '+fmt(eta,2)+' jam';
  $('actualMargin').textContent=marginLabel(hours,eta);
  updateScenario();
}
async function simulate(){
  resetSimulationAnswer();
  const controller=new AbortController();simulationRequest=controller;
  const dest=$('simAnswer'), leg=current();
  $('simAnalyze').disabled=true;dest.textContent='Model sedang menilai skenario…';
  try {
    const data=await api('/api/simulation',{method:'POST',headers:{'Content-Type':'application/json'},signal:controller.signal,
      body:JSON.stringify({provider:state.provider,model:state.provider==='local'?$('localModel').value:'',leg:leg.leg_id,log_item_id:leg.daily_log_item_id,eta_hours:$('simEta').valueAsNumber})});
    if(controller!==simulationRequest)return;
    const a=data.analysis;
    dest.replaceChildren(el('h3','Prioritas untuk ETA '+fmt(data.eta_hours)+' jam'),el('span',labels[a.status],'pill '+(a.status==='wajar'?'':'warn')),el('p',a.tindakan),el('p',a.alasan),el('span',data.model+' · '+data.leg,'small'));
  }catch(e){if(controller===simulationRequest)dest.textContent=e.message;}
  finally{if(controller===simulationRequest){simulationRequest=null;$('simAnalyze').disabled=false;}}
}
function renderOperations(c){
  const h=c.operational_history, box=$('operations');
  box.replaceChildren(el('p',fmt(c.observed_h)+' jam sejak log pertama · '+h.comparable_legs.length+' leg pembanding'));
  for(const [name,n,b] of [['Purchase order',c.po_count,h.po],['Transfer in',c.transfer_in_count,h.transfer]]){
    box.append(pair(name,n+' kejadian'));
    if(b)box.append(el('p','Median '+fmt(b.median)+' · ambang atas '+fmt(b.upper)+(b.high?' · frekuensi tinggi':''),b.high?'callout':'small'));
    else box.append(el('p','Histori sebanding belum cukup untuk menetapkan ambang.','small'));
  }
  if(h.recent.length){
    const details=el('details'), list=el('ul');
    details.append(el('summary','Riwayat interval dari '+h.recent.length+' leg terakhir'));
    for(const x of h.recent)list.append(el('li',x.log+' · '+fmt(x.ratio,2)+'× ekspektasi'));
    details.append(list);box.append(details);
  }
  if(h.repeated)box.append(el('p','Konsumsi di atas 115% ekspektasi juga ditemukan pada perjalanan sebelumnya.','callout'));
  const f=c.forecast, deadlines=$('deadlines');deadlines.replaceChildren();
  for(const [name,v] of [['Perkiraan mencapai cadangan',f.reserve_at],['Batas persiapan PO di port',f.po_by],['Batas mulai koordinasi transfer',f.transfer_by]]){
    if(v)deadlines.append(pair(name,time(v,true)+' WIB'));
  }
  if(f.po_by || f.transfer_by){
    const isPO=Boolean(f.po_by), limit=isPO?f.po_by:f.transfer_by;
    deadlines.append(el('p','Asumsi waktu persiapan '+fmt(isPO?c.po_lead_h:c.transfer_lead_h)+' jam.'+(Date.parse(limit)<=Date.parse(c.as_of)?' Batas waktu sudah tercapai pada saat log dicatat.':''),'small'));
  }
}
function render(){
  resetAI();const c=current();if(!c)return;
  $('routeid').textContent='Trip '+c.shipment_leg_id+' / '+c.leg_id+' / '+c.vessel;$('load').textContent=c.load_state==='Unknown'?'Muatan belum tercatat':c.load_state;$('route').textContent=c.from_port+' → '+c.to_port;$('routeMeta').textContent=fmt(c.distance_nm)+' mil laut · '+'Port #'+c.from_port_id+' → #'+c.to_port_id+' · Kapal #'+c.vessel_db_id;
  $('aiTarget').textContent='Trip #'+c.shipment_leg_id+' · Log #'+c.daily_log_item_id;
  $('stamp').textContent='Log '+time(c.as_of,true)+' WIB';
  const items=[['Konsumsi aktual',c.consumption_l,'L','Ekspektasi '+fmt(c.expected_l)+' L'],['Laju konsumsi',c.consumption_lph,'L/jam','Interval '+fmt(c.elapsed_h)+' jam'],['BBM tersisa',c.rob_l,'L','Cadangan '+fmt(c.reserve_l)+' L'],['Waktu ke cadangan',c.hours_to_reserve,'jam','ETA pengisian '+fmt(c.eta_to_refuel_h)+' jam']];
  $('metrics').replaceChildren(...items.map(([label,v,u,sub])=>{const n=el('div',null,'metric'),val=el('strong',fmt(v)+' ');val.append(el('small',u));n.append(el('span',label),val,el('em',sub));return n;}));
  renderVoyage(c,state.legs);
  benchmarkBars(c);
  renderOperations(c);
  renderDowntimeLog(c);
  renderSimulation(c);
  $('reserve').replaceChildren(pair('Perkiraan waktu menuju cadangan',fmt(c.hours_to_reserve)+' jam'),pair('ETA ke titik pengisian',fmt(c.eta_to_refuel_h)+' jam'));
  if(c.hours_to_reserve!=null && c.eta_to_refuel_h!=null){
    const margin=c.hours_to_reserve-c.eta_to_refuel_h;
    $('reserve').append(el('p',margin<=0?'Perkiraan BBM mencapai cadangan '+(margin===0?'saat tiba di titik pengisian.':fmt(-margin)+' jam sebelum titik pengisian.'):'Saat tiba, tersisa sekitar '+fmt(margin)+' jam sebelum mencapai cadangan.',margin<=0?'callout':'small'));
  }else $('reserve').append(el('p','Periksa ROB, laju konsumsi, dan ETA untuk menghitung selisih waktu.','callout'));
  const points=el('div',null,'trendlist'),series=c.series;
  if(series[0]?.interval_start) points.append(el('span',time(series[0].interval_start)+' · '+fmt(series[0].previous_rob_l)+' L'));
  for(const r of series)points.append(el('span',time(r.as_of)+' · '+fmt(r.rob_l)+' L'));
  $('trend').replaceChildren(el('h3','Riwayat ROB · WIB'),points);
  $('balance').replaceChildren(...[['ROB awal',c.previous_rob_l],['PO diterima',c.po_received_l],['Transfer masuk',c.transfer_in_l],['Transfer keluar',c.transfer_out_l],['ROB akhir',c.rob_l],['PO menunggu',c.po_pending_l]].map(([k,v])=>pair(k,fmt(v)+' L')),pair('Downtime',fmt(c.downtime_h)+' jam'));
  if(c.reported_usage_l!=null)$('balance').append(pair('Sounding Usage',fmt(c.reported_usage_l)+' L'));
  $('balance').append(el('p','Trip '+c.shipment_leg_id+' · Leg item '+c.shipment_leg_item_id+' · Daily log '+c.daily_log_id+' · Log item '+c.daily_log_item_id,'small'));
  if(c.downtime_reasons?.length)$('balance').append(el('p',c.downtime_reasons.join(', '),'small'));
  const issues={missing_reserve:'Cadangan BBM belum tercatat',missing_consumption_target:'Target konsumsi belum tercatat',negative_rob:'Saldo ROB negatif',usage_mismatch:'Sounding Usage dan konsumsi rekonsiliasi berbeda',missing_rob:'ROB belum lengkap',missing_refuel_eta:'ETA pengisian belum tersedia',invalid_interval_or_downtime:'Durasi interval atau downtime perlu diperiksa',inconsistent_fuel_balance:'Saldo BBM perlu diperiksa',no_positive_burn_rate:'Laju konsumsi nol'};
  if(c.data_issues.length)$('balance').append(el('p',c.data_issues.map(s=>issues[s]||s).join('. '),'callout'));
}
function resetInspection(){
  revision++; inspected=null;
  const leg=selectedLeg();
  $('snapshot').replaceChildren(...(leg?.series||[]).map(r=>new Option(time(r.as_of,true)+' · #'+r.daily_log_item_id,r.daily_log_item_id)));
  if(leg)$('snapshot').value=leg.daily_log_item_id;
  $('notice').textContent='';
  render();
}
async function inspect(){
  const token=++revision, leg=selectedLeg(), id=$('snapshot').value;
  resetAI();
  if(Number(id)===leg.daily_log_item_id){inspected=null;$('notice').textContent='';render();return;}
  $('analyze').disabled=true;$('simAnalyze').disabled=true;
  $('notice').textContent='Memuat bukti pada waktu yang dipilih…';
  try{
    const data=await api('/api/interval?'+new URLSearchParams({leg:leg.leg_id,log_item_id:id}));
    if(token!==revision)return;
    inspected=data;$('notice').textContent='';render();
  }catch(e){if(token===revision){resetInspection();$('notice').textContent=e.message;}}
}
function showProof(show) {
  $('proof').hidden=!show;$('results').hidden=show;
  $('resultsTab').setAttribute('aria-pressed',String(!show));
  $('proofTab').setAttribute('aria-pressed',String(show));
}
function openFinding(row, focusAI=false) {
  showProof(true);
  $('leg').value=row.leg_id;
  resetInspection();
  $('snapshot').value=row.daily_log_item_id;
  inspect();
  $(focusAI?'aiPanel':'detailTitle').focus();
}
function chooseTrip() {
  const rows=state.legs.filter(x=>x.vessel_id===$('vessel').value && x.shipment_leg_id===Number($('trip').value));
  $('leg').replaceChildren(...rows.map(x=>new Option(x.leg_id+' · '+x.from_port+' → '+x.to_port,x.leg_id)));
  renderTrip(rows,openFinding);
  showProof(false);
  resetInspection();
}
function chooseVessel(preferredTrip) {
  const rows=state.legs.filter(x=>x.vessel_id===$('vessel').value);
  const trips=new Map();
  for(const row of rows) if(!trips.has(row.shipment_leg_id))trips.set(row.shipment_leg_id,row);
  $('trip').replaceChildren();
  for(const [origin,label] of [['simulation','Simulasi OKR'],['historical','Historis Barging']]){
    const group=document.createElement('optgroup');
    group.label=label;
    for(const x of trips.values())if(x.data_origin===origin){
      group.append(new Option('#'+x.shipment_leg_id+' · '+x.trip_name+' · '+new Date(x.as_of).toLocaleDateString('id-ID',{timeZone:'Asia/Jakarta'}),x.shipment_leg_id));
    }
    if(group.children.length)$('trip').append(group);
  }
  if(trips.has(Number(preferredTrip)))$('trip').value=preferredTrip;
  chooseTrip();
}
async function load(){
  const preferred=$('trip').value, vessel=$('vessel').value;
  resetAI();$('workspace').hidden=true;$('reload').disabled=true;$('notice').textContent='';$('db').textContent='Memuat database…';$('db').className='db';
  try{
    const data=await api('/api/dashboard');state.legs=data.legs;state.providers=data.providers;
    $('db').textContent='PostgreSQL terhubung';$('db').className='db ok';
    if(!data.legs.length){$('notice').textContent='Belum ada perjalanan. Jalankan seeder di database lokal.';return;}
    const vessels=new Map(data.legs.map(r=>[r.vessel_id,r.vessel]));
    $('vessel').replaceChildren(...Array.from(vessels,([id,name])=>new Option(name,id)));
    if(vessels.has(vessel))$('vessel').value=vessel;
    const selected=$('localModel').value, defaultModel=data.providers.local.model;
    let models=[];
    try{models=await api('/api/local-models');}catch{ /* Uji koneksi reports provider availability. */ }
    $('localModel').replaceChildren(...[...new Set([...models,defaultModel])].map(m=>new Option(m,m)));
    $('localModel').value=models.includes(selected)?selected:models.includes(defaultModel)?defaultModel:models[0]||defaultModel;
    chooseVessel(preferred);$('workspace').hidden=false;
  }catch(e){$('db').textContent='Database belum tersedia';$('notice').textContent=e.message;}
  finally{$('reload').disabled=false;}
}
$('simEta').oninput=updateScenario;$('simAnalyze').onclick=simulate;
$('resultsTab').onclick=()=>showProof(false);$('proofTab').onclick=()=>showProof(true);$('trip').onchange=chooseTrip;$('reload').onclick=load;$('vessel').onchange=()=>chooseVessel('');$('leg').onchange=resetInspection;$('snapshot').onchange=inspect;
for(const input of document.querySelectorAll('input[name=provider]'))input.onchange=()=>{state.provider=input.value;resetAI();};
$('localModel').onchange=resetAI;
$('check').onclick=()=>modelRequest(false);$('analyze').onclick=()=>modelRequest(true);load();
