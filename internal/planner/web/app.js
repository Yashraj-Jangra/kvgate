'use strict';

const $ = id => document.getElementById(id);
const paths = {
  wave:'M2 12h5l3-9 4 18 3-9h5',
  search:'M10 3a7 7 0 1 1-.01 0M15 15l6 6',
  save:'M6 3h12v18l-6-4-6 4Z',
  history:'M3 4v6h6 M3 10a9 9 0 1 1 2 8 M12 7v6l4 2',
  redo:'M21 4v6h-6 M21 10a9 9 0 1 0-2 8',
  upload:'M12 15V3m-5 5 5-5 5 5M4 15v5h16v-5',
  bolt:'M14 2 4 14h7l-1 8 10-13h-7Z',
  cube:'M12 2l10 5v10l-10 5-10-5V7z M2 7l10 5 10-5M12 12v10',
  share:'M9 8H4v13h16V8h-5M12 15V2m-4 4 4-4 4 4',
  menu:'M3 5h18M3 12h18M3 19h18',
  folder:'M2 6q0-2 2-2h6l2 3h8q2 0 2 2v9q0 2-2 2H4q-2 0-2-2Z',
  sun: 'M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0',
  moon: 'M20.8 14A9 9 0 0 1 10 3.2 9 9 0 1 0 20.8 14Z',
  monitor: 'M4 4h16q2 0 2 2v9q0 2-2 2H4q-2 0-2-2V6q0-2 2-2M12 17v4m-4 0h8',
  grid: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  compare: 'M4 20V10h6v10z M14 20V4h6v16z',
  help: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M9 9a3 3 0 1 1 5 2.2q-2 1.2-2 2.8 M12 17h.01',
  download: 'M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5',
  reset: 'M3 4v6h6 M3 10a9 9 0 1 1 2 8',
  pin: 'M15 3l6 6-2 1-4 4v5L5 9h5l4-4z M10 14l-7 7',
  sliders: 'M4 6h6m4 0h6M4 12h10m4 0h2M4 18h2m4 0h10M10 4h4v4h-4z M14 10h4v4h-4z M6 16h4v4H6z',
  chip: 'M5 5h14v14H5z M9 9h6v6H9z M9 2v3m6-3v3m4 4h3m-3 6h3M9 19v3m6-3v3M2 9h3m-3 6h3',
  gear: 'M12 9a3 3 0 1 0 .01 0M10 2h4l1 3 2 1 3-.3 2 4-2 2v2l2 2-2 3-3-.3-2 1-1 2.3h-4L9 19l-2-1-3 .4-2-3 2-2v-3l-2-2 2-3 3 .4 2-1z',
  users: 'M15 20v-2q0-4-6-4t-6 4v2 M9 4a3.5 3.5 0 1 0 .01 0M16 4q6 3 0 7 M18 14q4 1 3 6',
  layers: 'M2 7l10-5 10 5-10 5z M2 12l10 5 10-5 M2 17l10 5 10-5',
  text: 'M4 5h16M4 10h16M4 15h11M4 20h7',
  chart: 'M3 3v17h18 M6 14l5-5 4 3 6-7',
  info: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M12 11v6 M12 7h.01',
  close: 'M6 6l12 12M18 6 6 18',
  pass: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M7 12l3 3 7-7',
  fail: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M12 7v6 M12 17h.01'
};
const icon = name => `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[name]}"/></svg>`;
document.querySelectorAll('[data-icon]').forEach(el => el.insertAdjacentHTML('afterbegin', icon(el.dataset.icon)));
const fmt = n => n.toLocaleString('en-US', {maximumFractionDigits: 2});
const signed = n => (n > 0 ? '+' : '') + n.toFixed(2);
const gpuName = row => row.Label.replace(/^NVIDIA /,'')+' · '+fmt(row.Capacity/result.gpu_count)+' GiB';
const fields = [...$('config').querySelectorAll('input[type=number], select:not(#model)')];
let session, state, baseline, result, analysis, pending = 0;

// Avoid flicker on fast local requests. Overlapping edits share one indicator
// until the latest analysis settles.
let activityTimer;
function beginActivity(label) {
  if (activityTimer !== undefined) return;
  activityTimer = setTimeout(() => {
    $('activityLabel').textContent = label;
    $('activity').hidden = false;
  }, 180);
}

