'use strict';

let requestNumber=0;
function showPanel() {
  for (const panel of document.querySelectorAll('[data-panel]')) panel.hidden=section!==panel.id.slice(1);
  const id=++requestNumber;
  if (!result || $('results').classList.contains('invalid')) return;
  if (section==='explorer') drawModel();
  if (section==='overview') drawDevices();
  if (section==='overview') fetchPanel(id,section==='overview');
}

async function fetchPanel(id,isGrid) {
  const rev=pending, box=$(isGrid?'matrix':'choices');
  box.setAttribute('aria-busy','true');
  box.replaceChildren();
  const timer=setTimeout(()=>{if (id===requestNumber) box.textContent='Checking combinations…';},180);
  try {
    const data=await (await post('grid')).json();
    if (id!==requestNumber || rev!==pending) return;
    if (isGrid) drawGrid(data);
    else drawChoices(data);
  } catch (e) { if (id===requestNumber) box.textContent=e.message; }
  finally {
    clearTimeout(timer);
    if (id===requestNumber) box.removeAttribute('aria-busy');
  }
}

function drawDevices() {
  $('allocation').innerHTML=result.devices.map(d=>{
    const total=Math.max(d.peak_gib,d.capacity_gib);
    const entries=[d.weight_gib,d.kv_gib,d.overhead_gib];
    return `<section><div class="head"><b>GPU #${d.index}</b><b>${fmt(d.peak_gib)} / ${fmt(d.capacity_gib)} GiB</b></div>
      <div class="meter">${entries.map((v,i)=>`<i style="width:${v/total*100}%;background:var(--s${i+1})"></i>`).join('')}</div>
      <p>Weights ${fmt(entries[0])} · KV ${fmt(entries[1])} · Buffer ${fmt(entries[2])} GiB</p></section>`;
  }).join('');
}

function drawGrid(points) {
  $('matrix').innerHTML='<small>Tokens ↓</small>'+points.slice(0,4).map(p=>'<small>'+fmt(p.Requests)+'</small>').join('')+
    points.map((p,i)=>(i%4===0?'<small>'+fmt(p.Context)+'</small>':'')+
      `<button data-cell="${i}" aria-label="${p.Context} tokens, ${p.Requests} requests, ${fmt(p.Peak)} GiB, ${p.Passed?'pass':'fail'}" class="${p.Passed?'fits':'miss'} ${p.Context===result.max_model_len&&p.Requests===result.concurrency?'here':''}">${p.Peak?fmt(p.Peak):'—'}<small>${p.Passed?'Pass':'Fail'}</small></button>`).join('');
  const rev=pending;
  $('matrix').onfocusin=$('matrix').onpointerover=e=>{
    const p=points[e.target.closest('button')?.dataset.cell];
    if (p) $('detail').textContent=fmt(p.Context)+' tokens × '+fmt(p.Requests)+' requests · '+(p.Reason||'All configured checks pass.');
  };
  $('matrix').onclick=e=>{
    const p=points[e.target.closest('button')?.dataset.cell];
    if (!p || rev!==pending || !p.Peak) return;
    Object.assign(state.Config,{MaxModelLen:p.Context,Concurrency:p.Requests});
    setControls();
    update();
  };
  $('detail').textContent='Focus a cell for its constraint. Select to try it.';
}

function drawModel() {
  const r=result;
  const rows=[
    [r.attention_type.toUpperCase()+' attention',analysis.QueryHeads,r.num_kv_heads,'query heads','KV heads',r.head_dim+' dimensions per head'],
    ['Window policy',r.num_layers,r.sliding_layers,'layers','windowed',r.sliding_window?'Window size '+fmt(r.sliding_window)+' tokens':'Full attention'],
    ['KV blocks',r.rounded_seq_len,r.effective_seq_len,'allocated tokens','effective tokens',fmt(r.block_size)+' tokens per block · '+fmt(r.kv_per_seq_mib)+' MiB per request']
  ];
  if (r.expert_count) rows.push(['Mixture of experts',r.num_layers,r.expert_layers||0,'layers','expert layers',r.expert_count+' experts per expert layer. Resident weights include inactive experts. Active routing is unknown.']);
  $('dimensions').innerHTML=`<h2>${escapeText(r.model_name)}</h2><p>${$('architecture').textContent} · ${fmt(r.weight_gib)} GiB GPU weights</p>`+
    rows.map(([name,max,n,a,b,desc])=>`<section><h3>${name}</h3><p>${fmt(max)} ${a} · ${fmt(n)} ${b}</p>
    <div class="diagram"><i style="width:${100*n/Math.max(1,max,n)}%"></i></div><p>${desc}</p></section>`).join('')+
    '<p>Simplified proportions. Counts describe the model. Memory reflects the current allocation policy.</p>';
}
