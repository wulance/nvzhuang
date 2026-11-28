// LookStudio · 图库引擎（三大图库按需加载、中英检索、管理员隐藏策略、收藏与详情抽屉）
window.LookGallery = (function(){
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const CAT_ZH = {
    '春':'春装','夏':'夏装','秋':'秋装','冬':'冬装',
    'ランジェリー':'内衣','パーティ':'派对','水着':'泳装','セクシー':'性感',
    '短发':'短发','中发':'中发','中长发':'中长发','长发':'长发',
  };
  const ZH_ALIAS = {
    '黑':'black','黑色':'black','白':'white','白色':'white','红':'red','红色':'red','粉':'pink','粉色':'pink',
    '蓝':'blue','蓝色':'blue','绿':'green','绿色':'green','黄':'yellow','紫':'purple','灰':'grey','棕':'brown',
    '裙':'dress','连衣裙':'dress','半身裙':'skirt','裙子':'skirt','外套':'coat','夹克':'jacket','毛衣':'sweater',
    '衬衫':'shirt','牛仔':'denim','牛仔裤':'jeans','短裤':'shorts','裤':'pants','靴':'boots','高跟鞋':'heels',
    '蕾丝':'lace','丝绒':'velvet','缎面':'satin','雪纺':'chiffon','针织':'knit','碎花':'floral','蝴蝶结':'ribbon','百褶':'pleated',
  };
  const DB_SCRIPTS = { anime: 'data-anime.js', portrait: 'data-portrait.js' };
  const loadPromises = {};
  const FAV_KEY = 'nvzhuang_favorites_v1';
  const PAGE_SIZE = 60;

  let currentDb = 'real';
  let currentCat = '';
  let currentQ = '';
  let isRandom = false;
  let shownCount = PAGE_SIZE;
  let randomMap = new Map();
  let viewList = [];

  let hiddenCats = new Set();
  let hiddenDbs = new Set();
  let customGarments = [];
  let favorites = new Set();
  try {
    const raw = JSON.parse(localStorage.getItem(FAV_KEY) || '[]');
    if (Array.isArray(raw)) favorites = new Set(raw.filter(Boolean));
  } catch(_) {}

  function isDbReady(db){
    if (db === 'anime') return typeof D_ANIME !== 'undefined';
    if (db === 'portrait') return typeof D_PORTRAIT !== 'undefined';
    return typeof D !== 'undefined';
  }
  function ensureDbLoaded(db){
    if (isDbReady(db)) return Promise.resolve(true);
    const src = DB_SCRIPTS[db];
    if (!src) return Promise.resolve(true);
    if (loadPromises[db]) return loadPromises[db];
    loadPromises[db] = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = src;
      s.async = true;
      s.onload = () => resolve(true);
      s.onerror = () => { delete loadPromises[db]; reject(new Error('load failed')); };
      document.body.appendChild(s);
    });
    return loadPromises[db];
  }

  function getItems(db = currentDb){
    if (db === 'portrait') return typeof D_PORTRAIT !== 'undefined' ? D_PORTRAIT : [];
    if (db === 'anime') {
      const list = typeof D_ANIME !== 'undefined' ? D_ANIME : [];
      return hiddenCats.size ? list.filter(x => !hiddenCats.has(x.カテゴリ)) : list;
    }
    const base = typeof D !== 'undefined' ? D : [];
    const merged = customGarments.length ? [...customGarments, ...base] : base;
    return hiddenCats.size ? merged.filter(x => !hiddenCats.has(x.カテゴリ)) : merged;
  }

  function itemThumb(item){
    if (item.isCustomPublic) return item.customUrl;
    return 'assets/' + item.サムネ;
  }
  function itemFull(item){
    if (item.isCustomPublic) return item.customUrl;
    return 'assets/' + (item.画像 || item.サムネ);
  }
  function catLabel(ja){ return CAT_ZH[ja] || ja || ''; }
  function favKey(id, db = currentDb){ return `${db}:${id}`; }
  function isFav(id, db = currentDb){ return favorites.has(favKey(id, db)); }
  function toggleFav(id, db = currentDb){
    const k = favKey(id, db);
    if (favorites.has(k)) favorites.delete(k); else favorites.add(k);
    try { localStorage.setItem(FAV_KEY, JSON.stringify([...favorites])); } catch(_) {}
    renderFavoritesView();
    return favorites.has(k);
  }

  function reshuffle(){
    const list = [...getItems()];
    for (let i = list.length - 1; i > 0; i--) {
      const j = Math.floor(Math.random() * (i + 1));
      [list[i], list[j]] = [list[j], list[i]];
    }
    randomMap = new Map(list.map((it, idx) => [it.id, idx]));
  }

  function matchItem(item, q){
    if (!q) return true;
    const hay = [
      item.id, item.カテゴリ, catLabel(item.カテゴリ), item.キーワード,
      item.hairZh, item.styleZh, item.secZh, item.hairEn, item.styleEn,
    ].filter(Boolean).join(' ').toLowerCase();
    return q.split(/\s+/).filter(Boolean).every(w => {
      const alias = ZH_ALIAS[w];
      return hay.includes(w) || (alias && hay.includes(alias));
    });
  }

  function renderDbPills(){
    document.querySelectorAll('#dbPills .db-pill').forEach(btn => {
      btn.hidden = hiddenDbs.has(btn.dataset.db);
      btn.classList.toggle('active', btn.dataset.db === currentDb);
    });
  }

  function renderCatStrip(){
    const el = document.getElementById('catStrip');
    if (!el) return;
    const items = getItems();
    const counts = {};
    const order = [];
    for (const it of items) {
      const c = it.カテゴリ;
      if (!counts[c]) order.push(c);
      counts[c] = (counts[c] || 0) + 1;
    }
    const chips = [
      { v: '', label: '全部', n: items.length, active: !isRandom && currentCat === '' },
      { v: '__random__', label: '随机', n: '', active: isRandom },
      ...order.map(c => ({ v: c, label: catLabel(c), n: counts[c], active: !isRandom && currentCat === c })),
    ];
    el.innerHTML = chips.map(ch =>
      `<button type="button" class="cat-chip ${ch.active ? 'active' : ''}" data-cat="${esc(ch.v)}">${esc(ch.label)}${ch.n !== '' ? `<em>${ch.n}</em>` : ''}</button>`
    ).join('');
  }

  function cardHTML(item, idx, db = currentDb){
    const faved = isFav(item.id, db);
    const tryText = item.isPortrait ? '设为模特' : '试穿';
    return `<article class="look-card" data-idx="${idx}" data-id="${esc(item.id)}" data-db="${esc(db)}">
      <img loading="lazy" decoding="async" src="${esc(itemThumb(item))}" alt="${esc(item.id)}">
      <button type="button" class="card-fav ${faved ? 'on' : ''}" data-fav="${esc(item.id)}" data-fav-db="${esc(db)}" aria-label="收藏">${faved ? '♥' : '♡'}</button>
      <span class="card-tag">${esc(catLabel(item.カテゴリ))}</span>
      <button type="button" class="card-try" data-try="${esc(item.id)}" data-try-db="${esc(db)}">${tryText}</button>
    </article>`;
  }

  function renderGrid(){
    const grid = document.getElementById('galleryGrid');
    const meta = document.getElementById('galleryCount');
    const moreBtn = document.getElementById('loadMoreBtn');
    if (!grid) return;

    const all = getItems();
    viewList = all.filter(it => (!currentCat || it.カテゴリ === currentCat) && matchItem(it, currentQ));
    if (isRandom) viewList.sort((a, b) => (randomMap.get(a.id) ?? 0) - (randomMap.get(b.id) ?? 0));

    if (meta) meta.textContent = `共 ${viewList.length} 款`;
    if (!viewList.length) {
      grid.innerHTML = `<div class="empty-box"><strong>没有找到匹配的款式</strong>尝试切换分类或更换搜索词</div>`;
      if (moreBtn) moreBtn.hidden = true;
      return;
    }
    grid.innerHTML = viewList.slice(0, shownCount).map((it, i) => cardHTML(it, i)).join('');
    if (moreBtn) {
      moreBtn.hidden = viewList.length <= shownCount;
      moreBtn.textContent = `加载更多（剩余 ${viewList.length - shownCount} 款）`;
    }
  }

  function appendMore(){
    if (shownCount >= viewList.length) return;
    const prev = shownCount;
    shownCount += PAGE_SIZE;
    const grid = document.getElementById('galleryGrid');
    const moreBtn = document.getElementById('loadMoreBtn');
    if (grid) grid.insertAdjacentHTML('beforeend', viewList.slice(prev, shownCount).map((it, k) => cardHTML(it, prev + k)).join(''));
    if (moreBtn) {
      moreBtn.hidden = viewList.length <= shownCount;
      moreBtn.textContent = `加载更多（剩余 ${viewList.length - shownCount} 款）`;
    }
  }

  async function setDatabase(db){
    if (hiddenDbs.has(db)) return;
    LookAPI.track('switch_db', db);
    currentDb = db;
    currentCat = '';
    isRandom = false;
    shownCount = PAGE_SIZE;
    renderDbPills();
    const grid = document.getElementById('galleryGrid');
    if (!isDbReady(db)) {
      if (grid) grid.innerHTML = `<div class="empty-box"><strong>正在按需加载图库…</strong></div>`;
      try { await ensureDbLoaded(db); } catch(_) { return; }
      if (currentDb !== db) return;
    }
    reshuffle();
    renderCatStrip();
    renderGrid();
  }

  function findItemById(id, preferredDb){
    const order = [preferredDb, 'real', 'anime', 'portrait'].filter(Boolean);
    for (const db of order) {
      const found = getItems(db).find(x => x.id === id);
      if (found) return { item: found, db };
    }
    return null;
  }

  // 详情抽屉
  let activeDetail = null;
  function openDetail(item, db){
    LookAPI.track('view_item', item.id, `${db} · ${catLabel(item.カテゴリ)}`);
    activeDetail = { item, db };
    const overlay = document.getElementById('detailSheet');
    const img = document.getElementById('detailImg');
    const title = document.getElementById('detailTitle');
    const tags = document.getElementById('detailTags');
    const tryBtn = document.getElementById('detailTryBtn');
    const favBtn = document.getElementById('detailFavBtn');
    const dlLink = document.getElementById('detailDlLink');
    const tbBtn = document.getElementById('detailTaobaoBtn');
    const pddBtn = document.getElementById('detailPddBtn');

    img.src = itemThumb(item);
    const full = new Image();
    full.onload = () => { if (activeDetail && activeDetail.item === item) img.src = itemFull(item); };
    full.src = itemFull(item);

    title.textContent = item.isPortrait ? `AI 模特 · ${item.hairZh || item.id}` : `${catLabel(item.カテゴリ)} · ${item.id}`;
    tags.textContent = item.isPortrait ? (item.styleZh || item.hairZh || '') : (item.キーワード || '');
    tryBtn.textContent = item.isPortrait ? '✨ 设为试穿人像' : '✨ AI 试穿这套';
    const faved = isFav(item.id, db);
    favBtn.textContent = faved ? '♥ 已收藏' : '♡ 收藏';
    dlLink.href = itemFull(item);
    dlLink.download = `${item.id}.webp`;
    tbBtn.hidden = !!item.isPortrait;
    pddBtn.hidden = !!item.isPortrait;
    overlay.hidden = false;
  }

  function renderFavoritesView(){
    const grid = document.getElementById('favGrid');
    const countEl = document.getElementById('favCount');
    if (!grid) return;
    const entries = [];
    for (const k of favorites) {
      const idx = k.indexOf(':');
      if (idx < 0) continue;
      const db = k.slice(0, idx);
      const id = k.slice(idx + 1);
      if (hiddenDbs.has(db)) continue;
      const found = getItems(db).find(x => x.id === id);
      if (found) entries.push({ item: found, db });
    }
    if (countEl) countEl.textContent = `共收藏 ${entries.length} 款`;
    if (!entries.length) {
      grid.innerHTML = `<div class="empty-box"><strong>还没有收藏的款式</strong>在图库里点击右上角 ♡ 即可加入心愿单</div>`;
      return;
    }
    grid.innerHTML = entries.map((e, i) => cardHTML(e.item, i, e.db)).join('');
  }

  function applyPolicy(policy){
    hiddenCats = new Set(Array.isArray(policy.hidden_categories) ? policy.hidden_categories : []);
    hiddenDbs = new Set(Array.isArray(policy.hidden_databases) ? policy.hidden_databases : []);
    customGarments = (Array.isArray(policy.custom_garments) ? policy.custom_garments : []).map(g => ({
      id: g.id_code || ('CUS-' + g.id),
      カテゴリ: g.category || '春',
      キーワード: [g.title, g.keywords].filter(Boolean).join(' '),
      サムネ: g.image_url,
      画像: g.image_url,
      customUrl: LookAPI.mediaUrl(g.image_url, false),
      isCustomPublic: true,
    }));
    renderDbPills();
    if (hiddenDbs.has(currentDb)) {
      const first = ['real','anime','portrait'].find(d => !hiddenDbs.has(d));
      if (first) { setDatabase(first); return; }
    }
    renderCatStrip();
    renderGrid();
    renderFavoritesView();
  }

  function bindEvents(){
    document.getElementById('dbPills')?.addEventListener('click', e => {
      const btn = e.target.closest('.db-pill');
      if (btn) setDatabase(btn.dataset.db);
    });
    document.getElementById('catStrip')?.addEventListener('click', e => {
      const btn = e.target.closest('.cat-chip');
      if (!btn) return;
      const v = btn.dataset.cat;
      LookAPI.track('switch_cat', v === '__random__' ? '随机' : (catLabel(v) || '全部'), currentDb);
      if (v === '__random__') { isRandom = true; currentCat = ''; reshuffle(); }
      else { isRandom = false; currentCat = v; }
      shownCount = PAGE_SIZE;
      renderCatStrip();
      renderGrid();
    });
    const qInput = document.getElementById('gallerySearch');
    const qClear = document.getElementById('searchClear');
    let timer;
    qInput?.addEventListener('input', () => {
      clearTimeout(timer);
      if (qClear) qClear.hidden = !qInput.value;
      timer = setTimeout(() => {
        currentQ = qInput.value.trim().toLowerCase();
        if (currentQ) LookAPI.track('search', currentQ, currentDb);
        shownCount = PAGE_SIZE;
        renderGrid();
      }, 160);
    });
    qClear?.addEventListener('click', () => {
      qInput.value = '';
      qClear.hidden = true;
      currentQ = '';
      shownCount = PAGE_SIZE;
      renderGrid();
    });
    document.getElementById('loadMoreBtn')?.addEventListener('click', appendMore);
    if ('IntersectionObserver' in window) {
      const moreBtn = document.getElementById('loadMoreBtn');
      if (moreBtn) new IntersectionObserver(es => { if (es.some(e => e.isIntersecting)) appendMore(); }, { rootMargin: '600px' }).observe(moreBtn);
    }

    const handleCardGridClick = e => {
      const favBtn = e.target.closest('.card-fav');
      if (favBtn) {
        e.stopPropagation();
        const on = toggleFav(favBtn.dataset.fav, favBtn.dataset.favDb);
        LookAPI.track('toggle_fav', favBtn.dataset.fav, on ? '收藏' : '取消收藏');
        favBtn.classList.toggle('on', on);
        favBtn.textContent = on ? '♥' : '♡';
        window.LookApp?.toast(on ? '已加入收藏' : '已取消收藏');
        return;
      }
      const tryBtn = e.target.closest('.card-try');
      if (tryBtn) {
        e.stopPropagation();
        const found = findItemById(tryBtn.dataset.try, tryBtn.dataset.tryDb);
        if (!found) return;
        if (found.item.isPortrait) window.LookStudio?.pickPersonFromGallery(found.item);
        else window.LookStudio?.pickGarmentFromGallery(found.item);
        window.LookApp?.switchTab('studio');
        return;
      }
      const card = e.target.closest('.look-card');
      if (card) {
        const found = findItemById(card.dataset.id, card.dataset.db);
        if (found) openDetail(found.item, found.db);
      }
    };
    document.getElementById('galleryGrid')?.addEventListener('click', handleCardGridClick);
    document.getElementById('favGrid')?.addEventListener('click', handleCardGridClick);

    const detailSheet = document.getElementById('detailSheet');
    document.getElementById('detailClose')?.addEventListener('click', () => detailSheet.hidden = true);
    detailSheet?.addEventListener('click', e => { if (e.target === detailSheet) detailSheet.hidden = true; });
    document.getElementById('detailTryBtn')?.addEventListener('click', () => {
      if (!activeDetail) return;
      detailSheet.hidden = true;
      if (activeDetail.item.isPortrait) window.LookStudio?.pickPersonFromGallery(activeDetail.item);
      else window.LookStudio?.pickGarmentFromGallery(activeDetail.item);
      window.LookApp?.switchTab('studio');
    });
    document.getElementById('detailFavBtn')?.addEventListener('click', () => {
      if (!activeDetail) return;
      const on = toggleFav(activeDetail.item.id, activeDetail.db);
      document.getElementById('detailFavBtn').textContent = on ? '♥ 已收藏' : '♡ 收藏';
      renderGrid();
    });
    document.getElementById('detailDlLink')?.addEventListener('click', e => {
      if (!activeDetail) return;
      e.preventDefault();
      LookAPI.saveImage(itemFull(activeDetail.item), `${activeDetail.item.id}.png`);
    });
    document.getElementById('detailTaobaoBtn')?.addEventListener('click', () => {
      if (activeDetail) LookAPI.searchEcommerce('taobao', itemFull(activeDetail.item), `taobao-${activeDetail.item.id}.webp`);
    });
    document.getElementById('detailPddBtn')?.addEventListener('click', () => {
      if (activeDetail) LookAPI.searchEcommerce('pdd', itemFull(activeDetail.item), `pdd-${activeDetail.item.id}.webp`);
    });
  }

  function init(){
    bindEvents();
    reshuffle();
    renderDbPills();
    renderCatStrip();
    renderGrid();
    renderFavoritesView();
  }

  return {
    init,
    applyPolicy,
    ensureDbLoaded,
    getItems,
    itemThumb,
    itemFull,
    catLabel,
    renderFavoritesView,
    isDbHidden: db => hiddenDbs.has(db),
  };
})();
