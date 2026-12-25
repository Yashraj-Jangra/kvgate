'use strict';

function commands() {
  const list=[
    ...Object.keys(headings).map(k=>[$(k).textContent,()=>navigate(k)]),
    ...['pin','save','import','export','undo','redo','reset','help'].map(k=>[$(k).getAttribute('aria-label') || $(k).textContent+' plan',()=>$(k).click()]),
    ...session.Models.map((m,i)=>['Model · '+m.Name,()=>{
      $('model').value=i;
      change('model');
      navigate('plan');
    }]),
    ...analysis.GPUs.map(g=>['GPU · '+gpuName(g),()=>{
      $('GPU').value=g.Name;
      change('GPU');
      navigate('plan');
    }])
  ];
  function filter() {
    const q=$('query').value.trim().toLowerCase();
    const items=list.filter(([name])=>name.toLowerCase().includes(q));
    $('matches').replaceChildren(...items.map(([name,run])=>{
      const el=document.createElement('button');
      el.textContent=name;
      el.onclick=()=>{$('palette').close(); run();};
      return el;
    }));
    $('count').textContent=items.length?items.length+' commands':'No matches';
  }
  $('launch').onclick=()=>{
    $('query').value='';
    filter();
    $('palette').showModal();
    $('query').focus();
  };
  $('query').oninput=filter;
  $('palette').onkeydown=e=>{
    if (e.key==='Enter' && e.target===$('query')) $('matches').firstChild?.click();
    if (e.key==='ArrowDown'||e.key==='ArrowUp') {
      e.preventDefault();
      const choices=[$('query'),...$('matches').children];
      const i=choices.indexOf(e.target);
      choices[(i+(e.key==='ArrowDown'?1:-1)+choices.length)%choices.length].focus();
    }
  };
  document.addEventListener('keydown',e=>{
    if (document.querySelector('dialog[open]') || !$('scrim').hidden) return;
    if ((e.key==='/' && !e.target.matches('input,select')) || (e.key.toLowerCase()==='k' && (e.ctrlKey||e.metaKey))) {
      e.preventDefault();
      $('launch').click();
    }
  });
  $('quiet').onchange=()=>document.documentElement.classList.toggle('quiet',$('quiet').checked);
  $('pose').onchange=()=>{
    $('sample').src='/poses.svg#'+$('pose').value;
    $('sampleText').textContent={
      loading:'Checking device budgets…',success:'Within budget',empty:'No saved plans yet',error:'Gate failed · Check the limiting device'
    }[$('pose').value];
  };
  $('pose').onchange();
}
