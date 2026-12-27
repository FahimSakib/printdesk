(function () {
  const HISTORY_KEY = 'printdesk_uploads_v1';
  const LANG_KEY = 'printdesk_lang_v1';

  const state = {
    lang: 'bn',
    config: null,
    selectedFile: null,
    fileKind: null,
    detectedPages: 0,
    isOffice: false,
    selectedOptionId: null,
    duplex: false,
    copies: 1,
    pageRange: '',
    lastJob: null,
    historyTokens: [],
    historyJobs: [],
    pollTimer: null,
  };

  const $ = (id) => document.getElementById(id);
  const t = (key) => (window.PRINTDESK_I18N[state.lang] && window.PRINTDESK_I18N[state.lang][key]) || window.PRINTDESK_I18N.en[key] || key;

  function toLocalDigits(val) {
    const s = String(val);
    if (state.lang !== 'bn') return s;
    const map = '০১২৩৪৫৬৭৮৯';
    return s.replace(/[0-9]/g, (d) => map[Number(d)]);
  }

  function formatMoney(amount) {
    const unit = (state.config && state.config.price_unit) || '৳';
    const fixed = Number(amount || 0) % 1 === 0 ? String(Math.round(amount || 0)) : Number(amount || 0).toFixed(2);
    return unit + toLocalDigits(fixed);
  }

  function formatBytes(bytes) {
    if (!bytes) return '0 KB';
    if (bytes < 1024 * 1024) return toLocalDigits(Math.max(1, Math.round(bytes / 1024))) + ' KB';
    return toLocalDigits((bytes / (1024 * 1024)).toFixed(1)) + ' MB';
  }

  function classifyFile(name) {
    const ext = (name.split('.').pop() || '').toLowerCase();
    if (ext === 'pdf') return 'pdf';
    if (['jpg', 'jpeg', 'png', 'webp', 'gif', 'bmp', 'tif', 'tiff'].includes(ext)) return 'image';
    if (['doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'rtf', 'odt', 'ods', 'odp', 'txt', 'csv'].includes(ext)) return 'office';
    return 'other';
  }

  function loadHistoryTokens() {
    try {
      const raw = localStorage.getItem(HISTORY_KEY);
      state.historyTokens = raw ? JSON.parse(raw) : [];
      if (!Array.isArray(state.historyTokens)) state.historyTokens = [];
    } catch {
      state.historyTokens = [];
    }
  }

  function saveHistoryToken(tok) {
    state.historyTokens = [tok, ...state.historyTokens.filter((x) => x !== tok)].slice(0, 20);
    try {
      localStorage.setItem(HISTORY_KEY, JSON.stringify(state.historyTokens));
    } catch {}
  }

  function getSelectedOption() {
    if (!state.config || !state.config.options) return null;
    return state.config.options.find((o) => o.id === state.selectedOptionId) || state.config.options[0] || null;
  }

  function optName(o) {
    if (!o) return '—';
    return state.lang === 'bn' ? (o.name_bn || o.name_en) : (o.name_en || o.name_bn);
  }

  function optDesc(o) {
    if (!o) return '';
    return state.lang === 'bn' ? (o.description_bn || o.description_en || '') : (o.description_en || o.description_bn || '');
  }

  function applyLanguage() {
    document.documentElement.lang = state.lang;
    $('langBN').setAttribute('aria-pressed', String(state.lang === 'bn'));
    $('langEN').setAttribute('aria-pressed', String(state.lang === 'en'));

    const shopName = state.config
      ? (state.lang === 'bn' ? (state.config.shop_name_bn || state.config.shop_name_en) : (state.config.shop_name_en || state.config.shop_name_bn))
      : (state.lang === 'bn' ? 'প্রিন্ট ডেস্ক' : 'PrintDesk');
    $('shopTitle').textContent = shopName;
    $('footerShopName').textContent = shopName;
    $('pageSubTitle').textContent = t('pageTitle');
    document.title = shopName + ' — ' + t('pageTitle');

    $('heroTitle').textContent = t('heroTitle');
    $('heroSubtitle').textContent = t('heroSubtitle');
    $('pausedTitle').textContent = t('pausedTitle');
    $('pausedBody').textContent = t('pausedBody');
    $('stepFileLabel').textContent = t('stepFile');
    $('dropTitle').textContent = t('dropTitle');
    $('dropHint').textContent = t('dropHint');
    $('removeFileBtn').textContent = t('removeFile');
    $('stepOptionLabel').textContent = t('stepOption');
    $('stepSettingsLabel').textContent = t('stepSettings');
    $('printSideLabel').textContent = t('printSideLabel');
    $('sideSingleBtn').textContent = t('singleSide');
    $('sideDuplexBtn').textContent = t('doubleSide');
    $('copiesLabel').textContent = t('copiesLabel');
    $('pageRangeLabel').textContent = t('pageRangeLabel');
    $('pageRangeInput').placeholder = t('pageRangePlaceholder');
    $('pageRangeHint').textContent = t('pageRangeHintAll');
    $('paperDefaultNote').textContent = t('paperDefaultNote');
    $('receiptTitle').textContent = t('receiptTitle');
    $('receiptFileLabel').textContent = t('receiptFile');
    $('receiptOptionLabel').textContent = t('receiptOption');
    $('receiptPagesLabel').textContent = t('receiptPages');
    $('receiptSheetsLabel').textContent = t('receiptSheets');
    $('receiptTotalLabel').textContent = t('receiptTotal');
    if ($('submitBtnText')) $('submitBtnText').textContent = t('submitBtn');
    else $('submitBtn').textContent = t('submitBtn');
    if ($('advOptionsLabel')) $('advOptionsLabel').textContent = t('advOptionsLabel');
    if ($('mobileSubmitBtn')) $('mobileSubmitBtn').textContent = t('submitBtn');
    if ($('mobileDockMeta')) $('mobileDockMeta').textContent = t('receiptTotal');
    $('confirmHeading').textContent = t('confirmTitle');
    $('confirmStatusLabel').textContent = t('statusLabel');
    $('confirmPriceLabel').textContent = t('receiptTotal');
    $('reuploadBtn').textContent = t('reuploadBtn');
    if ($('refreshOneText')) $('refreshOneText').textContent = t('refreshStatus');
    else $('refreshOneBtn').textContent = t('refreshStatus');
    $('historyTitle').textContent = t('historyTitle');
    if ($('refreshHistoryText')) $('refreshHistoryText').textContent = t('refreshStatus');
    else $('refreshHistoryBtn').textContent = t('refreshStatus');
    $('footerLocal').textContent = t('footerLocal');

    if (state.config && state.config.max_upload_mb) {
      $('maxSizeHint').textContent = (state.lang === 'bn' ? 'সর্বোচ্চ আকার: ' : 'Max size: ') + toLocalDigits(state.config.max_upload_mb) + ' MB';
    }

    renderOptions();
    renderSelectedFile();
    updateDuplexVisibility();
    updateReceipt();
    if (state.lastJob) renderConfirmation(state.lastJob);
    renderHistory();
  }

  function renderOptions() {
    const list = $('optionsList');
    if (!state.config || !state.config.options || state.config.options.length === 0) {
      list.innerHTML = `<div class="state-box">${state.lang === 'bn' ? 'কোনো প্রিন্ট অপশন কনফিগার করা নেই।' : 'No print options configured.'}</div>`;
      return;
    }

    if (!state.selectedOptionId || !state.config.options.some((o) => o.id === state.selectedOptionId)) {
      state.selectedOptionId = state.config.options[0].id;
    }

    list.innerHTML = state.config.options.map((o) => {
      const selected = o.id === state.selectedOptionId;
      const modeIcon = o.color_mode === 'color'
        ? `<svg class="option-row__icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><circle cx="12" cy="8.5" r="4.5" fill="var(--color-accent)" fill-opacity="0.22"/><circle cx="8.8" cy="14" r="4.5" fill="var(--color-warning)" fill-opacity="0.28"/><circle cx="15.2" cy="14" r="4.5" fill="var(--color-success)" fill-opacity="0.24"/></svg>`
        : `<svg class="option-row__icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><circle cx="12" cy="12" r="8"/><path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor"/></svg>`;
      const duplexIcon = o.supports_duplex
        ? `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="6" y="4" width="10" height="13"/><path d="M9 20h9V8"/></svg>`
        : '';
      const duplexSub = o.supports_duplex
        ? `${duplexIcon}<span>${t('duplexRateLabel')}: ${formatMoney(o.price_duplex)}</span>`
        : t('duplexUnsupportedLabel');
      return `
        <label class="option-row ${selected ? 'is-selected' : ''}">
          <input type="radio" name="print_option" value="${o.id}" ${selected ? 'checked' : ''}>
          <div class="option-row__lead">
            ${modeIcon}
            <div>
              <div class="option-row__name">${escapeHtml(optName(o))}</div>
              ${optDesc(o) ? `<div class="option-row__desc">${escapeHtml(optDesc(o))}</div>` : ''}
            </div>
          </div>
          <div class="option-row__price">
            ${formatMoney(o.price_single)} / ${t('singleRateLabel')}
            <span class="option-row__price-sub">${duplexSub}</span>
          </div>
        </label>
      `;
    }).join('');

    list.querySelectorAll('input[name="print_option"]').forEach((input) => {
      input.addEventListener('change', () => {
        state.selectedOptionId = Number(input.value);
        renderOptions();
        updateDuplexVisibility();
        updateReceipt();
      });
    });
  }

  function updateDuplexVisibility() {
    const opt = getSelectedOption();
    const supported = Boolean(opt && opt.supports_duplex);
    const duplexBlock = $('duplexBlock');
    const unsupBanner = $('duplexUnsupportedBanner');

    if (supported) {
      duplexBlock.hidden = false;
      unsupBanner.hidden = true;
      $('sideSingleBtn').setAttribute('aria-pressed', String(!state.duplex));
      $('sideDuplexBtn').setAttribute('aria-pressed', String(state.duplex));
      $('duplexHint').textContent = state.duplex ? t('duplexOddFormula') : '';
    } else {
      state.duplex = false;
      duplexBlock.hidden = true;
      unsupBanner.hidden = false;
      unsupBanner.textContent = t('duplexUnavailableNote');
    }
  }

  function renderSelectedFile() {
    const box = $('selectedFileBox');
    if (!state.selectedFile) {
      box.hidden = true;
      $('dropzone').hidden = false;
      return;
    }
    box.hidden = false;
    $('dropzone').hidden = true;
    $('selectedFileName').textContent = state.selectedFile.name;

    let meta = formatBytes(state.selectedFile.size);
    if (state.isOffice) {
      meta += ': ' + t('officeNote');
    } else if (state.detectedPages > 0) {
      meta += ': ' + toLocalDigits(state.detectedPages) + ' ' + t('pageCountLabel');
    } else if (state.fileKind === 'pdf') {
      meta += ': ' + t('pdfUnknownNote');
    }
    $('selectedFileMeta').textContent = meta;
  }

  async function detectLocalPDFPages(file) {
    try {
      const buf = await file.arrayBuffer();
      const text = new TextDecoder('latin1').decode(buf);
      const countMatches = [...text.matchAll(/\/Type\s*\/Pages\b[\s\S]{0,400}?\/Count\s+(\d+)/g)];
      let maxCount = 0;
      for (const m of countMatches) {
        const n = parseInt(m[1], 10);
        if (n > maxCount) maxCount = n;
      }
      if (maxCount > 0) return maxCount;
      const leaves = text.match(/\/Type\s*\/Page(?!s)\b/g);
      return leaves ? leaves.length : 0;
    } catch {
      return 0;
    }
  }

  function parsePageRangeClient(expr, maxPages) {
    const clean = (expr || '').trim();
    if (!clean) return maxPages;
    const seen = new Set();
    for (const raw of clean.split(',')) {
      const p = raw.trim();
      if (!p) return null;
      if (p.includes('-')) {
        const parts = p.split('-');
        if (parts.length !== 2) return null;
        const a = parseInt(parts[0].trim(), 10);
        const b = parseInt(parts[1].trim(), 10);
        if (!Number.isInteger(a) || !Number.isInteger(b) || a < 1 || b < a || b > maxPages) return null;
        for (let i = a; i <= b; i++) seen.add(i);
      } else {
        const n = parseInt(p, 10);
        if (!Number.isInteger(n) || n < 1 || n > maxPages) return null;
        seen.add(n);
      }
    }
    return seen.size > 0 ? seen.size : null;
  }

  function updateReceipt() {
    const opt = getSelectedOption();
    $('receiptFileVal').textContent = state.selectedFile ? state.selectedFile.name : t('noFileYet');
    $('receiptOptionVal').textContent = opt ? optName(opt) : '—';
    $('pageRangeInput').toggleAttribute('aria-invalid', false);
    $('formError').textContent = '';

    if (!state.selectedFile || !opt) {
      $('receiptPagesVal').textContent = '—';
      $('receiptSheetsVal').textContent = '—';
      $('receiptTotalVal').textContent = '—';
      $('receiptBreakdown').textContent = '';
      if ($('mobileDockPrice')) $('mobileDockPrice').textContent = '—';
      if ($('mobileDockMeta')) $('mobileDockMeta').textContent = t('receiptTotal');
      return;
    }

    if (state.isOffice || state.detectedPages <= 0) {
      $('receiptPagesVal').textContent = t('pricePendingShort');
      $('receiptSheetsVal').textContent = '—';
      $('receiptTotalVal').textContent = t('pricePendingShort');
      $('receiptBreakdown').textContent = t('pricePendingDetail');
      if ($('mobileDockPrice')) $('mobileDockPrice').textContent = t('pricePendingShort');
      if ($('mobileDockMeta')) $('mobileDockMeta').textContent = t('receiptTotal');
      return;
    }

    const selCount = parsePageRangeClient(state.pageRange, state.detectedPages);
    if (selCount === null) {
      $('pageRangeInput').setAttribute('aria-invalid', 'true');
      $('receiptPagesVal').textContent = '—';
      $('receiptSheetsVal').textContent = '—';
      $('receiptTotalVal').textContent = '—';
      $('receiptBreakdown').textContent = state.lang === 'bn'
        ? `সঠিক রেঞ্জ দিন (১-${toLocalDigits(state.detectedPages)})`
        : `Enter a valid range (1-${state.detectedPages})`;
      if ($('mobileDockPrice')) $('mobileDockPrice').textContent = '—';
      return;
    }

    const copies = Math.max(1, parseInt($('copiesInput').value, 10) || 1);
    const duplexOn = state.duplex && opt.supports_duplex && selCount >= 2;
    const fullDuplex = duplexOn ? Math.floor(selCount / 2) : 0;
    const remSingle = duplexOn ? (selCount % 2) : selCount;
    const sheetsPerCopy = fullDuplex + remSingle;
    const totalSheets = sheetsPerCopy * copies;
    const unitCost = fullDuplex * opt.price_duplex + remSingle * opt.price_single;
    const total = unitCost * copies;

    $('receiptPagesVal').textContent = `${toLocalDigits(selCount)} ${t('pageWord')} × ${toLocalDigits(copies)}`;
    $('receiptSheetsVal').textContent = `${toLocalDigits(totalSheets)} ${t('sheetWord')}`;
    $('receiptTotalVal').textContent = formatMoney(total);
    if ($('mobileDockPrice')) $('mobileDockPrice').textContent = formatMoney(total);
    if ($('mobileDockMeta')) $('mobileDockMeta').textContent = `${t('receiptTotal')} (${toLocalDigits(selCount)} ${t('pageWord')})`;

    const parts = [];
    if (fullDuplex > 0) {
      parts.push(state.lang === 'bn'
        ? `${toLocalDigits(fullDuplex)}টি উভয়-পৃষ্ঠা শিট`
        : `${fullDuplex} duplex sheet(s)`);
    }
    if (remSingle > 0) {
      parts.push(state.lang === 'bn'
        ? `${toLocalDigits(remSingle)}টি এক-পৃষ্ঠা শিট`
        : `${remSingle} single sheet(s)`);
    }
    let bd = parts.join(' + ');
    if (copies > 1) {
      bd = state.lang === 'bn' ? `(${bd}) × ${toLocalDigits(copies)} কপি` : `(${bd}) × ${copies} copies`;
    }
    $('receiptBreakdown').textContent = bd;
  }

  function statusTagClass(status) {
    if (status === 'needs_review') return 'tag tag--review';
    if (status === 'printing') return 'tag tag--printing';
    if (status === 'printed') return 'tag tag--printed';
    if (status === 'failed') return 'tag tag--failed';
    return 'tag';
  }

  function renderConfirmation(job) {
    $('confirmSection').hidden = false;
    $('uploadSection').hidden = true;
    $('confirmCode').textContent = job.code;
    const tag = $('confirmStatusTag');
    tag.className = statusTagClass(job.status);
    tag.textContent = t('status_' + job.status) || job.status;
    $('confirmStatusNote').textContent = job.status_note || '';
    $('confirmPrice').textContent = job.price_pending ? t('pricePendingShort') : formatMoney(job.total_price);
    const optLbl = state.lang === 'bn' ? job.option_name_bn : job.option_name_en;
    $('confirmMeta').textContent = `${job.original_name} (${optLbl}, ${toLocalDigits(job.copies)} ${t('copyWord')})`;
  }

  function renderHistory() {
    const el = $('historyContainer');
    if (!state.historyJobs || state.historyJobs.length === 0) {
      el.innerHTML = `<div class="state-box">${escapeHtml(t('historyEmpty'))}</div>`;
      return;
    }

    const rows = state.historyJobs.map((j) => {
      const optLbl = state.lang === 'bn' ? (j.option_name_bn || j.option_name_en) : (j.option_name_en || j.option_name_bn);
      const priceStr = j.price_pending ? t('pricePendingShort') : formatMoney(j.total_price);
      return `
        <tr>
          <td class="mono">${escapeHtml(j.code)}</td>
          <td>
            <div class="cell-primary">${escapeHtml(j.original_name)}</div>
            <div class="cell-meta">${toLocalDigits(j.copies)} ${t('copyWord')}${j.page_range ? ' · ' + escapeHtml(j.page_range) : ''}</div>
          </td>
          <td>${escapeHtml(optLbl)}</td>
          <td class="num">${escapeHtml(priceStr)}</td>
          <td><span class="${statusTagClass(j.status)}">${escapeHtml(t('status_' + j.status) || j.status)}</span></td>
        </tr>
      `;
    }).join('');

    el.innerHTML = `
      <div class="table-wrap">
        <table class="ledger">
          <thead>
            <tr>
              <th>${escapeHtml(t('colCode'))}</th>
              <th>${escapeHtml(t('colFile'))}</th>
              <th>${escapeHtml(t('colOption'))}</th>
              <th class="num">${escapeHtml(t('colTotal'))}</th>
              <th>${escapeHtml(t('colStatus'))}</th>
            </tr>
          </thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    `;
  }

  async function refreshHistory() {
    if (state.historyTokens.length === 0) {
      state.historyJobs = [];
      renderHistory();
      return;
    }
    try {
      const res = await fetch('/api/public/jobs/batch', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tokens: state.historyTokens }),
      });
      if (!res.ok) return;
      const data = await res.json();
      state.historyJobs = data.jobs || [];
      if (state.lastJob) {
        const latest = state.historyJobs.find((j) => j.token === state.lastJob.token);
        if (latest) {
          state.lastJob = latest;
          renderConfirmation(latest);
        }
      }
      renderHistory();
    } catch {}
  }

  async function handleFileSelected(file) {
    if (!file) return;
    $('formError').textContent = '';
    const maxMB = (state.config && state.config.max_upload_mb) || 50;
    if (file.size > maxMB * 1024 * 1024) {
      $('formError').textContent = t('errTooLarge');
      return;
    }
    const kind = classifyFile(file.name);
    state.selectedFile = file;
    state.fileKind = kind;
    state.detectedPages = 0;
    state.isOffice = (kind === 'office' || kind === 'other');

    if (kind === 'image') {
      state.detectedPages = 1;
    } else if (kind === 'pdf') {
      state.detectedPages = await detectLocalPDFPages(file);
    }

    renderSelectedFile();
    updateReceipt();
  }

  async function handleSubmit(e) {
    e.preventDefault();
    $('formError').textContent = '';

    if (state.config && state.config.uploads_paused) {
      $('formError').textContent = t('pausedTitle');
      return;
    }
    if (!state.selectedFile) {
      $('formError').textContent = t('errSelectFile');
      return;
    }
    const opt = getSelectedOption();
    if (!opt) {
      $('formError').textContent = t('errSelectOption');
      return;
    }

    const copies = Math.max(1, parseInt($('copiesInput').value, 10) || 1);
    const fd = new FormData();
    fd.append('file', state.selectedFile);
    fd.append('option_id', String(opt.id));
    fd.append('copies', String(copies));
    fd.append('duplex', String(state.duplex && opt.supports_duplex));
    fd.append('page_range', state.pageRange.trim());

    const btn = $('submitBtn');
    const mBtn = $('mobileSubmitBtn');
    const progWrap = $('uploadProgressWrap');
    const progFill = $('uploadProgressFill');
    const progLbl = $('uploadProgressLabel');
    btn.disabled = true;
    btn.setAttribute('aria-busy', 'true');
    if ($('submitBtnText')) $('submitBtnText').textContent = t('submittingBtn');
    else btn.textContent = t('submittingBtn');
    if (mBtn) { mBtn.disabled = true; mBtn.textContent = t('submittingBtn'); }
    if (progWrap) {
      progWrap.hidden = false;
      progFill.style.transform = 'scaleX(0)';
      progLbl.textContent = toLocalDigits(0) + '%';
    }

    try {
      const result = await new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', '/api/public/upload');
        xhr.upload.onprogress = (ev) => {
          if (!ev.lengthComputable) return;
          const pct = Math.min(100, Math.round((ev.loaded / ev.total) * 100));
          if (progFill) progFill.style.transform = `scaleX(${pct / 100})`;
          if (progLbl) progLbl.textContent = toLocalDigits(pct) + '%';
          if (mBtn) mBtn.textContent = toLocalDigits(pct) + '%';
          if ($('submitBtnText')) $('submitBtnText').textContent = `${t('submittingBtn')} ${toLocalDigits(pct)}%`;
          else btn.textContent = `${t('submittingBtn')} ${toLocalDigits(pct)}%`;
        };
        xhr.onload = () => {
          let data = {};
          try { data = JSON.parse(xhr.responseText || '{}'); } catch {}
          resolve({ ok: xhr.status >= 200 && xhr.status < 300, data });
        };
        xhr.onerror = () => reject(new Error('network error'));
        xhr.send(fd);
      });
      if (!result.ok) {
        $('formError').textContent = result.data.error || t('errUploadFailed');
        return;
      }
      state.lastJob = result.data.job;
      saveHistoryToken(result.data.job.token);
      renderConfirmation(result.data.job);
      if ($('mobileDock')) $('mobileDock').hidden = true;
      await refreshHistory();
    } catch {
      $('formError').textContent = t('errUploadFailed');
    } finally {
      const isPaused = Boolean(state.config && state.config.uploads_paused);
      btn.disabled = isPaused;
      btn.removeAttribute('aria-busy');
      if ($('submitBtnText')) $('submitBtnText').textContent = t('submitBtn');
      else btn.textContent = t('submitBtn');
      if (mBtn) { mBtn.disabled = isPaused; mBtn.textContent = t('submitBtn'); }
      if (progWrap) progWrap.hidden = true;
    }
  }

  async function loadConfig() {
    const bar = $('topLoadBar');
    if (bar) bar.hidden = false;
    try {
      const res = await fetch('/api/public/config', { cache: 'no-store' });
      if (!res.ok) throw new Error('config failed');
      state.config = await res.json();
      $('configError').hidden = true;
      const savedLang = localStorage.getItem(LANG_KEY);
      state.lang = savedLang || state.config.default_lang || 'bn';

      const paused = Boolean(state.config.uploads_paused);
      $('pausedBanner').hidden = !paused;
      $('submitBtn').disabled = paused;
      if ($('mobileSubmitBtn')) $('mobileSubmitBtn').disabled = paused;
      applyLanguage();
    } catch {
      $('configError').hidden = false;
      $('configError').textContent = t('errConfigFailed');
    } finally {
      if (bar) bar.hidden = true;
    }
  }

  function escapeHtml(str) {
    return String(str || '')
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;')
      .replaceAll("'", '&#39;');
  }

  // Event wiring
  $('langBN').addEventListener('click', () => { state.lang = 'bn'; localStorage.setItem(LANG_KEY, 'bn'); applyLanguage(); });
  $('langEN').addEventListener('click', () => { state.lang = 'en'; localStorage.setItem(LANG_KEY, 'en'); applyLanguage(); });

  $('fileInput').addEventListener('change', (e) => handleFileSelected(e.target.files[0]));
  $('removeFileBtn').addEventListener('click', () => {
    state.selectedFile = null;
    state.fileKind = null;
    state.detectedPages = 0;
    state.isOffice = false;
    $('fileInput').value = '';
    renderSelectedFile();
    updateReceipt();
  });

  const dz = $('dropzone');
  ['dragenter', 'dragover'].forEach((ev) => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.add('is-drag'); }));
  ['dragleave', 'drop'].forEach((ev) => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.remove('is-drag'); }));
  dz.addEventListener('drop', (e) => {
    const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (f) handleFileSelected(f);
  });

  $('sideSingleBtn').addEventListener('click', () => { state.duplex = false; updateDuplexVisibility(); updateReceipt(); });
  $('sideDuplexBtn').addEventListener('click', () => { state.duplex = true; updateDuplexVisibility(); updateReceipt(); });

  $('copiesDec').addEventListener('click', () => {
    const v = Math.max(1, (parseInt($('copiesInput').value, 10) || 1) - 1);
    $('copiesInput').value = String(v);
    state.copies = v;
    updateReceipt();
  });
  $('copiesInc').addEventListener('click', () => {
    const v = Math.min(500, (parseInt($('copiesInput').value, 10) || 1) + 1);
    $('copiesInput').value = String(v);
    state.copies = v;
    updateReceipt();
  });
  $('copiesInput').addEventListener('input', () => updateReceipt());
  $('pageRangeInput').addEventListener('input', (e) => { state.pageRange = e.target.value; updateReceipt(); });

  $('uploadForm').addEventListener('submit', handleSubmit);

  $('reuploadBtn').addEventListener('click', () => {
    if ($('mobileDock')) $('mobileDock').hidden = false;
    state.selectedFile = null;
    state.fileKind = null;
    state.detectedPages = 0;
    state.isOffice = false;
    state.pageRange = '';
    $('fileInput').value = '';
    $('pageRangeInput').value = '';
    $('copiesInput').value = '1';
    $('confirmSection').hidden = true;
    $('uploadSection').hidden = false;
    renderSelectedFile();
    updateReceipt();
  });

  $('refreshOneBtn').addEventListener('click', refreshHistory);
  $('refreshHistoryBtn').addEventListener('click', refreshHistory);

  loadHistoryTokens();
  loadConfig();
  refreshHistory();
  state.pollTimer = setInterval(refreshHistory, 5000);
})();
