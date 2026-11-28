import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

// 校验所有前端脚本语法无误
for (const rel of ['js/api.js', 'js/gallery.js', 'js/studio.js', 'js/app.js']) {
  const code = fs.readFileSync(new URL('../' + rel, import.meta.url), 'utf8');
  new vm.Script(code, { filename: rel });
}

// 运行 js/api.js 中的图片魔数校验与结果解析单元测试
const apiCode = fs.readFileSync(new URL('../js/api.js', import.meta.url), 'utf8');
const context = {
  window: {},
  location: { hostname: 'localhost', protocol: 'http:', origin: 'http://localhost:3000' },
  localStorage: { getItem: () => '', setItem: () => {}, removeItem: () => {} },
  atob,
  Uint8Array,
};
vm.createContext(context);
vm.runInContext(apiCode, context);

const api = context.window.LookAPI;
assert.ok(api, 'LookAPI must be exported');

const png = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB';
const jpeg = '/9j/4AAQSkZJRgABAQAAAQABAAD';
const webp = 'UklGRgQAAABXRUJQ';

assert.equal(api.detectImageMimeFromBase64(png), 'image/png');
assert.equal(api.detectImageMimeFromBase64(jpeg), 'image/jpeg');
assert.equal(api.detectImageMimeFromBase64(webp), 'image/webp');
assert.equal(api.imageExtensionForMime('image/jpeg'), 'jpg');
assert.equal(api.imageExtensionForMime('image/webp'), 'webp');

const resolved = api.resolveResultImageInfo(jpeg, 'image/png');
assert.equal(resolved.mime, 'image/jpeg', 'magic bytes must win over mismatched declaration');
assert.equal(resolved.extension, 'jpg');
assert.match(api.createResultImageDataUrl(resolved), /^data:image\/jpeg;base64,/);

assert.throws(() => api.resolveResultImageInfo('cGxhaW4gdGV4dA==', ''), /unsupported/i);
console.log('frontend try-on tests passed');
