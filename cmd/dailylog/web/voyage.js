// Every point links back to the same public log row as the reconciliation table.
export function renderVoyage(leg, legs) {
  const root=document.getElementById('fuelChart'), rows=document.getElementById('chartRows');
  const caption=document.getElementById('chartCaption');
  const segments=legs.filter(row=>row.shipment_leg_id===leg.shipment_leg_id);
  const points=segments.flatMap(row=>row.series).sort((a,b)=>Date.parse(a.as_of)-Date.parse(b.as_of)||a.daily_log_item_id-b.daily_log_item_id);
  const liters=new Intl.NumberFormat('id-ID',{maximumFractionDigits:1});
  const date=new Intl.DateTimeFormat('id-ID',{timeZone:'Asia/Jakarta',day:'numeric',month:'short',year:'numeric',hour:'2-digit',minute:'2-digit'});
  const volume=v=>v==null?'—':liters.format(v);
  const source=leg.data_origin==='simulation'?'Simulasi OKR':'Historis Barging';
  caption.textContent=source+' · Trip #'+leg.shipment_leg_id+' · Daily log #'+leg.daily_log_id+' · '+segments.length+' leg · '+points.length+' log. Garis putus-putus menunjukkan waktu penilaian. '+(leg.data_origin==='simulation'?'Muatan, cadangan, dan ETA pengisian memakai asumsi simulasi.':'');
  rows.replaceChildren(); root.replaceChildren();
  const table=document.createElement('table'), head=table.createTHead().insertRow();
  for(const label of ['Waktu WIB','Log / leg','Shipment','ROB (L)','PO (L)','Transfer masuk (L)','Downtime (jam)']){
    const cell=document.createElement('th');cell.scope='col';cell.textContent=label;head.append(cell);
  }
  const body=table.createTBody();
  for(const p of points){
    const row=body.insertRow();
    for(const value of [date.format(new Date(p.as_of)),p.daily_log_item_id+' / '+p.shipment_leg_item_id,p.shipment_ids?.join(', ')||'—',volume(p.rob_l),volume(p.po_received_l),volume(p.transfer_in_l),volume(p.downtime_h)])row.insertCell().textContent=value;
  }
  rows.append(table);
  const values=points.filter(p=>Number.isFinite(p.rob_l));if(!values.length){root.textContent='Belum ada pengukuran ROB dalam liter.';return;}
  const svgNS='http://www.w3.org/2000/svg';
  const add=(tag,attrs,parent)=>{const node=document.createElementNS(svgNS,tag);for(const [k,v] of Object.entries(attrs))node.setAttribute(k,v);parent.append(node);return node;};
  const svg=add('svg',{viewBox:'0 0 800 205',role:'img','aria-label':'Perubahan saldo BBM per waktu, dengan PO, transfer dan downtime. Angka tersedia dalam tabel log.'},root);
  const first=Date.parse(points[0].as_of),last=Date.parse(points.at(-1).as_of);
  const max=Math.max(1,...values.map(p=>p.rob_l))*1.05, min=Math.min(0,...values.map(p=>p.rob_l));
  const x=p=>65+710*(Date.parse(p.as_of)-first)/Math.max(last-first,1),y=p=>158-133*(p.rob_l-min)/(max-min);
  for(let i=0;i<=3;i++){const yy=158-i*133/3;add('line',{x1:65,x2:775,y1:yy,y2:yy,stroke:'#d7e4e2'},svg);add('text',{x:56,y:yy+4,'text-anchor':'end'},svg).textContent=volume(min+i*(max-min)/3);}
  for(const [value,pos,anchor] of [[first,65,'start'],[last,775,'end']])add('text',{x:pos,y:191,'text-anchor':anchor},svg).textContent=date.format(value)+' WIB';
  add('line',{x1:x(leg),x2:x(leg),y1:16,y2:161,stroke:'#255a75','stroke-dasharray':'4 3'},svg);
  let path='',move=true;
  for(const p of points){if(p.rob_l==null){move=true;continue;}path+=(move?'M':'L')+x(p)+' '+y(p)+' ';move=false;}
  add('path',{d:path,fill:'none',stroke:'#08766a','stroke-width':2.5},svg);
  for(const p of values){
    const px=x(p),py=y(p),g=add('g',{},svg);
    add('circle',{cx:px,cy:py,r:3,fill:'#08766a'},g);
    if(p.po_received_l>0)add('path',{d:`M ${px} ${py-7} l 7 7 -7 7 -7 -7 z`,fill:'#b45309'},g);
    if(p.transfer_in_l>0)add('path',{d:`M ${px} ${py-7} l 7 12 h -14 z`,fill:'#6844ad'},g);
    if(p.downtime_h>0)add('rect',{x:px-3,y:165,width:6,height:6,fill:'#435a6b'},g);
    add('title',{},g).textContent=date.format(new Date(p.as_of))+' WIB · Log #'+p.daily_log_item_id+' · ROB '+volume(p.rob_l)+' L · PO '+volume(p.po_received_l)+' L · Transfer '+volume(p.transfer_in_l)+' L · Downtime '+volume(p.downtime_h)+' jam';
  }
}