function endActivity() {
  clearTimeout(activityTimer);
  activityTimer = undefined;
  $('activity').hidden = true;
  $('activityLabel').textContent = '';
}

function setControls() {
  if ($('model').length>session.Models.length) $('model').remove(session.Models.length);
  if (state.Upload) $('model').add(new Option('Imported model',session.Models.length));
  $('model').value = state.Model;
  for (const field of fields) field.value = state.Config[field.id] ?? '';
  if (state.Config.VRAMGB != null) $('GPU').value = 'custom';
  sync();
}

function sync() {
  const custom = $('GPU').value === 'custom';
  $('custom').hidden = !custom;
  $('VRAMGB').disabled = !custom;
  $('VRAMGB').required = custom;
  $('context').max = Math.max(32768, Math.ceil(Number($('MaxModelLen').value)/512)*512);
  $('requests').max = Math.max(128, Number($('Concurrency').value));
  $('contextEnd').textContent = fmt(Number($('context').max))+' tokens';
  $('requestsEnd').textContent = fmt(Number($('requests').max));
  for (const [slider, number] of [['requests','Concurrency'],['context','MaxModelLen']]) {
    const range = $(slider);
    range.value = $(number).value;
    range.style.setProperty('--progress', (range.value-range.min)/(range.max-range.min)*100+'%');
  }
}

function change(id) {
  if (id === 'model') {
    const m = session.Models[+$('model').value];
    if (!m) return;
    delete state.Upload;
    if ($('model').length>session.Models.length) $('model').remove(session.Models.length);
    $('ParamsB').value = m.ParamsB ?? '';
    $('MaxModelLen').value = m.Context;
  }
  if (id === 'GPU' && $('GPU').value === 'custom' && !$('VRAMGB').value) {
    $('VRAMGB').value = result?.total_vram_gib / result?.gpu_count || 24;
  }
  if (id === 'requests') $('Concurrency').value = $('requests').value;
  if (id === 'context') $('MaxModelLen').value = $('context').value;
  sync();
  state.Model = +$('model').value;
  for (const el of fields) {
    if (el.id === 'TensorParallel' || el.id === 'FullKVCache') {
      state.Config[el.id] = el.value === 'true';
      continue;
    }
    state.Config[el.id] = el.tagName === 'SELECT' ? el.value : el.value === '' || el.disabled ? null : Number(el.value);
  }
  if (state.Config.GPU === 'custom') state.Config.GPU = '';
  update();
}

function message(text) {
  $('error').hidden = !text;
  $('error').textContent = text;
}

async function post(path,extra={}) {
  const response = await fetch('/api/'+path, {
    method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({Scenario:state, Base:baseline,...extra})
  });
  if (!response.ok) throw Error(await response.text());
  return response;
}

async function update() {
  const rev = ++pending;
  $('summaryLink').textContent='Checking…';
  beginActivity('Updating estimates…');
  $('export').disabled = $('save').disabled = $('pin').disabled = true;
  $('results').setAttribute('aria-busy','true');
  try {
    if (!$('config').checkValidity()) throw Error('Check the highlighted fields to continue.');
    const data = await (await post('analyze')).json();
    if (rev !== pending) return;
    message('');
    $('results').classList.remove('invalid');
    $('results').inert=false;
    analysis = data;
    result = data.Result;
    render(data);
    $('export').disabled = $('save').disabled = $('pin').disabled = false;
  } catch (e) {
    if (rev === pending) {
      $('results').classList.add('invalid');
      $('results').inert=true;
      $('baseline').hidden = true;
      $('architecture').textContent = '';
      $('summaryLink').textContent='Check inputs';
      $('summaryLink').href='#error';
      $('verdict').className='badge fail';
      $('verdict').textContent='Out of date';
      message(e.message+' Previous results are out of date.');
    }
  } finally {
    if (rev === pending) {
      $('results').removeAttribute('aria-busy');
      endActivity();
    }
  }
}

