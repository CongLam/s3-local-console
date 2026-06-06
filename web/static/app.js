let currentBucket = null;
let currentPrefix = '';

// ── Bootstrap ─────────────────────────────────────────────────────────────────

document.addEventListener('DOMContentLoaded', () => {
  checkHealth();
  loadBuckets();
  document.getElementById('btn-new-bucket').addEventListener('click', promptNewBucket);
  document.getElementById('btn-new-folder').addEventListener('click', promptNewFolder);
  document.getElementById('btn-bulk-delete').addEventListener('click', bulkDelete);
  document.getElementById('input-file').addEventListener('change', e => {
    for (const f of e.target.files) uploadFile(f);
    e.target.value = '';
  });
});

// ── Health ────────────────────────────────────────────────────────────────────

async function checkHealth() {
  const badge = document.getElementById('status-badge');
  try {
    const r = await fetch('/health');
    const d = await r.json();
    badge.textContent = d.status === 'ok' ? '● Connected' : '● Unavailable';
    badge.className = 'badge ' + (d.status === 'ok' ? 'ok' : 'unavailable');
  } catch {
    badge.textContent = '● Unavailable';
    badge.className = 'badge unavailable';
  }
}

// ── Buckets ───────────────────────────────────────────────────────────────────

async function loadBuckets() {
  const r = await fetch('/api/buckets');
  const d = await r.json();
  const ul = document.getElementById('bucket-list');
  ul.innerHTML = '';
  for (const name of (d.buckets || [])) {
    const li = document.createElement('li');
    li.dataset.name = name;
    const nameSpan = document.createElement('span');
    nameSpan.textContent = name;
    nameSpan.addEventListener('click', () => selectBucket(name));
    const delSpan = document.createElement('span');
    delSpan.className = 'del-bucket';
    delSpan.textContent = '✕';
    delSpan.addEventListener('click', e => deleteBucket(name, e));
    li.appendChild(nameSpan);
    li.appendChild(delSpan);
    if (name === currentBucket) li.classList.add('active');
    ul.appendChild(li);
  }
}

function selectBucket(name) {
  currentBucket = name;
  currentPrefix = '';
  document.querySelectorAll('#bucket-list li').forEach(li => li.classList.toggle('active', li.dataset.name === name));
  document.getElementById('btn-new-folder').disabled = false;
  loadObjects();
}

async function promptNewBucket() {
  const name = await showModal('New bucket name:', '');
  if (!name) return;
  const r = await fetch('/api/buckets', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) });
  if (r.ok) { toast('Bucket created'); await loadBuckets(); selectBucket(name); }
  else { const d = await r.json(); toast('Error: ' + d.error, true); }
}

async function deleteBucket(name, e) {
  e.stopPropagation();
  if (!confirm(`Delete bucket "${name}" and ALL its contents? This cannot be undone.`)) return;
  const r = await fetch(`/api/buckets/${name}`, { method: 'DELETE' });
  if (r.ok) {
    if (currentBucket === name) { currentBucket = null; currentPrefix = ''; renderObjects([]); }
    toast('Bucket deleted');
    loadBuckets();
  } else toast('Error deleting bucket', true);
}

// ── Objects ───────────────────────────────────────────────────────────────────

