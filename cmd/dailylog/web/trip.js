import {renderDowntimeTrip} from './downtime.js';
const get = id => document.getElementById(id);
const fmt = (n, digits=1) => n.toLocaleString('id-ID',{maximumFractionDigits:digits});
const date = new Intl.DateTimeFormat('id-ID',{timeZone:'Asia/Jakarta',day:'numeric',month:'short',year:'numeric'});
const clock = new Intl.DateTimeFormat('id-ID',{timeZone:'Asia/Jakarta',day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'});
const reasons = {
  missing_rob:'Saldo awal atau akhir belum tercatat dalam liter',
  negative_rob:'Saldo BBM negatif',
  invalid_interval_or_downtime:'Waktu log atau rentang downtime perlu diperiksa',
  usage_mismatch:'Pemakaian pada sounding berbeda dari hasil rekonsiliasi saldo',
  inconsistent_fuel_balance:'Kenaikan saldo melebihi penerimaan yang tercatat'
};
function element(tag, text, cls) {
  const node=document.createElement(tag);
  if (text!=null) node.textContent=text;
  if (cls) node.className=cls;
  return node;
}
function card(label, value, detail, warning) {
  const node=element('section',null,'resultCard'+(warning?' flagged':''));
  node.append(element('h3',label),element('strong',value),element('p',detail));
  return node;
}
export function renderTrip(segments, openLog) {
  const logs=segments.flatMap(leg=>leg.series).sort((a,b)=>Date.parse(a.as_of)-Date.parse(b.as_of)||a.daily_log_item_id-b.daily_log_item_id);
  const first=logs[0], last=logs.at(-1);
  renderDowntimeTrip(logs,openLog);
  const quality=logs.filter(r=>r.quality_issues.length);
  const comparable=logs.filter(r=>r.target_ratio!=null);
  const consumption=comparable.filter(r=>r.target_ratio<.85||r.target_ratio>1.15);
  const projected=logs.filter(r=>r.reserve_margin_h!=null);
  const shortfalls=projected.filter(r=>r.reserve_margin_h<=0);
  const frequent=segments.filter(r=>r.operational_history.po?.high||r.operational_history.transfer?.high);
  const lastMargin=last.reserve_margin_h;
  get('tripTitle').textContent=first.vessel+' · Trip #'+first.shipment_leg_id;
  get('sourceLabel').textContent=first.data_origin==='simulation'?'Simulasi OKR':'Historis Barging';
  get('tripMeta').textContent=first.trip_name;
  get('tripPeriod').textContent=date.format(new Date(first.as_of))+' – '+date.format(new Date(last.as_of))+' · '+segments.length+' leg · '+logs.length+' log';
  get('overview').replaceChildren(
    card('Kualitas pencatatan',quality.length?quality.length+' log perlu dicek':'Tanpa temuan',logs.length+' log tertaut diperiksa untuk kelengkapan saldo dan konsistensi data.',quality.length>0),
    card('Konsumsi BBM',comparable.length?consumption.length+' di luar target':'Data kurang',comparable.length?'Dari '+comparable.length+' interval yang bisa dibandingkan dengan target.':'Belum ada interval dengan saldo dan target yang bisa dibandingkan.',consumption.length>0),
    card('Pengisian pada log terakhir',lastMargin==null?'Belum bisa dinilai':lastMargin<0?'Periksa opsi transfer':lastMargin===0?'Tanpa margin':'Port dapat dicapai',
      lastMargin==null?'Perkiraan memerlukan saldo, laju konsumsi, cadangan, dan ETA.':lastMargin===0?'Cadangan diperkirakan tercapai saat tiba di titik isi.':'Cadangan diperkirakan tercapai '+fmt(Math.abs(lastMargin))+' jam '+(lastMargin>0?'setelah':'sebelum')+' tiba di titik isi.',lastMargin!=null && lastMargin<=0)
  );
  const priority=quality.at(-1) || (lastMargin!=null && lastMargin<=0?last:null) || shortfalls.at(-1) || frequent[0] || consumption.at(-1) || last;
  let next;
  if(quality.length) next='Cocokkan saldo dan catatan transaksi pada log yang ditandai sebelum memakai angkanya untuk keputusan pengisian.';
  else if(lastMargin!=null && lastMargin<=0) next='Konfirmasi ketersediaan pengisian lebih awal atau transfer sebelum kapal mencapai cadangan.';
  else if(shortfalls.length) next='Periksa bagaimana kebutuhan BBM ditangani pada '+shortfalls.length+' log yang sempat menunjukkan risiko cadangan selama trip.';
  else if(frequent.length) next='Periksa penyebab pengisian berulang pada leg yang melampaui ambang frekuensi historis.';
  else if(consumption.length) next='Bandingkan interval di luar target dengan aktivitas, downtime, dan riwayat kapal pada rute tersebut.';
  else if(lastMargin==null) next='Lengkapi data prediksi pada log terakhir untuk menilai kebutuhan pengisian.';
  else next='Pantau saldo berikutnya dan konfirmasi kebutuhan PO di port sesuai ETA.';
  const button=(r,label)=>{const b=element('button',label,'quiet');b.type='button';b.onclick=()=>openLog(r);return b;};
  get('nextStep').replaceChildren(element('span',next),element('span','', 'priorityActions'));
  get('coverageNote').textContent='Konsumsi dihitung antardua log dalam leg yang sama. Log pertama setiap leg menjadi saldo awal.';
  const actions=get('nextStep').querySelector('.priorityActions');
  const ask=element('button','Rekomendasi AI','quiet');
  ask.type='button';ask.onclick=()=>openLog(priority,true);
  actions.append(button(priority,'Periksa log #'+priority.daily_log_item_id),ask);
  const box=get('findingGroups');box.replaceChildren();
  function group(title,rows,explain,description) {
    const panel=element(rows.length?'details':'div',null,'findingGroup');
    const label=element(rows.length?'summary':'p',title+' · '+rows.length);
    panel.append(label);
    if(rows.length){
      panel.append(element('p',explain,'small'));
      for(const r of rows.toReversed()){
        const line=element('div',null,'findingRow');
        line.append(element('span',clock.format(new Date(r.as_of))+' WIB · '+r.leg_id+' · '+description(r)),button(r,'Buka log #'+r.daily_log_item_id));
        panel.append(line);
      }
    }
    box.append(panel);
  }
  group('Log dengan masalah pencatatan',quality,'Periksa interval dan transaksi terkait.',r=>r.quality_issues.map(key=>reasons[key]).join('. '));
  group('Interval konsumsi di luar target',consumption,'Selisih lebih dari 15% terhadap ekspektasi setelah memperhitungkan downtime.',r=>fmt(Math.abs((r.target_ratio-1)*100))+'% '+(r.target_ratio>1?'di atas':'di bawah')+' target');
  group('Log berisiko mencapai cadangan saat atau sebelum tiba',shortfalls,'Prediksi tersedia pada '+projected.length+' dari '+logs.length+' log.',r=>r.reserve_margin_h===0?'Tanpa margin saat tiba':fmt(-r.reserve_margin_h)+' jam sebelum tiba');
  group('Leg dengan frekuensi pengisian tinggi',frequent,'Jumlah kumulatif pada log terakhir setiap leg dibandingkan dengan leg historis sebanding.',r=>[r.operational_history.po?.high?'PO berulang':'',r.operational_history.transfer?.high?'Transfer masuk berulang':''].filter(Boolean).join(' dan '));
  if(!projected.length)box.append(element('p','Risiko cadangan belum dapat dinilai pada trip ini.','small'));
  if(!segments.some(r=>r.operational_history.po||r.operational_history.transfer))box.append(element('p','Histori sebanding belum cukup untuk menilai frekuensi pengisian.','small'));
}
