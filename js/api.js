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
    ctx.drawImage(img, 0, 0, w, h);
    let dataUrl = canvas.toDataURL('image/webp', 0.88);
    if (!dataUrl.startsWith('data:image/webp')) {
      dataUrl = canvas.toDataURL('image/jpeg', 0.88);
    }
    return dataUrl;
  }

  // 淘宝 / 拼多多搜同款（下载图片并引导打开）
  async function searchEcommerce(platform, imgSrc, filename){
    try {
      const resp = await fetch(imgSrc);
      const blob = await resp.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = filename || `${platform}-look.png`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 4000);
    } catch(_) {}
    const isMobile = /iPhone|iPad|Android/i.test(navigator.userAgent);
    if (platform === 'taobao') {
      window.open(isMobile ? 'https://s.taobao.com/' : 'https://s.taobao.com/', '_blank', 'noopener');
    } else {
      window.open('https://mobile.yangkeduo.com/', '_blank', 'noopener');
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
