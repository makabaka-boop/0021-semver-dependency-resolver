const API = '/api/v1';

async function api(path, opts) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...opts,
  });
  let body = null;
  try { body = await res.json(); } catch (e) { body = null; }
  return { status: res.status, body };
}

function esc(s) {
  return String(s).replace(/[&<>"]/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
}

function show(el, msg, ok) {
  el.textContent = msg || '';
  el.className = 'msg ' + (ok ? 'ok' : 'err');
}

async function checkHealth() {
  const el = document.getElementById('health');
  try {
    const r = await fetch('/healthz');
    const b = await r.json();
    if (r.ok && b.status === 'ok') { el.className = 'status ok'; el.textContent = '● 在线'; }
    else { el.className = 'status err'; el.textContent = '离线'; }
  } catch (e) {
    el.className = 'status err'; el.textContent = '离线';
  }
}

async function refreshPackages(q) {
  const url = API + '/packages?limit=200' + (q ? '&q=' + encodeURIComponent(q) : '');
  const { body } = await api(url);
  const list = document.getElementById('pkgList');
  const sel = document.getElementById('verPkg');
  list.innerHTML = '';
  sel.innerHTML = '';
  const items = (body && body.items) || [];
  items.forEach(p => {
    const li = document.createElement('li');
    li.textContent = p.name;
    list.appendChild(li);
    const opt = document.createElement('option');
    opt.value = p.name; opt.textContent = p.name;
    sel.appendChild(opt);
  });
}

document.getElementById('pkgSearch').addEventListener('input', e => refreshPackages(e.target.value.trim()));

document.getElementById('pkgForm').addEventListener('submit', async e => {
  e.preventDefault();
  const name = document.getElementById('pkgName').value.trim();
  const msg = document.getElementById('pkgMsg');
  if (!name) { show(msg, '请填写包名', false); return; }
  const { status, body } = await api(API + '/packages', { method: 'POST', body: JSON.stringify({ name }) });
  if (status === 201 || status === 200) { show(msg, '已登记: ' + name, true); refreshPackages(); }
  else show(msg, (body && body.error && body.error.message) || '登记失败', false);
});

function addDepRow(pkg, constraint) {
  const editor = document.getElementById('depsEditor');
  const row = document.createElement('div');
  row.className = 'dep-row';
  row.innerHTML = `<input type="text" class="dep-pkg" placeholder="依赖包名" value="${esc(pkg||'')}">
    <input type="text" class="dep-constraint" placeholder="约束，如 >=1.0.0" value="${esc(constraint||'')}">
    <button type="button" class="remove-dep">-</button>`;
  row.querySelector('.remove-dep').addEventListener('click', () => row.remove());
  editor.appendChild(row);
}

document.getElementById('addDep').addEventListener('click', () => addDepRow());

document.getElementById('verForm').addEventListener('submit', async e => {
  e.preventDefault();
  const msg = document.getElementById('verMsg');
  const pkg = document.getElementById('verPkg').value;
  const version = document.getElementById('verVersion').value.trim();
  const deps = [];
  document.querySelectorAll('.dep-row').forEach(row => {
    const p = row.querySelector('.dep-pkg').value.trim();
    const c = row.querySelector('.dep-constraint').value.trim();
    if (p && c) deps.push({ package: p, constraint: c });
  });
  if (!pkg || !version) { show(msg, '请填写包名和版本', false); return; }
  const { status, body } = await api(API + `/packages/${encodeURIComponent(pkg)}/versions`, {
    method: 'POST', body: JSON.stringify({ version, dependencies: deps }),
  });
  if (status === 201 || status === 200) show(msg, `已登记 ${pkg}@${version}`, true);
  else show(msg, (body && body.error && body.error.message) || '登记失败', false);
});

document.getElementById('resolveBtn').addEventListener('click', async () => {
  const msg = document.getElementById('resolveResult');
  const tree = document.getElementById('resolveTree');
  let manifest;
  try { manifest = JSON.parse(document.getElementById('manifest').value); }
  catch (e) { show(msg, 'Manifest JSON 格式错误', false); return; }
  const { status, body } = await api(API + '/resolve', { method: 'POST', body: JSON.stringify(manifest) });
  if (status === 200) {
    show(msg, '解析成功 (id=' + body.resolution_id + ')', true);
    let out = '';
    Object.entries(body.resolved || {}).forEach(([k, v]) => { out += `${k} @ ${v}\n`; });
    tree.textContent = out || '(空)';
  } else {
    tree.textContent = '';
    const e = body && body.error;
    show(msg, (e ? e.code + ': ' + e.message : '解析失败'), false);
  }
});

document.getElementById('historyBtn').addEventListener('click', refreshHistory);
async function refreshHistory() {
  const { body } = await api(API + '/resolutions?limit=50');
  const list = document.getElementById('historyList');
  list.innerHTML = '';
  const items = (body && body.items) || [];
  items.forEach(r => {
    const li = document.createElement('li');
    li.textContent = `#${r.id} [${r.status}] ${new Date(r.created_at).toLocaleString()}` + (r.error_code ? ` (${r.error_code})` : '');
    li.addEventListener('click', async () => {
      const d = await api(API + `/resolutions/${r.id}`);
      const detail = document.getElementById('historyDetail');
      const lockfileBtn = document.getElementById('lockfileBtn');
      if (d.status === 200) {
        let itemsTxt = (d.body.items || []).map(i => `  ${i.package_name}@${i.selected_version} [${i.source}]`).join('\n');
        show(detail, `manifest: ${d.body.manifest_json}\nresolved: ${d.body.resolved_json}\nitems:\n${itemsTxt}`, true);
        if (d.body.status === 'success') {
          lockfileBtn.style.display = 'inline-block';
          lockfileBtn.onclick = () => {
            window.location.href = API + `/resolutions/${r.id}/lockfile`;
          };
        } else {
          lockfileBtn.style.display = 'none';
        }
      } else {
        show(detail, '加载详情失败', false);
        lockfileBtn.style.display = 'none';
      }
    });
    list.appendChild(li);
  });
}

checkHealth();
setInterval(checkHealth, 10000);
refreshPackages();
refreshHistory();
refreshOverrides();

async function refreshOverrides() {
  const { body } = await api(API + '/overrides');
  const list = document.getElementById('overrideList');
  list.innerHTML = '';
  const items = (body && body.items) || [];
  items.forEach(o => {
    const li = document.createElement('li');
    li.textContent = `${o.package} -> ${o.version}`;
    const del = document.createElement('button');
    del.textContent = '删除';
    del.addEventListener('click', async () => {
      const { status } = await api(API + `/overrides/${encodeURIComponent(o.package)}`, { method: 'DELETE' });
      if (status === 204) refreshOverrides();
    });
    li.appendChild(del);
    list.appendChild(li);
  });
}

document.getElementById('overrideForm').addEventListener('submit', async e => {
  e.preventDefault();
  const msg = document.getElementById('overrideMsg');
  const pkg = document.getElementById('ovPkg').value.trim();
  const ver = document.getElementById('ovVer').value.trim();
  if (!pkg || !ver) { show(msg, '请填写包名和版本', false); return; }
  const { status, body } = await api(API + '/overrides', { method: 'POST', body: JSON.stringify({ package: pkg, version: ver }) });
  if (status === 201 || status === 200) { show(msg, '已设置覆盖 ' + pkg + '=' + ver, true); refreshOverrides(); }
  else show(msg, (body && body.error && body.error.message) || '设置覆盖失败', false);
});

document.getElementById('auditBtn').addEventListener('click', async () => {
  const t = document.getElementById('auditType').value.trim();
  const { body } = await api(API + '/audit?limit=100' + (t ? '&entity_type=' + encodeURIComponent(t) : ''));
  const list = document.getElementById('auditList');
  list.innerHTML = '';
  const items = (body && body.items) || [];
  items.forEach(c => {
    const li = document.createElement('li');
    li.textContent = `#${c.id} [${c.entity_type}:${c.entity_id}] ${c.action} ${new Date(c.created_at).toLocaleString()}`;
    list.appendChild(li);
  });
});