function render({Result:r, Diff:d, Fit}) {
  const cap = r.total_vram_gib;
  const pct = r.vram_used_pct;
  const passed = (d||r).passed;
  $('usage').textContent = (pct >= 1000 ? '>999' : pct.toFixed(1))+'%';
  $('total').textContent = r.peak_vram_gib.toFixed(2);
  $('capacity').textContent = '/ '+fmt(cap)+' GiB';
  $('verdict').className = 'badge'+(passed ? '' : ' fail');
  $('verdict').innerHTML = passed ? icon('pass')+'Within budget' : icon('fail')+'Gate failed';
  $('summaryLink').href='#budget';
  $('summaryLink').textContent=(passed?'Pass':'Fail')+' · '+r.peak_vram_gib.toFixed(2)+' GiB';
  $('summaryLink').classList.toggle('reason',!passed);
  $('max').textContent = fmt(r.max_safe_concurrency);
  $('perSeq').textContent = fmt(r.kv_per_seq_gib >= 1 ? r.kv_per_seq_gib : r.kv_per_seq_mib);
  $('perUnit').textContent = r.kv_per_seq_gib >= 1 ? 'GiB' : 'MiB';
  $('remaining').textContent = fmt(r.remaining_user_tokens);
  const info = [r.attention_type.toUpperCase(),r.num_layers+' layers',fmt(r.params_b)+'B '+(r.params_estimated?'estimated':'provided')];
  if (r.expert_count) info.push(r.expert_count+' experts');
  if (r.sliding_layers) info.push(r.sliding_layers+' windowed');
  if (r.tensor_parallel) info.push('TP '+r.gpu_count+' · KV ×'+r.kv_replication);
  $('architecture').textContent = info.join('  ·  ');
  $('margin').textContent = fmt(Math.abs(r.headroom_gib))+' GiB '+(r.headroom_gib<0?'over budget':'free');
  const parts = [r.weight_gib,r.kv_total_gib,r.overhead_gib,r.headroom_gib];
  const labels = ['Weights','KV cache','Overhead',r.headroom_gib<0?'Over budget':'Headroom'];
  $('ring').classList.toggle('over',r.headroom_gib<0);
  $('ring').style.setProperty('--limit',100*cap/Math.max(cap,r.peak_vram_gib)+'%');
  $('ring').innerHTML = parts.map((n,i) => n<=0?'':
    `<i data-i="${i}" style="width:${100*n/Math.max(cap,r.peak_vram_gib)}%;background:var(--s${i+1})"></i>`).join('');
  $('legend').innerHTML = parts.map((n,i) =>
    `<div tabindex="0"><i style="background:var(--${n<0?'red':'s'+(i+1)})"></i><span>${labels[i]}</span><b>${Math.abs(n).toFixed(2)} GiB</b></div>`).join('');
  [...$('legend').children].forEach((el,i) => {
    const highlight = on => {
      for (const bar of $('ring').children) bar.classList.toggle('dim',on && parts[i]>0 && +bar.dataset.i!==i);
    };
    el.onfocus = el.onpointerenter = () => highlight(true);
    el.onblur = el.onpointerleave = () => highlight(false);
  });
  $('baseline').hidden = !d;
  if (d) {
    $('delta').textContent = `Pinned · ${modelName(baseline)}   /   ${d.passed?'PASS':'FAIL'}   ·   Peak ${signed(d.delta_peak_gib)} GiB (${signed(d.delta_peak_pct)}%)   ·   Max requests ${d.delta_max_concurrency > 0 ? '+' : ''}${d.delta_max_concurrency}`;
  }
  const findings = (d || r).findings || [];
  $('violations').hidden = !findings.length;
  $('violations').replaceChildren();
  if (findings.length) {
    const title=document.createElement('strong');
    title.textContent=r.headroom_gib<0 ? fmt(-r.headroom_gib)+' GiB over total capacity'
      : findings.some(f=>f.rule_id==='KVG001') ? 'Device memory exceeded' : 'Plan constraints failed';
    $('violations').append(title);
  }
  for (const f of findings) {
    const line = document.createElement('div');
    line.textContent = f.rule_id+' · '+f.message;
    $('violations').append(line);
  }
  if (Fit > 0) {
    const action = document.createElement('button');
    action.className='border';
    action.textContent = 'Fit within limits · Reduce to '+fmt(Fit)+' requests';
    action.onclick = () => { $('Concurrency').value = Fit; change('Concurrency'); };
    $('violations').append(action);
  }
  $('assumptions').replaceChildren(...r.assumptions.map(text => {
    const li = document.createElement('li');
    li.textContent = text;
    return li;
  }));
  const prompt = r.prompt.estimated ? 'heuristic' : r.prompt.method === 'local-wordlevel' ? 'WordLevel' : r.prompt.method ? 'exact' : 'none';
  $('foot').textContent = `1 GiB = 1024^3 bytes · Buffer ${fmt(r.overhead_fixed_gib)} GiB + ${r.overhead_pct}% · Prompt ${fmt(r.prompt.tokens)} tokens (${prompt}) · Output reserve ${fmt(r.output_tokens || 0)} · Maximum at physical capacity`;
  if (r.gpu_count > 1 || r.cpu_weight_gib > 0) {
    const device = r.hottest_device;
    $('foot').textContent += ` · Busiest GPU #${device.index} at ${fmt(device.peak_gib)} / ${fmt(device.capacity_gib)} GiB · CPU weights ${fmt(r.cpu_weight_gib)} GiB`;
  }
  showOptions();
  chart();
  record();
}

