'use strict';

// Keep the trace out of snapshots, shared URLs and static plan exports.
let traceData=null, simTimer, simID=0, latestRun;
const simLabels={
 seed:'Seed',count:'Requests',spike:'Burst / step',batch:'Batch limit',steps:'Steps',
 turns:'Turns / session',prefix:'Shared tokens',prompt_min:'Min input',prompt_max:'Max input',
 output_min:'Min output',output_max:'Max output',queue:'Queue slots',decode:'Tokens / step',
 fragment_pct:'Fragmentation %',retain:'Retain steps'
};
const generatorKeys=new Set(['seed','count','spike','turns','prefix','prompt_min','prompt_max','output_min','output_max']);
function fieldsFor(id,defaults) {
  $(id).innerHTML=Object.entries(defaults).map(([k,v])=>
    `<label>${simLabels[k]}<input name="${k}" type="number" step="${k==='fragment_pct'?'any':1}" min="0" value="${v}" required></label>`).join('');
}
function setupSimulation() {
  setupCosts();
  $('editCosts').onclick=()=>{
    $('priceSetup').open=true;
    $('costForm').elements.rental_per_hour.focus();
  };
  fieldsFor('coreFields',{seed:42,count:60,spike:6,batch:16,steps:96});
  fieldsFor('lengthFields',{turns:2,prefix:128,prompt_min:256,prompt_max:2048,output_min:32,output_max:384});
  fieldsFor('cacheFields',{queue:64,decode:32,fragment_pct:0,retain:4});
  $('workload').oninput=queueReplay;
  $('workload').onsubmit=e=>{e.preventDefault();queueReplay();};
  $('loadTrace').onclick=()=>$('traceFile').click();
  $('traceFile').onchange=async e=>{
    const file=e.target.files[0];
    e.target.value='';
    if (!file) return;
    try {
      if (file.size>65536) throw Error('Maximum trace size is 64 KiB.');
      const rows=JSON.parse(await file.text());
      const keys=['arrival','prompt','output','session','prefix_id','prefix'];
      if (!Array.isArray(rows)||!rows.length||rows.length>512||!rows.every(row=>
        row&&Number.isInteger(row.prompt)&&Number.isInteger(row.output)&&
        Object.entries(row).every(([k,v])=>keys.includes(k)&&Number.isSafeInteger(v)))) {
        throw Error('Choose an array of 1–512 numeric requests. Prompt text is never accepted.');
      }
      useTrace(rows);
    } catch(err) {simError('Trace was not loaded. '+err.message);}
  };
  $('seeded').onclick=()=>useTrace(null);
  $('simStep').oninput=inspectStep;
  $('scrub').onpointermove=e=>{if (e.pointerType==='mouse'||e.buttons) scrubStep(e);};
  $('scrub').onclick=scrubStep;
  $('simExport').onclick=()=>{
    if (!latestRun) return;
    const a=document.createElement('a');
    a.href=URL.createObjectURL(new Blob([JSON.stringify(latestRun,null,2)],{type:'application/json'}));
    a.download='kvgate-simulation.json';
    a.click();
    setTimeout(()=>URL.revokeObjectURL(a.href),5000);
  };
}
function useTrace(rows) {
  traceData=rows;
  $('seeded').hidden=!rows;
  $('traceInfo').textContent=rows?rows.length+' numeric requests loaded. Report JSON includes this trace.':'Synthetic turns arrive in bursts. Only send numeric JSON traces to a trusted planner server.';
  for (const k of generatorKeys) $('workload').elements[k].parentElement.hidden=!!rows;
  queueReplay();
}
function simError(text) {
  $('simMessage').textContent=text;
  $('simMessage').className='problem';
}
function queueReplay() {
  const id=++simID,rev=pending;
  clearTimeout(simTimer);
  if (section!=='simulator') return;
  $('simResults').hidden=true;
  latestRun=null;
  $('simMessage').className='';
  $('simMessage').textContent='';
  const input={profile:{},generator:{}};
  for (const el of $('workload').elements) {
    if (traceData&&generatorKeys.has(el.name)) continue;
    if (!el.validity.valid) return simError('Check '+simLabels[el.name]+'.');
    input[generatorKeys.has(el.name)?'generator':'profile'][el.name]=el.type==='checkbox'?el.checked:Number(el.value);
  }
  if (traceData) input.trace=traceData;
  try { pricingInput(input); } catch(e) { simError(e.message); return; }
  const current=()=>id===simID&&rev===pending&&section==='simulator';
  simTimer=setTimeout(async()=>{
    const delay=setTimeout(()=>{if(current()) $('simMessage').textContent='Replaying workload…';},180);
    try {
      const response=await post('simulate',{Base:undefined,Experiment:input});
      const run=await response.json();
      if (!current()) return;
      $('simMessage').textContent='';
      latestRun=run;
      drawReplay(run);
      $('simResults').hidden=false;
    } catch(err) {if(current()) simError(err.message);}
    finally {clearTimeout(delay);}
  },140);
}

