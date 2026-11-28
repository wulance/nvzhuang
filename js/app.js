// LookStudio · 主控模块（导航切换、账号鉴权、个人中心与云端记录）
window.LookApp = (function(){
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  let currentTab = 'gallery';
  let currentUser = null;
  let allowRegister = false;
  let authMode = 'login';
  let toastTimer = null;

  function toast(msg){
    const el = document.getElementById('toast');
    if (!el) return;
    el.textContent = msg;
    el.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove('show'), 2200);
  }

  function switchTab(tab){
    currentTab = tab;
    ['gallery','studio','fav','me'].forEach(t => {
      const v = document.getElementById('view-' + t);
      if (v) v.hidden = (t !== tab);
    });
    document.querySelectorAll('[data-tab]').forEach(btn => {
      btn.classList.toggle('active', btn.dataset.tab === tab);
    });
    if (tab === 'fav') LookGallery.renderFavoritesView();
    if (tab === 'me') loadMeData();
    if (tab === 'studio') LookStudio.loadMyPortraits();
    window.scrollTo({ top: 0, behavior: 'instant' });
  }

  function syncUserUI(){
    const topLogin = document.getElementById('topLoginBtn');
    const topAdmin = document.getElementById('topAdminLink');
    const meName = document.getElementById('meName');
    const meSub = document.getElementById('meSub');
    const meAvatar = document.getElementById('meAvatar');
    const meLoginBtn = document.getElementById('meLoginBtn');
    const mePwdBtn = document.getElementById('mePwdBtn');
    const meAdminLink = document.getElementById('meAdminLink');
    const meLogoutBtn = document.getElementById('meLogoutBtn');
    const meAuthedSections = document.getElementById('meAuthedSections');

    if (currentUser) {
      if (topLogin) topLogin.textContent = (currentUser.role === 'admin' ? '👑 ' : '👤 ') + currentUser.username;
      if (topAdmin) topAdmin.hidden = currentUser.role !== 'admin';
      if (meName) meName.textContent = currentUser.username;
      if (meSub) meSub.textContent = currentUser.role === 'admin' ? '管理员账号' : '已登录 · 畅享无限试穿';
      if (meAvatar) meAvatar.textContent = currentUser.username.slice(0, 1).toUpperCase();
      if (meLoginBtn) meLoginBtn.hidden = true;
      if (mePwdBtn) mePwdBtn.hidden = false;
      if (meAdminLink) meAdminLink.hidden = currentUser.role !== 'admin';
      if (meLogoutBtn) meLogoutBtn.hidden = false;
      if (meAuthedSections) meAuthedSections.hidden = false;
    } else {
      if (topLogin) topLogin.textContent = '登录';
      if (topAdmin) topAdmin.hidden = true;
      if (meName) meName.textContent = '未登录';
      if (meSub) meSub.textContent = '登录后解锁 AI 试穿、常用人像与云端记录';
      if (meAvatar) meAvatar.textContent = '?';
      if (meLoginBtn) meLoginBtn.hidden = false;
      if (mePwdBtn) mePwdBtn.hidden = true;
      if (meAdminLink) meAdminLink.hidden = true;
      if (meLogoutBtn) meLogoutBtn.hidden = true;
      if (meAuthedSections) meAuthedSections.hidden = true;
    }
    LookStudio.loadMyPortraits();
  }

  async function loadPublicConfig(){
    try {
      const data = await LookAPI.request('/api/v1/models/public');
      allowRegister = Boolean(data.allow_register);
      if (data.site_title) {
        document.title = data.site_title;
        document.getElementById('brandName').textContent = data.site_title;
      }
      const noticeWrap = document.getElementById('noticeWrap');
      const noticeBar = document.getElementById('noticeBar');
      if (noticeWrap && noticeBar) {
        const txt = String(data.site_notice || '').trim();
        noticeBar.textContent = txt;
        noticeWrap.hidden = !txt;
      }
      LookGallery.applyPolicy(data);
      const btnModel = document.getElementById('btnPickAiModel');
      if (btnModel) btnModel.hidden = LookGallery.isDbHidden('portrait');

      const sel = document.getElementById('studioModel');
      const models = Array.isArray(data.models) ? data.models : [];
      if (!models.length) {
        sel.innerHTML = `<option value="">管理员暂未启用模型</option>`;
        return;
      }
      let saved = '';
      try { saved = localStorage.getItem(LookAPI.LAST_MODEL_KEY) || ''; } catch(_) {}
      const def = models.find(m => m.is_default) || models[0];
      const chosen = models.some(m => m.alias === saved) ? saved : def.alias;
      sel.innerHTML = models.map(m =>
        `<option value="${esc(m.alias)}">${esc(m.display_name)}${m.is_default ? '（推荐）' : ''}</option>`
      ).join('');
      sel.value = chosen;
    } catch(_) {}
  }

  async function loadCurrentUser(){
    if (!LookAPI.getToken()) { currentUser = null; syncUserUI(); return; }
    try {
      currentUser = await LookAPI.request('/api/v1/auth/me');
    } catch(_) {
      currentUser = null;
      LookAPI.setToken('');
    }
    syncUserUI();
  }

  async function loadMeData(){
    if (!LookAPI.getToken()) return;
    // 1. 我的常用人像
    try {
      const portraits = await LookAPI.request('/api/v1/user/portraits');
      const pGrid = document.getElementById('mePortraitsGrid');
      if (pGrid) {
        if (!portraits.length) {
          pGrid.innerHTML = `<div class="empty-box" style="padding:24px 0"><strong>暂无常用人像</strong>在试衣间上传照片后点「+ 存为常用」即可保存</div>`;
        } else {
          pGrid.innerHTML = portraits.map(p => {
            const src = LookAPI.mediaUrl(p.image_url, true);
            return `<div class="saved-card">
              <div class="saved-thumb" data-use-portrait="${esc(src)}"><img loading="lazy" src="${esc(src)}" alt=""></div>
              <div class="saved-foot">
                <span>${esc(p.label)}</span>
                <button type="button" class="del" data-del-portrait="${p.id}">删除</button>
              </div>
            </div>`;
          }).join('');
        }
      }
    } catch(_) {}

    // 2. 云端生成记录
    try {
      const logs = await LookAPI.request('/api/v1/user/history?limit=60');
      const hGrid = document.getElementById('meHistoryGrid');
      if (hGrid) {
        if (!logs.length) {
          hGrid.innerHTML = `<div class="empty-box" style="padding:24px 0"><strong>暂无生成记录</strong>完成 AI 试穿后会自动同步到这里</div>`;
        } else {
          hGrid.innerHTML = logs.map(rec => {
            const src = LookAPI.mediaUrl(rec.image_url, true);
            const t = (rec.created_at || '').replace('T', ' ').slice(5, 16);
            return `<div class="saved-card">
              <div class="saved-thumb" data-open-history="${esc(src)}"><img loading="lazy" src="${esc(src)}" alt=""></div>
              <div class="saved-foot">
                <span>${esc(t)}</span>
                <div style="display:flex;gap:4px">
                  <button type="button" data-open-history="${esc(src)}">微调</button>
                  <button type="button" class="del" data-del-history="${rec.id}">删</button>
                </div>
              </div>
            </div>`;
          }).join('');
        }
      }
    } catch(_) {}
  }

  function openAuth(mode = 'login'){
    authMode = mode;
    const sheet = document.getElementById('authSheet');
    const title = document.getElementById('authTitle');
    const loginForm = document.getElementById('authLoginForm');
    const pwdForm = document.getElementById('authPwdForm');
    const switchBtn = document.getElementById('authSwitchMode');
    document.getElementById('authMsg').textContent = '';
    document.getElementById('pwdMsg').textContent = '';
    if (mode === 'password') {
      title.textContent = '修改密码';
      loginForm.hidden = true;
      pwdForm.hidden = false;
      switchBtn.hidden = true;
    } else {
      const isReg = mode === 'register' && allowRegister;
      authMode = isReg ? 'register' : 'login';
      title.textContent = isReg ? '注册账号' : '账号登录';
      document.getElementById('authSubmitBtn').textContent = isReg ? '注册并登录' : '登录';
      loginForm.hidden = false;
      pwdForm.hidden = true;
      switchBtn.hidden = !allowRegister;
      switchBtn.textContent = isReg ? '已有账号？去登录' : '没有账号？去注册';
    }
    sheet.hidden = false;
  }

  function onAuthExpired(){
    currentUser = null;
    LookAPI.setToken('');
    syncUserUI();
    openAuth('login');
  }

  function bindEvents(){
    document.querySelectorAll('[data-tab]').forEach(btn => {
      btn.addEventListener('click', () => switchTab(btn.dataset.tab));
    });
    document.getElementById('brandHome')?.addEventListener('click', () => switchTab('gallery'));
    document.getElementById('themeToggleBtn')?.addEventListener('click', () => {
      const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      document.documentElement.dataset.theme = next;
      try { localStorage.setItem('nvzhuang_theme', next); } catch(_) {}
    });
    document.getElementById('topLoginBtn')?.addEventListener('click', () => {
      if (currentUser) switchTab('me');
      else openAuth('login');
    });
    document.getElementById('meLoginBtn')?.addEventListener('click', () => openAuth('login'));
    document.getElementById('mePwdBtn')?.addEventListener('click', () => openAuth('password'));
    document.getElementById('meLogoutBtn')?.addEventListener('click', () => {
      LookAPI.setToken('');
      currentUser = null;
      syncUserUI();
      toast('已退出登录');
    });

    const authSheet = document.getElementById('authSheet');
    document.getElementById('authClose')?.addEventListener('click', () => authSheet.hidden = true);
    authSheet?.addEventListener('click', e => { if (e.target === authSheet) authSheet.hidden = true; });
    document.getElementById('authSwitchMode')?.addEventListener('click', () => openAuth(authMode === 'register' ? 'login' : 'register'));

    document.getElementById('authLoginForm')?.addEventListener('submit', async e => {
      e.preventDefault();
      const msg = document.getElementById('authMsg');
      msg.textContent = '';
      try {
        const path = authMode === 'register' ? '/api/v1/auth/register' : '/api/v1/auth/login';
        const data = await LookAPI.request(path, {
          method: 'POST',
          body: JSON.stringify({
            username: document.getElementById('authUser').value.trim(),
            password: document.getElementById('authPass').value,
          }),
        });
        LookAPI.setToken(data.token);
        currentUser = data.user;
        authSheet.hidden = true;
        syncUserUI();
        loadMeData();
        toast(`欢迎回来，${currentUser.username}`);
      } catch(err) {
        msg.textContent = err.message;
      }
    });

    document.getElementById('authPwdForm')?.addEventListener('submit', async e => {
      e.preventDefault();
      const msg = document.getElementById('pwdMsg');
      msg.textContent = '';
      try {
        const data = await LookAPI.request('/api/v1/auth/password', {
          method: 'POST',
          body: JSON.stringify({
            old_password: document.getElementById('oldPass').value,
            new_password: document.getElementById('newPass').value,
          }),
        });
        if (data && data.token) LookAPI.setToken(data.token);
        authSheet.hidden = true;
        toast('密码修改成功');
      } catch(err) {
        msg.textContent = err.message;
      }
    });

    document.getElementById('mePortraitsGrid')?.addEventListener('click', async e => {
      const del = e.target.closest('[data-del-portrait]');
      if (del) {
        await LookAPI.request(`/api/v1/user/portraits/${del.dataset.delPortrait}`, { method: 'DELETE' }).catch(() => {});
        loadMeData();
        LookStudio.loadMyPortraits();
        return;
      }
      const use = e.target.closest('[data-use-portrait]');
      if (use) {
        LookStudio.setPersonUrl(use.dataset.usePortrait);
        switchTab('studio');
        toast('已载入常用人像');
      }
    });

    document.getElementById('meHistoryGrid')?.addEventListener('click', async e => {
      const del = e.target.closest('[data-del-history]');
      if (del) {
        if (!confirm('确定删除这条生成记录？')) return;
        await LookAPI.request(`/api/v1/user/history/${del.dataset.delHistory}`, { method: 'DELETE' }).catch(() => {});
        loadMeData();
        return;
      }
      const open = e.target.closest('[data-open-history]');
      if (open) {
        try {
          const r = await fetch(open.dataset.openHistory);
          const blob = await r.blob();
          const dataUrl = await new Promise((res, rej) => { const fr = new FileReader(); fr.onload = () => res(fr.result); fr.onerror = rej; fr.readAsDataURL(blob); });
          const info = LookAPI.resolveResultImageInfo(String(dataUrl).split(',')[1] || '', blob.type);
          LookStudio.loadExternalResult(dataUrl, info, '云端记录');
        } catch(_) { toast('加载图片失败'); }
      }
    });
  }

  function init(){
    bindEvents();
    LookGallery.init();
    LookStudio.init();
    loadPublicConfig();
    loadCurrentUser();
  }

  return { init, toast, switchTab, openAuth, onAuthExpired, loadMeData };
})();

document.addEventListener('DOMContentLoaded', () => LookApp.init());