let optionOrder = '';
function showOptions() {
  if (!analysis) return;
  const gpu = $('hardware').getAttribute('aria-pressed') === 'true';
  $('vendor').hidden = !gpu;
  const rows = gpu ? analysis.GPUs.filter(row => row.Label.startsWith($('vendor').value)) : analysis.Precisions;
  const passing = rows.filter(row => row.Passed);
  const shown = $('passing').checked ? passing : gpu ? [...passing, ...rows.filter(row => !row.Passed)] : rows;
  let note = passing.length+' of '+rows.length+' pass. ';
  if (gpu && passing.length) note += 'Smallest passing budget per device is '+fmt(passing[0].Capacity/result.gpu_count)+' GiB. ';
  note += 'Peak changes are relative to the current plan. Check precision support in your engine.';
  $('options').innerHTML = gpu
    ? comparison('Device comparison','GPU',shown,state.Config.GPU,note)
    : comparison('Weight precision','Weights',shown,result.weight_dtype,note);
  $('options').querySelector('.order').value=optionOrder;
}

function comparison(title, label, rows, active, note) {
  const gpu = label === 'GPU';
  const columns = {Peak:'Peak GiB', Capacity:'Total GiB', Max:'Max requests'};
  const [field,direction] = optionOrder.split(' ');
  const header = Object.entries(columns).map(([key,text]) => {
    const current = field===key;
    const next = current && direction==='descending' ? '' :
      key+(current?' descending':' ascending');
    const arrow = current ? (direction==='ascending'?'↑':'↓') : '↕';
    return `<th scope="col"${current?' aria-sort="'+direction+'"':''}><button data-order="${next}" data-field="${key}">${text}<span aria-hidden="true">${arrow}</span></button></th>`;
  }).join('');
  const choices = Object.entries(columns).map(([key,text]) =>
    `<option value="${key} ascending">${text} ↑</option><option value="${key} descending">${text} ↓</option>`
  ).join('');
  // The catalog and precision lists also feed the editor. Sort only a copy.
  if (field) rows = [...rows].sort((a,b)=>(a[field]-b[field])*(direction==='ascending'?1:-1));
  const body = rows.map(row => {
    const selected = row.Name === active;
    const name = gpu ? row.Label+' · '+fmt(row.Capacity/result.gpu_count)+' GiB' : row.Name.toUpperCase();
    const delta = row.Peak-result.peak_vram_gib;
    const reason = row.Reason ? '<details><summary>Why?</summary><p>'+escapeText(row.Reason)+'</p></details>' : '';
    return `<tr class="${selected?'selected':''}">
      <td>${escapeText(name)}</td>
      <td><span class="field" aria-hidden="true">Peak GiB</span>${row.Peak.toFixed(2)}<small>${signed(delta)} GiB</small></td>
      <td><span class="field" aria-hidden="true">Total GiB</span>${fmt(row.Capacity)}</td>
      <td><span class="field" aria-hidden="true">Max requests</span>${fmt(row.Max)}</td>
      <td><span class="badge ${row.Passed?'':'fail'}">${row.Passed?'Pass':'Fail'}</span>${reason}</td>
      <td><button data-key="${gpu?'GPU':'WeightDtype'}" value="${row.Name}" ${selected?'disabled':''}>${selected?'Active':'Apply'}<span class="sr"> ${escapeText(name)}</span></button></td>
    </tr>`;
  }).join('') || '<tr><td class="empty" colspan="6">No passing options. Change the workload or clear the filter.</td></tr>';
  return `<article class="card"><div class="head"><h2>${icon(gpu?'chip':'layers')}${title}</h2></div><p>${note}</p>
    <select class="order" aria-label="Sort comparison"><option value="">Default order</option>${choices}</select>
    <div class="table options"><table><caption class="sr">${title}. Peak differences are relative to the current plan.</caption><thead><tr><th>${label}</th>${header}<th>Gate</th><th>Plan</th></tr></thead><tbody>${body}</tbody></table></div></article>`;
}

