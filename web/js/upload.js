(function () {
  const HISTORY_KEY = 'printdesk_uploads_v1';
  const LANG_KEY = 'printdesk_lang_v1';
  const MAX_FILES = 10;

  const state = {
    lang: 'bn',
    config: null,
    selectedFiles: [], // [{ id, file, kind, detectedPages, isOffice }]
    nextFileId: 1,
    selectedOptionId: null,
    duplex: false,
    copies: 1,
    pageRange: '',
    lastJobs: [],
    lastBatchErrors: [],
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
    $('dropTitle').textContent = state.selectedFiles.length > 0 ? t('addMoreTitle') : t('dropTitle');
    $('dropHint').textContent = t('dropHint');
    if ($('dropCta')) $('dropCta').textContent = t('dropCta');
    $('stepOptionLabel').textContent = t('stepOption');
    $('stepSettingsLabel').textContent = t('stepSettings');
    $('printSideLabel').textContent = t('printSideLabel');
    $('sideSingleBtn').textContent = t('singleSide');
    $('sideDuplexBtn').textContent = t('doubleSide');
    $('copiesLabel').textContent = t('copiesLabel');
    $('pageRangeLabel').textContent = t('pageRangeLabel');
    $('pageRangeInput').placeholder = t('pageRangePlaceholder');
    $('pageRangeHint').textContent = state.selectedFiles.length > 1 ? t('multiPageRangeHint') : t('pageRangeHintAll');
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
    renderSelectedFiles();
    updateDuplexVisibility();
    updateReceipt();
    if (state.lastJobs.length > 0) renderConfirmation(state.lastJobs, state.lastBatchErrors);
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
        ? `<svg class="option-row__icon" viewBox="0 0 32 32" aria-hidden="true"><rect x="8" y="3.5" width="16" height="7" fill="#8CCBFF"/><rect x="6.5" y="7.5" width="1.5" height="3" fill="#3A3C40"/><rect x="24" y="7.5" width="1.5" height="3" fill="#3A3C40"/><path d="M3 14a3.5 3.5 0 0 1 3.5-3.5h19A3.5 3.5 0 0 1 29 14v2.5H3Z" fill="#5A5D61"/><path d="M3 16.5h26V20a3.5 3.5 0 0 1-3.5 3.5h-19A3.5 3.5 0 0 1 3 20Z" fill="#3A3C40"/><circle cx="25.2" cy="13.6" r="1.25" fill="#16C66A"/><rect x="6" y="18.5" width="20" height="2.6" rx="1.3" fill="#1E2022"/><rect x="8" y="19.8" width="16" height="8.7" fill="#8CCBFF"/><rect x="8" y="19.8" width="16" height="1.5" fill="#3697F2"/><rect x="10.5" y="23.1" width="11" height="1.5" fill="#1A66C2"/><rect x="10.5" y="25.6" width="8.5" height="1.5" fill="#1A66C2"/></svg>`
        : `<svg class="option-row__icon" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 10.5V5a1.5 1.5 0 0 1 1.5-1.5h11A1.5 1.5 0 0 1 23 5v5.5"/><path d="M8 23H5.5A2.5 2.5 0 0 1 3 20.5V13a2.5 2.5 0 0 1 2.5-2.5h21A2.5 2.5 0 0 1 29 13v7.5a2.5 2.5 0 0 1-2.5 2.5H24"/><line x1="22.5" y1="14" x2="25" y2="14"/><line x1="6" y1="17.8" x2="26" y2="17.8"/><path d="M8 17.8V27a1.5 1.5 0 0 0 1.5 1.5h13A1.5 1.5 0 0 0 24 27v-9.2"/><line x1="11.5" y1="20.7" x2="20.5" y2="20.7"/><line x1="11.5" y1="23.2" x2="20.5" y2="23.2"/><line x1="11.5" y1="25.7" x2="20.5" y2="25.7"/></svg>`;
      const duplexSub = o.supports_duplex
        ? `${t('duplexRateLabel')}: ${formatMoney(o.price_duplex)}`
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
            <span class="option-row__price-main">
              <span class="option-row__amount">${formatMoney(o.price_single)}</span><span class="option-row__unit">/${t('singleRateLabel')}</span>
            </span>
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

  const TRASH_SVG = `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6"/><path d="M14 11v6"/><path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2"/></svg>`;

  function renderSelectedFiles() {
    const list = $('selectedFilesList');
    const dz = $('dropzone');
    const count = state.selectedFiles.length;
    dz.hidden = count >= MAX_FILES;
    dz.classList.toggle('is-compact', count > 0);
    $('dropTitle').textContent = count > 0 ? t('addMoreTitle') : t('dropTitle');

    const prInput = $('pageRangeInput');
    const multi = count > 1;
    prInput.disabled = multi;
    $('pageRangeHint').textContent = multi ? t('multiPageRangeHint') : t('pageRangeHintAll');

    if (count === 0) {
      list.hidden = true;
      list.innerHTML = '';
      return;
    }

    list.hidden = false;
    list.innerHTML = state.selectedFiles.map((item) => {
      let meta = formatBytes(item.file.size);
      if (item.isOffice) {
        meta += ': ' + t('officeNote');
      } else if (item.detectedPages > 0) {
        meta += ': ' + toLocalDigits(item.detectedPages) + ' ' + t('pageCountLabel');
      } else if (item.kind === 'pdf') {
        meta += ': ' + t('pdfUnknownNote');
      }
      return `
        <div class="selected-file">
          <div class="selected-file__info">
            <div class="selected-file__name">${escapeHtml(item.file.name)}</div>
            <div class="selected-file__meta">${escapeHtml(meta)}</div>
          </div>
          <button type="button" class="btn btn--danger btn--sm btn--icon" data-remove-id="${item.id}">
            ${TRASH_SVG}
            <span>${escapeHtml(t('removeFile'))}</span>
          </button>
        </div>
      `;
    }).join('');

    list.querySelectorAll('[data-remove-id]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const id = Number(btn.getAttribute('data-remove-id'));
        state.selectedFiles = state.selectedFiles.filter((x) => x.id !== id);
        $('fileInput').value = '';
        renderSelectedFiles();
        updateReceipt();
      });
    });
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
    const files = state.selectedFiles;
    const count = files.length;
    if (count === 0) {
      $('receiptFileVal').textContent = t('noFileYet');
    } else if (count === 1) {
      $('receiptFileVal').textContent = files[0].file.name;
    } else {
      $('receiptFileVal').textContent = state.lang === 'bn'
        ? `${toLocalDigits(count)}${t('filesCountWord')}`
        : `${count} ${t('filesCountWord')}`;
    }
    $('receiptOptionVal').textContent = opt ? optName(opt) : '—';
    $('pageRangeInput').toggleAttribute('aria-invalid', false);
    $('formError').textContent = '';

    if (count === 0 || !opt) {
      $('receiptPagesVal').textContent = '—';
      $('receiptSheetsVal').textContent = '—';
      $('receiptTotalVal').textContent = '—';
      $('receiptBreakdown').textContent = '';
      if ($('mobileDockPrice')) $('mobileDockPrice').textContent = '—';
      if ($('mobileDockMeta')) $('mobileDockMeta').textContent = t('receiptTotal');
      return;
    }

    const copies = Math.max(1, parseInt($('copiesInput').value, 10) || 1);
    let totalPages = 0;
    let totalSheets = 0;
    let totalDuplexSheets = 0;
    let totalSingleSheets = 0;
    let totalCost = 0;
    let countable = 0;
    let pendingCount = 0;

    for (const item of files) {
      if (item.isOffice || item.detectedPages <= 0) {
        pendingCount++;
        continue;
      }
      let selCount = item.detectedPages;
      if (count === 1) {
        selCount = parsePageRangeClient(state.pageRange, item.detectedPages);
        if (selCount === null) {
          $('pageRangeInput').setAttribute('aria-invalid', 'true');
          $('receiptPagesVal').textContent = '—';
          $('receiptSheetsVal').textContent = '—';
          $('receiptTotalVal').textContent = '—';
          $('receiptBreakdown').textContent = state.lang === 'bn'
            ? `সঠিক রেঞ্জ দিন (১-${toLocalDigits(item.detectedPages)})`
            : `Enter a valid range (1-${item.detectedPages})`;
          if ($('mobileDockPrice')) $('mobileDockPrice').textContent = '—';
          return;
        }
      }
      const duplexOn = state.duplex && opt.supports_duplex && selCount >= 2;
      const fullDuplex = duplexOn ? Math.floor(selCount / 2) : 0;
      const remSingle = duplexOn ? (selCount % 2) : selCount;
      countable++;
      totalPages += selCount;
      totalDuplexSheets += fullDuplex;
      totalSingleSheets += remSingle;
      totalSheets += (fullDuplex + remSingle) * copies;
      totalCost += (fullDuplex * opt.price_duplex + remSingle * opt.price_single) * copies;
    }

    if (countable === 0) {
      $('receiptPagesVal').textContent = t('pricePendingShort');
      $('receiptSheetsVal').textContent = '—';
      $('receiptTotalVal').textContent = t('pricePendingShort');
      $('receiptBreakdown').textContent = t('pricePendingDetail');
      if ($('mobileDockPrice')) $('mobileDockPrice').textContent = t('pricePendingShort');
      if ($('mobileDockMeta')) $('mobileDockMeta').textContent = t('receiptTotal');
      return;
    }

    const totalText = pendingCount > 0
      ? `${formatMoney(totalCost)} ${t('partialPendingSuffix')}`
      : formatMoney(totalCost);

    $('receiptPagesVal').textContent = `${toLocalDigits(totalPages)} ${t('pageWord')} × ${toLocalDigits(copies)}`;
    $('receiptSheetsVal').textContent = `${toLocalDigits(totalSheets)} ${t('sheetWord')}`;
    if (pendingCount > 0) {
      $('receiptTotalVal').innerHTML = `${escapeHtml(formatMoney(totalCost))}<span class="receipt__total-sub">${escapeHtml(t('partialPendingSuffix'))}</span>`;
    } else {
      $('receiptTotalVal').textContent = formatMoney(totalCost);
    }
    if ($('mobileDockPrice')) $('mobileDockPrice').textContent = totalText;
    if ($('mobileDockMeta')) {
      $('mobileDockMeta').textContent = count > 1
        ? `${t('receiptTotal')} (${state.lang === 'bn' ? toLocalDigits(count) + t('filesCountWord') : count + ' ' + t('filesCountWord')})`
        : `${t('receiptTotal')} (${toLocalDigits(totalPages)} ${t('pageWord')})`;
    }

    const parts = [];
    if (totalDuplexSheets > 0) {
      parts.push(state.lang === 'bn'
        ? `${toLocalDigits(totalDuplexSheets)}টি উভয়-পৃষ্ঠা শিট`
        : `${totalDuplexSheets} duplex sheet(s)`);
    }
    if (totalSingleSheets > 0) {
      parts.push(state.lang === 'bn'
        ? `${toLocalDigits(totalSingleSheets)}টি এক-পৃষ্ঠা শিট`
        : `${totalSingleSheets} single sheet(s)`);
    }
    let bd = parts.join(' + ');
    if (copies > 1) {
      bd = state.lang === 'bn' ? `(${bd}) × ${toLocalDigits(copies)} কপি` : `(${bd}) × ${copies} copies`;
    }
    if (pendingCount > 0) {
      bd += (state.lang === 'bn'
        ? ` · ${toLocalDigits(pendingCount)}টি ফাইল যাচাই সাপেক্ষে`
        : ` · ${pendingCount} file(s) pending review`);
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

  function renderConfirmation(jobs, batchErrors) {
    $('confirmSection').hidden = false;
    $('uploadSection').hidden = true;
    const singleWrap = $('confirmSingleWrap');
    const batchWrap = $('confirmBatchWrap');
    const errEl = $('confirmPartialErr');

    if (batchErrors && batchErrors.length > 0) {
      errEl.hidden = false;
      errEl.textContent = `${t('errSomeFailed')} ${batchErrors.map((e) => `${e.name} (${e.error})`).join(', ')}`;
    } else {
      errEl.hidden = true;
      errEl.textContent = '';
    }

    if (jobs.length === 1) {
      const job = jobs[0];
      $('confirmHeading').textContent = t('confirmTitle');
      singleWrap.hidden = false;
      batchWrap.hidden = true;
      $('confirmCode').textContent = job.code;
      const tag = $('confirmStatusTag');
      tag.className = statusTagClass(job.status);
      tag.textContent = t('status_' + job.status) || job.status;
      $('confirmStatusNote').textContent = job.status_note || '';
      $('confirmPrice').textContent = job.price_pending ? t('pricePendingShort') : formatMoney(job.total_price);
      const optLbl = state.lang === 'bn' ? job.option_name_bn : job.option_name_en;
      $('confirmMeta').textContent = `${job.original_name} (${optLbl}, ${toLocalDigits(job.copies)} ${t('copyWord')})`;
      return;
    }

    $('confirmHeading').textContent = state.lang === 'bn'
      ? `${toLocalDigits(jobs.length)}${t('batchConfirmTitle')}`
      : `${jobs.length} ${t('batchConfirmTitle')}`;
    singleWrap.hidden = true;
    batchWrap.hidden = false;
    batchWrap.innerHTML = jobs.map((job) => {
      const priceStr = job.price_pending ? t('pricePendingShort') : formatMoney(job.total_price);
      const optLbl = state.lang === 'bn' ? job.option_name_bn : job.option_name_en;
      return `
        <div class="confirm-batch__row">
          <div class="confirm-batch__code mono">${escapeHtml(job.code)}</div>
          <div class="confirm-batch__meta">
            <div class="cell-primary">${escapeHtml(job.original_name)}</div>
            <div class="cell-meta">${escapeHtml(optLbl)}, ${toLocalDigits(job.copies)} ${escapeHtml(t('copyWord'))}</div>
          </div>
          <div class="confirm-batch__right">
            <div class="mono">${escapeHtml(priceStr)}</div>
            <span class="${statusTagClass(job.status)}">${escapeHtml(t('status_' + job.status) || job.status)}</span>
          </div>
        </div>
      `;
    }).join('');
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
      if (state.lastJobs.length > 0) {
        let changed = false;
        state.lastJobs = state.lastJobs.map((prev) => {
          const latest = state.historyJobs.find((j) => j.token === prev.token);
          if (latest) { changed = true; return latest; }
          return prev;
        });
        if (changed) renderConfirmation(state.lastJobs, state.lastBatchErrors);
      }
      renderHistory();
    } catch {}
  }

  async function handleFilesSelected(fileList) {
    if (!fileList || fileList.length === 0) return;
    $('formError').textContent = '';
    const maxMB = (state.config && state.config.max_upload_mb) || 50;
    const maxBytes = maxMB * 1024 * 1024;
    const errs = [];

    for (const file of Array.from(fileList)) {
      if (state.selectedFiles.length >= MAX_FILES) {
        errs.push(t('errMaxFiles'));
        break;
      }
      if (file.size > maxBytes) {
        errs.push(`${file.name}: ${t('errTooLarge')}`);
        continue;
      }
      const dup = state.selectedFiles.some(
        (x) => x.file.name === file.name && x.file.size === file.size && x.file.lastModified === file.lastModified
      );
      if (dup) continue;

      const kind = classifyFile(file.name);
      const isOffice = (kind === 'office' || kind === 'other');
      let detectedPages = 0;
      if (kind === 'image') detectedPages = 1;
      else if (kind === 'pdf') detectedPages = await detectLocalPDFPages(file);

      state.selectedFiles.push({
        id: state.nextFileId++,
        file,
        kind,
        detectedPages,
        isOffice,
      });
    }

    $('fileInput').value = '';
    renderSelectedFiles();
    updateReceipt();
    if (errs.length > 0) $('formError').textContent = errs.join(' ');
  }

  function uploadOneFile(fd, onProgress) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/public/upload');
      xhr.upload.onprogress = (ev) => {
        if (!ev.lengthComputable) return;
        onProgress(ev.loaded / ev.total);
      };
      xhr.onload = () => {
        let data = {};
        try { data = JSON.parse(xhr.responseText || '{}'); } catch {}
        resolve({ ok: xhr.status >= 200 && xhr.status < 300, data });
      };
      xhr.onerror = () => reject(new Error('network error'));
      xhr.send(fd);
    });
  }

  async function handleSubmit(e) {
    e.preventDefault();
    $('formError').textContent = '';

    if (state.config && state.config.uploads_paused) {
      $('formError').textContent = t('pausedTitle');
      return;
    }
    if (state.selectedFiles.length === 0) {
      $('formError').textContent = t('errSelectFile');
      return;
    }
    const opt = getSelectedOption();
    if (!opt) {
      $('formError').textContent = t('errSelectOption');
      return;
    }

    const queue = [...state.selectedFiles];
    const total = queue.length;
    const copies = Math.max(1, parseInt($('copiesInput').value, 10) || 1);
    const duplexOn = state.duplex && opt.supports_duplex;
    const singleRange = total === 1 ? state.pageRange.trim() : '';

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

    const succeeded = [];
    const failed = [];
    const failedItems = [];

    try {
      for (let i = 0; i < total; i++) {
        const item = queue[i];
        const fd = new FormData();
        fd.append('file', item.file);
        fd.append('option_id', String(opt.id));
        fd.append('copies', String(copies));
        fd.append('duplex', String(duplexOn));
        fd.append('page_range', singleRange);

        const prefix = total > 1 ? `${toLocalDigits(i + 1)}/${toLocalDigits(total)} ` : '';
        try {
          const result = await uploadOneFile(fd, (frac) => {
            const overall = Math.min(100, Math.round(((i + frac) / total) * 100));
            if (progFill) progFill.style.transform = `scaleX(${overall / 100})`;
            if (progLbl) progLbl.textContent = `${prefix}${toLocalDigits(overall)}%`;
            if (mBtn) mBtn.textContent = `${prefix}${toLocalDigits(overall)}%`;
            if ($('submitBtnText')) $('submitBtnText').textContent = `${t('submittingBtn')} ${prefix}${toLocalDigits(overall)}%`;
          });
          if (!result.ok) {
            failed.push({ name: item.file.name, error: result.data.error || t('errUploadFailed') });
            failedItems.push(item);
          } else {
            succeeded.push(result.data.job);
            saveHistoryToken(result.data.job.token);
          }
        } catch {
          failed.push({ name: item.file.name, error: t('errUploadFailed') });
          failedItems.push(item);
        }
      }

      if (succeeded.length === 0) {
        $('formError').textContent = failed.map((f) => `${f.name}: ${f.error}`).join(' ');
        return;
      }

      state.selectedFiles = failedItems;
      state.lastJobs = succeeded;
      state.lastBatchErrors = failed;
      renderConfirmation(succeeded, failed);
      if ($('mobileDock')) $('mobileDock').hidden = true;
      await refreshHistory();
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

  $('fileInput').addEventListener('change', (e) => handleFilesSelected(e.target.files));

  const dz = $('dropzone');
  ['dragenter', 'dragover'].forEach((ev) => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.add('is-drag'); }));
  ['dragleave', 'drop'].forEach((ev) => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.remove('is-drag'); }));
  dz.addEventListener('drop', (e) => {
    const files = e.dataTransfer && e.dataTransfer.files;
    if (files && files.length > 0) handleFilesSelected(files);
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
    state.selectedFiles = [];
    state.lastJobs = [];
    state.lastBatchErrors = [];
    state.pageRange = '';
    $('fileInput').value = '';
    $('pageRangeInput').value = '';
    $('copiesInput').value = '1';
    $('confirmSection').hidden = true;
    $('uploadSection').hidden = false;
    renderSelectedFiles();
    updateReceipt();
  });

  $('refreshOneBtn').addEventListener('click', refreshHistory);
  $('refreshHistoryBtn').addEventListener('click', refreshHistory);

  loadHistoryTokens();
  loadConfig();
  refreshHistory();
  state.pollTimer = setInterval(refreshHistory, 5000);
})();
