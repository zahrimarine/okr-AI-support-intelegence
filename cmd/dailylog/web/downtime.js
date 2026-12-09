const get=id=>document.getElementById(id);
const fmt=n=>n==null?'—':n.toLocaleString('id-ID',{maximumFractionDigits:2});
function el(tag,text,cls) {
  const node=document.createElement(tag);
  if(text!=null)node.textContent=text;
  if(cls)node.className=cls;
  return node;
}
function pair(label,value){
  const row=el('div',null,'pair');
  row.append(el('span',label),el('strong',value));
  return row;
}
export function renderDowntimeTrip(logs,openLog){
  const periods=logs.filter(r=>r.downtime_h>0);
  const valid=periods.filter(r=>r.expected_l!=null && !r.downtime_invalid);
  const hours=periods.reduce((n,r)=>n+r.downtime_h,0);
  get('downtimeSummary').textContent=periods.length
    ?fmt(hours)+' jam downtime pada '+periods.length+' log. Pilih contoh untuk melihat penyesuaian ekspektasi BBM.'
    :'Belum ada downtime tercatat pada trip ini.';
  const box=get('downtimeExamples');box.replaceChildren();
  if(!periods.length)return;
  const largest=valid.toSorted((a,b)=>b.downtime_h-a.downtime_h)[0];
  if(largest){
    const sail=largest.elapsed_h*largest.target_sailing_lph;
    box.append(el('p','Log #'+largest.daily_log_item_id+' · '+largest.downtime_reasons.join(', ')),
      el('p','Dalam interval '+fmt(largest.elapsed_h)+' jam, '+fmt(largest.downtime_h)+' jam merupakan downtime. Ekspektasi bila seluruh interval beroperasi '+fmt(sail)+' L. Setelah memperhitungkan downtime, ekspektasinya '+fmt(largest.expected_l)+' L dan konsumsi aktual '+fmt(largest.consumption_l)+' L.','downtimeEffect'));
  }
  const details=el('details');details.append(el('summary','Lihat '+periods.length+' log dengan downtime'));
  for(const row of periods.toSorted((a,b)=>b.downtime_h-a.downtime_h)){
    const line=el('div',null,'findingRow'),button=el('button','Buka log #'+row.daily_log_item_id,'quiet');
    button.type='button';button.onclick=()=>openLog(row);
    line.append(el('span',fmt(row.downtime_h)+' jam · '+row.downtime_reasons.join(', ')),button);details.append(line);
  }
  box.append(details);
}
export function renderDowntimeLog(row){
  const box=get('downtimeDetail');box.replaceChildren();
  box.append(pair('Downtime tercatat',fmt(row.downtime_h)+' jam'));
  if(row.downtime_reasons?.length)box.append(el('p',row.downtime_reasons.join(', ')));
  if(row.expected_l==null || row.elapsed_h==null || row.downtime_invalid){
    box.append(el('p','Lengkapi target dan periksa durasi untuk menghitung pengaruh downtime.','small'));return;
  }
  const operating=row.elapsed_h-row.downtime_h,full=row.elapsed_h*row.target_sailing_lph;
  box.append(
    pair('Jam operasi',fmt(operating)+' jam × '+fmt(row.target_sailing_lph)+' L/jam'),
    pair('Jam downtime',fmt(row.downtime_h)+' jam × '+fmt(row.target_standby_lph)+' L/jam'),
    pair('Ekspektasi jika seluruh interval beroperasi',fmt(full)+' L'),
    pair('Ekspektasi setelah downtime',fmt(row.expected_l)+' L'),
    pair('Konsumsi aktual dari saldo',fmt(row.consumption_l)+' L'),
    el('p','Perbandingan ini memakai target operasi dan target standby. Estimasi waktu ke cadangan mengasumsikan laju konsumsi interval terakhir berlanjut.','small')
  );
}