function chart(hover) {
  const g = $('graph'), w = g.clientWidth, h = 194;
  if (!result || w < 1) return;
  const r = result;
  const left = 48, right = w-14, top = 23, bottom = h-23;
  const tick = w < 480 ? 4 : 8;
  const count = Math.max(8,Math.min(512,Math.ceil(r.max_safe_concurrency*1.12)),r.concurrency);
  const step = count>tick*5?Math.ceil(count/tick/5)*5:Math.ceil(count/tick);
  const end = step*tick;
  g.setAttribute('aria-valuemax',end);
  g.setAttribute('aria-valuenow',r.concurrency);
  g.setAttribute('aria-valuetext',fmt(r.concurrency)+' requests, '+fmt(r.peak_vram_gib)+' GiB');
  g.onkeydown = e => {
    const n=state.Config.Concurrency;
    const next={ArrowUp:n+1,ArrowRight:n+1,ArrowLeft:n-1,ArrowDown:n-1,Home:1,End:end}[e.key];
    if (typeof next!=='number') return;
    e.preventDefault();
    $('Concurrency').value=Math.min(end,Math.max(1,next));
    change('Concurrency');
  };
  const peak = n => r.weight_gib+r.overhead_gib+r.kv_per_seq_gib*n;
  const upper = Math.max(peak(end),r.total_vram_gib);
  const unit = 10**Math.floor(Math.log10(upper/4));
  const max = Math.ceil(upper/(4*unit))*unit*4;
  const x = n => left+(right-left)*n/end;
  const y = v => bottom-(bottom-top)*v/max;
  const target = hover ?? r.concurrency;
  const text = (a,b,value,align='middle',fill='var(--sub)') => `<text x="${a}" y="${b}" text-anchor="${align}" fill="${fill}" font-size="11.5">${value}</text>`;
  let grid = '';
  for (let i=0;i<=4;i++) {
    const val = i*max/4;
    grid += `<path d="M${left} ${y(val)}H${right}" stroke="var(--line)"/>`+text(left-9,y(val)+4,fmt(val),'end');
  }
  for (let i=0;i<=tick;i++) grid+=text(x(i*step),h-3,fmt(i*step));
  const capacity = y(r.total_vram_gib);
  const line = `M${left} ${y(peak(0))}L${right} ${y(peak(end))}`;
  const px = x(target), py = y(peak(target));
  const label = fmt(target)+' · '+peak(target).toFixed(2)+' GiB';
  const boxWidth = label.length*6.3+18;
  const tx = Math.max(left, Math.min(right-boxWidth,px-boxWidth/2));
  const ty = py<38?py+12:py-36;
  g.innerHTML = `<svg viewBox="0 0 ${w} ${h}">
  <defs><linearGradient id="shade" x2="0" y2="1"><stop stop-color="var(--blue)" stop-opacity=".22"/><stop offset="1" stop-color="var(--blue)" stop-opacity=".025"/></linearGradient></defs>
  ${grid}${text(left-9,10,'GiB','end')}
  <path d="${line} V${bottom}H${left}Z" fill="url(#shade)"/>
  <path d="M${left} ${capacity}H${right}" stroke="var(--capacity)" stroke-width="1.8" stroke-dasharray="6 5"/>
  <path d="${line}" stroke="var(--blue)" stroke-width="2.6" fill="none"/>
  <path d="M${px} ${py}V${bottom}" stroke="var(--blue)" stroke-dasharray="4 3"/>
  <circle cx="${px}" cy="${py}" r="6" fill="var(--blue)" stroke="var(--panel)" stroke-width="2.5"/>
  <rect x="${tx}" y="${ty}" width="${boxWidth}" height="25" rx="6" fill="var(--tip)"/>
  ${text(tx+boxWidth/2,ty+16.5,label,'middle','var(--tip-text)')}</svg>`;
  const position = e => Math.max(1,Math.min(end,Math.round((e.clientX-g.getBoundingClientRect().left-left)/(right-left)*end)));
  g.onpointermove = e => {if(e.pointerType==='mouse') chart(position(e));};
  g.onpointerleave = () => chart();
  g.onclick = e => { $('Concurrency').value=position(e); change('Concurrency'); };
}