async function loadObjects() {
  if (!currentBucket) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects?prefix=${encodeURIComponent(currentPrefix)}`);
  const d = await r.json();
  renderObjects(d.objects || []);
  renderBreadcrumb();
}

function renderObjects(objects) {
  const tbody = document.getElementById('object-list');
  const empty = document.getElementById('empty-msg');
  tbody.innerHTML = '';
  if (!objects.length) { empty.style.display = 'block'; return; }
  empty.style.display = 'none';

  for (const obj of objects) {
    const tr = document.createElement('tr');

    const tdCheck = document.createElement('td');
    const checkbox = document.createElement('input');
    checkbox.type = 'checkbox';
    checkbox.className = 'row-check';
    checkbox.dataset.key = obj.key;
    if (obj.isFolder) checkbox.disabled = true;
    tdCheck.appendChild(checkbox);

    const tdName = document.createElement('td');
    tdName.className = 'name';
    tdName.textContent = obj.isFolder
      ? '📁 ' + obj.key.replace(currentPrefix, '').replace(/\/$/, '')
      : '📄 ' + obj.key.replace(currentPrefix, '');
    if (obj.isFolder) {
      tdName.addEventListener('click', () => { currentPrefix = obj.key; loadObjects(); });
    }

    const tdSize = document.createElement('td');
    tdSize.textContent = obj.isFolder ? '—' : formatBytes(obj.size);

    const tdMod = document.createElement('td');
    tdMod.textContent = obj.isFolder ? '—' : new Date(obj.lastModified).toLocaleString();

    const tdAct = document.createElement('td');
    const actDiv = document.createElement('div');
    actDiv.className = 'actions';
    if (obj.isFolder) {
      const btnDel = document.createElement('button');
      btnDel.title = 'Delete folder'; btnDel.textContent = '🗑';
      btnDel.addEventListener('click', () => deleteFolder(obj.key));
      actDiv.appendChild(btnDel);
    } else {
      const btnDown = document.createElement('button');
      btnDown.title = 'Download'; btnDown.textContent = '↓';
      btnDown.addEventListener('click', () => downloadObject(obj.key));
      const btnLink = document.createElement('button');
      btnLink.title = 'Copy link'; btnLink.textContent = '🔗';
      btnLink.addEventListener('click', () => presignObject(obj.key));
      const btnDel = document.createElement('button');
      btnDel.title = 'Delete'; btnDel.textContent = '🗑';
      btnDel.addEventListener('click', () => deleteObject(obj.key));
      actDiv.appendChild(btnDown);
      actDiv.appendChild(btnLink);
      actDiv.appendChild(btnDel);
    }
    tdAct.appendChild(actDiv);

    tr.appendChild(tdCheck);
    tr.appendChild(tdName);
    tr.appendChild(tdSize);
    tr.appendChild(tdMod);
    tr.appendChild(tdAct);
    tbody.appendChild(tr);
  }
  updateBulkDeleteBtn();
  document.querySelectorAll('.row-check').forEach(cb =>
    cb.addEventListener('change', updateBulkDeleteBtn)
  );
}

function renderBreadcrumb() {
  const bc = document.getElementById('breadcrumb');
  bc.innerHTML = '';
  if (!currentBucket) return;
  const rootSpan = document.createElement('span');
  rootSpan.textContent = currentBucket;
  rootSpan.addEventListener('click', () => selectBucket(currentBucket));
  bc.appendChild(rootSpan);
  const parts = currentPrefix.split('/').filter(Boolean);
  let path = '';
  for (const part of parts) {
    path += part + '/';
    bc.appendChild(document.createTextNode(' / '));
    const p = path;
    const span = document.createElement('span');
    span.textContent = part;
    span.addEventListener('click', () => navigateTo(p));
    bc.appendChild(span);
  }
}

function navigateTo(prefix) {
  currentPrefix = prefix;
  loadObjects();
}

function toggleAll(master) {
  document.querySelectorAll('.row-check:not(:disabled)').forEach(cb => cb.checked = master.checked);
  updateBulkDeleteBtn();
}

function updateBulkDeleteBtn() {
  const anyChecked = [...document.querySelectorAll('.row-check:not(:disabled)')].some(cb => cb.checked);
  document.getElementById('btn-bulk-delete').disabled = !anyChecked;
}

async function deleteObject(key) {
  if (!confirm(`Delete "${key}"?`)) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects/${encodeKey(key)}`, { method: 'DELETE' });
  if (r.ok) { toast('Deleted'); loadObjects(); }
  else toast('Error deleting', true);
}

async function deleteFolder(prefix) {
  const name = prefix.replace(/\/$/, '');
  if (!confirm(`Delete folder "${name}" and ALL its contents? This cannot be undone.`)) return;
  const r = await fetch(`/api/buckets/${currentBucket}/folders/${encodeKey(prefix)}`, { method: 'DELETE' });
  if (r.ok) { toast('Folder deleted'); loadObjects(); }
  else toast('Error deleting folder', true);
}

