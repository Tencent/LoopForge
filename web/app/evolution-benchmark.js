// This panel reads immutable snapshots and existing replays. It never starts
// an execution or changes a proposal's release state.
function evoBenchmarkButton(settings, available) {
  if (!settings) return;
  let button = $('#evoBenchmarkOpen');
  if (!button) {
    button = document.createElement('button');
    button.type = 'button';
    button.id = 'evoBenchmarkOpen';
    button.className = 'kb-btn';
    button.onclick = evoBenchmarkOpen;
    settings.before(button);
  }
  button.innerHTML = evoIcon('chart') + lfT('项目评测', 'Benchmarks');
  button.hidden = !available || !evoProjectId();
}

function evoBenchDuration(ms) {
  if (!Number.isFinite(ms)) return '—';
  if (ms < 1000) return ms + ' ms';
  if (ms < 60000) return (ms / 1000).toFixed(1) + ' s';
  if (ms < 3600000) return (ms / 60000).toFixed(1) + ' min';
  return (ms / 3600000).toFixed(1) + ' h';
}

function evoBenchTable(data) {
  const compare = !!data.proposalId;
  const columns = compare ? [data.before, data.after] : [data.baseline];
  const ratio = (n,d) => d ? `${Math.round(100*n/d)}% (${n}/${d})` : '—';
  const time = (ms,n) => n ? `${evoBenchDuration(ms)} · n=${n}` : '—';
  const effort = (x,k) => x.effortSamples ? `${x[k]} min · n=${x.effortSamples}` : '—';
  const rows = [
    [lfT('人工配置合计','Setup effort'), x => effort(x,'setupMinutes')],
    [lfT('人工维护合计','Maintenance effort'), x => effort(x,'maintenanceMinutes')],
    [lfT('人工处理合计','Hands-on work'), x => effort(x,'handlingMinutes')],
    [lfT('成功运行','Successful runs'), x => ratio(x.succeeded, x.runs)],
    [lfT('验收通过','Accepted'), x => ratio(x.accepted, x.checked)],
    [lfT('首次验收通过','First pass'), x => ratio(x.firstPass, x.checked)],
    [lfT('返工次数','Reworks'), x => x.reworks],
    [lfT('打回 / 人工决策','Rejected / human decisions'), x => x.rejections + ' / ' + x.decisions],
    [lfT('人工审批等待合计','Total approval wait'), x => time(x.approvalWaitMs, x.waitSamples)],
    [lfT('运行周期中位数','Median elapsed time'), x => time(x.medianCycleMs, x.cycleSamples)],
    [lfT('确认至合并中位数','Median time to merge'), x => time(x.medianMergeMs, x.mergeSamples)],
    [lfT('单次成功成本','Cost per success'), x => x.costPerSuccess == null ? '—' : (x.estimated ? '≈ ' : '') + '$' + x.costPerSuccess.toFixed(4)],
    [lfT('已计价 / 含估算','Priced / estimated'), x => x.priced + ' / ' + x.estimated],
    [lfT('Review 发现数','Review findings'), x => x.findings],
    [lfT('交付产物数','Artifacts'), x => x.artifacts],
    [lfT('平均过程评分','Mean process score'), x => x.score?.toFixed(1) ?? '—']
  ];
  if (!columns[0]?.runs) return '';
  return `<table><thead><tr><th scope="col">${compare?lfT('仅完整配对','Matched only'):lfT('全部样本','All samples')}</th>
    <th scope="col">${lfT('历史运行','Historical')} · ${columns[0].runs}</th>
    ${compare?`<th scope="col">${lfT('候选回放','Replay')} · ${columns[1].runs}</th>`:''}
    </tr></thead><tbody>${rows.map(([label,read])=>`<tr><th scope="row">${label}</th>${columns.map(x=>`<td>${escapeHTML(String(read(x)))}</td>`).join('')}</tr>`).join('')}</tbody></table>`;
}