function setupNavigation() {
  const compact=matchMedia('(max-width:930px)');
  const quick=$('quick'), trigger=quick.querySelector('summary');
  const theme=document.querySelector('.appearance');
  const tools=document.querySelector('.intro .tools');
  const place=()=>{
    const focused=document.activeElement;
    const host=quick.querySelector('div');
    if (compact.matches) {
      host.append(theme,tools);
      if (host.contains(focused)) quick.open=true;
    } else {
      $('export').before(theme);
      document.querySelector('.intro').append(tools);
      quick.open=false;
    }
    if (focused===trigger && !compact.matches) $('launch').focus();
    else if (focused!==document.body) focused.focus({preventScroll:true});
  };
  compact.addEventListener('change',place);
  place();
  for (const event of ['pointerdown','focusin']) document.addEventListener(event,e=>{
    if (quick.open && !quick.contains(e.target)) quick.open=false;
  });
  quick.addEventListener('keydown',e=>{
    if (e.key==='Escape') {
      quick.open=false;
      trigger.focus();
    }
  });
  $('collapse').onclick=()=>{
    const folded=document.body.classList.toggle('folded');
    $('collapse').setAttribute('aria-expanded',String(!folded));
    $('collapse').setAttribute('aria-label',folded?'Show sidebar':'Hide sidebar');
  };
}

function menu(open) {
  document.body.classList.toggle('menuOpen',open);
  $('menu').setAttribute('aria-expanded',open);
  document.querySelector('.skip').inert=open;
  $('scrim').hidden=!open;
  document.querySelector('.stage').inert=open;
  if (open) document.querySelector('nav .active').focus();
  else $('menu').focus();
}