async function bulkDelete() {
  const keys = [...document.querySelectorAll('.row-check:checked')].map(cb => cb.dataset.key);
  if (!keys.length) return;
  if (!confirm(`Delete ${keys.length} object(s)?`)) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ keys }),
  });
  if (r.ok) { toast(`${keys.length} object(s) deleted`); loadObjects(); }
  else toast('Error deleting', true);
}

function downloadObject(key) {
  window.location.href = `/api/buckets/${currentBucket}/objects/${encodeKey(key)}`;
}

async function presignObject(key) {
  const r = await fetch(`/api/buckets/${currentBucket}/presign/${encodeKey(key)}`);
  const d = await r.json();
  if (!r.ok) { toast('Error generating link', true); return; }
  if (await copyToClipboard(d.url)) toast('Link copied to clipboard');
  else prompt('Copy this link:', d.url);
}

async function promptNewFolder() {
  const name = await showModal('Folder name:', '');
  if (!name) return;
  const prefix = currentPrefix + name;
  const r = await fetch(`/api/buckets/${currentBucket}/folders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ prefix }),
  });
  if (r.ok) { toast('Folder created'); loadObjects(); }
  else { const d = await r.json(); toast('Error: ' + d.error, true); }
}

// ── Upload ────────────────────────────────────────────────────────────────────

async function uploadFile(file) {
  if (!currentBucket) return toast('Select a bucket first', true);
  const fd = new FormData();
  fd.append('file', file);
  fd.append('prefix', currentPrefix);
  const r = await fetch(`/api/buckets/${currentBucket}/objects`, { method: 'POST', body: fd });
  if (r.ok) { toast(`Uploaded ${file.name}`); loadObjects(); }
  else { const d = await r.json(); toast('Upload failed: ' + d.error, true); }
}

function handleDrop(e) {
  e.preventDefault();
  document.getElementById('drop-zone').classList.remove('drag-over');
  for (const f of e.dataTransfer.files) uploadFile(f);
}

// ── Modal ─────────────────────────────────────────────────────────────────────

function showModal(message, placeholder) {
  return new Promise(resolve => {
    document.getElementById('modal-msg').textContent = message;
    const input = document.getElementById('modal-input');
    input.placeholder = placeholder;
    input.value = '';
    document.getElementById('modal-overlay').style.display = 'flex';
    input.focus();

    const ok = document.getElementById('modal-ok');
    const done = val => { closeModal(); resolve(val); };
    ok.onclick = () => done(input.value.trim() || null);
    input.onkeydown = e => { if (e.key === 'Enter') done(input.value.trim() || null); };
    document.getElementById('modal-cancel').onclick = () => done(null);
  });
}

function closeModal() {
  document.getElementById('modal-overlay').style.display = 'none';
}

// ── Helpers ───────────────────────────────────────────────────────────────────

function toast(msg, isError = false) {
  const t = document.getElementById('toast');
  t.textContent = msg;
  t.style.background = isError ? '#c62828' : '#333';
  t.classList.add('show');
  setTimeout(() => t.classList.remove('show'), 3000);
}

function formatBytes(bytes) {
  if (bytes === 0) return '0 B';
  const k = 1024, sizes = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1);
  return (bytes / Math.pow(k, i)).toFixed(1) + ' ' + sizes[i];
}

function encodeKey(key) {
  return key.split('/').map(encodeURIComponent).join('/');
}

// The Clipboard API only works in a secure context (HTTPS/localhost).
// When accessed over HTTP/IP, fall back to textarea + execCommand.
async function copyToClipboard(text) {
  if (navigator.clipboard && window.isSecureContext) {
    try { await navigator.clipboard.writeText(text); return true; } catch {}
  }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.style.position = 'fixed';
  ta.style.opacity = '0';
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch {}
  document.body.removeChild(ta);
  return ok;
}