function evoBenchEvidence(runId, result) {
  const status = result.status==='succeeded'?lfT('成功','Succeeded'):lfT('失败','Failed');
  const accepted = result.checks ? result.passedChecks+'/'+result.checks : lfT('无适用规则','No applicable checks');
  const extra = result.evaluation == null ? '' : ` · ${lfT('AI 参考分','AI reference')} ${result.evaluation}`;
  return `<div class="eb-run"><b>${status}</b> · ${evoRunLink(runId)} · ${lfT('验收','Checks')} ${accepted}
    · ${lfT('返工','Reworks')} ${result.reworks} · ${lfT('打回','Rejected')} ${result.rejections}
    · ${lfT('产物','Artifacts')} ${result.artifacts} · ${evoBenchDuration(result.cycleMs)}${extra}
    ${result.effort?`<div>${lfT('人工记录（分钟）','Recorded effort (min)')} · ${lfT('配置','Setup')} ${result.effort.setup} · ${lfT('维护','Maintenance')} ${result.effort.maintenance} · ${lfT('处理','Handling')} ${result.effort.handling}</div>`:''}
    ${(result.evidence||[]).map(line=>`<div>${escapeHTML(line)}</div>`).join('')}</div>`;
}

function evoBenchReport(data) {
  const matched = new Map((data.pairs||[]).map(pair => [pair.sourceId, pair]));
  return `<div class="eb-report-head"><b>v${data.version} · ${escapeHTML(data.name)}</b>
    <span>${data.examples.length} ${lfT('条样本','runs')} · ${data.checks} ${lfT('条规则','rules')} · ${escapeHTML(data.scorer)} / ${escapeHTML(data.policyHash.slice(0,10))}</span></div>
    ${data.assessment?`<p class="eb-note">${escapeHTML(data.assessment)}</p>`:''}
    ${evoBenchTable(data)}
    <details><summary>${lfT('如何解读这些数字','How to read these numbers')}</summary>
    <p>${lfT('首次通过要求运行成功、全部适用验收项通过，且无重试、返工或打回。验收比例只统计有适用规则的样本。AI 评分仅供参考。','First pass requires a successful run, all applicable checks passed, and no rework, retries or rejections. Rates exclude runs without applicable checks. AI evaluations are for reference only.')}</p>
    <p>${lfT('人工等待从请求审批计至决策，无法推算实际工时。合并周期从需求确认回写计至已合并需求完成，仅统计有记录的样本。n 表示有效样本数。','Approval wait measures time to a decision. Merge time spans confirmation write-back to closure of a merged issue. n is the observed sample size.')}</p>
    <p>${lfT('单次成功成本包含失败开销，≈ 表示含估算。缺少记录或计价不全时以 — 表示。回放不会产生真实的合并记录。','Cost per success includes failed runs. ≈ includes estimates. A dash marks missing or incomplete data. Replays do not create real merges.')}</p></details>
    <h3>${lfT('逐条查看证据','Run evidence')}</h3>
    ${data.examples.map(item=>{
      const pair=matched.get(item.runId);
      return `<details><summary>${escapeHTML(item.issueId)} · LOOP v${item.workflowVersion} · ${item.outcome.status==='failed'?lfT('失败','Failed'):lfT('成功','Succeeded')}${pair?.reason?` · ${escapeHTML(pair.reason)}`:''}</summary>
        ${evoBenchEvidence(item.runId,item.outcome)}
        ${pair?.outcome?`<div class="eb-ref">${lfT('候选回放','Replay')}${evoBenchEvidence(pair.candidateId,pair.outcome)}</div>`:''}
      </details>`;
    }).join('')}`;
}