async function init() {
  beginActivity('Loading the memory planner…');
  const response = await fetch('/api/session');
  if (!response.ok) throw Error('Check your server address and connection (HTTP '+response.status+').');
  session = await response.json();
  state = structuredClone(session.Initial);
  const initial = await (await post('analyze')).json();
  result = initial.Result;
  session.Models.forEach((m,i) => $('model').add(new Option(m.Name,i)));
  for (const name of ['NVIDIA','AMD','Intel','Apple','AWS']) {
    const group = document.createElement('optgroup');
    group.label = name;
    for (const p of initial.GPUs.filter(p => p.Label.startsWith(name))) group.append(new Option(gpuName(p),p.Name));
    $('GPU').append(group);
  }
  $('GPU').add(new Option('Custom GPU','custom'));
  for (const id of ['WeightDtype','KVDtype']) {
    const types = id === 'WeightDtype' ? ['bf16','fp16','fp32','fp8','int8','int4'] : ['bf16','fp16','fp8','int8'];
    for (const t of types) $(id).add(new Option(t.toUpperCase(),t));
  }
  setControls();
  $('config').oninput = e => change(e.target.id);
  $('config').onsubmit = e => e.preventDefault();
  for (const mode of ['hardware','precision']) $(mode).onclick = () => {
    $('hardware').setAttribute('aria-pressed',mode==='hardware');
    $('precision').setAttribute('aria-pressed',mode==='precision');
    showOptions();
  };
  $('vendor').onchange = $('passing').onchange = showOptions;
  $('options').onchange = e => {
    if (!e.target.matches('.order')) return;
    optionOrder=e.target.value;
    showOptions();
    $('options').querySelector('.order').focus();
  };
  $('tables').onclick = e => {
    const button = e.target.closest('[data-order]');
    if (button) {
      optionOrder=button.dataset.order;
      showOptions();
      $('options').querySelector('[data-field="'+button.dataset.field+'"]').focus();
      return;
    }
    const key = e.target.dataset.key;
    if (key) { $(key).value=e.target.value; change(key); }
  };
  setupNavigation();
  for (const button of document.querySelectorAll('.stepper button')) {
    button.onclick=()=>{
      const slider=$(button.getAttribute('aria-controls'));
      if (button.value==='next') slider.stepUp();
      else slider.stepDown();
      slider.dispatchEvent(new Event('input'));
    };
  }
  $('summaryLink').onclick=e=>{
    e.preventDefault();
    const target=document.querySelector(e.currentTarget.hash);
    target.focus({preventScroll:true});
    target.scrollIntoView({block:'center'});
  };
  new IntersectionObserver(([entry])=>{
    $('summaryLink').hidden=entry.boundingClientRect.bottom>0 || $('dashboard').hidden;
  }).observe(document.querySelector('.hero'));
  $('menu').onclick = () => menu(true);
  $('scrim').onclick = () => menu(false);
  document.addEventListener('keydown',e => {
    if ($('scrim').hidden || document.querySelector('dialog[open]')) return;
    if (e.key==='Escape') { menu(false); return; }
    if (e.altKey || e.metaKey || e.ctrlKey) return;
    const items=[...$('rail').querySelectorAll('button:not(:disabled)')].filter(b=>b.getClientRects().length);
    const i=items.indexOf(document.activeElement);
    if (e.key==='Tab') {
      if (i<0 || i===(e.shiftKey ? 0 : items.length-1)) {
        e.preventDefault();
        items[e.shiftKey ? items.length-1 : 0].focus();
      }
      return;
    }
    const target={ArrowDown:(i+1)%items.length, ArrowUp:(i+items.length-1)%items.length, Home:0, End:items.length-1}[e.key];
    if (Number.isInteger(target)) {
      e.preventDefault();
      items[target].focus();
    }
  });
  matchMedia('(max-width:1150px)').onchange = () => { if (!$('scrim').hidden) menu(false); };
  $('version').textContent = session.Version;

  $('reset').onclick = () => {baseline=null; state=structuredClone(session.Initial); setControls(); update();};
  $('pin').onclick = () => {baseline=structuredClone(state); update();};
  $('restore').onclick = () => {state=structuredClone(baseline); setControls(); update();};
  $('unpin').onclick = () => {baseline=null; update();};
  $('help').onclick = () => $('guide').showModal();
  $('close').onclick = () => $('guide').close();
  setupTransfer();
  new ResizeObserver(() => requestAnimationFrame(() => chart())).observe($('graph'));
  analysis = initial;
  const isTeam=response.headers.get('X-Kvgate-Team')==='1';
  if (isTeam) {
    const styles = new Promise((resolve,reject) => {
      const link = document.createElement('link');
      link.rel = 'stylesheet';
      link.href = '/team.css';
      link.onload = resolve;
      link.onerror = () => reject(Error('Could not load project styles.'));
      document.head.append(link);
    });
    await Promise.all([styles, import('/team.js')]);
    window.setupTeam();
  }
  setupWorkspace();
  document.body.classList.remove('starting');
  $('sessionLabel').textContent = isTeam?'Team session':['localhost','127.0.0.1','[::1]'].includes(location.hostname) ? 'Local session' : 'Planner online';
  render(initial);
  readShare();
}
init().catch(e => {
  document.body.classList.add('starting');
  $('sessionLabel').textContent = 'Unavailable';
  $('startupDetail').textContent = e.message;
  $('startupError').hidden = false;
  $('retry').onclick = () => location.reload();
}).finally(endActivity);
