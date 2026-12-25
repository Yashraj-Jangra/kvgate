'use strict';

function setupCosts() {
  const units=['USD','INR','EUR','GBP'];
  const list=(key,label,items)=>`<label>${label}<select name="${key}">${items.map(([k,v])=>`<option value="${k}">${v}</option>`).join('')}</select></label>`;
  const field=(name,label,value='',type='number')=>`<label>${label}<input type="${type}" name="${name}" value="${value}" ${type==='number'?'step="any" min="0"':''}></label>`;
  $('moneyFields').innerHTML=list('currency','Input currency',units.map(k=>[k,k]))+
    field('rental_per_hour','Rental / hour')+field('hours','Monthly hours',730)+
    field('utilization_pct','Utilization %','25, 50, 90','text')+
    field('hourly_budget','Hourly budget')+field('monthly_budget','Monthly budget')+
    field('purchase','Purchase price')+field('per_kwh','Price / kWh')+
    field('active_watts','Active watts')+field('idle_watts','Idle watts')+
    field('measured_output_tps','Measured output tokens/s')+field('uncertainty_pct','Uncertainty %',10)+
    list('quantize','Compare weights',[['int8','INT8'],['int4','INT4'],['','None']])+
    field('quantized_per_hour','Alternate rental / hour');
  $('fxFields').innerHTML=field('provider','Rate source','','text')+field('rate_date','Rate date','','date')+
    list('display','Display currency',[['','Same as input'],...units.map(k=>[k,k])])+
    field('fx','FX multiplier')+field('fx_source','FX source','','text')+field('fx_date','FX date','','date');
  $('costForm').oninput=queueReplay;
  $('costForm').onsubmit=e=>{e.preventDefault();queueReplay();};
}

function pricingInput(input) {
  const prices={};
  for (const el of $('costForm').elements) {
    if (el.name==='quantize') {input.quantize=el.value;continue;}
    if (!el.validity.valid) throw Error('Check '+el.parentElement.textContent+'.');
    if (el.name==='utilization_pct') {
      const a=el.value.split(',').map(s=>s.trim());
      if (a.some(v=>!v||!Number.isFinite(Number(v)))) throw Error('Enter utilization percentages separated by commas.');
      prices[el.name]=a.map(Number);
    } else if (el.type==='checkbox') prices[el.name]=el.checked;
    else if (el.value!=='') prices[el.name]=el.type==='number'?el.valueAsNumber:el.value.trim();
  }
  input.prices=prices;
}

function drawCosts(run) {
  const info=run.input.prices;
  const amount=v=>v.toLocaleString('en-US',{maximumSignificantDigits:5});
  const range=r=>r?`${amount(r.estimate)} [${amount(r.low)} – ${amount(r.high)}]`:'—';
  const rows=run.costs;
  $('moneyTitle').textContent='Monthly costs · '+run.currency;
  $('moneyBasis').textContent=info.hours+' hours · ±'+info.uncertainty_pct+'% sensitivity · '+
    (info.measured_output_tps?info.measured_output_tps+' measured output tokens/s':'Unit cost requires measured output tokens/s');
  $('rentalRows').innerHTML=simTable(['Busy','Idle hours','Rental','Idle share','Electricity','Budget'],
    rows.map(c=>[c.utilization_pct+'%',fmt(c.idle_hours),c.monthly_rental?amount(c.monthly_rental.estimate):'—',c.idle_rental==null?'—':amount(c.idle_rental),
      c.monthly_electricity?amount(c.monthly_electricity.estimate):'—',
      info.hourly_budget==null&&info.monthly_budget==null?'No limit':!c.hourly_rental?'Unknown':c.over_budget?'Over':'Within']));
  $('costBands').innerHTML=rows.map((c,i)=>`<details ${i===0?'open':''}><summary>${c.utilization_pct}% utilization · estimates and ranges</summary>
    <dl>${[['Rental / hour',c.hourly_rental],['Monthly rental',c.monthly_rental],['Monthly electricity',c.monthly_electricity],['Purchase',c.purchase],
      ['Break-even in months',c.break_even_months],['Rental / million output tokens',c.rental_per_million_output_tokens],
      ['Monthly savings at alternate rate',c.monthly_quantized_savings]].map(([label,v])=>`<div><dt>${label}</dt><dd>${range(v)}</dd></div>`).join('')}</dl>
    ${c.notes.map(v=>'<p>'+escapeText(v)+'</p>').join('')}</details>`).join('');
}
