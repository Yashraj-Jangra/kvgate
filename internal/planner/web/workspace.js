'use strict';

// Only validated analyses enter the tab's undo stack.
const saved = [], timeline = [];
let cursor = -1, section = 'plan';
const escapeText = value => String(value).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
const modelName = scenario => scenario.Upload ? 'Imported model' : session.Models[scenario.Model].Name;
const headings = {
  calibration:['Calibration','Compare memory predictions with recorded measurements.'],
  simulator:['Workload simulator','Replay synthetic bursts or a numeric trace against the selected hardware.'],
  optimize:['Optimize','Rank hardware options that meet the current constraints.'],
  settings:['Settings','Adjust this workspace and preview status illustrations.'],
  explorer:['Model explorer','Select a model to inspect its attention and cache layout.'],
  overview:['Overview','Find the workload boundary and inspect memory on each device.'],
  plan:['Memory planner','Size your model, cache and workload before deployment.'],
  compare:['Compare plans','Check changes against a reference and try other weight formats.'],
  devices:['Hardware','Check the current workload against each GPU budget.'],
  saved:['Saved plans','Named snapshots stay in this tab until you reload.'],
  history:['History','Restore any of the last 40 valid configurations in this tab.']
};

function navigate(id) {
  section = id;
  document.body.dataset.workspace=id;
  if (id==='team') window.refreshTeam();
  if (!$('scrim').hidden) menu(false);
  for (const button of document.querySelectorAll('nav button')) {
    button.classList.toggle('active',button.id===id);
    if (button.id===id) button.setAttribute('aria-current','page');
    else button.removeAttribute('aria-current');
  }
  $('current').textContent=$(id).textContent;
  [$('title').textContent,$('subtitle').textContent]=headings[id];
  document.title=$('title').textContent+' · kvgate';
  $('dashboard').hidden=id!=='plan';
  $('tables').hidden=!['devices','compare'].includes(id);
  $('library').hidden=!['saved','compare','history'].includes(id);
  if (!$('tables').hidden) $(id==='devices'?'hardware':'precision').click();
  drawLibrary();
  showPanel();
  chart();
  if (!document.body.classList.contains('starting')) $('title').focus();
}

function record() {
  const key = JSON.stringify([state,baseline]);
  if (timeline[cursor]?.key!==key) {
    timeline.splice(cursor+1);
    timeline.push({key,scenario:structuredClone(state),base:structuredClone(baseline),r:result});
    if (timeline.length>40) timeline.shift();
    cursor=timeline.length-1;
  }
  $('undo').disabled=cursor<=0;
  $('redo').disabled=cursor>=timeline.length-1;
  drawLibrary();
  showPanel();
}

function jump(index) {
  if (!timeline[index]) return;
  cursor=index;
  baseline=structuredClone(timeline[index].base);
  loadScenario(timeline[index].scenario);
}
function loadScenario(scenario) {
  state=structuredClone(scenario);
  setControls();
  return update();
}

function drawLibrary() {
  if ($('library').hidden || !result) return;
  const past=section==='history', compare=section==='compare';
  const ref=analysis.Diff?.base || result;
  const items=past?timeline.map((item,i)=>({...item,name:'Edit '+(i+1),i})).reverse():saved.map((item,i)=>({...item,i}));
  if (compare) {
    items.unshift({name:'Current',scenario:state,r:result});
    if (baseline && analysis.Diff) items.unshift({name:'Pinned',scenario:baseline,r:ref});
  }
  const rows=items.map(({name,r,scenario,i})=>{
    const values=[
      ['Model',modelName(scenario),modelName(baseline || state)],
      ['Hardware',r.gpu_count+' × '+r.gpu_label,ref.gpu_count+' × '+ref.gpu_label],
      ['Weights / KV',r.weight_dtype+' / '+r.kv_dtype,ref.weight_dtype+' / '+ref.kv_dtype],
      ['Context',fmt(r.max_model_len),fmt(ref.max_model_len)],
      ['Requests',fmt(r.concurrency),fmt(ref.concurrency)]
    ];
    const delta=r.peak_vram_gib-ref.peak_vram_gib;
    const actions=i==null?'':`<button class="border" data-load="${i}">Restore</button>`+
      (past?'':`<button data-pin="${i}">Pin</button><button data-remove="${i}" aria-label="Delete plan ${i+1}">Delete</button>`);
    return `<section class="snapshot">
      <div class="head"><h3>${escapeText(name)}</h3><span class="badge ${r.passed?'':'fail'}">${icon(r.passed?'pass':'fail')}${r.passed?'Pass':'Fail'}</span></div>
      <strong>${r.peak_vram_gib.toFixed(2)} GiB</strong> <b class="delta">${signed(delta)} GiB</b>
      <dl>${values.map(([key,v,b])=>`<div class="${v!==b?'changed':''}"><dt>${key}</dt><dd>${escapeText(v)}</dd></div>`).join('')}</dl>
      ${(r.findings||[]).map(f=>'<p>'+escapeText(f.message)+'</p>').join('')}
      <div>${actions}</div></section>`;
  });
  $('library').innerHTML=`<div class="head"><h2>${past?'Recent edits':compare?'Plan comparison':'Saved plans'}</h2><button data-save>Save plan</button></div>
    <p>Individual gates · Differences from ${baseline?'pinned':'current'} plan. Baseline growth is checked separately above.</p>
    <div class="plans">${rows.join('') || '<div class="emptyPlans"><img src="/poses.svg#empty" width="132" alt=""><h3>No plans saved yet</h3><p>Save the current workload here to compare it later in this tab.</p><button class="border" data-save>Save current plan</button></div>'}</div>`;
}

function setupWorkspace() {
  document.querySelectorAll('nav button').forEach(el=>el.onclick=()=>navigate(el.id));
  $('rank').onchange=$('int8').onchange=showPanel;
  setupSimulation();
  setupCalibration();
  commands();
  $('undo').onclick=()=>jump(cursor-1);
  $('redo').onclick=()=>jump(cursor+1);
  $('save').onclick=()=>{
    $('name').value=modelName(state)+' · '+result.concurrency+' requests';
    $('naming').showModal();
    $('name').select();
  };
  $('saveForm').onsubmit=e=>{
    e.preventDefault();
    if (!$('name').value.trim() || $('pin').disabled) return;
    saved.unshift({...timeline[cursor],name:$('name').value.trim()});
    $('naming').close();
    navigate('saved');
  };
  $('library').onclick=e=>{
    const d=e.target.dataset;
    if (d.save!=null) $('save').click();
    if (d.remove!=null && confirm('Delete “'+saved[+d.remove].name+'” from this tab?')) {
      saved.splice(+d.remove,1);
      drawLibrary();
      $('library').querySelector('button').focus();
    }
    if (d.pin!=null) { baseline=structuredClone(saved[+d.pin].scenario); update(); navigate('compare'); }
    if (d.load!=null) {
      if (section==='history') jump(+d.load);
      else loadScenario(saved[+d.load].scenario);
      navigate('plan');
    }
  };
  document.querySelectorAll('[data-dismiss]').forEach(b=>b.onclick=()=>b.closest('dialog').close());
  document.addEventListener('keydown',e=>{
    if (document.querySelector('dialog[open]') || !(e.ctrlKey||e.metaKey) || e.target.matches('input,select,textarea')) return;
    if (e.key.toLowerCase()==='z') {
      e.preventDefault();
      $(e.shiftKey?'redo':'undo').click();
    }
  });
  navigate('plan');
}
