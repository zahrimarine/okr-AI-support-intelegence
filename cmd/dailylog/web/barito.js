const $=id=>document.getElementById(id);
const node=(tag,text,cls)=>{const e=document.createElement(tag);if(text!=null)e.textContent=text;if(cls)e.className=cls;return e};
const num=(x,d=1)=>x==null?'belum tersedia':x.toLocaleString('id-ID',{maximumFractionDigits:d});
const date=x=>new Date(x).toLocaleString('id-ID',{timeZone:'Asia/Jakarta',dateStyle:'medium',timeStyle:'medium'})+' WIB';
const btn=(text,fn)=>{const b=node('button',text,'quiet');b.type='button';b.onclick=fn;return b};
let trips=[],current,notes=[],answer,revision=0,activeAI,originalLogs=[],scenario=null;
const input=()=>({Trip:Number($('trip').value),Log:Number($('snapshot').value),Leg:Number($('leg').value),...scenario});
async function api(path,data,signal){
 const response=await fetch('/api/'+path,data?{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(data),signal}:{signal});
 const result=await response.json();if(!response.ok)throw Error(result.error||'Gagal mengakses dashboard.');return result;
}
function resetAI(){activeAI?.abort();activeAI=null;answer=null;$('ai').hidden=true;$('feedbackForm').hidden=true;$('investigate').disabled=false}
function movement(m){return [m.Kind,m.Ordered,num(m.Quantity)+' L'].filter(Boolean).join(' · ')}
function stage(f){return {evaluasi_transfer:'Periksa opsi transfer sebelum cadangan tercapai',siapkan_po:'Siapkan pengisian di port',tanpa_margin:'Kedatangan tepat pada batas cadangan',trip_selesai:'Perjalanan selesai',data_kurang:'Data proyeksi perlu dilengkapi'}[f.State]}
function table(headers,rows){
 const t=node('table'),head=t.createTHead().insertRow();for(const label of headers)head.append(node('th',label));
 const body=t.createTBody();for(const [id,values] of rows){const row=body.insertRow();if(id)row.id=id;for(const value of values)row.insertCell().textContent=value}return t
}
function chart(logs){
 const canvas=$('chart'),c=canvas.getContext('2d'),w=canvas.width,h=canvas.height;
 c.clearRect(0,0,w,h);const valid=logs.filter(l=>l.ROB!=null);if(!valid.length)return;
 const max=Math.max(...valid.map(l=>l.ROB),1)*1.1;const lo=Date.parse(logs[0].At),span=Math.max(1,Date.parse(logs.at(-1).At)-lo);
 const xy=l=>[64+(w-90)*(Date.parse(l.At)-lo)/span,h-26-(h-50)*l.ROB/max];
 c.font='14px system-ui';c.fillStyle='#42615e';c.strokeStyle='#c6d8d4';for(const n of [0,.5,1]){const y=h-26-(h-50)*n;c.fillText(num(n*max,0),2,y);c.beginPath();c.moveTo(60,y);c.lineTo(w-20,y);c.stroke()}
 c.beginPath();valid.forEach((l,i)=>{const [x,y]=xy(l);if(i)c.lineTo(x,y);else c.moveTo(x,y)});c.lineWidth=2;c.strokeStyle='#117d6b';c.stroke();
 for(const l of valid){const [x,y]=xy(l);if(l.Movements.some(m=>m.Kind==='PO'||m.Kind==='Transfer In')){c.fillStyle='#a34d12';c.fillRect(x-4,y-4,8,8)}}
}
function render(){
 const r=current,t=r.Trip,f=r.Forecast,h=r.History,first=r.Findings[0];
 const legs=new Map(t.Legs.map(l=>[l.ID,l])),logs=new Map(r.Logs.map(l=>[l.ID,l]));
 const supply=notes.some(n=>n.Kind==='po_prepared')&&f.State==='siapkan_po';
 $('meta').textContent=t.Name+' · '+(r.Scope?legs.get(r.Scope).Label:'Seluruh trip')+' · '+date(r.AsOf);
 $('headline').textContent=first?.Title||(f.State==='trip_selesai'?'Tidak ada temuan prioritas':supply?'Konfirmasi waktu penerimaan PO':stage(f));
 $('reason').textContent=first?.Detail||('Konsumsi tercatat '+num(r.Totals.Liters)+' L dari '+r.Logs.length+' log. '+(h.Median!=null?'Median pembanding '+num(h.Median)+' L.':''));
 const priorityLog=logs.get(first?.Logs?.[0]);
 if(priorityLog)$('reason').textContent+=' Periksa '+legs.get(priorityLog.Leg).Label+' pada '+date(priorityLog.At)+'.';
 $('metrics').replaceChildren(...[['Konsumsi',num(r.Totals.Liters)+' L'],['Dokumen PO / penerimaan',r.Totals.PO+' / '+r.Totals.Receipts],['Transfer In',r.Totals.Transfers]].map(([k,v])=>{const e=node('div',null,'resultCard');e.append(node('h3',k),node('strong',v));return e}));
 $('findings').replaceChildren();for(const finding of r.Findings){const row=node('div',null,'evidenceLine');row.append(node('strong',finding.Title),node('p',finding.Detail));
  for(const id of finding.Logs||[]){const log=logs.get(id);if(log)row.append(btn(date(log.At),()=>{const line=$('log-'+id);line?.scrollIntoView({block:'center'});line?.classList.add('selectedRow')}))} $('findings').append(row)}
 if(r.Contributions?.length)$('findings').append(table(['Leg dan rute','Aktual','Median histori','Selisih'],r.Contributions.map(l=>['',[legs.get(l.Leg).Label,num(l.Actual)+' L',num(l.Median)+' L',num(l.Delta)+' L']])));
 if(!r.Findings.length)$('findings').textContent='Tidak ada penyimpangan pada cakupan ini.';
 const own=h.Own||[],peers=h.Peers||[];
 $('baseline').textContent=own.length+' trip kapal sendiri · '+peers.length+' trip kapal sekelas · '+(h.Median==null?'Histori belum cukup.':h.Basis+' · ambang '+num(h.Low)+'–'+num(h.High)+' L.');
 const history=node('details');history.append(node('summary','Lihat trip dan log pembanding'),table(['Sumber','Trip','Kapal','Leg dan waktu log terakhir yang dibandingkan','Konsumsi'],[...own.map(x=>['Sendiri',x]),...peers.map(x=>['Sejalur',x])].map(([k,x])=>['',[k,x.TripName,x.VesselName,x.LogLeg+' · '+date(x.LogAt),num(x.Liters)+' L']])));$('history').replaceChildren(history);
 chart(r.Logs);$('logtable').replaceChildren(table(['Waktu daily log','Leg dan aktivitas','Konsumsi','BBM ROB','Catatan terkait'],r.Logs.map(l=>['log-'+l.ID,[date(l.At),legs.get(l.Leg).Label+' · '+l.Activity,num(l.Burn)+' L',num(l.ROB)+' L',[l.ShipmentCodes&&'Shipment '+l.ShipmentCodes,l.Reason,...l.Movements.map(movement)].filter(Boolean).join(' · ')]])));
 $('forecast').textContent=(supply?'Konfirmasi waktu penerimaan PO':stage(f))+' · '+f.Basis+' ('+f.Samples+' trip). Berlayar '+num(f.Sail)+' jam × '+num(f.Rate)+' L/jam, tunggu '+num(f.Wait)+' jam × '+num(f.Idle)+' L/jam. BBM ROB saat suplai '+num(f.Arrival)+' L, cadangan '+num(f.Reserve)+' L, margin '+num(f.Margin)+' L.'+(f.State==='siapkan_po'&&!supply?' Mulai siapkan PO dalam '+num(f.OrderIn)+' jam.':'');
 $('sail').value=f.Sail.toFixed(3);$('wait').value=f.Wait;$('scenario').textContent=scenario?'Skenario waktu operator aktif.':'Waktu berdasarkan rencana leg dan asumsi supplier demo.';
 $('notesPanel').hidden=!notes.length;$('notes').replaceChildren();for(const n of notes){const row=node('p',n.Note+' · '+legs.get(n.Leg).Label+' · '+date(n.At)+' ');row.append(btn('Batalkan',async()=>{try{await api('revoke',{...input(),FeedbackID:n.ID});await refresh()}catch(e){$('status').textContent=e.message}}));$('notes').append(row)}
}
async function refresh(newTrip=false){
 const version=++revision;resetAI();$('investigate').disabled=true;
 if(newTrip){originalLogs=[];$('snapshot').replaceChildren(new Option('Log terbaru','0'));const v=trips.find(t=>t.ID===Number($('trip').value));$('leg').replaceChildren(new Option('Seluruh trip','0'),...v.Legs.map(l=>new Option(l.Label+' · '+l.FromName+' → '+l.ToName,l.ID)))}
 try{const data=await api('review',input());if(version!==revision)return;current=data.review;notes=data.feedback;
  if(newTrip)originalLogs=current.Logs;
  const leg=Number($('leg').value),selected=$('snapshot').value;
  $('snapshot').replaceChildren(new Option('Log terbaru','0'),...originalLogs.filter(l=>!leg||l.Leg===leg).map(l=>new Option('#'+l.Seq+' · '+date(l.At),l.ID)));$('snapshot').value=selected||'0';
  render();$('investigate').disabled=false;$('status').textContent='Database demo lokal · data simulasi'
 }catch(e){if(version===revision)$('status').textContent=e.message}
}
function chooseVessel(){const mine=trips.filter(t=>t.VesselID===Number($('vessel').value)).sort((a,b)=>Date.parse(b.Departure)-Date.parse(a.Departure));$('trip').replaceChildren(...mine.map(t=>new Option(t.Name+(t.End?'':' · berjalan'),t.ID)));scenario=null;return refresh(true)}
async function load(){
 const v=$('vessel').value,trip=$('trip').value;
 try{const data=await api('trips'+(trips.length?'?refresh=1':''));trips=data.trips;const vessels=new Map(trips.map(t=>[t.VesselID,t.Vessel]));$('vessel').replaceChildren(...[...vessels].map(([id,n])=>new Option(n,id)));
 if(v)$('vessel').value=v;const names=await api('local-models').catch(()=>[]);$('model').replaceChildren(...[...new Set([data.model,...names])].map(n=>new Option(n,n)));
 $('rules').textContent=(await api('rules')).text;$('workspace').hidden=false;
 await chooseVessel();if(trip&&[...$('trip').options].some(o=>o.value===trip)){$('trip').value=trip;await refresh(true)}
 }catch(e){$('status').textContent=e.message}
}
$('investigate').onclick=async()=>{
 resetAI();const c=new AbortController();activeAI=c;$('ai').hidden=false;$('investigate').disabled=true;$('answer').textContent='Ollama sedang memilih pemeriksaan dan membaca bukti…';
 try{const a=await api('investigate',{...input(),Model:$('model').value},c.signal);if(c!==activeAI)return;answer=a;
  const refs=node('ul');for(const e of a.Evidence){const item=node('li');item.append(node('strong',e.Source),node('div',e.Text));refs.append(item)}
  $('answer').replaceChildren(node('h3',a.Advice),node('p',a.Context,'small'),node('p',a.Explanation),...(a.Question?[node('p',a.Question)]:[]),node('p',a.Model+' · '+a.Version+' · '+a.Checks.join(' dan '),'small'),refs);
  $('kind').replaceChildren(...[...(a.Action==='po'?[['po_prepared','PO sudah dibuat']]:[]),['context','Koreksi konteks'],['irrelevant','Saran kurang relevan']].map(([v,k])=>new Option(k,v)));$('note').value='';$('feedbackForm').hidden=false;
 }catch(e){if(activeAI===c)$('answer').textContent=e.message}finally{if(activeAI===c)$('investigate').disabled=false}
};
$('save').onclick=async()=>{if(!answer)return;try{await api('feedback',{...input(),Action:answer.Action,Kind:$('kind').value,Note:$('note').value});await refresh();$('status').textContent='Masukan tersimpan. Pilih Selidiki dengan AI untuk menilai ulang.'}catch(e){$('status').textContent=e.message}};
$('trip').onchange=()=>{scenario=null;refresh(true)};$('vessel').onchange=chooseVessel;$('leg').onchange=()=>{$('snapshot').value='0';scenario=null;refresh()};$('snapshot').onchange=()=>{scenario=null;refresh()};
$('simulate').onclick=()=>{if(!$('sail').value||!$('wait').value||!$('sail').checkValidity()||!$('wait').checkValidity())return;scenario={Sail:Number($('sail').value),Wait:Number($('wait').value)};refresh()};$('reset').onclick=()=>{scenario=null;refresh()};$('reload').onclick=load;$('model').onchange=resetAI;load();
