// LookStudio · AI 试衣间（双槽位配对、我的常用人像、对比滑块、多轮微调与版本链）
window.LookStudio = (function(){
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));

  let personSrc = '';
  let garment = null; // { id, src, thumb, label }
  let versions = [];  // [{ label, info, dataUrl }]
  let verIdx = -1;
  let compareOn = false;
  let pickerMode = 'garment'; // 'garment' | 'portrait'
  let pickerDb = 'real';

  function updateStudioDot(){
    const dot = document.getElementById('studioDot');
    const badge = document.getElementById('deskStudioBadge');
    const count = (personSrc ? 1 : 0) + (garment ? 1 : 0);
    if (dot) dot.hidden = count === 0;
    if (badge) { badge.hidden = count === 0; badge.textContent = String(count); }
  }

  function renderSlots(){
    const pSlot = document.getElementById('personSlot');
    const gSlot = document.getElementById('garmentSlot');
    const saveBtn = document.getElementById('studioSavePortraitBtn');

    if (personSrc) {
      pSlot.classList.add('filled');
      pSlot.innerHTML = `<img src="${esc(personSrc)}" alt="人像"><span class="slot-badge">人像</span><button type="button" class="slot-rm" id="rmPersonBtn" aria-label="移除人像">×</button>`;
      document.getElementById('rmPersonBtn').onclick = e => { e.stopPropagation(); personSrc = ''; renderSlots(); syncCompareUI(); };
    } else {
      pSlot.classList.remove('filled');
      pSlot.innerHTML = `<span class="slot-empty-ico">👤</span><span class="slot-empty-tx">选择人像</span><span class="slot-empty-sub">拍照 / 常用人像 / 模特库</span>`;
    }

    if (garment) {
      gSlot.classList.add('filled');
      gSlot.innerHTML = `<img src="${esc(garment.thumb || garment.src)}" alt="服装"><span class="slot-badge">${esc(garment.label || '服装')}</span><button type="button" class="slot-rm" id="rmGarmentBtn" aria-label="移除服装">×</button>`;
      document.getElementById('rmGarmentBtn').onclick = e => { e.stopPropagation(); garment = null; renderSlots(); };
    } else {
      gSlot.classList.remove('filled');
      gSlot.innerHTML = `<span class="slot-empty-ico">👗</span><span class="slot-empty-tx">选择服装</span><span class="slot-empty-sub">从图库挑选 / 上传服装</span>`;
    }

    if (saveBtn) saveBtn.hidden = !(personSrc && LookAPI.getToken());
    updateStudioDot();
  }

  function setPersonUrl(url){
    personSrc = url;
    renderSlots();
    syncCompareUI();
  }
  function pickPersonFromGallery(item){
    setPersonUrl(LookGallery.itemThumb(item));
    LookAPI.track('pick_portrait', item.id);
    window.LookApp?.toast('已选定试穿人像');
  }
  function pickGarmentFromGallery(item){
    garment = {
      id: item.id,
      src: LookGallery.itemFull(item),
      thumb: LookGallery.itemThumb(item),
      label: LookGallery.catLabel(item.カテゴリ) || item.id,
    };
    LookAPI.track('pick_garment', item.id, garment.label);
    renderSlots();
    window.LookApp?.toast('已选定服装，点击立即试穿');
  }

  // ===== 我的常用人像（不限数量）=====
  async function loadMyPortraits(){
    const strip = document.getElementById('studioMyPortraits');
    const wrap = document.getElementById('studioMyPortraitsWrap');
    if (!strip || !wrap) return;
    if (!LookAPI.getToken()) { wrap.hidden = true; return; }
    wrap.hidden = false;
    try {
      const list = await LookAPI.request('/api/v1/user/portraits');
      if (!list.length) {
        strip.innerHTML = `<span style="font-size:12px;color:var(--tx3);padding:8px 0">上传照片后点右侧「+ 存为常用」，下次一键复用</span>`;
        return;
      }
      strip.innerHTML = list.map(p => {
        const src = LookAPI.mediaUrl(p.image_url, true);
        return `<div class="mini-portrait ${personSrc === src ? 'active' : ''}" data-url="${esc(src)}">
          <img loading="lazy" src="${esc(src)}" alt="${esc(p.label)}">
          <button type="button" class="mini-portrait-del" data-del="${p.id}" aria-label="删除">×</button>
        </div>`;
      }).join('');
    } catch(_) {}
  }

  async function saveCurrentPortrait(){
    if (!personSrc || !LookAPI.getToken()) return;
    const btn = document.getElementById('studioSavePortraitBtn');
    btn.disabled = true;
    btn.textContent = '保存中…';
    try {
      const dataUrl = await LookAPI.prepareImageDataUrl(personSrc, 1280);
      await LookAPI.request('/api/v1/user/portraits', {
        method: 'POST',
        body: JSON.stringify({ image: dataUrl, label: '常用人像' }),
      });
      window.LookApp?.toast('已保存到我的常用人像');
      await loadMyPortraits();
      window.LookApp?.loadMeData();
    } catch(err) {
      window.LookApp?.toast(err.message || '保存失败');
    } finally {
      btn.disabled = false;
      btn.textContent = '+ 存为常用';
    }
  }

  // ===== 对比滑块与版本展示 =====
  function syncCompareUI(){
    const wrap = document.getElementById('compareWrap');
    const singleImg = document.getElementById('resultImg');
    const toggleBtn = document.getElementById('compareToggleBtn');
    const cur = versions[verIdx];
    const canCompare = Boolean(personSrc && cur);
    if (toggleBtn) toggleBtn.hidden = !canCompare;
    if (!canCompare) compareOn = false;

    if (compareOn && canCompare) {
      document.getElementById('compareBeforeImg').src = personSrc;
      document.getElementById('compareAfterImg').src = cur.dataUrl;
      wrap.classList.add('active');
      singleImg.hidden = true;
      toggleBtn.classList.add('on');
      toggleBtn.textContent = '🖼 单图查看';
    } else {
      wrap.classList.remove('active');
      if (cur) singleImg.hidden = false;
      if (toggleBtn) { toggleBtn.classList.remove('on'); toggleBtn.textContent = '↔ 对比原图'; }
    }
  }

  function renderVersionBar(){
    const bar = document.getElementById('versionBar');
    if (versions.length <= 1) { bar.hidden = true; return; }
    bar.hidden = false;
    bar.innerHTML = versions.map((v, i) =>
      `<button type="button" class="ver-pill ${i === verIdx ? 'active' : ''}" data-ver="${i}">${esc(v.label)}</button>`
    ).join('');
  }

  function showVersion(idx){
    const v = versions[idx];
    if (!v) return;
    verIdx = idx;
    document.getElementById('resultPlaceholder').hidden = true;
    const img = document.getElementById('resultImg');
    img.src = v.dataUrl;
    img.hidden = false;
    document.getElementById('resultActions').hidden = false;
    document.getElementById('refineCard').hidden = false;
    syncCompareUI();
    renderVersionBar();
  }

  function loadExternalResult(dataUrl, info, label = '历史记录'){
    versions = [{ label, info, dataUrl }];
    compareOn = false;
    showVersion(0);
    window.LookApp?.switchTab('studio');
  }

  function setStatus(msg, isErr = false){
    const el = document.getElementById('studioStatus');
    el.textContent = msg || '';
    el.className = 'status-line' + (isErr ? ' err' : '');
  }

  // ===== 执行 AI 试穿 =====
  async function runTryon(){
    if (!LookAPI.getToken()) { window.LookApp?.openAuth('login'); return; }
    if (!personSrc) { setStatus('请先上传或选择一张人像照片', true); return; }
    if (!garment) { setStatus('请先选择或上传一件服装', true); return; }
    const modelSel = document.getElementById('studioModel');
    if (!modelSel.value) { setStatus('管理员尚未配置可用模型', true); return; }

    const btn = document.getElementById('runTryonBtn');
    LookAPI.track('run_tryon', garment.id || 'custom', modelSel.value);
    btn.disabled = true;
    btn.innerHTML = `<span class="spinner"></span><span>AI 正在试穿合成中…</span>`;
    setStatus('正在处理图片并调用大模型，通常需要 15~25 秒');

    try {
      const personB64 = await LookAPI.prepareImageDataUrl(personSrc, 1280);
      const garmentB64 = await LookAPI.prepareImageDataUrl(garment.src, 1280);
      const data = await LookAPI.request('/tryon', {
        method: 'POST',
        body: JSON.stringify({
          person_image: personB64,
          garment_image: garmentB64,
          model: modelSel.value,
          size: '1024x1536',
          lang: 'zh',
          cost_acknowledged: true,
        }),
      });
      const info = LookAPI.resolveResultImageInfo(data.image, data.mime);
      const url = LookAPI.createResultImageDataUrl(info);
      versions = [{ label: 'v1 初版', info, dataUrl: url }];
      compareOn = false;
      showVersion(0);
      setStatus('试穿完成，已自动保存到云端生成记录');
      document.getElementById('resultStage')?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      window.LookApp?.loadMeData();
    } catch(err) {
      if (err.status === 401) { window.LookApp?.onAuthExpired(); return; }
      setStatus(err.message || '换装失败，请重试', true);
    } finally {
      btn.disabled = false;
      btn.innerHTML = `<span>✨ 立即试穿</span>`;
    }
  }

  // ===== 多轮继续微调 =====
  async function runRefine(){
    if (!LookAPI.getToken()) { window.LookApp?.openAuth('login'); return; }
    const cur = versions[verIdx];
    if (!cur) return;
    const input = document.getElementById('refineInput');
    const inst = input.value.trim();
    if (!inst) { setStatus('请输入修改指令或点选上方快捷标签', true); input.focus(); return; }

    const btn = document.getElementById('refineBtn');
    LookAPI.track('run_refine', document.getElementById('studioModel').value, inst);
    btn.disabled = true;
    btn.textContent = '微调中…';
    setStatus('正在基于当前图片进行高保真微调…');
    try {
      let personB64 = '';
      if (personSrc) {
        try { personB64 = await LookAPI.prepareImageDataUrl(personSrc, 1280); } catch(_) {}
      }
      const data = await LookAPI.request('/api/v1/tryon/refine', {
        method: 'POST',
        body: JSON.stringify({
          base_image: cur.dataUrl,
          person_image: personB64,
          instruction: inst,
          model: document.getElementById('studioModel').value,
          size: '1024x1536',
          lang: 'zh',
        }),
      });
      const info = LookAPI.resolveResultImageInfo(data.image, data.mime);
      const url = LookAPI.createResultImageDataUrl(info);
      const vNum = versions.length + 1;
      versions.push({ label: `v${vNum} 微调`, info, dataUrl: url });
      showVersion(versions.length - 1);
      input.value = '';
      setStatus(`微调完成（已保存为 v${vNum}）`);
      window.LookApp?.loadMeData();
    } catch(err) {
      if (err.status === 401) { window.LookApp?.onAuthExpired(); return; }
      setStatus(err.message || '微调失败，请重试', true);
    } finally {
      btn.disabled = false;
      btn.textContent = '✨ 修改';
    }
  }

  // ===== 快速选择抽屉（选图库服装 / 选 AI 模特）=====
  async function openPicker(mode){
    pickerMode = mode;
    const sheet = document.getElementById('pickerSheet');
    const title = document.getElementById('pickerTitle');
    const dbBar = document.getElementById('pickerDbBar');
    const search = document.getElementById('pickerSearch');
    search.value = '';
    if (mode === 'portrait') {
      title.textContent = '挑选 AI 模特';
      dbBar.hidden = true;
      sheet.hidden = false;
      document.getElementById('pickerGrid').innerHTML = `<div class="empty-box"><strong>正在加载模特库…</strong></div>`;
      await LookGallery.ensureDbLoaded('portrait');
      renderPickerGrid('');
    } else {
      title.textContent = '从图库选择服装';
      dbBar.hidden = false;
      pickerDb = LookGallery.isDbHidden('real') ? 'anime' : 'real';
      document.querySelectorAll('#pickerDbBar button').forEach(b => {
        b.hidden = LookGallery.isDbHidden(b.dataset.pdb);
        b.classList.toggle('active', b.dataset.pdb === pickerDb);
      });
      sheet.hidden = false;
      await LookGallery.ensureDbLoaded(pickerDb);
      renderPickerGrid('');
    }
  }

  function renderPickerGrid(q){
    const grid = document.getElementById('pickerGrid');
    const db = pickerMode === 'portrait' ? 'portrait' : pickerDb;
    const list = LookGallery.getItems(db).filter(it => {
      if (!q) return true;
      const s = [it.id, it.カテゴリ, LookGallery.catLabel(it.カテゴリ), it.キーワード, it.hairZh, it.styleZh].filter(Boolean).join(' ').toLowerCase();
      return s.includes(q.toLowerCase());
    }).slice(0, 80);
    if (!list.length) {
      grid.innerHTML = `<div class="empty-box"><strong>没有匹配项</strong></div>`;
      return;
    }
    grid.innerHTML = list.map(it =>
      `<article class="look-card" data-pick-id="${esc(it.id)}" data-pick-db="${esc(db)}">
        <img loading="lazy" src="${esc(LookGallery.itemThumb(it))}" alt="${esc(it.id)}">
        <span class="card-tag">${esc(it.isPortrait ? (it.hairZh || it.id) : LookGallery.catLabel(it.カテゴリ))}</span>
      </article>`
    ).join('');
  }

  function bindEvents(){
    const pFile = document.getElementById('personFileInput');
    const gFile = document.getElementById('garmentFileInput');
    document.getElementById('personSlot')?.addEventListener('click', () => pFile.click());
    document.getElementById('garmentSlot')?.addEventListener('click', () => openPicker('garment'));
    document.getElementById('btnUploadPerson')?.addEventListener('click', () => pFile.click());
    document.getElementById('btnPickAiModel')?.addEventListener('click', () => openPicker('portrait'));
    document.getElementById('btnPickGarment')?.addEventListener('click', () => openPicker('garment'));
    document.getElementById('btnUploadGarment')?.addEventListener('click', () => gFile.click());

    pFile?.addEventListener('change', e => {
      const f = e.target.files[0]; if (!f) return;
      LookAPI.track('upload_person', f.name);
      setPersonUrl(URL.createObjectURL(f));
      e.target.value = '';
    });
    gFile?.addEventListener('change', e => {
      const f = e.target.files[0]; if (!f) return;
      LookAPI.track('upload_garment', f.name);
      const url = URL.createObjectURL(f);
      garment = { id: 'custom-upload', src: url, thumb: url, label: '自定义上传' };
      renderSlots();
      e.target.value = '';
    });

    document.getElementById('studioSavePortraitBtn')?.addEventListener('click', saveCurrentPortrait);
    document.getElementById('studioMyPortraits')?.addEventListener('click', async e => {
      const del = e.target.closest('.mini-portrait-del');
      if (del) {
        e.stopPropagation();
        await LookAPI.request(`/api/v1/user/portraits/${del.dataset.del}`, { method: 'DELETE' }).catch(() => {});
        loadMyPortraits();
        window.LookApp?.loadMeData();
        return;
      }
      const item = e.target.closest('.mini-portrait');
      if (item) setPersonUrl(item.dataset.url);
    });

    document.getElementById('studioModel')?.addEventListener('change', e => {
      try { if (e.target.value) localStorage.setItem(LookAPI.LAST_MODEL_KEY, e.target.value); } catch(_) {}
    });
    document.getElementById('runTryonBtn')?.addEventListener('click', runTryon);
    document.getElementById('regenBtn')?.addEventListener('click', runTryon);
    document.getElementById('compareToggleBtn')?.addEventListener('click', () => { compareOn = !compareOn; syncCompareUI(); });
    document.getElementById('compareRange')?.addEventListener('input', e => {
      document.getElementById('compareWrap').style.setProperty('--pos', e.target.value + '%');
    });
    document.getElementById('downloadResultBtn')?.addEventListener('click', () => {
      const cur = versions[verIdx]; if (!cur) return;
      LookAPI.saveImage(cur.dataUrl, `LookStudio-${Date.now()}.${cur.info.extension}`);
    });
    document.getElementById('resultTaobaoBtn')?.addEventListener('click', () => {
      const cur = versions[verIdx]; if (cur) LookAPI.searchEcommerce('taobao', cur.dataUrl, `taobao-look-${Date.now()}.png`);
    });
    document.getElementById('resultPddBtn')?.addEventListener('click', () => {
      const cur = versions[verIdx]; if (cur) LookAPI.searchEcommerce('pdd', cur.dataUrl, `pdd-look-${Date.now()}.png`);
    });
    document.getElementById('versionBar')?.addEventListener('click', e => {
      const btn = e.target.closest('.ver-pill');
      if (btn) showVersion(Number(btn.dataset.ver));
    });
    document.getElementById('refineChips')?.addEventListener('click', e => {
      const ch = e.target.closest('.refine-chip');
      if (ch) {
        const inp = document.getElementById('refineInput');
        inp.value = ch.dataset.inst || ch.textContent;
        inp.focus();
      }
    });
    document.getElementById('refineBtn')?.addEventListener('click', runRefine);
    document.getElementById('refineInput')?.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); runRefine(); } });

    const pickerSheet = document.getElementById('pickerSheet');
    document.getElementById('pickerClose')?.addEventListener('click', () => pickerSheet.hidden = true);
    pickerSheet?.addEventListener('click', e => { if (e.target === pickerSheet) pickerSheet.hidden = true; });
    document.getElementById('pickerDbBar')?.addEventListener('click', async e => {
      const btn = e.target.closest('button[data-pdb]');
      if (!btn) return;
      pickerDb = btn.dataset.pdb;
      document.querySelectorAll('#pickerDbBar button').forEach(b => b.classList.toggle('active', b === btn));
      await LookGallery.ensureDbLoaded(pickerDb);
      renderPickerGrid(document.getElementById('pickerSearch').value.trim());
    });
    let pt;
    document.getElementById('pickerSearch')?.addEventListener('input', e => {
      clearTimeout(pt);
      pt = setTimeout(() => renderPickerGrid(e.target.value.trim()), 150);
    });
    document.getElementById('pickerGrid')?.addEventListener('click', e => {
      const card = e.target.closest('.look-card');
      if (!card) return;
      const item = LookGallery.getItems(card.dataset.pickDb).find(x => x.id === card.dataset.pickId);
      if (!item) return;
      if (pickerMode === 'portrait') pickPersonFromGallery(item);
      else pickGarmentFromGallery(item);
      pickerSheet.hidden = true;
    });
  }

  function init(){
    bindEvents();
    renderSlots();
  }

  return {
    init,
    setPersonUrl,
    pickPersonFromGallery,
    pickGarmentFromGallery,
    loadMyPortraits,
    loadExternalResult,
  };
})();