function evoBenchBuilder(index, writable) {
  if (!writable) return '';
  if (!index.runs?.length) return `<p class="eb-note">${lfT('当前流程暂无可选样本。请先在需求中运行一次此 LOOP，成功和失败都可以纳入评测。','No runs yet. Run this LOOP on an issue first. Successful and failed runs are both eligible.')}</p>`;
  const fields = [['setup',lfT('配置','Setup')],['maintenance',lfT('维护','Maintenance')],['handling',lfT('处理','Handling')]];
  return `<details class="eb-builder" ${index.versions?.length?'':'open'}>
    <summary>${lfT('建立样本版本','Create a sample version')} · v${(index.versions?.[0]?.version||0)+1}</summary>
    <form>
    <p>${lfT('从最近 100 条需求运行中选取 1–30 条，保存当前指标和验收规则。不会触发执行或覆盖旧版本。','Select 1–30 of the last 100 issue runs. This freezes current metrics and rules without running workflows or replacing earlier versions.')}</p>
    ${!index.checks?`<p class="eb-note">${lfT('尚无验收规则。此版本只能观察运行指标，无法判断是否达标。','No active rules. This version can only track operational metrics.')}</p>`:''}
    <label>${lfT('版本名称','Version name')}<input name="name" required maxlength="100" placeholder="${lfT('例如，支付流程首轮回归','Example: payments regression')}"></label>
    <div class="eb-runs">${index.runs.map(r=>`<div class="eb-entry"><label><input type="checkbox" name="run" value="${escapeHTML(r.runId)}"><span>${escapeHTML(r.title||r.issueId)}
      <small>${escapeHTML(r.runId)} · LOOP v${r.version}</small></span><b>${r.status==='failed'?lfT('失败','Failed'):lfT('成功','Succeeded')}</b></label>
      <details hidden><summary>${lfT('记录实际工时（可选）','Record effort (optional)')}</summary>
        <small>${lfT('按人分钟填写，不含等待。未参与的环节填 0，未记录时全部留空。','Enter person-minutes excluding wait time. Use 0 for no work or leave all blank if unknown.')}</small>
        <div class="eb-effort">${fields.map(([k,label])=>`<label>${label}<input type="number" data-effort="${k}" disabled min="0" max="525600" step="1" inputmode="numeric" placeholder="min"></label>`).join('')}</div>
      </details></div>`).join('')}</div>
    <div class="eb-save"><output>0 / 30</output><button type="submit" class="kb-btn primary" disabled>${lfT('保存新版本','Save version')}</button></div>
    <div role="alert"></div></form></details>`;
}