function simTable(head,rows) {
  return `<table><thead><tr>${head.map(h=>'<th scope="col">'+h+'</th>').join('')}</tr></thead><tbody>`+
    rows.map(row=>'<tr>'+row.map(v=>'<td>'+escapeText(v)+'</td>').join('')+'</tr>').join('')+'</tbody></table>';
}

function drawReplay(run) {
  drawCosts(run);
  const a=run.replay,points=a.timeline;
  $('simPeak').textContent=a.peak_gib.toFixed(3);
  $('simGate').className='badge'+(run.passed?'':' fail');
  $('simGate').textContent=run.passed?'Simulation passed':'Simulation failed';
  const causes=[];
  if (a.memory.fixed_over_limit) causes.push('Weights and buffers exceed the device limit.');
  if (a.too_large) causes.push(a.too_large+' exceed the context or cache limit.');
  if (a.queue_full) causes.push(a.queue_full+' rejected by the queue limit.');
  if (a.unfinished) causes.push(a.unfinished+' unfinished. Try more steps.');
  if (run.costs.some(c=>c.over_budget)) causes.push('Rental exceeds a budget. Review monthly costs.');
  $('simCause').hidden=!causes.length;
  $('simCause').textContent=causes.join(' ');
  $('simStats').innerHTML=[['Completed',a.finished+'/'+run.requests],['Max blocked',a.max_blocked],['Rejected',a.rejected],['Preemptions',a.preempted]]
    .map(([label,value])=>`<div><small>${label}</small><b>${value}</b></div>`).join('');
  const tracks=[
    ['peak_gib','Peak memory','GiB','var(--blue)',a.memory.fixed_gib,a.peak_gib],
    ['blocked','Blocked requests','','var(--capacity)',0,a.max_blocked],
    ['cache_pct','Cache pressure','%','var(--green)',0,100]
  ];
  $('scrub').innerHTML=tracks.map(([key,name,unit,color,base,top])=>{
    const y=p=>99-96*(p[key]-base)/(top-base||1);
    const line=points.map((p,i)=>`V${y(p).toFixed(2)}H${i+1}`).join('');
    return `<div class="head"><b>${name}</b><span>${fmt(base)} – ${fmt(top)} ${unit}</span></div>
      <svg viewBox="0 0 ${points.length} 100" preserveAspectRatio="none" aria-hidden="true">
       <path d="M0 99${line}V100H0Z" fill="${color}" opacity=".17"/>
       <path d="M0 ${y(points[0])}${line}" stroke="${color}" stroke-width="2" vector-effect="non-scaling-stroke" fill="none"/>
       <line y2="100" class="playhead"/>
      </svg>`;
  }).join('');
  $('simStep').max=points.length-1;
  $('simStep').value=points.findIndex(p=>p.peak_gib===a.peak_gib);
  inspectStep();
  $('simRows').innerHTML=simTable(['Step','Peak GiB','Active','Blocked','Cache %','Rejected','Preempted','Evicted'],
    points.map(p=>[p.step,p.peak_gib.toFixed(3),p.active,p.blocked,fmt(p.cache_pct),p.rejected,p.preempted,p.evicted]));
  $('simWeights').textContent=(run.quantized_weight_savings_gib==null?'':run.input.quantize.toUpperCase()+' GPU weight savings '+fmt(run.quantized_weight_savings_gib)+' GiB. ')+'Workload gates only. Verify engine support and quality separately.';
  $('simAlternatives').innerHTML=simTable(['Change','Peak GiB','Completed','Max blocked','Gate'],
    run.sensitivity.map(s=>[s.name,s.peak_gib.toFixed(3),s.finished,s.max_blocked,s.passed?'Pass':'Fail']));
  $('simNotes').innerHTML=[...run.assumptions,
    `GPU #${a.memory.limiting_device} limits cache to ${fmt(a.memory.usable_cache_gib)} GiB. Overhead ${fmt(run.buffer_gib)} GiB including ${fmt(run.fixed_buffer_gib)} GiB + ${run.buffer_pct}% and extras.`,
    `${fmt(run.params_b)}B parameters (${run.params_estimated?'estimated':'provided'}). ${run.engine}, ${run.block_size} tokens per block.`]
    .map(v=>'<li>'+escapeText(v)+'</li>').join('');
}
function scrubStep(e) {
  if (!latestRun) return;
  const box=$('scrub').getBoundingClientRect();
  $('simStep').value=Math.floor((e.clientX-box.left)/box.width*latestRun.replay.timeline.length);
  inspectStep();
}
function inspectStep() {
  if (!latestRun) return;
  const slider=$('simStep'),i=+slider.value,p=latestRun.replay.timeline[i];
  slider.style.setProperty('--progress',100*i/(+slider.max||1)+'%');
  for (const l of $('scrub').querySelectorAll('line')) {
    l.setAttribute('x1',i+.5);
    l.setAttribute('x2',i+.5);
  }
  $('inspectStep').innerHTML=`<b>Step ${i}</b><span>${p.peak_gib.toFixed(3)} GiB</span><span>${p.active} active</span><span>${p.blocked} blocked</span><span>${fmt(p.cache_pct)}% cache</span>`;
  slider.setAttribute('aria-valuetext',Array.from($('inspectStep').children,c=>c.textContent).join(', '));
}
