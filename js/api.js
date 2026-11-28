// LookStudio · 统一 API 客户端、图片编解码校验与认证状态
window.LookAPI = (function(){
  const AUTH_TOKEN_KEY = 'nvzhuang_auth_token_v1';
  const LAST_MODEL_KEY = 'nvzhuang_last_model_v1';

  const API_BASE = window.AI_API_URL || (()=>{
    if (location.hostname === 'localhost' || location.hostname === '127.0.0.1' || location.protocol === 'file:') {
      return 'http://127.0.0.1:8000';
    }
    if ((location.protocol === 'https:' || location.protocol === 'http:') && !location.hostname.endsWith('.github.io')) {
      return location.origin;
    }
    return '';
  })();

  let token = '';
  try { token = localStorage.getItem(AUTH_TOKEN_KEY) || ''; } catch(_) {}

  function getToken(){ return token; }
  function setToken(t){
    token = t || '';
    try {
      if (token) localStorage.setItem(AUTH_TOKEN_KEY, token);
      else localStorage.removeItem(AUTH_TOKEN_KEY);
    } catch(_) {}
  }

  function mediaUrl(relPath, withToken = true){
    if (!relPath) return '';
    if (relPath.startsWith('http://') || relPath.startsWith('https://') || relPath.startsWith('data:') || relPath.startsWith('blob:')) {
      return relPath;
    }
    if (!withToken || relPath.includes('/garments/')) return API_BASE + relPath;
    const sep = relPath.includes('?') ? '&' : '?';
    return `${API_BASE}${relPath}${sep}token=${encodeURIComponent(token)}`;
  }

  async function request(path, opts = {}){
    if (!API_BASE) throw new Error('后端服务地址未配置');
    const headers = Object.assign({'Content-Type': 'application/json'}, opts.headers || {});
    if (token) headers['Authorization'] = 'Bearer ' + token;
    const resp = await fetch(API_BASE + path, Object.assign({}, opts, {headers}));
    const json = await resp.json().catch(() => null);
    if (resp.status === 401) {
      setToken('');
      const err = new Error((json && json.message) || '请先登录账号');
      err.status = 401;
      throw err;
    }
    if (!resp.ok || !json || json.code !== 0) {
      const err = new Error((json && json.message) || `请求失败 (${resp.status})`);
      err.status = resp.status;
      throw err;
    }
    return json.data;
  }

  // 图片魔数检测与压缩（确保 256~2048px、WebP/JPEG 自适应压缩）
  function detectImageMimeFromBytes(bytes){
    if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4E && bytes[3] === 0x47) return 'image/png';
    if (bytes.length >= 3 && bytes[0] === 0xFF && bytes[1] === 0xD8 && bytes[2] === 0xFF) return 'image/jpeg';
    if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 && bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return 'image/webp';
    return '';
  }
  function detectImageMimeFromBase64(b64){
    const raw = String(b64 || '').replace(/^data:[^,]+,/, '');
    const bin = atob(raw.slice(0, 32));
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return detectImageMimeFromBytes(bytes);
  }
  function imageExtensionForMime(mime){
    if (mime === 'image/jpeg') return 'jpg';
    if (mime === 'image/webp') return 'webp';
    return 'png';
  }
  function resolveResultImageInfo(b64, declaredMime){
    const clean = String(b64 || '').replace(/^data:[^,]+,/, '').trim();
    const detected = detectImageMimeFromBase64(clean);
    const mime = detected || (['image/png','image/jpeg','image/webp'].includes(declaredMime) ? declaredMime : '');
    if (!mime) throw new Error('Unsupported generated image format');
    return { b64: clean, mime, extension: imageExtensionForMime(mime) };
  }
  function createResultImageDataUrl(info){
    return `data:${info.mime};base64,${info.b64}`;
  }

  async function prepareImageDataUrl(src, maxEdge = 1280){
    const img = await new Promise((resolve, reject) => {
      const el = new Image();
      el.crossOrigin = 'anonymous';
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error('图片加载失败'));
      el.src = src;
    });
    let w = img.naturalWidth || img.width;
    let h = img.naturalHeight || img.height;
    if (!w || !h) throw new Error('图片尺寸无效');
    if (Math.min(w, h) < 256) {
      const scale = 256 / Math.min(w, h);
      w = Math.round(w * scale);
      h = Math.round(h * scale);
    }
    if (Math.max(w, h) > maxEdge) {
      const scale = maxEdge / Math.max(w, h);
      w = Math.round(w * scale);
      h = Math.round(h * scale);
    }
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d');
    // 铺白底防止透明 PNG/WebP 转为黑底，并统一输出高兼容 JPEG
    ctx.fillStyle = '#FFFFFF';
    ctx.fillRect(0, 0, w, h);
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(img, 0, 0, w, h);
    return canvas.toDataURL('image/jpeg', 0.90);
  }

  // 将图片转为 PNG Blob（淘宝/拼多多拍照搜同款与相册保存兼容性最佳）
  async function sourceToPngBlob(imgSrc){
    const img = await new Promise((resolve, reject) => {
      const el = new Image();
      el.crossOrigin = 'anonymous';
      el.onload = () => resolve(el);
      el.onerror = () => reject(new Error('图片加载失败'));
      el.src = imgSrc;
    });
    const canvas = document.createElement('canvas');
    canvas.width = img.naturalWidth || img.width;
    canvas.height = img.naturalHeight || img.height;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#FFFFFF';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(img, 0, 0);
    const blob = await new Promise(res => canvas.toBlob(res, 'image/png'));
    if (!blob) throw new Error('PNG 转换失败');
    return blob;
  }

  function triggerBlobDownload(blob, filename){
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = String(filename || 'look.png').replace(/[^\w.\-\u4e00-\u9fff]/g, '-');
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 4000);
  }

  const SHOP_TARGETS = {
    taobao: {
      name: '淘宝',
      desktopUrl: 'https://s.taobao.com',
      mobileUrl: 'taobao://',
    },
    pdd: {
      name: '拼多多',
      desktopUrl: 'https://www.yangkeduo.com/',
      mobileUrl: 'pinduoduo://com.xunmeng.pinduoduo',
    },
  };

  let shopState = { platform: 'taobao', blob: null, filename: 'look.png', isMobile: false };
  let shopBound = false;

  function bindShopSheet(){
    if (shopBound) return;
    shopBound = true;
    const sheet = document.getElementById('shopSheet');
    document.getElementById('shopSheetClose')?.addEventListener('click', () => { if (sheet) sheet.hidden = true; });
    sheet?.addEventListener('click', e => { if (e.target === sheet) sheet.hidden = true; });
    document.getElementById('shopSheetSaveBtn')?.addEventListener('click', () => {
      if (shopState.blob) {
        triggerBlobDownload(shopState.blob, shopState.filename);
        window.LookApp?.toast('已重新触发图片保存');
      }
    });
    document.getElementById('shopSheetOpenBtn')?.addEventListener('click', () => {
      const target = SHOP_TARGETS[shopState.platform] || SHOP_TARGETS.taobao;
      if (shopState.isMobile) {
        window.location.href = target.mobileUrl;
      } else {
        window.open(target.desktopUrl, '_blank', 'noopener,noreferrer');
      }
    });
  }

  // 淘宝 / 拼多多搜同款（转 PNG 保存 + 复制剪贴板 + 引导抽屉 + 自动唤起 App / 打开网页）
  async function searchEcommerce(platform, imgSrc, filename){
    bindShopSheet();
    const key = platform === 'pinduoduo' || platform === 'pdd' ? 'pdd' : 'taobao';
    const target = SHOP_TARGETS[key];
    const isMobile = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent);
    const pngName = String(filename || `${key}-look.png`).replace(/\.(webp|jpe?g)$/i, '.png');

    // 桌面端必须在 await 之前同步打开新标签，防止浏览器拦截弹窗
    if (!isMobile) {
      window.open(target.desktopUrl, '_blank', 'noopener,noreferrer');
    }

    let blob = null;
    let copied = false;
    let downloaded = false;
    try {
      blob = await sourceToPngBlob(imgSrc);
      if (navigator.clipboard && navigator.clipboard.write && window.ClipboardItem) {
        try {
          await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
          copied = true;
        } catch(_) {}
      }
      triggerBlobDownload(blob, pngName);
      downloaded = true;
    } catch(_) {
      try {
        const resp = await fetch(imgSrc);
        blob = await resp.blob();
        triggerBlobDownload(blob, pngName);
        downloaded = true;
      } catch(_) {}
    }

    shopState = { platform: key, blob, filename: pngName, isMobile };

    const sheet = document.getElementById('shopSheet');
    if (sheet) {
      const preview = document.getElementById('shopSheetPreview');
      const title = document.getElementById('shopSheetTitle');
      const msg = document.getElementById('shopSheetMsg');
      const status = document.getElementById('shopSheetStatus');
      const openBtn = document.getElementById('shopSheetOpenBtn');
      if (preview) preview.src = imgSrc;
      if (title) title.textContent = `${key === 'pdd' ? '🛒' : '🛍'} ${target.name}搜同款`;
      if (msg) {
        msg.textContent = isMobile
          ? `图片已为您准备好（iPhone 也可长按上方图片存到相册）。点击下方按钮打开${target.name} App，点搜索栏相机图标即可拍立淘/拍照搜同款。`
          : `已为您打开${target.name}网页并保存服装图片，点击搜索框相机图标上传刚保存的图片（或直接 Ctrl+V 粘贴）即可搜同款。`;
      }
      if (status) {
        status.textContent = downloaded
          ? (copied ? '✓ 图片已下载并复制到剪贴板' : '✓ 图片已触发下载（手机端也可长按上图保存）')
          : '请长按上方图片保存到相册，再打开购物 App 搜同款';
      }
      if (openBtn) openBtn.textContent = isMobile ? `打开${target.name} App` : `打开${target.name}网页`;
      sheet.hidden = false;
    }

    if (isMobile) {
      setTimeout(() => { window.location.href = target.mobileUrl; }, 350);
    }
  }

  return {
    API_BASE,
    LAST_MODEL_KEY,
    getToken,
    setToken,
    mediaUrl,
    request,
    detectImageMimeFromBytes,
    detectImageMimeFromBase64,
    imageExtensionForMime,
    resolveResultImageInfo,
    createResultImageDataUrl,
    prepareImageDataUrl,
    searchEcommerce,
  };
})();
