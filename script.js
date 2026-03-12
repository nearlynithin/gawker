const API = 'http://localhost:8080';

// ── Test cases ────────────────────────────────────────────────────────────────

let tests = [
  { input: '1 2', expected: '3' },
  { input: '5 7', expected: '12' },
];

function renderTests() {
  document.getElementById('tests-list').innerHTML = tests.map((t, i) => `
    <div class="test-row">
      <div class="test-field">
        <label>Input</label>
        <input value="${esc(t.input)}" oninput="tests[${i}].input=this.value" placeholder="stdin…">
      </div>
      <div class="test-field">
        <label>Expected</label>
        <input value="${esc(t.expected)}" oninput="tests[${i}].expected=this.value" placeholder="expected…">
      </div>
      <button class="btn-remove" onclick="removeTest(${i})">×</button>
    </div>
  `).join('');
}

function addTest() { tests.push({ input: '', expected: '' }); renderTests(); }
function removeTest(i) { tests.splice(i, 1); renderTests(); }

// ── Submit ────────────────────────────────────────────────────────────────────

async function submitJob() {
  const btn = document.getElementById('exec-btn');
  const code = document.getElementById('code-editor').value.trim();
  const lang = document.getElementById('lang-select').value;
  if (!code) return;

  btn.disabled = true;

  const res = await fetch(`${API}/execute`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ language: lang, code, tests }),
  });

  btn.disabled = false;

  if (!res.ok) return;
  const { job_id } = await res.json();
  addJobCard(job_id, lang);
  poll(job_id);
}

// ── Job card ──────────────────────────────────────────────────────────────────

function addJobCard(job_id, lang) {
  // Remove empty state
  const empty = document.querySelector('.empty-state');
  if (empty) empty.remove();

  const card = document.createElement('div');
  card.id = `job-${job_id}`;
  card.className = 'job-card pending';
  card.innerHTML = `
    <div class="job-header" onclick="toggleBody('${job_id}', this)">
      <div class="job-meta">
        <span class="job-id">${job_id.slice(0, 8)}…</span>
        <span class="job-lang">${esc(lang)}</span>
      </div>
      <div class="job-status"><span class="status-dot"></span><span class="status-text">pending</span></div>
      <span class="chevron">▾</span>
    </div>
    <div class="job-body" id="body-${job_id}"></div>
  `;

  document.getElementById('jobs-list').prepend(card);
}

function toggleBody(job_id, header) {
  const body = document.getElementById(`body-${job_id}`);
  const open = body.classList.toggle('open');
  header.classList.toggle('open', open);
}

// ── Poll ──────────────────────────────────────────────────────────────────────

function poll(job_id) {
  const interval = setInterval(async () => {
    const res = await fetch(`${API}/get_result?job_id=${job_id}`);
    if (res.status === 404) return; // not ready yet
    clearInterval(interval);
    const data = await res.json();
    renderResult(job_id, data);
  }, 1000);
}

// ── Render result ─────────────────────────────────────────────────────────────

function renderResult(job_id, data) {
  const card = document.getElementById(`job-${job_id}`);
  if (!card) return;

  const results = data.results || [];
  const hasError = data.error && data.error.length > 0;
  const passed = results.filter(r => r.result).length;

  // Update card status class + label
  let statusClass, statusLabel;
  if (hasError) {
    statusClass = 'error'; statusLabel = 'compile error';
  } else if (passed === results.length) {
    statusClass = 'success'; statusLabel = `${passed}/${results.length} passed`;
  } else if (passed === 0) {
    statusClass = 'failed'; statusLabel = `0/${results.length} passed`;
  } else {
    statusClass = 'failed'; statusLabel = `${passed}/${results.length} passed`;
  }

  card.className = `job-card ${statusClass}`;
  card.querySelector('.status-text').textContent = statusLabel;

  // Build body HTML
  const body = document.getElementById(`body-${job_id}`);
  if (hasError) {
    body.innerHTML = `<div class="compile-error">⚠ Compilation Error<pre>${esc(data.error)}</pre></div>`;
  } else {
    body.innerHTML = results.map(r => `
      <div class="test-result">
        <div class="tr-header ${r.result ? 'pass' : 'fail'}">
          Test #${r.test + 1} — ${r.result ? '✓ PASS' : '✗ FAIL'}
        </div>
        ${r.stdout ? `<div class="tr-row">stdout: ${esc(r.stdout)}</div>` : ''}
        ${r.stderr ? `<div class="tr-row err">stderr: ${esc(r.stderr)}</div>` : ''}
        ${r.error ? `<div class="tr-row err">error: ${esc(r.error)}</div>` : ''}
      </div>
    `).join('');
  }

  // Auto-open the body on completion
  body.classList.add('open');
  card.querySelector('.job-header').classList.add('open');
}

// ── Misc ──────────────────────────────────────────────────────────────────────

function clearJobs() {
  document.getElementById('jobs-list').innerHTML = `
    <div class="empty-state">
      <div class="empty-icon">◎</div>
      <div>No jobs yet</div>
    </div>`;
}

function esc(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

document.addEventListener('keydown', e => {
  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') { e.preventDefault(); submitJob(); }
});

renderTests();
