const output = document.getElementById('output');
const certTable = document.getElementById('certTable');
const pemText = document.getElementById('pemText');
const fileInput = document.getElementById('fileInput');
const sendBtn = document.getElementById('sendBtn');
const showTableBtn = document.getElementById('showTableBtn');
const showRawBtn = document.getElementById('showRawBtn');

function setOutput(text) {
  if (output) output.textContent = text;
  if (output) output.style.display = '';
  if (certTable) certTable.style.display = 'none';
}

async function postPem(pem) {
  if (!output || !certTable) return;
  output.style.display = '';
  certTable.style.display = 'none';
  output.textContent = '正在解析...';

  try {
    const res = await fetch('/certinfo', {
      method: 'POST',
      headers: { 'Content-Type': 'text/plain' },
      body: pem,
    });
    const json = await res.json();
    if (json.code !== 0) {
      setOutput(`错误: ${json.msg}`);
      return;
    }
    renderCert(json.data);
    output.textContent = JSON.stringify(json.data, null, 2);
    output.style.display = 'none';
    certTable.style.display = '';
  } catch (err) {
    setOutput('请求失败: ' + err.message);
  }
}

function makeList(items) {
  if (!items || items.length === 0) return '<span class="muted">—</span>';
  if (items.length === 1) return escapeHtml(items[0]);
  return '<ul class="compact">' + items.map(i => `<li>${escapeHtml(i)}</li>`).join('') + '</ul>';
}

function escapeHtml(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function copyToClipboard(text) {
  navigator.clipboard.writeText(text).then(() => {
    alert('已复制到剪贴板');
  }).catch(err => {
    console.error('复制失败:', err);
    alert('复制失败，请手动复制');
  });
}

function renderInfoTable(title, info) {
  if (!info) return '';
  return `
    <table class="info-table">
      <caption>${escapeHtml(title)}</caption>
      <tbody>
        <tr><th>Common Name</th><td>${escapeHtml(info.common_name || info.CommonName || '')}</td></tr>
        <tr><th>Country</th><td>${makeList(info.country || info.Country)}</td></tr>
        <tr><th>Organization</th><td>${makeList(info.organization || info.Organization)}</td></tr>
        <tr><th>Org Unit</th><td>${makeList(info.organizational_unit || info.OrganizationalUnit)}</td></tr>
        <tr><th>Locality</th><td>${makeList(info.locality || info.Locality)}</td></tr>
        <tr><th>Province</th><td>${makeList(info.province || info.Province)}</td></tr>
      </tbody>
    </table>
  `;
}

function renderCert(data) {
  if (!data || !certTable) {
    if (certTable) certTable.innerHTML = '无数据';
    return;
  }
  const subject = data.subject || data.Subject || {};
  const issuer = data.issuer || data.Issuer || {};

  const html = `
    <div class="grid">
      <div class="col">${renderInfoTable('Subject', subject.info || subject.Info || subject)}</div>
      <div class="col">${renderInfoTable('Issuer', issuer.info || issuer.Info || issuer)}</div>
    </div>

    <table class="summary">
      <tbody>
        <tr><th>Not Before</th><td>${escapeHtml(data.not_before || data.NotBefore || '')}</td></tr>
        <tr><th>Not After</th><td>${escapeHtml(data.not_after || data.NotAfter || '')}</td></tr>
        <tr><th>Validity (days)</th><td>${escapeHtml(data.validity || data.Validity || '')}</td></tr>
        <tr><th>Serial Number</th><td>${escapeHtml(data.serial_number || data.SerialNumber || '')}</td></tr>
        <tr><th>DNS Names</th><td>${makeList(data.dns_names || data.DNSNames)}</td></tr>
        <tr><th>IP Addresses</th><td>${makeList(data.ip_addresses || data.IPAddresses)}</td></tr>
        <tr><th>Root CA</th><td>${escapeHtml(data.root_ca === true || data.RootCA === true ? '是' : '否')}</td></tr>
      </tbody>
    </table>
  `;

  certTable.innerHTML = html;
}

fileInput && fileInput.addEventListener('change', async (e) => {
  const f = e.target.files[0];
  if (!f) return;
  const txt = await f.text();
  pemText.value = txt;
});

// Unified send button: if a file is selected read it and send; otherwise send textarea content
sendBtn && sendBtn.addEventListener('click', async () => {
  if (!output || !certTable) return;
  // If a file is selected, read it
  if (fileInput && fileInput.files && fileInput.files.length > 0) {
    try {
      const f = fileInput.files[0];
      const txt = await f.text();
      if (!txt || txt.trim() === '') { setOutput('选择的文件为空'); return; }
      postPem(txt);
      return;
    } catch (err) {
      setOutput('读取文件失败: ' + err.message);
      return;
    }
  }

  // else use textarea content
  const pem = pemText.value ? pemText.value.trim() : '';
  if (!pem) { setOutput('请先选择文件或粘贴 PEM 内容'); return; }
  postPem(pem);
});

showTableBtn && showTableBtn.addEventListener('click', () => {
  certTable.style.display = '';
  output.style.display = 'none';
});

showRawBtn && showRawBtn.addEventListener('click', () => {
  output.style.display = '';
  certTable.style.display = 'none';
});

// Copy button for raw JSON output
const copyRawBtn = document.getElementById('copyRawBtn');
copyRawBtn && copyRawBtn.addEventListener('click', () => {
  if (!output.textContent) { alert('没有内容可复制'); return; }
  copyToClipboard(output.textContent);
});

// End of cert info script