function evoBenchmarkOpen(workflowId) {
  const projectId = evoProjectId();
  if (!projectId) return;
  const flows = new Map();
  for (const sop of evo.overview?.sops || []) {
    if (sop.workflowId) flows.set(sop.workflowId, sop.workflowName || sop.workflowId);
  }
  for (const wf of state.data?.workflows || []) {
    if (wf.id && (wf.generic || wf.shared || wf.projectId===projectId)) flows.set(wf.id, wf.name||wf.id);
  }
  const seq = evoDrawerOpen(lfT('项目交付评测','Project benchmarks'),
    lfT('固定一批真实需求，评估候选流程能否试用。','Compare candidate replays against the same issue runs.'),
    '<section id="evoBenchmarkPanel"></section>', '', {wide:true});
  const host = $('#evoBenchmarkPanel');
  if (!host) return;
  if (!flows.size) {
    host.textContent = lfT('当前项目暂无流程。先从需求选择一条 LOOP 并完成一次交付。','Select a LOOP on an issue and finish a run to start collecting samples.');
    return;
  }
  const option = (value,label) => `<option value="${escapeHTML(String(value))}">${escapeHTML(label)}</option>`;
  host.innerHTML = `<div class="eb-scope"><label>LOOP<select name="workflow">${Array.from(flows,([id,label])=>option(id,label)).join('')}</select></label>
    <button type="button" class="kb-btn">${lfT('刷新','Refresh')}</button></div><div class="eb-content"></div>`;
  const workflow = host.querySelector('select');
  if (flows.has(workflowId)) workflow.value = workflowId;
  const refresh = host.querySelector('button');
  const content = host.querySelector('.eb-content');
  const writable = issueProjectWritable(projectId);
  const base = '/api/evolution/benchmarks';
  const params = extra => new URLSearchParams({projectId,workflowId:workflow.value,...extra});
  let generation = 0, reading, saving = false;
  const active = (token) => host.isConnected && token===generation && evoDrawerLive(seq) && projectId===evoProjectId();
  async function load(target,url,render) {
    if (saving) return;
    const token = ++generation;
    reading?.abort();
    reading = new AbortController();
    target.innerHTML = `<p role="status">${lfT('正在读取评测记录…','Loading benchmarks…')}</p>`;
    try {
      const data = await api(url, {signal:reading.signal});
      if (active(token)) render(data);
    } catch (err) {
      if (!active(token)) return;
      target.innerHTML = `<p role="alert">${escapeHTML(err.message)}</p><button class="kb-btn" type="button">${lfT('重试','Retry')}</button>`;
      target.querySelector('button').onclick = () => load(target,url,render);
    }
  }
  function showIndex(index) {
    const versions = index.versions||[], candidates = index.candidates||[];
    content.innerHTML = evoBenchBuilder(index,writable);
    if (versions.length) {
      content.insertAdjacentHTML('beforeend',`<div class="eb-filters">
        <label>${lfT('样本版本','Sample version')}<select name="version">${versions.map(v=>option(v.version, `v${v.version} · ${v.name} (${v.samples})`)).join('')}</select></label>
        <label>${lfT('对比提案','Compare proposal')}<select name="proposal" ${candidates.length?'':'disabled'}>
        ${option('',candidates.length?lfT('只看历史表现','Historical only'):lfT('暂无候选提案','No proposals yet'))}
        ${candidates.map(p=>option(p.id,p.title||p.id)).join('')}</select></label></div>
        <section class="eb-report" aria-live="polite"></section>`);
      const version = content.querySelector('[name=version]');
      const proposal = content.querySelector('[name=proposal]');
      const report = content.querySelector('.eb-report');
      const update = () => load(report,base+'/report?'+params({version:version.value,proposalId:proposal.value}),data=>{
        report.innerHTML = evoBenchReport(data);
      });
      version.onchange = proposal.onchange = update;
      update();
    } else if (!writable) {
      content.innerHTML = `<p>${lfT('此流程暂无评测版本，可请项目维护者创建。','Ask a project maintainer to create the first benchmark.')}</p>`;
    }
    const form = content.querySelector('form');
    if (!form) return;
    const submit = form.querySelector('[type=submit]');
    const alertBox = form.querySelector('[role=alert]');
    const selected = () => new FormData(form).getAll('run');
    const name = () => form.elements.namedItem('name').value.trim();
    function validate() {
      const count = selected().length;
      submit.disabled = saving || !name() || count===0 || count>30;
      form.querySelector('output').textContent = `${count} / 30`;
      alertBox.textContent = count>30 ? lfT('最多可选择 30 条运行。','Select at most 30 runs.') : '';
    }
    form.oninput = event => {
      const entry = event.target.closest('.eb-entry');
      if (entry) {
        const details = entry.querySelector('details');
        const inputs = [...details.querySelectorAll('input')];
        details.hidden = !entry.querySelector('[name=run]').checked;
        const started = inputs.some(input=>input.value!=='' || input.validity.badInput);
        inputs.forEach(input=>{
          input.disabled = details.hidden;
          input.required = !details.hidden && started;
        });
      }
      validate();
    };
    form.addEventListener('invalid',event=>{
      const row = event.target.closest('.eb-entry details');
      if (row) row.open = true;
    },true);
    form.onsubmit = async event => {
      event.preventDefault();
      if (saving || !active(generation) || submit.disabled) return;
      const token = generation;
      const effort = Object.create(null);
      for (const box of form.querySelectorAll('[name=run]:checked')) {
        const inputs = [...box.closest('.eb-entry').querySelectorAll('[data-effort]')];
        if (inputs.every(input=>input.value!=='')) {
          effort[box.value] = Object.fromEntries(inputs.map(input=>[input.dataset.effort,input.valueAsNumber]));
        }
      }
      const body = JSON.stringify({name:name(),runIds:selected(),effort,baseVersion:versions[0]?.version||0});
      const control = new AbortController();
      const timeout = setTimeout(()=>control.abort(), 30000);
      saving = true;
      const controls = [...host.querySelectorAll('select,input,button')].filter(el=>!el.disabled);
      controls.forEach(el=>el.disabled=true);
      submit.textContent = lfT('保存中…','Saving…');
      alertBox.textContent = '';
      try {
        await api(base+'?'+params({}),{method:'POST',body,signal:control.signal});
      } catch (err) {
        if (active(token)) alertBox.textContent = control.signal.aborted
          ? lfT('保存结果未知，先刷新查看版本。','Refresh to check whether the version was saved.') : err.message;
        return;
      } finally {
        clearTimeout(timeout);
        saving = false;
        controls.forEach(el=>el.disabled=false);
        submit.textContent = lfT('保存新版本','Save version');
      }
      if (active(token)) reload();
    };
  }
  const reload = () => load(content,base+'?'+params({}),showIndex);
  workflow.onchange = refresh.onclick = reload;
  reload();
}
