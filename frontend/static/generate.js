const genDomain = document.getElementById('genDomain');
const genValidity = document.getElementById('genValidity');
const genIPs = document.getElementById('genIPs');
const genBtn = document.getElementById('genBtn');
const certPem = document.getElementById('certPem');
const keyPem = document.getElementById('keyPem');
const downloadCert = document.getElementById('downloadCert');
const downloadKey = document.getElementById('downloadKey');

function escapeHtml(s) {
  return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function downloadText(filename, text) {
  const blob = new Blob([text], { type: 'application/x-pem-file' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

function copyToClipboard(text) {
  navigator.clipboard.writeText(text).then(() => {
    alert('已复制到剪贴板');
  }).catch(err => {
    console.error('复制失败:', err);
    alert('复制失败，请手动复制');
  });
}

genBtn && genBtn.addEventListener('click', async () => {
  const genError = document.getElementById('genError');
  const clearError = () => { if (genError) { genError.style.display = 'none'; genError.innerHTML = ''; } };

  const setError = (messages) => {
    if (!genError) { alert(messages.join('\n')); return; }
    genError.style.display = '';
    const html = '<strong>输入有误，请修正：</strong><ul>' + messages.map(m => '<li>' + escapeHtml(m) + '</li>').join('') + '</ul>';
    genError.innerHTML = html;
  };

  const domain = (genDomain && genDomain.value || '').trim();
  const validity = parseInt(genValidity && genValidity.value) || 365;
  const ips = (genIPs && genIPs.value || '').split(',').map(s => s.trim()).filter(Boolean);
  const caCertInput = document.getElementById('caCertInput');
  const caKeyInput = document.getElementById('caKeyInput');

  // validation helpers
  const isIPv4 = (s) => {
    const parts = s.split('.'); if (parts.length !== 4) return false;
    return parts.every(p => { if (!/^[0-9]+$/.test(p)) return false; const n = Number(p); return n >=0 && n <= 255; });
  };
  const isIPv6 = (s) => {
    return s.includes(':');
  };
  const isIP = (s) => isIPv4(s) || isIPv6(s);
  const isDomain = (s) => {
    if (!s) return false;
    if (s === 'localhost') return true;
    if (isIP(s)) return true;
    const re = /^([a-zA-Z0-9-]{1,63}\.)+[a-zA-Z]{2,63}$/;
    return re.test(s);
  };

  const errors = [];
  if (!domain) errors.push('域名不能为空');
  else if (!isDomain(domain)) errors.push('域名格式不正确（支持 FQDN、本地 localhost 或 IP）');

  if (validity <= 0) errors.push('有效期必须为正整数（天）');

  for (const ip of ips) {
    if (!isIP(ip)) errors.push('IP 格式不正确：' + ip);
  }

  if ((caCertInput && caCertInput.value.trim() !== '') ^ (caKeyInput && caKeyInput.value.trim() !== '')) {
    errors.push('若提供 CA，必须同时提供 CA 证书和 CA 私钥');
  } else if (caCertInput && caCertInput.value.trim() !== '') {
    if (!/-----BEGIN CERTIFICATE-----/.test(caCertInput.value)) errors.push('CA 证书看起来不是有效的 PEM（缺少 BEGIN CERTIFICATE）');
    // Accept PKCS#1 (RSA), PKCS#8 (PRIVATE KEY) and EC private key headers
    if (!/-----BEGIN (RSA |EC )?PRIVATE KEY-----/.test(caKeyInput.value) && !/-----BEGIN PRIVATE KEY-----/.test(caKeyInput.value)) {
      errors.push('CA 私钥看起来不是有效的 PEM（应以 "-----BEGIN PRIVATE KEY-----"、"-----BEGIN RSA PRIVATE KEY-----" 或 "-----BEGIN EC PRIVATE KEY-----" 之一开头）');
    }
  }

  if (errors.length > 0) { setError(errors); return; }
  clearError();

  genBtn.disabled = true;
  genBtn.textContent = '生成中...';

  try {
    const payload = { domain, validity, ips };
    if (caCertInput && caCertInput.value.trim() !== '') payload.ca_cert_pem = caCertInput.value;
    if (caKeyInput && caKeyInput.value.trim() !== '') payload.ca_key_pem = caKeyInput.value;

    const res = await fetch('/generate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const json = await res.json();
    if (json.code !== 0) {
      setError([json.msg || '生成失败']);
      return;
    }
    const data = json.data || {};
    certPem.value = data.cert_pem || '';
    keyPem.value = data.key_pem || '';
    const caCertOut = document.getElementById('caCertOut');
    const caKeyOut = document.getElementById('caKeyOut');
    if (caCertOut) caCertOut.value = data.ca_cert_pem || '';
    if (caKeyOut) caKeyOut.value = data.ca_key_pem || '';
  } catch (e) {
    setError(['请求失败: ' + (e.message || e)]);
  } finally {
    genBtn.disabled = false;
    genBtn.textContent = '生成证书';
  }
});

downloadCert && downloadCert.addEventListener('click', () => {
  if (!certPem.value) { alert('没有证书可下载'); return; }
  downloadText('cert.pem', certPem.value);
});

downloadKey && downloadKey.addEventListener('click', () => {
  if (!keyPem.value) { alert('没有私钥可下载'); return; }
  downloadText('key.pem', keyPem.value);
});

// Copy button handlers for generated certificates
const copyCertBtn = document.getElementById('copyCertBtn');
const copyKeyBtn = document.getElementById('copyKeyBtn');
const copyCaCertBtn = document.getElementById('copyCaCertBtn');
const copyCaKeyBtn = document.getElementById('copyCaKeyBtn');

copyCertBtn && copyCertBtn.addEventListener('click', () => {
  if (!certPem.value) { alert('没有证书可复制'); return; }
  copyToClipboard(certPem.value);
});

copyKeyBtn && copyKeyBtn.addEventListener('click', () => {
  if (!keyPem.value) { alert('没有私钥可复制'); return; }
  copyToClipboard(keyPem.value);
});

copyCaCertBtn && copyCaCertBtn.addEventListener('click', () => {
  const caCertOut = document.getElementById('caCertOut');
  if (!caCertOut || !caCertOut.value) { alert('没有 CA 证书可复制'); return; }
  copyToClipboard(caCertOut.value);
});

copyCaKeyBtn && copyCaKeyBtn.addEventListener('click', () => {
  const caKeyOut = document.getElementById('caKeyOut');
  if (!caKeyOut || !caKeyOut.value) { alert('没有 CA 私钥可复制'); return; }
  copyToClipboard(caKeyOut.value);
});
