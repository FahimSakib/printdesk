(function () {
  const state = {
    tab: 'queue',
    filter: 'all',
    search: '',
    settings: null,
    stats: null,
    jobs: [],
    options: [],
    printers: [],
    pdfEngine: null,
    network: null,
    expandedReviewId: null,
    eventSource: null,
  };

  const $ = (id) => document.getElementById(id);

  function escapeHtml(s) {
    return String(s || '')
      .replaceAll('&', '&amp;')
      .replaceAll('<', '&lt;')
      .replaceAll('>', '&gt;')
      .replaceAll('"', '&quot;')
      .replaceAll("'", '&#39;');
  }

  function money(n) {
    const unit = (state.settings && state.settings.price_unit) || '৳';
    const num = Number(n || 0);
    return unit + (num % 1 === 0 ? Math.round(num) : num.toFixed(2));
  }

  let toastTimer = null;
  function showToast(msg) {
    const el = $('adminToast');
    if (!el || !msg) return;
    el.textContent = msg;
    el.classList.add('is-visible');
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.classList.remove('is-visible'); }, 2800);
  }

  function showError(msg) {
    const el = $('globalError');
    if (!msg) {
      el.hidden = true;
      el.textContent = '';
      return;
    }
    el.hidden = false;
    el.textContent = msg;
  }

  let sharedAudioCtx = null;
  function playChime() {
    if (!state.settings || !state.settings.sound_enabled) return;
    try {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      if (!Ctx) return;
      if (!sharedAudioCtx || sharedAudioCtx.state === 'closed') {
        sharedAudioCtx = new Ctx();
      }
      if (sharedAudioCtx.state === 'suspended') {
        sharedAudioCtx.resume().catch(() => {});
      }
      const now = sharedAudioCtx.currentTime;
      [660, 880].forEach((freq, idx) => {
        const osc = sharedAudioCtx.createOscillator();
        const gain = sharedAudioCtx.createGain();
        osc.type = 'sine';
        osc.frequency.value = freq;
        gain.gain.setValueAtTime(0.08, now + idx * 0.11);
        gain.gain.exponentialRampToValueAtTime(0.001, now + idx * 0.11 + 0.18);
        osc.connect(gain);
        gain.connect(sharedAudioCtx.destination);
        osc.start(now + idx * 0.11);
        osc.stop(now + idx * 0.11 + 0.2);
      });
    } catch {}
  }

  function switchTab(tab) {
    state.tab = tab;
    ['queue', 'options', 'printers', 'network', 'stats', 'settings'].forEach((t) => {
      const btn = $('tab-' + t);
      const panel = $('panel-' + t);
      const active = t === tab;
      btn.setAttribute('aria-selected', String(active));
      panel.hidden = !active;
    });
    if (tab === 'network') renderNetwork();
  }

  async function api(url, opts = {}) {
    const res = await fetch(url, opts);
    const data = res.headers.get('content-type')?.includes('application/json') ? await res.json() : {};
    if (!res.ok) throw new Error(data.error || ('Request failed: ' + res.status));
    return data;
  }

  async function loadOverview(opts = {}) {
    const queueOnly = Boolean(opts.queueOnly);
    try {
      showError('');
      const data = await api('/api/admin/overview');
      state.settings = data.settings;
      state.stats = data.stats;
      state.jobs = data.jobs || [];
      state.options = data.options || [];
      state.printers = data.printers || [];
      state.pdfEngine = data.pdf_engine || null;
      state.network = data.network;
      if (queueOnly) {
        renderHeader();
        renderStatsStrip();
        renderQueue();
        renderStatsTable();
      } else {
        renderAll();
      }
    } catch (e) {
      showError(e.message);
      $('queueContainer').innerHTML = `<div class="state-box"><div class="state-box__title">Could not load data</div>${escapeHtml(e.message)}</div>`;
    }
  }

  function renderAll() {
    renderHeader();
    renderStatsStrip();
    renderQueue();
    renderOptions();
    renderPrinters();
    renderNetwork();
    renderSettings();
    renderStatsTable();
  }

  function renderHeader() {
    if (!state.settings) return;
    $('adminBrand').textContent = state.settings.shop_name_en || state.settings.shop_name_bn || 'PrintDesk';
    const paused = Boolean(state.settings.uploads_paused);
    const pBtn = $('pauseToggleBtn');
    const pauseIcon = paused
      ? `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="7 5 19 12 7 19 7 5"/></svg>`
      : `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/></svg>`;
    pBtn.innerHTML = `${pauseIcon}<span>${paused ? 'Resume uploads' : 'Pause uploads'}</span>`;
    pBtn.className = paused ? 'btn btn--sm btn--icon btn--paused' : 'btn btn--sm btn--icon';

    const sBtn = $('soundToggleBtn');
    const snd = Boolean(state.settings.sound_enabled);
    const soundIcon = snd
      ? `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="12 5 7 9 3 9 3 15 7 15 12 19 12 5"/><path d="M16 9a4.5 4.5 0 0 1 0 6"/><path d="M19 6.5a8 8 0 0 1 0 11"/></svg>`
      : `<svg class="ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="12 5 7 9 3 9 3 15 7 15 12 19 12 5"/><line x1="21" y1="9" x2="15" y2="15"/><line x1="15" y1="9" x2="21" y2="15"/></svg>`;
    sBtn.innerHTML = `${soundIcon}<span>${snd ? 'Sound: On' : 'Sound: Off'}</span>`;
    sBtn.className = 'btn btn--quiet btn--sm btn--icon';
    sBtn.setAttribute('aria-pressed', String(snd));

    $('modeIndicator').textContent = 'Mode: ' + (state.settings.global_mode === 'auto' ? 'Auto-print (Office queued)' : 'Approval queue');

    const openCount = state.jobs.filter((j) => ['queued', 'needs_review', 'printing', 'failed'].includes(j.status)).length;
    $('navOpenCount').textContent = String(openCount);

    const revCount = state.jobs.filter((j) => j.status === 'needs_review').length;
    const revEl = $('filterReviewCount');
    if (revEl) {
      revEl.textContent = String(revCount);
      revEl.hidden = revCount === 0;
    }
  }

  function renderStatsStrip() {
    const s = state.stats;
    if (!s) return;
    $('statTodayJobs').textContent = String(s.today.jobs);
    $('statTodayPages').textContent = String(s.today.pages);
    $('statReviewNow').textContent = String(s.review_now);
    $('statTodayPaid').textContent = money(s.today.paid_total);
  }

  function tagClass(status) {
    if (status === 'needs_review') return 'tag tag--review';
    if (status === 'queued') return 'tag tag--queued';
    if (status === 'printing') return 'tag tag--printing';
    if (status === 'printed') return 'tag tag--printed';
    if (status === 'failed') return 'tag tag--failed';
    return 'tag';
  }

  function statusLabel(status) {
    const map = {
      queued: 'Queued',
      needs_review: 'Needs review',
      printing: 'Printing',
      printed: 'Printed',
      failed: 'Failed',
      cancelled: 'Cancelled',
    };
    return map[status] || status;
  }

  function formatTime(iso) {
    if (!iso) return '';
    try {
      return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    } catch {
      return '';
    }
  }

  function renderQueue() {
    const container = $('queueContainer');
    const q = (state.search || '').trim().toLowerCase();
    const filtered = state.jobs.filter((j) => {
      if (state.filter !== 'all' && j.status !== state.filter) return false;
      if (!q) return true;
      const hay = `${j.code} ${j.original_name} ${j.option_name_en || ''} ${j.option_name_bn || ''} ${j.printer_name || ''}`.toLowerCase();
      return hay.includes(q);
    });

    if (filtered.length === 0) {
      container.innerHTML = `
        <div class="state-box">
          <div class="state-box__title">${q ? 'No matching jobs' : (state.filter === 'all' ? 'No print jobs yet' : 'No jobs in this filter')}</div>
          ${q ? 'Try a different pickup code or filename.' : (state.filter === 'all' ? 'Share your Public Link or counter QR code so customers can upload files.' : 'Switch back to All to view every job.')}
        </div>`;
      return;
    }

    const rows = filtered.map((j) => {
      const sideText = j.duplex_applied ? '2-sided' : '1-sided';
      const colorText = j.color_mode === 'color' ? 'Color' : 'B&W';
      const pageSummary = j.selected_page_count > 0
        ? `${j.selected_page_count}p × ${j.copies} (${j.total_sheets} sheet${j.total_sheets === 1 ? '' : 's'})`
        : `${j.file_kind.toUpperCase()} — ${j.copies} copy`;
      const priceText = j.price_pending ? 'TBD' : money(j.total_price);

      const canAutoPrint = (j.file_kind === 'pdf' || j.file_kind === 'image') && ['queued', 'failed', 'needs_review'].includes(j.status);
      const isOffice = j.file_kind !== 'pdf' && j.file_kind !== 'image';

      const mainRow = `
        <tr>
          <td class="mono">
            <div>${escapeHtml(j.code)}</div>
            <div class="cell-meta">${escapeHtml(formatTime(j.created_at))}</div>
          </td>
          <td>
            <div class="cell-primary">${escapeHtml(j.original_name)}</div>
            <div class="cell-meta">${escapeHtml(j.file_kind.toUpperCase())}${j.page_range ? ', Range: ' + escapeHtml(j.page_range) : ''}${j.status_note ? ': ' + escapeHtml(j.status_note) : ''}</div>
          </td>
          <td>
            <div>${escapeHtml(j.option_name_en || j.option_name_bn)}</div>
            <div class="cell-meta">${escapeHtml(j.printer_name)} (${colorText}, ${sideText})</div>
          </td>
          <td class="num">
            <div>${escapeHtml(priceText)}</div>
            <div class="cell-meta">${escapeHtml(pageSummary)}</div>
          </td>
          <td>
            <button type="button" class="tag ${j.paid ? 'tag--paid' : 'tag--unpaid'}" data-action="toggle-paid" data-id="${j.id}" data-paid="${j.paid}" style="cursor:pointer;">
              ${j.paid ? '✓ Paid' : 'Unpaid'}
            </button>
          </td>
          <td><span class="${tagClass(j.status)}">${statusLabel(j.status)}</span></td>
          <td>
            <div class="row-actions">
              ${(isOffice || j.price_pending) && j.status === 'needs_review'
                ? `<button type="button" class="btn btn--accent btn--sm" data-action="review-toggle" data-id="${j.id}">Review</button>`
                : (canAutoPrint ? `<button type="button" class="btn btn--primary btn--sm" data-action="print" data-id="${j.id}">${j.status === 'failed' ? 'Retry' : 'Print'}</button>` : '')}
              <button type="button" class="btn btn--quiet btn--sm" data-action="open" data-id="${j.id}">Open</button>
              <details class="action-menu">
                <summary class="action-menu__btn" aria-label="More actions">⋯</summary>
                <div class="action-menu__pop">
                  ${(isOffice || j.price_pending) && j.status !== 'needs_review' ? `<button type="button" class="action-menu__item" data-action="review-toggle" data-id="${j.id}">Edit price</button>` : ''}
                  ${j.status !== 'printed' && j.status !== 'cancelled' ? `<button type="button" class="action-menu__item" data-action="mark-printed" data-id="${j.id}">Mark done</button>` : ''}
                  ${j.status !== 'cancelled' && j.status !== 'printed' ? `<button type="button" class="action-menu__item action-menu__item--danger" data-action="cancel" data-id="${j.id}">Cancel job</button>` : ''}
                  <button type="button" class="action-menu__item action-menu__item--danger" data-action="delete" data-id="${j.id}">Delete</button>
                </div>
              </details>
            </div>
          </td>
        </tr>
      `;

      if (state.expandedReviewId !== j.id) return mainRow;

      const reviewRow = `
        <tr>
          <td colspan="7" style="padding: 0;">
            <form class="inline-review" data-review-form="${j.id}">
              <div class="field">
                <label class="field__label">Pages</label>
                <input class="input input--mono" name="pages" type="number" min="0" value="${j.selected_page_count || 1}">
              </div>
              <div class="field">
                <label class="field__label">Physical sheets</label>
                <input class="input input--mono" name="total_sheets" type="number" min="0" value="${j.total_sheets || 1}">
              </div>
              <div class="field">
                <label class="field__label">Confirmed price</label>
                <input class="input input--mono" name="total_price" type="number" min="0" step="0.5" value="${j.total_price || 0}">
              </div>
              <div class="field">
                <label class="field__label">Note</label>
                <input class="input" name="note" type="text" value="${escapeHtml(j.status_note)}" placeholder="Confirmed in Word">
              </div>
              <div class="row-actions">
                <button type="submit" class="btn btn--primary btn--sm">Save price</button>
                <button type="button" class="btn btn--quiet btn--sm" data-action="review-close">Close</button>
              </div>
            </form>
          </td>
        </tr>
      `;
      return mainRow + reviewRow;
    }).join('');

    container.innerHTML = `
      <div class="table-wrap">
        <table class="ledger">
          <thead>
            <tr>
              <th>Code</th>
              <th>File</th>
              <th>Option &amp; printer</th>
              <th class="num">Total</th>
              <th>Payment</th>
              <th>Status</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    `;

    container.querySelectorAll('[data-action]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const menu = btn.closest('details.action-menu');
        if (menu) menu.open = false;
        handleQueueAction(btn.dataset.action, Number(btn.dataset.id), btn.dataset.paid === 'true');
      });
    });

    // Keep at most one row action menu open at a time.
    container.querySelectorAll('details.action-menu').forEach((d) => {
      d.addEventListener('toggle', () => {
        if (!d.open) return;
        container.querySelectorAll('details.action-menu[open]').forEach((other) => {
          if (other !== d) other.open = false;
        });
      });
    });

    container.querySelectorAll('[data-review-form]').forEach((form) => {
      form.addEventListener('submit', async (e) => {
        e.preventDefault();
        const id = Number(form.dataset.reviewForm);
        const fd = new FormData(form);
        try {
          await api(`/api/admin/jobs/${id}/review`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              pages: Number(fd.get('pages')),
              total_sheets: Number(fd.get('total_sheets')),
              total_price: Number(fd.get('total_price')),
              note: String(fd.get('note') || ''),
            }),
          });
          state.expandedReviewId = null;
          await loadOverview();
        } catch (err) {
          showError(err.message);
        }
      });
    });
  }

  async function handleQueueAction(action, id, currentlyPaid) {
    try {
      showError('');
      if (action === 'review-toggle') {
        state.expandedReviewId = state.expandedReviewId === id ? null : id;
        renderQueue();
        return;
      }
      if (action === 'review-close') {
        state.expandedReviewId = null;
        renderQueue();
        return;
      }
      if (action === 'print') {
        await api(`/api/admin/jobs/${id}/print`, { method: 'POST' });
      } else if (action === 'mark-printed') {
        await api(`/api/admin/jobs/${id}/mark-printed`, { method: 'POST' });
      } else if (action === 'cancel') {
        await api(`/api/admin/jobs/${id}/cancel`, { method: 'POST' });
      } else if (action === 'open') {
        await api(`/api/admin/jobs/${id}/open`, { method: 'POST' });
      } else if (action === 'toggle-paid') {
        await api(`/api/admin/jobs/${id}/paid`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ paid: !currentlyPaid }),
        });
      } else if (action === 'delete') {
        if (!confirm('Delete this job and its uploaded file from disk?')) return;
        await api(`/api/admin/jobs/${id}`, { method: 'DELETE' });
      }
      await loadOverview();
    } catch (e) {
      showError(e.message);
    }
  }

  function renderOptions() {
    // Populate printer select dropdown
    const sel = $('optPrinter');
    const prevVal = sel.value;
    sel.innerHTML = state.printers.map((p) => `<option value="${escapeHtml(p.name)}">${escapeHtml(p.name)}</option>`).join('');
    if (prevVal && state.printers.some((p) => p.name === prevVal)) sel.value = prevVal;

    const wrap = $('optionsTableWrap');
    if (state.options.length === 0) {
      wrap.innerHTML = `<div class="state-box">No print options defined yet. Use the form below to create one.</div>`;
      return;
    }

    const rows = state.options.map((o) => `
      <tr>
        <td class="mono">${o.sort_order}</td>
        <td>
          <div class="cell-primary">${escapeHtml(o.name_bn)}</div>
          <div class="cell-meta">${escapeHtml(o.name_en)}</div>
        </td>
        <td>
          <div>${escapeHtml(o.printer_name)}</div>
          <div class="cell-meta">${o.color_mode === 'color' ? 'Color' : 'B&W (grayscale)'}, ${o.allow_duplex ? 'Duplex allowed' : '1-sided only'}</div>
        </td>
        <td class="num">${money(o.price_single)}</td>
        <td class="num">${o.allow_duplex ? money(o.price_duplex) : '—'}</td>
        <td><span class="tag">${o.enabled ? 'Visible' : 'Hidden'}</span></td>
        <td>
          <div class="row-actions">
            <button type="button" class="btn btn--quiet btn--sm" data-opt-edit="${o.id}">Edit</button>
            <button type="button" class="btn btn--danger btn--sm" data-opt-del="${o.id}">Delete</button>
          </div>
        </td>
      </tr>
    `).join('');

    wrap.innerHTML = `
      <div class="table-wrap">
        <table class="ledger">
          <thead>
            <tr>
              <th>#</th>
              <th>Label (বাংলা / English)</th>
              <th>Printer &amp; mode</th>
              <th class="num">1-sided</th>
              <th class="num">2-sided</th>
              <th>State</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    `;

    wrap.querySelectorAll('[data-opt-edit]').forEach((b) => {
      b.addEventListener('click', () => {
        const o = state.options.find((x) => x.id === Number(b.dataset.optEdit));
        if (!o) return;
        $('optFormHeading').textContent = 'Edit print option';
        $('optId').value = String(o.id);
        $('optNameBN').value = o.name_bn;
        $('optNameEN').value = o.name_en;
        $('optDescBN').value = o.description_bn || '';
        $('optDescEN').value = o.description_en || '';
        $('optPrinter').value = o.printer_name;
        $('optColorMode').value = o.color_mode;
        $('optPriceSingle').value = String(o.price_single);
        $('optPriceDuplex').value = String(o.price_duplex);
        $('optPaperSize').value = o.paper_size || 'A4';
        $('optSortOrder').value = String(o.sort_order || 1);
        $('optAllowDuplex').checked = Boolean(o.allow_duplex);
        $('optAutoPrint').checked = Boolean(o.auto_print);
        $('optEnabled').checked = Boolean(o.enabled);
        $('optFormMsg').textContent = '';
        syncOptionCapabilities(false);
        setOptionFormOpen(true);
        $('optNameBN').focus();
      });
    });

    wrap.querySelectorAll('[data-opt-del]').forEach((b) => {
      b.addEventListener('click', async () => {
        if (!confirm('Delete this print option?')) return;
        try {
          await api(`/api/admin/options/${b.dataset.optDel}`, { method: 'DELETE' });
          await loadOverview();
        } catch (e) {
          showError(e.message);
        }
      });
    });
    syncOptionActionButtons();
  }

  function syncOptionActionButtons() {
    const isOpen = $('optFormPanel') && !$('optFormPanel').hidden;
    if ($('optNewBtn')) $('optNewBtn').disabled = isOpen;
    document.querySelectorAll('#optionsTableWrap [data-opt-edit], #optionsTableWrap [data-opt-del]').forEach((btn) => {
      btn.disabled = isOpen;
    });
  }

  function syncOptionCapabilities(autoSet = false) {
    const printerName = $('optPrinter').value;
    const p = state.printers.find((x) => x.name === printerName);
    if (!p) return;

    const dupChk = $('optAllowDuplex');
    const dupPrice = $('optPriceDuplex');
    const canDup = Boolean(p.effective_duplex);
    dupChk.disabled = !canDup;
    dupChk.parentElement.style.opacity = canDup ? '' : '0.55';
    if (!canDup) {
      dupChk.checked = false;
    } else if (autoSet) {
      dupChk.checked = true;
    }
    dupPrice.disabled = !canDup || !dupChk.checked;

    const colOpt = $('optColorMode').querySelector('option[value="color"]');
    if (colOpt) {
      colOpt.disabled = !p.effective_color;
      if (!p.effective_color) {
        $('optColorMode').value = 'bw';
      } else if (autoSet) {
        $('optColorMode').value = 'color';
      }
    }
  }

  function setOptionFormOpen(open) {
    if ($('optFormPanel')) $('optFormPanel').hidden = !open;
    syncOptionActionButtons();
  }

  function resetOptionForm() {
    $('optFormHeading').textContent = 'Add new print option';
    $('optId').value = '';
    $('optionForm').reset();
    $('optPaperSize').value = 'A4';
    $('optPriceSingle').value = '2';
    $('optPriceDuplex').value = '3';
    $('optSortOrder').value = String(state.options.length + 1);
    $('optAutoPrint').checked = true;
    $('optEnabled').checked = true;
    $('optFormMsg').textContent = '';
    syncOptionCapabilities(true);
    setOptionFormOpen(false);
  }

  function renderPDFEngine() {
    const badge = $('pdfEngineBadge');
    const dlBtn = $('pdfiumDownloadBtn');
    const eng = state.pdfEngine;
    if (!badge || !eng) return;
    if (eng.available) {
      badge.className = 'tag tag--printed';
      badge.textContent = 'PDF engine: PDFium';
      badge.title = eng.path ? `Active: ${eng.path}` : 'Fast vector PDF printing active';
      if (dlBtn) dlBtn.hidden = true;
    } else if (eng.engine === 'preview') {
      badge.className = 'tag tag--queued';
      badge.textContent = 'PDF engine: Preview';
      badge.title = 'Non-Windows preview build';
      if (dlBtn) dlBtn.hidden = true;
    } else {
      badge.className = 'tag tag--queued';
      badge.textContent = 'PDF engine: PowerShell fallback';
      const checked = (eng.search_paths || []).join(' or ');
      badge.title = checked ? `pdfium.dll not found (checked: ${checked})` : 'pdfium.dll not found';
      if (dlBtn) dlBtn.hidden = !eng.downloadable;
    }
  }

  function renderPrinters() {
    renderPDFEngine();
    const el = $('printersContainer');
    if (state.printers.length === 0) {
      el.innerHTML = `<div class="state-box">No installed printers detected on this machine.</div>`;
      return;
    }

    const rows = state.printers.map((p, idx) => `
      <tr>
        <td>
          <div class="cell-primary">${escapeHtml(p.name)} ${p.is_default ? '<span class="tag">Default</span>' : ''} ${p.is_virtual_preview ? '<span class="tag tag--review">Preview</span>' : ''}</div>
          <div class="cell-meta">${escapeHtml(p.driver)} (Port: ${escapeHtml(p.port)})</div>
        </td>
        <td>
          <div class="cell-meta">Detected: Color ${p.detected_color ? 'Yes' : 'No'}, Duplex ${p.detected_duplex ? 'Yes' : 'No'}</div>
          <div class="cell-meta"><strong>Effective:</strong> Color ${p.effective_color ? 'Yes' : 'No'}, Duplex ${p.effective_duplex ? 'Yes' : 'No'}</div>
        </td>
        <td>
          <label class="check-row"><input type="checkbox" data-p-ov="${idx}" ${p.override_enabled ? 'checked' : ''}> Manual override</label>
          <label class="check-row" style="${p.override_enabled ? '' : 'opacity:0.55;'}"><input type="checkbox" data-p-col="${idx}" ${p.effective_color ? 'checked' : ''} ${p.override_enabled ? '' : 'disabled'}> Supports Color</label>
          <label class="check-row" style="${p.override_enabled ? '' : 'opacity:0.55;'}"><input type="checkbox" data-p-dup="${idx}" ${p.effective_duplex ? 'checked' : ''} ${p.override_enabled ? '' : 'disabled'}> Supports Auto-Duplex</label>
        </td>
        <td>
          <input class="input" style="max-width:90px;" data-p-paper="${idx}" value="${escapeHtml(p.paper_size || 'A4')}">
        </td>
        <td>
          <button type="button" class="btn btn--primary btn--sm" data-p-save="${idx}">Save</button>
        </td>
      </tr>
    `).join('');

    el.innerHTML = `
      <div class="table-wrap">
        <table class="ledger">
          <thead>
            <tr>
              <th>Printer</th>
              <th>Capabilities</th>
              <th>Override settings</th>
              <th>Default paper</th>
              <th>Save</th>
            </tr>
          </thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    `;

    el.querySelectorAll('[data-p-ov]').forEach((ov) => {
      ov.addEventListener('change', () => {
        const idx = Number(ov.dataset.pOv);
        const p = state.printers[idx];
        const col = el.querySelector(`[data-p-col="${idx}"]`);
        const dup = el.querySelector(`[data-p-dup="${idx}"]`);
        const enabled = ov.checked;
        col.disabled = !enabled;
        dup.disabled = !enabled;
        col.parentElement.style.opacity = enabled ? '' : '0.55';
        dup.parentElement.style.opacity = enabled ? '' : '0.55';
        if (!enabled) {
          col.checked = Boolean(p.detected_color);
          dup.checked = Boolean(p.detected_duplex);
        }
      });
    });

    el.querySelectorAll('[data-p-save]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const idx = Number(btn.dataset.pSave);
        const p = state.printers[idx];
        const ovOn = el.querySelector(`[data-p-ov="${idx}"]`).checked;
        try {
          await api('/api/admin/printers', {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              printer_name: p.name,
              override_enabled: ovOn,
              supports_color: el.querySelector(`[data-p-col="${idx}"]`).checked,
              supports_duplex: el.querySelector(`[data-p-dup="${idx}"]`).checked,
              paper_size: el.querySelector(`[data-p-paper="${idx}"]`).value.trim() || 'A4',
              notes: p.notes || '',
            }),
          });
          await loadOverview();
          showToast(ovOn ? `Saved ${p.name} (manual override on).` : `Saved ${p.name} (using detected capabilities).`);
        } catch (e) {
          showError(e.message);
        }
      });
    });
  }

  function syncNetworkModePanels() {
    const mode = $('netModeSelect') ? $('netModeSelect').value : 'lan';
    const n = state.network || {};
    const ts = n.tailscale || {};
    if ($('customUrlBlock')) $('customUrlBlock').hidden = mode !== 'port_forward';
    if ($('cloudflareBlock')) $('cloudflareBlock').hidden = mode !== 'tunnel' && !n.tunnel_running;
    if ($('tailscaleBlock')) $('tailscaleBlock').hidden = mode !== 'tailscale' && !ts.running;
  }

  function renderNetwork() {
    if (!state.network || !state.settings) return;
    const n = state.network;
    $('activePublicURL').value = n.effective_public_url || n.lan_url;
    $('openUrlLink').href = n.effective_public_url || n.lan_url;
    if ($('tsHostname') && state.settings.tailscale_hostname && document.activeElement !== $('tsHostname')) {
      $('tsHostname').value = state.settings.tailscale_hostname;
    }
    if (document.activeElement !== $('netModeSelect')) {
      $('netModeSelect').value = state.settings.network_mode || 'lan';
    }
    if (document.activeElement !== $('netOverrideURL')) {
      $('netOverrideURL').value = state.settings.public_url_override || '';
    }
    const qrURL = `/api/admin/qr.png?url=${encodeURIComponent(n.effective_public_url || n.lan_url)}&t=${Date.now()}`;
    $('qrImage').src = qrURL;
    if ($('qrDownloadLink')) $('qrDownloadLink').href = `/api/admin/qr.png?url=${encodeURIComponent(n.effective_public_url || n.lan_url)}`;
    $('qrCaption').textContent = n.effective_public_url || n.lan_url;

    $('tunnelStartBtn').hidden = n.tunnel_running;
    $('tunnelStopBtn').hidden = !n.tunnel_running;

    if (n.tunnel_running) {
      $('tunnelStatusText').textContent = n.tunnel_url ? 'Tunnel running: ' + n.tunnel_url : 'Starting Cloudflare Quick Tunnel…';
    } else if (!n.tunnel_available) {
      $('tunnelStatusText').textContent = 'cloudflared is not installed on this PC. Use LAN Wi-Fi QR or Built-in Tailscale Funnel instead.';
    } else if (n.tunnel_error) {
      $('tunnelStatusText').textContent = n.tunnel_error;
    } else {
      $('tunnelStatusText').textContent = 'Ready to start a temporary HTTPS URL.';
    }

    const ts = n.tailscale || {};
    if ($('tsStartBtn')) $('tsStartBtn').hidden = Boolean(ts.running);
    if ($('tsStopBtn')) $('tsStopBtn').hidden = !ts.running;
    if ($('tsAuthLink')) {
      $('tsAuthLink').hidden = !ts.auth_url;
      if (ts.auth_url) $('tsAuthLink').href = ts.auth_url;
    }
    if ($('tsStatusText')) {
      if (ts.connected && ts.url) {
        $('tsStatusText').textContent = 'Funnel live (permanent URL): ' + ts.url;
      } else if (ts.running && ts.auth_url) {
        $('tsStatusText').textContent = 'Waiting for one-time Tailscale sign-in — click "Sign in to Tailscale".';
      } else if (ts.running) {
        $('tsStatusText').textContent = 'Connecting embedded Tailscale Funnel node…';
      } else if (ts.error) {
        $('tsStatusText').textContent = ts.error;
      } else {
        $('tsStatusText').textContent = 'Off (using LAN / selected mode).';
      }
    }
    syncNetworkModePanels();
    if (ts.running && !(ts.connected && ts.url)) ensureTsPolling();
  }

  let tsPollTimer = null;
  function ensureTsPolling() {
    if (tsPollTimer) return;
    tsPollTimer = setInterval(async () => {
      try {
        const net = await api('/api/admin/network');
        state.network = net;
        renderNetwork();
        const ts = net.tailscale || {};
        if (!ts.running || (ts.connected && ts.url)) {
          clearInterval(tsPollTimer);
          tsPollTimer = null;
        }
      } catch {
        clearInterval(tsPollTimer);
        tsPollTimer = null;
      }
    }, 2000);
  }

  function renderSettings() {
    const s = state.settings;
    if (!s) return;
    $('setShopBN').value = s.shop_name_bn || '';
    $('setShopEN').value = s.shop_name_en || '';
    $('setPriceUnit').value = s.price_unit || '৳';
    $('setDefaultLang').value = s.default_lang || 'bn';
    $('setGlobalMode').value = s.global_mode || 'approval';
    $('setUploadDir').value = s.upload_dir || '';
    $('setMaxMB').value = String(s.max_upload_mb || 50);
    $('setRetention').value = String(s.retention_days || 0);
    $('setAutoMarkPaid').checked = s.auto_mark_paid !== false;
    $('setAutostart').checked = Boolean(s.autostart_enabled);
    $('setSound').checked = Boolean(s.sound_enabled);
    $('setAutoMaxSheets').value = String(s.auto_max_sheets ?? 20);
    $('setAutoMaxPrice').value = String(s.auto_max_price ?? 100);
    $('setAutoMaxCopies').value = String(s.auto_max_copies ?? 5);
    $('setAutoHoldImages').checked = Boolean(s.auto_hold_images);
  }

  function renderStatsTable() {
    const st = state.stats;
    if (!st) return;
    const rows = [
      ['Today', st.today],
      ['Last 7 days', st.week],
      ['All time', st.all_time],
    ].map(([label, b]) => `
      <tr>
        <td class="cell-primary">${label}</td>
        <td class="num">${b.jobs}</td>
        <td class="num">${b.printed_jobs}</td>
        <td class="num">${b.pages}</td>
        <td class="num">${b.sheets}</td>
        <td class="num">${money(b.paid_total)}</td>
        <td class="num">${money(b.unpaid_total)}</td>
      </tr>
    `).join('');

    $('statsTableWrap').innerHTML = `
      <div class="table-wrap">
        <table class="ledger">
          <thead>
            <tr>
              <th>Period</th>
              <th class="num">Jobs</th>
              <th class="num">Printed</th>
              <th class="num">Pages</th>
              <th class="num">Sheets</th>
              <th class="num">Paid</th>
              <th class="num">Unpaid</th>
            </tr>
          </thead>
          <tbody>${rows}</tbody>
        </table>
      </div>
    `;
  }

  function connectEvents() {
    if (state.eventSource) state.eventSource.close();
    const es = new EventSource('/api/admin/events');
    es.onmessage = (ev) => {
      try {
        const msg = JSON.parse(ev.data);
        if (msg.type === 'job_created') {
          playChime();
          loadOverview({ queueOnly: true });
        } else if (msg.type === 'job_updated') {
          loadOverview({ queueOnly: true });
        } else if (msg.type === 'settings_updated') {
          const active = document.activeElement;
          const editingForm = active && (active.closest('#panel-network') || active.closest('#settingsForm'));
          loadOverview({ queueOnly: Boolean(editingForm) });
        }
      } catch {}
    };
    es.onopen = () => { $('liveConnLabel').textContent = 'Live updates active'; };
    es.onerror = () => { $('liveConnLabel').textContent = 'Reconnecting…'; };
    state.eventSource = es;
  }

  // Event wiring
  ['queue', 'options', 'printers', 'network', 'stats', 'settings'].forEach((t) => {
    $('tab-' + t).addEventListener('click', () => switchTab(t));
  });

  document.querySelectorAll('.filter-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.filter = btn.dataset.filter;
      document.querySelectorAll('.filter-btn').forEach((b) => b.setAttribute('aria-pressed', String(b === btn)));
      renderQueue();
    });
  });

  $('refreshQueueBtn').addEventListener('click', loadOverview);
  $('refreshPrintersBtn').addEventListener('click', loadOverview);
  if ($('pdfiumDownloadBtn')) {
    $('pdfiumDownloadBtn').addEventListener('click', async () => {
      const btn = $('pdfiumDownloadBtn');
      const prev = btn.textContent;
      btn.disabled = true;
      btn.textContent = 'Downloading…';
      try {
        const res = await api('/api/admin/pdfium/download', { method: 'POST' });
        state.pdfEngine = res.pdf_engine || null;
        renderPDFEngine();
        showToast('PDFium installed — fast vector printing active.');
      } catch (err) {
        showToast(err.message);
      } finally {
        btn.disabled = false;
        btn.textContent = prev;
      }
    });
  }
  if ($('queueSearch')) {
    $('queueSearch').addEventListener('input', (e) => {
      state.search = e.target.value;
      renderQueue();
    });
  }
  if ($('tsStartBtn')) {
    $('tsStartBtn').addEventListener('click', async () => {
      const hostname = ($('tsHostname').value || 'printdesk').trim();
      const authKey = ($('tsAuthKey').value || '').trim();
      $('tsStatusText').textContent = 'Starting embedded Tailscale Funnel…';
      try {
        state.network = await api('/api/admin/tailscale/start', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ hostname, auth_key: authKey }),
        });
        $('tsAuthKey').value = '';
        await loadOverview();
        ensureTsPolling();
      } catch (err) {
        $('tsStatusText').textContent = err.message;
      }
    });
  }

  if ($('tsStopBtn')) {
    $('tsStopBtn').addEventListener('click', async () => {
      try {
        state.network = await api('/api/admin/tailscale/stop', { method: 'POST' });
        await loadOverview();
      } catch (err) {
        $('tsStatusText').textContent = err.message;
      }
    });
  }

  if ($('qrPrintBtn')) {
    $('qrPrintBtn').addEventListener('click', () => {
      const url = $('activePublicURL').value || '';
      const qrSrc = $('qrImage').src;
      const w = window.open('', '_blank', 'width=520,height=640');
      if (!w) return;
      w.document.write(`<!doctype html><html><head><title>PrintDesk QR</title><style>body{font-family:system-ui,sans-serif;text-align:center;padding:40px}img{width:280px;height:280px;border:1px solid #222;padding:12px}p{font-size:16px;margin:14px 0;word-break:break-all}</style></head><body><h1>Scan to Print</h1><img src="${escapeHtml(qrSrc)}" alt="QR code"><p>${escapeHtml(url)}</p><p>স্ক্যান করে ফাইল আপলোড করুন</p><script>window.onload=()=>{window.print();}</script></body></html>`);
      w.document.close();
    });
  }

  $('pauseToggleBtn').addEventListener('click', async () => {
    if (!state.settings) return;
    try {
      await api('/api/admin/pause', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ paused: !state.settings.uploads_paused }),
      });
      await loadOverview();
    } catch (e) {
      showError(e.message);
    }
  });

  $('soundToggleBtn').addEventListener('click', async () => {
    if (!state.settings) return;
    const next = { ...state.settings, sound_enabled: !state.settings.sound_enabled };
    try {
      await api('/api/admin/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(next),
      });
      await loadOverview();
    } catch (e) {
      showError(e.message);
    }
  });

  $('optionForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    const id = $('optId').value;
    const payload = {
      name_bn: $('optNameBN').value.trim(),
      name_en: $('optNameEN').value.trim(),
      description_bn: $('optDescBN').value.trim(),
      description_en: $('optDescEN').value.trim(),
      printer_name: $('optPrinter').value,
      color_mode: $('optColorMode').value,
      price_single: Number($('optPriceSingle').value || 0),
      price_duplex: Number($('optPriceDuplex').value || 0),
      paper_size: $('optPaperSize').value.trim() || 'A4',
      sort_order: Number($('optSortOrder').value || 1),
      allow_duplex: $('optAllowDuplex').checked,
      auto_print: $('optAutoPrint').checked,
      enabled: $('optEnabled').checked,
    };
    try {
      if (id) {
        await api(`/api/admin/options/${id}`, {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
      } else {
        await api('/api/admin/options', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
      }
      resetOptionForm();
      if ($('optTopMsg')) $('optTopMsg').textContent = '';
      showToast('Print option saved.');
      await loadOverview();
    } catch (err) {
      $('optFormMsg').textContent = err.message;
    }
  });

  if ($('optNewBtn')) {
    $('optNewBtn').addEventListener('click', () => {
      resetOptionForm();
      if ($('optTopMsg')) $('optTopMsg').textContent = '';
      syncOptionCapabilities(true);
      setOptionFormOpen(true);
      $('optNameBN').focus();
    });
  }

  $('optPrinter').addEventListener('change', () => syncOptionCapabilities(true));
  $('optAllowDuplex').addEventListener('change', () => syncOptionCapabilities(false));

  $('optResetBtn').addEventListener('click', resetOptionForm);

  $('copyUrlBtn').addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText($('activePublicURL').value);
      $('copyMsg').textContent = 'Copied to clipboard.';
    } catch {
      $('copyMsg').textContent = 'Select and copy the URL manually.';
    }
  });

  $('netModeSelect').addEventListener('change', syncNetworkModePanels);

  $('saveNetBtn').addEventListener('click', async () => {
    if (!state.settings) return;
    const next = {
      ...state.settings,
      network_mode: $('netModeSelect').value,
      public_url_override: $('netOverrideURL').value.trim(),
    };
    try {
      await api('/api/admin/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(next),
      });
      await loadOverview();
      $('copyMsg').textContent = 'Network settings saved.';
    } catch (e) {
      showError(e.message);
    }
  });

  $('tunnelStartBtn').addEventListener('click', async () => {
    try {
      await api('/api/admin/tunnel/start', { method: 'POST' });
      setTimeout(loadOverview, 1500);
      await loadOverview();
    } catch (e) {
      showError(e.message);
    }
  });

  $('tunnelStopBtn').addEventListener('click', async () => {
    await api('/api/admin/tunnel/stop', { method: 'POST' });
    await loadOverview();
  });

  $('settingsForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!state.settings) return;
    const next = {
      ...state.settings,
      shop_name_bn: $('setShopBN').value.trim(),
      shop_name_en: $('setShopEN').value.trim(),
      price_unit: $('setPriceUnit').value.trim() || '৳',
      default_lang: $('setDefaultLang').value,
      global_mode: $('setGlobalMode').value,
      upload_dir: $('setUploadDir').value.trim(),
      max_upload_mb: Number($('setMaxMB').value || 50),
      retention_days: Number($('setRetention').value || 0),
      auto_mark_paid: $('setAutoMarkPaid').checked,
      autostart_enabled: $('setAutostart').checked,
      sound_enabled: $('setSound').checked,
      auto_max_sheets: Math.max(0, Number($('setAutoMaxSheets').value || 0)),
      auto_max_price: Math.max(0, Number($('setAutoMaxPrice').value || 0)),
      auto_max_copies: Math.max(0, Number($('setAutoMaxCopies').value || 0)),
      auto_hold_images: $('setAutoHoldImages').checked,
    };
    try {
      await api('/api/admin/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(next),
      });
      $('settingsMsg').textContent = '';
      showToast('Settings saved.');
      await loadOverview();
    } catch (err) {
      $('settingsMsg').textContent = err.message;
    }
  });

  if ($('pickUploadDirBtn')) {
    $('pickUploadDirBtn').addEventListener('click', async () => {
      const btn = $('pickUploadDirBtn');
      btn.disabled = true;
      try {
        const res = await api('/api/admin/pick-folder', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ initial_dir: $('setUploadDir').value.trim() }),
        });
        if (!res.cancelled && res.path) {
          $('setUploadDir').value = res.path;
          showToast('Folder selected — click Save settings to apply.');
        }
      } catch (err) {
        showToast(err.message);
      } finally {
        btn.disabled = false;
      }
    });
  }

  if ($('goOptionsLink')) {
    $('goOptionsLink').addEventListener('click', () => switchTab('options'));
  }

  $('pruneBtn').addEventListener('click', async () => {
    try {
      const res = await api('/api/admin/prune', { method: 'POST' });
      $('settingsMsg').textContent = res.message || `Removed ${res.removed} old file(s).`;
    } catch (err) {
      $('settingsMsg').textContent = err.message;
    }
  });

  if ($('updCheckBtn')) {
    $('updCheckBtn').addEventListener('click', async () => {
      const incBeta = $('updIncludeBeta').checked;
      $('updStatusMsg').textContent = 'Checking GitHub Releases…';
      $('updApplyBtn').hidden = true;
      $('updNotes').hidden = true;
      try {
        const res = await api(`/api/admin/update/check?prerelease=${incBeta ? '1' : '0'}`);
        $('updCurrentVer').textContent = res.current_version || '0.0.0-dev';
        if (res.update_available) {
          const kind = res.is_prerelease ? ' (beta)' : '';
          $('updStatusMsg').textContent = `Update available: ${res.latest_version}${kind}${res.has_checksum ? '' : ' (missing checksums.txt)'}`;
          $('updApplyBtn').hidden = !res.has_checksum;
          if (res.notes) {
            $('updNotes').textContent = res.notes;
            $('updNotes').hidden = false;
          }
        } else if (res.latest_version) {
          $('updStatusMsg').textContent = `Up to date (latest release: ${res.latest_version}).`;
        } else {
          $('updStatusMsg').textContent = 'No releases published yet.';
        }
      } catch (err) {
        $('updStatusMsg').textContent = err.message;
      }
    });
  }

  if ($('updApplyBtn')) {
    $('updApplyBtn').addEventListener('click', async () => {
      if (!confirm('Download update, verify SHA256, and restart PrintDesk now? Wait until active prints finish.')) return;
      const incBeta = $('updIncludeBeta').checked;
      $('updApplyBtn').disabled = true;
      $('updStatusMsg').textContent = 'Downloading and verifying update…';
      try {
        const res = await api('/api/admin/update/apply', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ include_prerelease: incBeta }),
        });
        $('updStatusMsg').textContent = `Updated to ${res.latest_version}. Restarting PrintDesk… reload in a few seconds.`;
      } catch (err) {
        $('updStatusMsg').textContent = err.message;
        $('updApplyBtn').disabled = false;
      }
    });
  }

  loadOverview();
  connectEvents();
})();
