// SPDX-FileCopyrightText: 2026 Kaede Akino
// SPDX-License-Identifier: AGPL-3.0-or-later

// src/utils.ts
function tr(text, values) {
  const translated = host.t(text);
  if (!values) return translated;
  return translated.replace(
    /\{(\w+)\}/g,
    (token, key) => Object.prototype.hasOwnProperty.call(values, key) ? String(values[key]) : token
  );
}
function signalOf(arg) {
  return arg?.signal;
}
function fail(code, message, transient = false) {
  const error = new Error(message);
  error.code = code;
  if (transient) error.transient = true;
  return error;
}
var refusals = /* @__PURE__ */ new Set([-460]);
function check(data2, path, allowed = [200]) {
  if (!allowed.includes(Number(data2?.code))) {
    const code = Number(data2?.code);
    throw Object.assign(
      fail(
        code === 301 || code === 302 || code === 401 ? "signIn" : "",
        tr("NetEase {path}: {message} ({code})", {
          path,
          message: data2?.message || data2?.msg || tr("Request failed"),
          code
        }),
        refusals.has(code)
      ),
      { serviceCode: code, serviceMessage: String(data2?.message || data2?.msg || "").trim() }
    );
  }
  return data2;
}
function refused(error, whole = false) {
  const e = error;
  const message = e?.serviceMessage || "";
  if (!e?.code && !e?.transient && message && (whole || [...message].length <= 40 && !/[{}<>]/.test(message)))
    throw fail("refused", message);
  throw error;
}
function id(value) {
  const text = String(value);
  if (!/^[1-9]\d*$/.test(text) || typeof value === "number" && !Number.isSafeInteger(value) || text.length > 19 || text.length === 19 && text > "9223372036854775807") {
    throw fail("unavailable", tr("Invalid NetEase ID"));
  }
  return text;
}
function offsetOf(value = 0) {
  if (!Number.isSafeInteger(value) || value < 0) throw new Error(tr("Invalid page offset"));
  return value;
}
function https(value = "") {
  return String(value || "").replace(/^http:\/\//, "https://");
}
function picture(value = "") {
  const url = https(value);
  let parsed;
  try {
    parsed = new URL(url);
  } catch {
    return url;
  }
  if (!/(^|\.)music\.126\.net$/.test(parsed.hostname)) return url;
  parsed.searchParams.delete("param");
  const query = parsed.search ? `${parsed.search.slice(1)}&` : "";
  return `${parsed.origin}${parsed.pathname}?${query}param={size}y{size}`;
}
function date(value) {
  return value !== void 0 && value > 0 ? new Date(value + 288e5).toISOString().slice(0, 10) : "";
}
function route(page2, params = {}) {
  const query = new URLSearchParams(
    Object.entries(params).map(([k, v]) => [k, String(v)])
  ).toString();
  return page2 + (query ? `?${query}` : "");
}
function nextSection(page2, params, more) {
  return more ? [{ links: [{ title: tr("Next Page"), page: route(page2, params) }] }] : [];
}
var retryID = 0;
function retrySection(title2, page2, error) {
  const target = `${page2}${page2.includes("?") ? "&" : "?"}retry=${++retryID}`;
  return {
    title: title2,
    links: [
      {
        title: tr("Retry"),
        subtitle: error instanceof Error ? error.message : String(error),
        page: target
      }
    ]
  };
}

// src/session.ts
var session = {
  epoch: 0,
  likesRevision: 0,
  likedCache: null,
  likedPending: null,
  heart: null,
  loginPending: null
};
var load = (key, fallback) => {
  if (key === "cookies" && host.secrets)
    return JSON.parse(host.secrets.get(key) || claimed() || "{}");
  return host.storage.get(key) ?? fallback;
};
function claimed() {
  const text = host.secrets?.get("session");
  if (!text) return void 0;
  const cookies = {};
  for (const part of text.split(";")) {
    const m = /^\s*(MUSIC_U|__csrf)=([^\s;]+)\s*$/.exec(part);
    if (m) cookies[m[1]] = m[2];
  }
  host.secrets?.remove("session");
  if (!cookies.MUSIC_U) return void 0;
  const json = JSON.stringify(cookies);
  host.secrets?.set("cookies", json);
  return json;
}
var save = (key, value) => {
  if (key === "cookies" && host.secrets) {
    host.secrets.set(key, JSON.stringify(value));
    host.storage.remove(key);
  } else host.storage.set(key, value);
};
function accountNow() {
  return load("account", null);
}
function requireAccount() {
  const me = accountNow();
  if (!me || !load("cookies", {}).MUSIC_U) throw fail("signIn", "sign in first");
  return me;
}
var listeners = /* @__PURE__ */ new Set();
function watchSession(listener) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
function advanceSession() {
  session.epoch++;
  for (const listener of listeners) listener();
}
function resetSession() {
  advanceSession();
  host.secrets?.remove("cookies");
  session.likesRevision++;
  session.likedCache = null;
  session.likedPending = null;
  session.heart = null;
  for (const key of [
    "cookies",
    "account",
    "recent",
    "lastArtists",
    "stationCovers",
    "stationFallbacks",
    "discoveryCovers"
  ])
    host.storage.remove(key);
}
function cookieHeader(cookies = load("cookies", {})) {
  return Object.entries(cookies).map(([key, value]) => `${key}=${value}`).join("; ");
}
function storeCookies(headers, generation) {
  if (generation !== session.epoch) return;
  const values = typeof headers.getSetCookie === "function" ? headers.getSetCookie() : (headers.get("set-cookie") || "").split(/,(?=\s*[^;,\s]+=)/);
  const cookies = load("cookies", {});
  let changed = false;
  for (const line of values) {
    const match = /^\s*(MUSIC_U|__csrf|NMTID|WNMCID|JSESSIONID-WYYY|_ntes_nnid|_ntes_nuid)=([^;]*)/.exec(line);
    if (!match) continue;
    if (!match[2] || /;\s*max-age=0(?:;|$)/i.test(line)) delete cookies[match[1]];
    else cookies[match[1]] = match[2];
    changed = true;
  }
  if (changed) save("cookies", cookies);
}

// src/call.ts
var snapshot = () => load("cookies", {});
async function withCall(args, run, signedIn = true) {
  const signal = signalOf(args);
  const controller = new AbortController();
  const abort = () => controller.abort();
  const epoch = session.epoch;
  const self = (signedIn ? requireAccount() : accountNow())?.id ?? "";
  const cookies = snapshot();
  const assertCurrent = () => {
    if (epoch !== session.epoch || self !== (accountNow()?.id ?? "") || cookies.MUSIC_U !== snapshot().MUSIC_U)
      throw fail("signIn", "NetEase account changed");
    if (signal?.aborted || controller.signal.aborted)
      throw fail("cancelled", "NetEase request cancelled");
  };
  const detach = watchSession(abort);
  signal?.addEventListener("abort", abort);
  try {
    assertCurrent();
    const result = await run({ signal: controller.signal, cookies, assertCurrent }, self);
    assertCurrent();
    return result;
  } catch (error) {
    assertCurrent();
    throw error;
  } finally {
    detach();
    signal?.removeEventListener("abort", abort);
  }
}
function serviceStatus(code, allowed = [200]) {
  const n = Number(code);
  if (allowed.includes(n)) return;
  const names = {
    250: "sendRejected",
    301: "signIn",
    302: "signIn",
    401: "signIn",
    429: "rateLimited",
    507: "cloudFull"
  };
  throw Object.assign(
    fail(
      names[n] ?? "",
      "NetEase request failed" + (Number.isSafeInteger(n) ? ` (${n})` : ""),
      n === 429 || n >= 500
    ),
    { serviceCode: n }
  );
}
function optionalID(value) {
  try {
    return id(value);
  } catch {
    return "";
  }
}
function milliseconds(value) {
  return typeof value === "number" && Number.isSafeInteger(value) ? value : 0;
}
function uuid() {
  const bytes3 = globalThis.crypto.getRandomValues(new Uint8Array(16));
  bytes3[6] = bytes3[6] & 15 | 64;
  bytes3[8] = bytes3[8] & 63 | 128;
  const hex = Array.from(bytes3, (b) => b.toString(16).padStart(2, "0")).join("");
  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20)
  ].join("-");
}
function wait(ms, call) {
  call.assertCurrent();
  return new Promise((resolve, reject) => {
    const abort = () => {
      clearTimeout(timer);
      reject(fail("cancelled", "NetEase request cancelled"));
    };
    const timer = setTimeout(() => {
      call.signal.removeEventListener("abort", abort);
      resolve();
    }, ms);
    call.signal.addEventListener("abort", abort, { once: true });
  });
}

// src/constants.ts
var SITE = "https://music.163.com";
var EAPI = "https://interfacepc.music.163.com";
var EAPI_KEY = "e82ckenh8dichen8";
var UA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15";
var EAPI_UA = "Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Safari/537.36 Chrome/91.0.4472.164 NeteaseMusicDesktop/3.1.17.204416";
var PAGE = 50;
var ARTIST_PAGE = 100;
var LEVELS = ["standard", "higher", "exhigh", "lossless", "hires", "jymaster"];

// node_modules/.pnpm/@noble+ciphers@2.4.0/node_modules/@noble/ciphers/utils.js
/*! noble-ciphers - MIT License (c) 2023 Paul Miller (paulmillr.com) */
function isBytes(a) {
  return a instanceof Uint8Array || ArrayBuffer.isView(a) && a.constructor.name === "Uint8Array" && "BYTES_PER_ELEMENT" in a && a.BYTES_PER_ELEMENT === 1;
}
var atitle = (title2) => title2 ? `"${title2}" ` : "";
function abool(value, title2 = "") {
  if (typeof value !== "boolean")
    throw new TypeError(atitle(title2) + "expected boolean, got type=" + typeof value);
  return value;
}
function anumber(n, title2 = "") {
  if (typeof n !== "number")
    throw new TypeError(atitle(title2) + "expected number, got " + typeof n);
  if (!Number.isSafeInteger(n) || n < 0)
    throw new RangeError(atitle(title2) + "expected integer >= 0, got " + n);
  return n;
}
function abytes(value, length, title2 = "") {
  if (isBytes(value) && (length === void 0 || value.length === length))
    return value;
  if (length !== void 0)
    anumber(length, "length");
  const bytes3 = isBytes(value);
  const ofLen = length !== void 0 ? ` of length ${length}` : "";
  const got = bytes3 ? `length=${value.length}` : `type=${typeof value}`;
  const message = atitle(title2) + "expected Uint8Array" + ofLen + ", got " + got;
  if (!bytes3)
    throw new TypeError(message);
  throw new RangeError(message);
}
var aobject = (value, label) => {
  if (value === null || typeof value !== "object" || Array.isArray(value))
    throw new TypeError(label === "object" ? "expected valid options object" : `"${label}" expected object, got type=${typeof value}`);
};
function u32(arr) {
  return new Uint32Array(arr.buffer, arr.byteOffset, Math.floor(arr.byteLength / 4));
}
function clean(...arrays) {
  for (let i2 = 0; i2 < arrays.length; i2++) {
    arrays[i2].fill(0);
  }
}
var isLE = /* @__PURE__ */ (() => new Uint8Array(new Uint32Array([287454020]).buffer)[0] === 68)();
function byteSwap(word) {
  return word << 24 & 4278190080 | word << 8 & 16711680 | word >>> 8 & 65280 | word >>> 24 & 255;
}
function byteSwap32(arr) {
  for (let i2 = 0; i2 < arr.length; i2++) {
    arr[i2] = byteSwap(arr[i2]);
  }
  return arr;
}
var swap32IfBE = isLE ? (u) => u : byteSwap32;
var hasHexBuiltin = /* @__PURE__ */ (() => (
  // @ts-ignore
  typeof Uint8Array.from([]).toHex === "function" && typeof Uint8Array.fromHex === "function"
))();
var hexes = /* @__PURE__ */ Array.from({ length: 256 }, (_, i2) => i2.toString(16).padStart(2, "0"));
function bytesToHex(bytes3) {
  abytes(bytes3);
  if (hasHexBuiltin)
    return bytes3.toHex();
  let hex = "";
  for (let i2 = 0; i2 < bytes3.length; i2++) {
    hex += hexes[bytes3[i2]];
  }
  return hex;
}
function asciiToBase16(ch) {
  return ch >= 48 && ch <= 57 ? ch - 48 : ch >= 65 && ch <= 70 ? ch - (65 - 10) : ch >= 97 && ch <= 102 ? ch - (97 - 10) : void 0;
}
function hexToBytes(hex) {
  if (typeof hex !== "string")
    throw new TypeError("hex string expected, got " + typeof hex);
  if (hasHexBuiltin) {
    try {
      return Uint8Array.fromHex(hex);
    } catch (error) {
      if (error instanceof SyntaxError)
        throw new RangeError(error.message);
      throw error;
    }
  }
  const hl = hex.length;
  const al = hl / 2;
  if (hl % 2)
    throw new RangeError("hex string expected, got unpadded hex of length " + hl);
  const array = new Uint8Array(al);
  for (let ai = 0, hi = 0; ai < al; ai++, hi += 2) {
    const n1 = asciiToBase16(hex.charCodeAt(hi));
    const n2 = asciiToBase16(hex.charCodeAt(hi + 1));
    if (n1 === void 0 || n2 === void 0) {
      const char = hex[hi] + hex[hi + 1];
      throw new RangeError('hex string expected, got non-hex character "' + char + '" at index ' + hi);
    }
    array[ai] = n1 * 16 + n2;
  }
  return array;
}
function overlapBytes(a, b) {
  if (!a.byteLength || !b.byteLength)
    return false;
  return a.buffer === b.buffer && // best we can do, may fail with an obscure Proxy
  a.byteOffset < b.byteOffset + b.byteLength && // a starts before b end
  b.byteOffset < a.byteOffset + a.byteLength;
}
function complexOverlapBytes(input, output) {
  if (overlapBytes(input, output) && input.byteOffset < output.byteOffset)
    throw new Error("complex overlap of input and output is not supported");
}
function concatBytes(...arrays) {
  let sum = 0;
  for (let i2 = 0; i2 < arrays.length; i2++) {
    const a = arrays[i2];
    abytes(a);
    sum += a.length;
  }
  const res = new Uint8Array(sum);
  for (let i2 = 0, pad = 0; i2 < arrays.length; i2++) {
    const a = arrays[i2];
    res.set(a, pad);
    pad += a.length;
  }
  return res;
}
function checkOpts(defaults, opts) {
  aobject(defaults, "defaults");
  aobject(opts, "opts");
  const merged = Object.assign(defaults, opts);
  return merged;
}
var wrapCipher = /* @__NO_SIDE_EFFECTS__ */ (params, constructor) => {
  function wrappedCipher(key, ...args) {
    abytes(key, void 0, "key");
    if (params.nonceLength !== void 0) {
      const nonce = args[0];
      abytes(nonce, params.varSizeNonce ? void 0 : params.nonceLength, "nonce");
    }
    const tagl = params.tagLength;
    const aadStart = params.nonceLength !== void 0 ? 1 : 0;
    if (!params.withAAD) {
      for (let i2 = aadStart; i2 < args.length; i2++)
        if (isBytes(args[i2]))
          throw new Error("AAD not supported");
    }
    if (params.withAAD && args[aadStart] !== void 0)
      abytes(args[aadStart], void 0, "AAD");
    const cipher = constructor(key, ...args);
    const checkOutput = (fnLength, output) => {
      if (output !== void 0) {
        if (fnLength !== 2)
          throw new Error("cipher output not supported");
        abytes(output, void 0, "output");
      }
    };
    let called = false;
    const wrCipher = {
      encrypt(data2, output) {
        if (called)
          throw new Error("cannot encrypt() twice with same key + nonce");
        called = true;
        abytes(data2, void 0, "data");
        checkOutput(cipher.encrypt.length, output);
        return cipher.encrypt(data2, output);
      },
      decrypt(data2, output) {
        abytes(data2, void 0, "data");
        if (tagl && data2.length < tagl)
          throw new Error('"ciphertext" expected length >= tagLength=' + tagl);
        checkOutput(cipher.decrypt.length, output);
        return cipher.decrypt(data2, output);
      }
    };
    return wrCipher;
  }
  Object.assign(wrappedCipher, params);
  return wrappedCipher;
};
function getOutput(expectedLength, out, onlyAligned = true) {
  if (out === void 0)
    return new Uint8Array(expectedLength);
  abytes(out, expectedLength, "output");
  if (onlyAligned && !isAligned32(out))
    throw new Error("invalid output, must be aligned");
  return out;
}
function isAligned32(bytes3) {
  return bytes3.byteOffset % 4 === 0;
}
function copyBytes(bytes3) {
  return Uint8Array.from(abytes(bytes3));
}

// node_modules/.pnpm/@noble+ciphers@2.4.0/node_modules/@noble/ciphers/aes.js
var BLOCK_SIZE = 16;
var POLY = 283;
function validateKeyLength(key) {
  if (![16, 24, 32].includes(key.length))
    throw new Error('"aes key" expected Uint8Array of length 16/24/32, got length=' + key.length);
}
function mul2(n) {
  return n << 1 ^ POLY & -(n >> 7);
}
function mul(a, b) {
  let res = 0;
  for (; b > 0; b >>= 1) {
    res ^= a & -(b & 1);
    a = mul2(a);
  }
  return res;
}
var sbox = /* @__PURE__ */ (() => {
  const t = new Uint8Array(256);
  for (let i2 = 0, x2 = 1; i2 < 256; i2++, x2 ^= mul2(x2))
    t[i2] = x2;
  const box = new Uint8Array(256);
  box[0] = 99;
  for (let i2 = 0; i2 < 255; i2++) {
    let x2 = t[255 - i2];
    x2 |= x2 << 8;
    box[t[i2]] = (x2 ^ x2 >> 4 ^ x2 >> 5 ^ x2 >> 6 ^ x2 >> 7 ^ 99) & 255;
  }
  clean(t);
  return box;
})();
var invSbox = /* @__PURE__ */ sbox.map((_, j) => sbox.indexOf(j));
var rotr32_8 = (n) => n << 24 | n >>> 8;
var rotl32_8 = (n) => n << 8 | n >>> 24;
function genTtable(sbox2, fn) {
  if (sbox2.length !== 256)
    throw new Error("wrong sbox length");
  const T0 = new Uint32Array(256).map((_, j) => fn(sbox2[j]));
  const T1 = T0.map(rotl32_8);
  const T2 = T1.map(rotl32_8);
  const T3 = T2.map(rotl32_8);
  const T01 = new Uint32Array(256 * 256);
  const T23 = new Uint32Array(256 * 256);
  const sbox22 = new Uint16Array(256 * 256);
  for (let i2 = 0; i2 < 256; i2++) {
    for (let j = 0; j < 256; j++) {
      const idx = i2 * 256 + j;
      T01[idx] = T0[i2] ^ T1[j];
      T23[idx] = T2[i2] ^ T3[j];
      sbox22[idx] = sbox2[i2] << 8 | sbox2[j];
    }
  }
  return { sbox: sbox2, sbox2: sbox22, T0, T1, T2, T3, T01, T23 };
}
var tableEncoding = /* @__PURE__ */ genTtable(sbox, (s) => mul(s, 3) << 24 | s << 16 | s << 8 | mul(s, 2));
var tableDecoding = /* @__PURE__ */ genTtable(invSbox, (s) => mul(s, 11) << 24 | mul(s, 13) << 16 | mul(s, 9) << 8 | mul(s, 14));
var xPowers = /* @__PURE__ */ (() => {
  const p = new Uint8Array(16);
  for (let i2 = 0, x2 = 1; i2 < 16; i2++, x2 = mul2(x2))
    p[i2] = x2;
  return p;
})();
function expandKeyLE(key) {
  abytes(key);
  const len = key.length;
  validateKeyLength(key);
  const { sbox2 } = tableEncoding;
  const toClean = [];
  if (!isLE || !isAligned32(key))
    toClean.push(key = copyBytes(key));
  const k32 = swap32IfBE(u32(key));
  const Nk = k32.length;
  const subByte = (n) => applySbox(sbox2, n, n, n, n);
  const xk = new Uint32Array(len + 28);
  xk.set(k32);
  for (let i2 = Nk; i2 < xk.length; i2++) {
    let t = xk[i2 - 1];
    if (i2 % Nk === 0)
      t = subByte(rotr32_8(t)) ^ xPowers[i2 / Nk - 1];
    else if (Nk > 6 && i2 % Nk === 4)
      t = subByte(t);
    xk[i2] = xk[i2 - Nk] ^ t;
  }
  clean(...toClean);
  return xk;
}
function expandKeyDecLE(key) {
  const encKey = expandKeyLE(key);
  const xk = encKey.slice();
  const Nk = encKey.length;
  const { sbox2 } = tableEncoding;
  const { T0, T1, T2, T3 } = tableDecoding;
  for (let i2 = 0; i2 < Nk; i2 += 4) {
    for (let j = 0; j < 4; j++)
      xk[i2 + j] = encKey[Nk - i2 - 4 + j];
  }
  clean(encKey);
  for (let i2 = 4; i2 < Nk - 4; i2++) {
    const x2 = xk[i2];
    const w = applySbox(sbox2, x2, x2, x2, x2);
    xk[i2] = T0[w & 255] ^ T1[w >>> 8 & 255] ^ T2[w >>> 16 & 255] ^ T3[w >>> 24];
  }
  return xk;
}
function apply0123(T01, T23, s0, s1, s2, s3) {
  return T01[s0 << 8 & 65280 | s1 >>> 8 & 255] ^ T23[s2 >>> 8 & 65280 | s3 >>> 24 & 255];
}
function applySbox(sbox2, s0, s1, s2, s3) {
  return sbox2[s0 & 255 | s1 & 65280] | sbox2[s2 >>> 16 & 255 | s3 >>> 16 & 65280] << 16;
}
function encrypt(xk, s0, s1, s2, s3) {
  const { sbox2, T01, T23 } = tableEncoding;
  let k = 0;
  s0 ^= xk[k++], s1 ^= xk[k++], s2 ^= xk[k++], s3 ^= xk[k++];
  const rounds = xk.length / 4 - 2;
  for (let i2 = 0; i2 < rounds; i2++) {
    const t02 = xk[k++] ^ apply0123(T01, T23, s0, s1, s2, s3);
    const t12 = xk[k++] ^ apply0123(T01, T23, s1, s2, s3, s0);
    const t22 = xk[k++] ^ apply0123(T01, T23, s2, s3, s0, s1);
    const t32 = xk[k++] ^ apply0123(T01, T23, s3, s0, s1, s2);
    s0 = t02, s1 = t12, s2 = t22, s3 = t32;
  }
  const t0 = xk[k++] ^ applySbox(sbox2, s0, s1, s2, s3);
  const t1 = xk[k++] ^ applySbox(sbox2, s1, s2, s3, s0);
  const t2 = xk[k++] ^ applySbox(sbox2, s2, s3, s0, s1);
  const t3 = xk[k++] ^ applySbox(sbox2, s3, s0, s1, s2);
  return { s0: t0, s1: t1, s2: t2, s3: t3 };
}
function decrypt(xk, s0, s1, s2, s3) {
  const { sbox2, T01, T23 } = tableDecoding;
  let k = 0;
  s0 ^= xk[k++], s1 ^= xk[k++], s2 ^= xk[k++], s3 ^= xk[k++];
  const rounds = xk.length / 4 - 2;
  for (let i2 = 0; i2 < rounds; i2++) {
    const t02 = xk[k++] ^ apply0123(T01, T23, s0, s3, s2, s1);
    const t12 = xk[k++] ^ apply0123(T01, T23, s1, s0, s3, s2);
    const t22 = xk[k++] ^ apply0123(T01, T23, s2, s1, s0, s3);
    const t32 = xk[k++] ^ apply0123(T01, T23, s3, s2, s1, s0);
    s0 = t02, s1 = t12, s2 = t22, s3 = t32;
  }
  const t0 = xk[k++] ^ applySbox(sbox2, s0, s3, s2, s1);
  const t1 = xk[k++] ^ applySbox(sbox2, s1, s0, s3, s2);
  const t2 = xk[k++] ^ applySbox(sbox2, s2, s1, s0, s3);
  const t3 = xk[k++] ^ applySbox(sbox2, s3, s2, s1, s0);
  return { s0: t0, s1: t1, s2: t2, s3: t3 };
}
function validateBlockDecrypt(data2, dst) {
  abytes(data2);
  if (data2.length % BLOCK_SIZE !== 0) {
    throw new Error("ciphertext must be multiple of " + BLOCK_SIZE);
  }
  if (dst !== void 0) {
    getOutput(data2.length, dst);
    complexOverlapBytes(data2, dst);
  }
}
function validateBlockEncrypt(plaintext, pkcs5, dst) {
  abytes(plaintext);
  let outLen = plaintext.length;
  const remaining = outLen % BLOCK_SIZE;
  if (!pkcs5 && remaining !== 0)
    throw new Error("plaintext must be multiple of " + BLOCK_SIZE);
  if (pkcs5) {
    let left = BLOCK_SIZE - remaining;
    if (!left)
      left = BLOCK_SIZE;
    outLen = outLen + left;
  }
  if (dst !== void 0) {
    getOutput(outLen, dst);
    complexOverlapBytes(plaintext, dst);
  }
  return outLen;
}
function prepareBlockEncrypt(plaintext, outLen, dst) {
  if (dst === void 0)
    dst = new Uint8Array(outLen);
  if (!isLE || !isAligned32(plaintext))
    plaintext = copyBytes(plaintext);
  const o = u32(dst);
  return { b: plaintext, o, out: dst };
}
function validatePKCS(data2, pkcs5) {
  if (!pkcs5)
    return data2;
  const len = data2.length;
  if (len === 0)
    throw new Error("pkcs7: empty ciphertext not allowed");
  const lastByte = data2[len - 1];
  let valid = 1;
  valid &= lastByte - 1 >>> 31 ^ 1;
  valid &= 16 - lastByte >>> 31 ^ 1;
  for (let i2 = 0; i2 < 16; i2++) {
    const shouldCheck = i2 - lastByte >>> 31;
    const eq = (data2[len - 1 - i2] ^ lastByte) === 0 ? 1 : 0;
    valid &= eq | shouldCheck ^ 1;
  }
  if (!valid)
    throw new Error("aes: bad decrypt");
  return data2.subarray(0, len - lastByte);
}
function padPCKS(left) {
  const tmp = new Uint8Array(16);
  const tmp32 = u32(tmp);
  tmp.set(left);
  const paddingByte = BLOCK_SIZE - left.length;
  for (let i2 = BLOCK_SIZE - paddingByte; i2 < BLOCK_SIZE; i2++)
    tmp[i2] = paddingByte;
  return tmp32;
}
var cbc = /* @__PURE__ */ wrapCipher({ blockSize: 16, nonceLength: 16 }, function aescbc(key, iv2, opts = {}) {
  const pkcs5 = !opts.disablePadding;
  return {
    encrypt(plaintext, dst) {
      const outLen = validateBlockEncrypt(plaintext, pkcs5, dst);
      const xk = expandKeyLE(key);
      const { b: input, o, out: _out } = prepareBlockEncrypt(plaintext, outLen, dst);
      const b = u32(input);
      swap32IfBE(b);
      let _iv = iv2;
      const toClean = [xk];
      if (!isLE || !isAligned32(_iv))
        toClean.push(_iv = copyBytes(_iv));
      const n32 = u32(_iv);
      swap32IfBE(n32);
      let s0 = n32[0], s1 = n32[1], s2 = n32[2], s3 = n32[3];
      let i2 = 0;
      for (; i2 + 4 <= b.length; ) {
        s0 ^= b[i2 + 0], s1 ^= b[i2 + 1], s2 ^= b[i2 + 2], s3 ^= b[i2 + 3];
        ({ s0, s1, s2, s3 } = encrypt(xk, s0, s1, s2, s3));
        o[i2++] = s0, o[i2++] = s1, o[i2++] = s2, o[i2++] = s3;
      }
      if (pkcs5) {
        const tmp32 = padPCKS(plaintext.subarray(i2 * 4));
        swap32IfBE(tmp32);
        s0 ^= tmp32[0], s1 ^= tmp32[1], s2 ^= tmp32[2], s3 ^= tmp32[3];
        ({ s0, s1, s2, s3 } = encrypt(xk, s0, s1, s2, s3));
        o[i2++] = s0, o[i2++] = s1, o[i2++] = s2, o[i2++] = s3;
        clean(tmp32);
      }
      swap32IfBE(o);
      clean(...toClean);
      if (input !== plaintext)
        clean(input);
      return _out;
    },
    decrypt(ciphertext, dst) {
      validateBlockDecrypt(ciphertext, dst);
      const xk = expandKeyDecLE(key);
      if (dst === void 0)
        dst = new Uint8Array(ciphertext.length);
      let _iv = iv2;
      const toClean = [xk];
      if (!isLE || !isAligned32(_iv))
        toClean.push(_iv = copyBytes(_iv));
      const n32 = u32(_iv);
      swap32IfBE(n32);
      if (!isLE || !isAligned32(ciphertext))
        toClean.push(ciphertext = copyBytes(ciphertext));
      const b = u32(ciphertext);
      const o = u32(dst);
      swap32IfBE(b);
      let s0 = n32[0], s1 = n32[1], s2 = n32[2], s3 = n32[3];
      for (let i2 = 0; i2 + 4 <= b.length; ) {
        const ps0 = s0, ps1 = s1, ps2 = s2, ps3 = s3;
        s0 = b[i2 + 0], s1 = b[i2 + 1], s2 = b[i2 + 2], s3 = b[i2 + 3];
        const { s0: o0, s1: o1, s2: o2, s3: o3 } = decrypt(xk, s0, s1, s2, s3);
        o[i2++] = o0 ^ ps0, o[i2++] = o1 ^ ps1, o[i2++] = o2 ^ ps2, o[i2++] = o3 ^ ps3;
      }
      swap32IfBE(o);
      clean(...toClean);
      return validatePKCS(dst, pkcs5);
    }
  };
});

// src/weapi.ts
var alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789";
var base64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
var presetKey = "0CoJUm6Qyw8W8jud";
var iv = "0102030405060708";
var modulus = BigInt(
  "0xe0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda92557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
);
var bytes = (text) => Uint8Array.from(Array.from(text, (c) => c.charCodeAt(0)));
function toBase64(data2) {
  let result = "";
  for (let i2 = 0; i2 < data2.length; i2 += 3) {
    const word = data2[i2] << 16 | (data2[i2 + 1] || 0) << 8 | (data2[i2 + 2] || 0);
    result += base64[word >>> 18 & 63] + base64[word >>> 12 & 63] + (i2 + 1 < data2.length ? base64[word >>> 6 & 63] : "=") + (i2 + 2 < data2.length ? base64[word & 63] : "=");
  }
  return result;
}
function aes(text, key) {
  return toBase64(cbc(bytes(key), bytes(iv)).encrypt(bytes(text)));
}
function rsa(key) {
  const hex = Array.from(key).reverse().map((c) => c.charCodeAt(0).toString(16).padStart(2, "0")).join("");
  let value = BigInt(`0x${hex}`), result = 1n;
  for (let exponent = 65537n; exponent; exponent >>= 1n) {
    if (exponent & 1n) result = result * value % modulus;
    value = value * value % modulus;
  }
  return result.toString(16).padStart(256, "0");
}
function encodeFields(data2, numericKeys = []) {
  if (!numericKeys.length) return JSON.stringify(data2);
  return "{" + Object.entries(data2).map(([key, value]) => {
    const text = String(value);
    if (numericKeys.includes(key)) {
      if (!/^\d+$/.test(text)) throw Error("Invalid NetEase integer");
      return JSON.stringify(key) + ":" + text;
    }
    return JSON.stringify(key) + ":" + JSON.stringify(value);
  }).join(",") + "}";
}
function encodeWeapi(data2, numericKeys = []) {
  const key = Array.from(
    { length: 16 },
    () => alphabet[Math.floor(Math.random() * alphabet.length)]
  ).join("");
  const text = encodeFields(data2, numericKeys).replace(
    /[\u007f-\uffff]/g,
    (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`
  );
  return { params: aes(aes(text, presetKey), key), encSecKey: rsa(key) };
}

// src/api.ts
async function request(url, options, generation = session.epoch, timeoutMs = 2e4, call, decode2 = parseResponse) {
  const controller = new AbortController();
  call?.assertCurrent();
  const abort = () => controller.abort();
  call?.signal.addEventListener("abort", abort);
  let timedOut = false;
  const timeout = setTimeout(() => {
    timedOut = true;
    abort();
  }, timeoutMs);
  try {
    const response = await fetch(url, { ...options, signal: controller.signal, redirect: "error" });
    call?.assertCurrent();
    if (call && !response.ok) serviceStatus(response.status, []);
    if (!response.ok)
      throw fail(
        "",
        tr("NetEase request failed (HTTP {status})", { status: response.status }),
        response.status === 429 || response.status >= 500
      );
    const raw = await response.text();
    call?.assertCurrent();
    const result = decode2(raw);
    if (!call) storeCookies(response.headers, generation);
    return result;
  } catch (error) {
    if (!call) throw error;
    call.assertCurrent();
    if (timedOut) throw fail("timeout", "NetEase request timed out", true);
    if (error?.serviceCode !== void 0) throw error;
    throw fail("", "NetEase request failed", true);
  } finally {
    call?.signal.removeEventListener("abort", abort);
    clearTimeout(timeout);
  }
}
async function web(path, data2 = {}, method = "GET", options = {}) {
  const params = new URLSearchParams(Object.entries(data2).map(([k, v]) => [k, String(v)]));
  const query = params.toString();
  const result = await request(
    SITE + path + (method === "GET" && query ? `?${query}` : ""),
    {
      method,
      headers: {
        "User-Agent": UA,
        Referer: `${SITE}/`,
        Cookie: options.cookie ?? cookieHeader(options.call?.cookies),
        ...method === "POST" ? { "Content-Type": "application/x-www-form-urlencoded" } : {}
      },
      ...method === "POST" ? { body: query } : {}
    },
    options.generation ?? session.epoch,
    options.timeout,
    options.call
  );
  return check(result, path);
}
async function weapi(path, data2, allowed = [200], call, numericKeys = []) {
  const cookies = call?.cookies ?? load("cookies", {});
  const csrf = cookies.__csrf || "";
  const result = await request(
    `${SITE}${path.replace(/^\/api\//, "/weapi/")}?csrf_token=${encodeURIComponent(csrf)}`,
    {
      method: "POST",
      headers: {
        "Content-Type": "application/x-www-form-urlencoded",
        "User-Agent": UA,
        Origin: SITE,
        Referer: `${SITE}/`,
        Cookie: cookieHeader(cookies),
        Accept: "*/*",
        "Accept-Language": "en-US,en;q=0.5"
      },
      body: new URLSearchParams(encodeWeapi({ ...data2, csrf_token: csrf }, numericKeys)).toString()
    },
    session.epoch,
    void 0,
    call
  );
  if (call) {
    serviceStatus(result?.code, allowed);
    return result;
  }
  return check(result, path, allowed);
}
function deviceID() {
  let device = load("device", "");
  if (!device) {
    device = Array.from({ length: 52 }, () => Math.floor(Math.random() * 16).toString(16)).join("").toUpperCase();
    save("device", device);
  }
  return device;
}
async function eapi(path, data2 = {}, allowed = [200], call, numericKeys = [], rawStatus = false) {
  const cookies = call?.cookies ?? load("cookies", {});
  const header = {
    osver: "Microsoft-Windows-10-Professional-build-19045-64bit",
    deviceId: deviceID(),
    os: "pc",
    appver: "3.1.17.204416",
    versioncode: "140",
    mobilename: "",
    buildver: String(Math.floor(Date.now() / 1e3)),
    resolution: "1920x1080",
    channel: "netease",
    requestId: `${Date.now()}_${String(Math.floor(Math.random() * 1e3)).padStart(4, "0")}`,
    __csrf: cookies.__csrf || ""
  };
  for (const key of ["MUSIC_U", "NMTID"]) if (cookies[key]) header[key] = cookies[key];
  const text = encodeFields({ ...data2, header, e_r: false }, numericKeys);
  const digest = host.crypto.md5(`nobody${path}use${text}md5forencrypt`);
  const plain = `${path}-36cd479b6b5-${text}-36cd479b6b5-${digest}`;
  const params = host.crypto.aesEcbEncrypt(EAPI_KEY, plain).toUpperCase();
  const result = await request(
    EAPI + path.replace(/^\/api\//, "/eapi/"),
    {
      method: "POST",
      headers: {
        "Content-Type": "application/x-www-form-urlencoded",
        "User-Agent": EAPI_UA,
        Cookie: Object.entries(header).map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`).join("; ")
      },
      body: new URLSearchParams({ params }).toString()
    },
    session.epoch,
    void 0,
    call
  );
  if (rawStatus) return result;
  if (call) {
    serviceStatus(result?.code, allowed);
    return result;
  }
  return check(result, path, allowed);
}
function parseResponse(text) {
  const keys = [];
  let key = "";
  return JSON.parse(
    text.replace(/"(?:\\.|[^"\\])*"\s*:?|[{}[\],]|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g, (token) => {
      if (token.startsWith('"')) {
        if (token.endsWith(":")) key = JSON.parse(token.slice(0, -1));
      } else if (token === "[" || token === "{") {
        keys.push(token === "[" ? key : "");
        key = keys[keys.length - 1];
      } else if (token === "]" || token === "}") keys.pop();
      else if (token === ",") key = keys[keys.length - 1] || "";
      else if (/^-?\d+$/.test(token) && (/ids?$/i.test(key) || token.length >= 16))
        return '"' + token + '"';
      return token;
    })
  );
}

// src/auth.ts
async function account() {
  if (!load("cookies", {}).MUSIC_U) return null;
  const generation = session.epoch;
  let result;
  try {
    result = await web("/api/nuser/account/get");
  } catch (error) {
    if (!(error instanceof Error) || !("code" in error) || error.code !== "signIn") throw error;
    if (generation === session.epoch) resetSession();
    return null;
  }
  if (generation !== session.epoch) return null;
  const p = result.profile;
  if (!p?.userId) {
    resetSession();
    return null;
  }
  const me = {
    id: String(p.userId),
    name: p.nickname,
    imageUrl: picture(p.avatarUrl),
    page: "profile"
  };
  save("account", me);
  return me;
}
function signIn(arg) {
  if (!session.loginPending) {
    const pending2 = login().finally(() => {
      if (session.loginPending === pending2) session.loginPending = null;
    });
    session.loginPending = pending2;
  }
  const pending = session.loginPending, signal = signalOf(arg);
  signal?.addEventListener(
    "abort",
    () => {
      if (session.loginPending !== pending) return;
      advanceSession();
      session.loginPending = null;
    },
    { once: true }
  );
  return pending;
}
async function login() {
  resetSession();
  const generation = session.epoch;
  const active = () => {
    if (generation !== session.epoch) throw new Error(tr("Sign-in cancelled"));
  };
  if (host.setting("loginMethod") === "web") {
    const result = await host.webSignIn({
      url: `${SITE}/`,
      cookiesOf: `${SITE}/`,
      until: ["MUSIC_U"],
      userAgent: UA
    });
    active();
    const cookies = {};
    for (const part of result.cookie.split(";")) {
      const match = /^\s*(MUSIC_U|__csrf|NMTID)=(.*)$/.exec(part);
      if (match) cookies[match[1]] = match[2];
    }
    save("cookies", cookies);
  } else {
    const started = Date.now();
    const key = (await eapi("/api/login/qrcode/unikey", { type: 3 })).unikey;
    if (!key) throw new Error(tr("NetEase did not return a sign-in QR code"));
    active();
    const qr = `${SITE}/login?codekey=${encodeURIComponent(key)}`;
    host.signInPrompt({ qr, text: tr("Scan with the NetEase Cloud Music app to sign in") });
    let confirmed = false;
    while (Date.now() - started < 24e4) {
      await new Promise((resolve) => setTimeout(resolve, 2e3));
      active();
      const result = await eapi(
        "/api/login/qrcode/client/login",
        { key, type: 3 },
        [800, 801, 802, 803]
      ).catch((e) => {
        if (e instanceof Error && "serviceCode" in e) throw e;
        return null;
      });
      if (!result) continue;
      active();
      if (result.code === 800) throw new Error(tr("The QR code expired. Please sign in again."));
      if (result.code === 802)
        host.signInPrompt({
          name: result.nickname,
          avatar: result.avatarUrl,
          qr,
          text: tr("Code scanned. Confirm sign-in on your phone.")
        });
      if (result.code === 803) {
        confirmed = true;
        break;
      }
    }
    if (!confirmed) throw new Error(tr("Sign-in timed out. Please try again."));
  }
  active();
  const me = await account();
  if (!me)
    throw new Error(
      tr("No valid session received. Try again or choose web sign-in in plugin settings.")
    );
  host.signInPrompt({ text: tr("Welcome back, {name}", { name: me.name }) });
  return me;
}
async function signOut() {
  const cookie = cookieHeader();
  resetSession();
  try {
    await web("/api/logout", {}, "POST", { cookie, generation: -1 });
  } catch {
  }
}
function setSetting({ key, value }) {
  if (key === "quality" && value && !LEVELS.includes(value)) {
    throw fail(
      "setup",
      tr("Quality must be standard / higher / exhigh / lossless / hires / jymaster, or empty")
    );
  }
  if (key === "loginMethod" && value && !["qr", "web"].includes(value)) {
    throw fail("setup", tr("Sign-in method must be qr / web, or empty"));
  }
}

// src/models.ts
function position(v) {
  const s = String(v).split("/")[0].trim();
  return /^\d+$/.test(s) ? Number(s) : 0;
}
var sid = (v) => v && v !== "0" ? String(v) : "";
function userInfo(u) {
  return {
    id: sid(u.userId),
    name: u.nickname || "",
    imageUrl: u.avatarUrl,
    signature: u.signature,
    followers: u.followeds,
    follows: u.follows
  };
}
function basic(a = {}) {
  return { id: sid(a.id), name: a.name || "" };
}
function record(a = {}) {
  const key = sid(a.id);
  return {
    ...basic(a),
    tagArtist: a.tagArtist,
    imageUrl: picture(a.picUrl),
    explicit: !!(BigInt(a.mark || 0) & 1048576n),
    thread: key ? "R_AL_3_" + key : void 0
  };
}
function toArtist(a = {}) {
  return {
    id: sid(a.id),
    name: a.name || "",
    imageUrl: picture(a.img1v1Url || a.picUrl),
    following: !!a.followed,
    wideUrl: a.picUrl,
    alias: a.alias,
    trans: a.trans,
    brief: a.briefDesc,
    trackCount: a.musicSize,
    albumCount: a.albumSize,
    userId: sid(a.accountId)
  };
}
function toAlbum(a = {}) {
  return {
    artists: (a.artists || (a.artist ? [a.artist] : [])).map(basic),
    released: date(a.publishTime),
    ...record(a),
    releasedAt: a.publishTime,
    trackCount: a.size,
    description: a.description,
    savedAt: a.subTime,
    saved: !!a.subTime,
    url: sid(a.id) ? SITE + "/album?id=" + a.id : void 0
  };
}
function toTrack(t, privilege = t.privilege) {
  const p = privilege ? {
    id: String(privilege.id ?? 0),
    st: privilege.st || 0,
    pl: privilege.pl || 0,
    cs: !!privilege.cs
  } : void 0;
  const episodeId = sid(t.programId);
  const paid = t.fee === 1 || t.fee === 4, unavailable = episodeId ? false : p ? !p.cs && (p.st < 0 || p.pl <= 0) : paid;
  const badges = paid ? [t.fee === 1 ? "vip" : "paid"] : [];
  if (p?.cs) badges.push("cloud");
  else if (unavailable && paid && (!p || p.st >= 0)) badges.push("preview");
  const a = t.al || t.album, origin = sid(t.originSongSimpleData?.songId);
  const extra = {
    fee: t.fee || void 0,
    mark: t.mark || void 0,
    albumMark: a?.mark || void 0,
    privilege: p
  };
  return {
    id: String(t.id),
    name: t.name || "",
    artists: (t.ar || t.artists || []).map(basic),
    album: record(a),
    duration: t.dt ?? t.duration ?? 0,
    url: episodeId ? SITE + "/program?id=" + episodeId : SITE + "/song?id=" + t.id,
    episodeId: episodeId || void 0,
    showId: episodeId ? sid(t.podcastId) : void 0,
    description: t.description,
    source: "netease",
    thread: episodeId ? "A_DJ_1_" + episodeId : "R_SO_4_" + t.id,
    explicit: !!(BigInt(t.mark || 0) & 1048576n),
    unavailable,
    takenDown: p && p.st < 0 || void 0,
    badges,
    no: position(t.no),
    disc: position(t.cd),
    aliases: t.alia,
    reason: t.reason,
    coverOf: origin ? `netease:${origin}` : void 0,
    extra: Object.values(extra).some(Boolean) ? extra : void 0
  };
}
function toPlaylist(p) {
  const tracks = p.tracks?.filter((t) => "id" in t);
  return {
    id: String(p.id),
    name: p.name || "",
    imageUrl: picture(p.coverImgUrl || p.picUrl),
    description: p.description || "",
    owner: p.creator?.nickname || "",
    trackCount: p.trackCount || 0,
    mine: !!accountNow() && String(p.creator?.userId) === accountNow().id,
    fixed: p.specialType === 5,
    saved: !!p.subscribed,
    ownerId: sid(p.creator?.userId),
    private: p.privacy === 10,
    playCount: p.playCount,
    savedCount: p.subscribedCount,
    commentCount: p.commentCount,
    shareCount: p.shareCount,
    updates: p.updateFrequency,
    thread: "A_PL_0_" + p.id,
    url: SITE + "/playlist?id=" + p.id,
    ...tracks?.length ? { tracks: tracks.map((t) => toTrack(t)) } : {},
    trackIds: p.trackIds?.map((t) => sid(t.id)),
    extra: p.specialType || p.picUrl ? { specialType: p.specialType || void 0, picUrl: p.picUrl || void 0 } : void 0
  };
}
function toShow(s) {
  let publisherPage = "";
  try {
    publisherPage = route("user", { id: id(s.dj?.userId) });
  } catch {
  }
  return {
    id: String(s.id),
    name: s.name || "",
    imageUrl: picture(s.picUrl),
    description: s.desc || "",
    publisher: s.dj?.nickname || "",
    publisherPage,
    episodeCount: s.programCount || 0,
    subscribed: !!s.subed,
    publisherId: sid(s.dj?.userId),
    category: s.category,
    subscribers: s.subCount,
    playCount: s.playCount,
    commentCount: s.commentCount,
    shareCount: s.shareCount,
    note: s.rcmdtext,
    lastEpisode: s.lastProgramName,
    thread: "A_DR_14_" + s.id,
    url: SITE + "/djradio?id=" + s.id
  };
}
function toEpisode(p, show2) {
  return {
    id: id(p.mainSong.id),
    source: "netease",
    episodeId: id(p.id),
    thread: "A_DJ_1_" + p.id,
    publishedAt: p.createTime,
    name: p.name,
    artists: show2.dj?.nickname ? [{ id: "", name: show2.dj.nickname }] : [],
    album: { id: "", name: show2.name, imageUrl: picture(p.coverUrl || show2.picUrl) },
    duration: p.duration || 0,
    showId: String(show2.id),
    description: p.description || "",
    published: date(p.createTime),
    url: `${SITE}/program?id=${p.id}`
  };
}
function trackIdentity(value) {
  const match = /^program:(\d+):(\d+)$/.exec(String(value));
  if (match)
    return { program: id(match[1]), audio: id(match[2]), thread: `A_DJ_1_${id(match[1])}` };
  const song = id(value);
  return { audio: song, thread: `R_SO_4_${song}` };
}
function toComment(c) {
  return {
    id: String(c.commentId),
    author: c.user?.nickname || "",
    avatarUrl: picture(c.user?.avatarUrl),
    text: c.content || "",
    authorId: sid(c.user?.userId),
    location: c.ipLocation?.location,
    replied: c.beReplied?.map((r) => ({ author: r.user?.nickname || "", text: r.content || "" })),
    time: c.time || 0,
    likes: c.likedCount || 0,
    liked: !!c.liked
  };
}

// src/podcasts.ts
async function shows() {
  requireAccount();
  const generation = session.epoch;
  const all = [];
  for (let offset = 0; ; offset += 100) {
    const result = await web(
      "/api/djradio/get/subed",
      { limit: 100, offset, total: true }
    );
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const page2 = result.djRadios || [];
    all.push(...page2.map((s) => ({ ...toShow(s), subscribed: true })));
    if (!result.hasMore || !page2.length) return all;
  }
}
async function show({
  id: sid2,
  offset = 0,
  limit = PAGE
}) {
  const [detail, programs] = await Promise.all([
    web("/api/djradio/v2/get", { id: id(sid2) }),
    web("/api/dj/program/byradio", {
      radioId: id(sid2),
      limit,
      offset: offsetOf(offset),
      asc: false
    })
  ]);
  if (!detail.data) throw fail("unavailable", tr("Podcast not found"));
  return {
    show: toShow(detail.data),
    episodes: (programs.programs || []).map((p) => toEpisode(p, detail.data)),
    more: !!programs.more
  };
}
async function subscribeShow({ id: sid2, on }) {
  requireAccount();
  await eapi(`/api/djradio/${on ? "sub" : "unsub"}`, { id: id(sid2) });
}

// src/tracks.ts
async function details(ids, partial = false) {
  const generation = session.epoch;
  const out = [];
  for (let i2 = 0; i2 < ids.length; i2 += 400) {
    const batch = ids.slice(i2, i2 + 400).map(id);
    const result = await eapi(
      "/api/v3/song/detail",
      { c: "[" + batch.map((n) => '{"id":' + n + "}").join(",") + "]" }
    ).catch((e) => {
      if (!partial || session.epoch !== generation) throw e;
      return null;
    });
    if (!result) continue;
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const privileges = new Map((result.privileges || []).map((p) => [String(p.id), p]));
    const tracks = new Map(
      (result.songs || []).map((t) => [String(t.id), toTrack(t, privileges.get(String(t.id)))])
    );
    for (const n of batch) if (tracks.has(n)) out.push(tracks.get(n));
  }
  return out;
}
async function hydrate(songs) {
  if (!songs?.length) return [];
  const generation = session.epoch;
  const tracks = await details(
    songs.map((t) => t.id),
    true
  ).catch((e) => {
    if (generation !== session.epoch) throw e;
    return [];
  });
  const byID = new Map(tracks.map((t) => [t.id, t]));
  return songs.map((t) => toTrack(t, byID.get(String(t.id))?.extra?.privilege));
}

// src/catalog.ts
async function album({ id: aid }) {
  if (String(aid).startsWith("show:")) {
    const page2 = await show({ id: aid.slice(5) });
    return {
      album: { id: aid, name: page2.show.name, imageUrl: page2.show.imageUrl },
      tracks: page2.episodes
    };
  }
  const result = await web(
    `/api/v1/album/${id(aid)}`
  );
  if (!result.album) throw fail("unavailable", tr("Album not found"));
  return { album: toAlbum(result.album), tracks: await hydrate(result.songs || []) };
}
async function artistDetail(aid) {
  const generation = session.epoch;
  const result = await web(
    `/api/v1/artist/${aid}`
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  if (String(result.artist?.id) !== aid) throw fail("unavailable", tr("Artist not found"));
  return { ...result, artist: result.artist };
}
async function artistAlbums(aid, offset = 0, limit = PAGE) {
  const generation = session.epoch;
  const result = await web(
    `/api/artist/albums/${aid}`,
    { limit, offset }
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const albums = (result.hotAlbums || []).map(toAlbum);
  return { albums, more: !!result.more && albums.length > 0 };
}
async function artistLatest(aid, offset) {
  const generation = session.epoch;
  const result = await web(
    "/api/v1/artist/songs",
    { id: aid, order: "time", limit: ARTIST_PAGE, offset },
    "POST"
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const songs = result.songs || [];
  const tracks = await details(songs.map((t) => t.id));
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  return { tracks, more: !!result.more && songs.length > 0 };
}
function artistBrowseHeader(a) {
  const aliases = [...new Set([a.trans, ...a.alias || []].map((s) => s?.trim()).filter(Boolean))];
  const meta = [
    aliases.join(" / "),
    (a.musicSize ?? 0) > 0 ? tr("{count} songs", { count: a.musicSize }) : "",
    (a.albumSize ?? 0) > 0 ? tr("{count} albums", { count: a.albumSize }) : ""
  ].filter(Boolean).join(" \xB7 ");
  return {
    title: a.name,
    subtitle: tr("Artist"),
    imageUrl: toArtist(a).imageUrl,
    description: [meta, (a.briefDesc || "").trim().replace(/\r?\n/g, " ")].filter(Boolean).join("\n")
  };
}
async function artist({ id: value }) {
  const aid = id(value), generation = session.epoch;
  const [result, albums] = await Promise.all([
    artistDetail(aid),
    artistAlbums(aid, 0, 30).then((r) => r.albums).catch(() => [])
  ]);
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const songs = result.hotSongs || [];
  let tracks;
  try {
    tracks = await hydrate(songs);
  } catch {
    tracks = songs.map((song) => toTrack(song));
  }
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const a = toArtist(result.artist);
  save("lastArtists", [a, ...load("lastArtists", []).filter((x2) => x2.id !== a.id)].slice(0, 20));
  return { artist: a, tracks, albums };
}
async function followArtist({ id: aid, on }) {
  requireAccount();
  await web(
    `/api/artist/${on ? "sub" : "unsub"}`,
    { artistId: id(aid), artistIds: `[${id(aid)}]` },
    "POST"
  );
}
async function saveAlbum({ id: aid, on }) {
  requireAccount();
  await web(`/api/album/${on ? "sub" : "unsub"}`, { id: id(aid) }, "POST");
}
async function savedAlbums({ offset = 0 } = {}) {
  requireAccount();
  const albums = [];
  if (offsetOf(offset)) return { albums, more: false };
  for (let at = 0; ; at += 100) {
    const r = await web("/api/album/sublist", {
      limit: 100,
      offset: at,
      total: true
    });
    albums.push(...(r.data || []).map(toAlbum));
    if (!r.hasMore || !r.data?.length) return { albums, more: false };
  }
}
async function followedArtists(offset = 0) {
  requireAccount();
  const generation = session.epoch;
  const result = await web("/api/artist/sublist", {
    limit: PAGE,
    offset: offsetOf(offset),
    total: true
  });
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const artists = (result.data || []).map((artist2) => ({ ...toArtist(artist2), following: true }));
  return { artists, more: !!result.hasMore && artists.length > 0 };
}
async function allFollowedArtists() {
  const all = [];
  for (let offset = 0; ; offset += PAGE) {
    const result = await followedArtists(offset);
    all.push(...result.artists);
    if (!result.more) return all;
  }
}

// src/discovery.ts
async function daily() {
  const generation = session.epoch;
  const result = await web(
    "/api/v3/discovery/recommend/songs"
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const songs = result.data?.dailySongs || [];
  let tracks;
  try {
    tracks = await hydrate(songs);
  } catch {
    tracks = songs.map((song) => toTrack(song));
  }
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  return tracks;
}
function dailyBlurb() {
  return load("cookies", {}).MUSIC_U ? tr("Picked for your taste, updated daily at 06:00") : tr("Songs everyone is listening to. Sign in for your own recommendations");
}
async function pickedForYou() {
  const generation = session.epoch;
  const signedIn = !!load("cookies", {}).MUSIC_U;
  if (!signedIn && accountNow()) requireAccount();
  if (!signedIn) return [];
  const result = await web(
    "/api/v1/discovery/recommend/resource"
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  return result.recommend || [];
}
async function recommendedPlaylists() {
  const generation = session.epoch;
  const result = await web("/api/personalized/playlist", {
    limit: 30
  });
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  return result.result || [];
}
function toChart(playlist2) {
  return {
    ...toPlaylist(playlist2),
    description: [
      playlist2.updateFrequency,
      ...(playlist2.tracks || []).slice(0, 3).map((track, index) => `${index + 1}. ${track.first} \xB7 ${track.second}`)
    ].filter(Boolean).join("\n")
  };
}
async function charts() {
  return ((await web("/api/toplist/detail")).list || []).map(toChart);
}
async function home() {
  const generation = session.epoch;
  const [songs, picks, rankings, playlists2] = await Promise.allSettled([
    daily(),
    pickedForYou(),
    charts(),
    recommendedPlaylists()
  ]);
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const results = [songs, picks, rankings, playlists2];
  if (!results.some((result) => result.status === "fulfilled" && result.value.length)) {
    const failed = results.find((result) => result.status === "rejected");
    if (failed) throw failed.reason;
  }
  const sections = [];
  if (songs.status === "fulfilled" && songs.value.length) {
    sections.push({
      title: tr("Daily Recommendations"),
      pageTitle: tr("Daily Song Recommendations"),
      subtitle: dailyBlurb(),
      tracks: songs.value
    });
  } else if (songs.status === "rejected") {
    sections.push(retrySection(tr("Daily Recommendations"), "daily", songs.reason));
  }
  if (picks.status === "fulfilled" && picks.value.length) {
    sections.push({ title: tr("Picked for You Today"), playlists: picks.value.map(toPlaylist) });
  } else if (picks.status === "rejected") {
    sections.push(retrySection(tr("Picked for You Today"), "picked-for-you", picks.reason));
  }
  if (rankings.status === "fulfilled" && rankings.value.length) {
    sections.push({
      title: tr("Official Charts"),
      playlists: rankings.value.slice(0, 4),
      morePage: "charts"
    });
  } else if (rankings.status === "rejected") {
    sections.push(retrySection(tr("Official Charts"), "charts", rankings.reason));
  }
  if (playlists2.status === "fulfilled" && playlists2.value.length) {
    sections.push({
      title: tr("Recommended Playlists"),
      playlists: playlists2.value.map(toPlaylist)
    });
  } else if (playlists2.status === "rejected") {
    sections.push(retrySection(tr("Recommended Playlists"), "recommended", playlists2.reason));
  }
  return { title: tr("For You"), sections };
}

// src/playlists.ts
async function userPlaylists(uid) {
  const generation = session.epoch;
  const all = [];
  const seen = /* @__PURE__ */ new Set();
  for (let offset = 0; ; offset += 200) {
    const result = await web(
      "/api/user/playlist",
      { uid: id(uid), limit: 200, offset }
    ).catch((e) => {
      if (!offset) throw e;
      return { playlist: [], more: false };
    });
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const page2 = result.playlist || [];
    for (const p of page2)
      if (!seen.has(String(p.id))) {
        seen.add(String(p.id));
        all.push(p);
      }
    if (offset >= 4800 || !result.more || !page2.length) return all;
  }
}
async function playlists() {
  return (await userPlaylists(requireAccount().id)).sort((a, b) => Number(!!a.subscribed) - Number(!!b.subscribed)).map(toPlaylist);
}
async function playlistRaw(pid) {
  const generation = session.epoch, target = id(pid);
  const result = await web(
    "/api/v6/playlist/detail",
    {
      id: target,
      n: 1e4
    }
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  if (String(result.playlist?.id) !== target)
    throw fail("unavailable", tr("This playlist is missing or private"));
  const privileges = new Map(result.privileges?.map((p) => [String(p.id), p]));
  for (const t of result.playlist.tracks || [])
    t.privilege = privileges.get(String(t.id)) || t.privilege;
  return result.playlist;
}
async function editablePlaylist(pid) {
  requireAccount();
  const generation = session.epoch;
  const p = await playlistRaw(pid);
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  if (p.specialType === 5)
    throw fail("unsupported", tr("Use song hearts to change your liked songs"));
  return p;
}
async function playlist({ id: pid }) {
  const generation = session.epoch;
  const p = await playlistRaw(pid);
  const raw = p.tracks || [], ids = (p.trackIds?.length ? p.trackIds : raw).slice(0, 1e4).map((t) => String(t.id));
  const enriched = new Map((await details(ids, true).catch(() => [])).map((t) => [t.id, t]));
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const original = new Map(raw.map((t) => [String(t.id), t]));
  const tracks = ids.flatMap((key) => {
    const t = original.get(key), d = enriched.get(key);
    return t ? [toTrack(t, d?.extra?.privilege)] : d ? [d] : [];
  });
  return { ...toPlaylist(p), tracks };
}
async function likedIDs(refresh = false) {
  const me = requireAccount();
  if (!session.likedPending && !refresh && session.likedCache && Date.now() - session.likedCache.time < 6e4)
    return session.likedCache.ids;
  if (!session.likedPending) {
    const generation = session.epoch;
    const revision = session.likesRevision;
    const pending = eapi("/api/song/like/get", { uid: me.id }).then((result) => {
      if (generation !== session.epoch)
        throw new Error(tr("The account changed. Reload this page."));
      const ids = (result.ids || []).map(String);
      if (revision === session.likesRevision) session.likedCache = { time: Date.now(), ids };
      return ids;
    }).finally(() => {
      if (session.likedPending === pending) session.likedPending = null;
    });
    session.likedPending = pending;
  }
  return session.likedPending;
}
async function liked({ offset = 0 } = {}) {
  offsetOf(offset);
  const p = (await playlists()).find((p2) => p2.fixed && !p2.saved);
  if (!p) throw fail("unsupported", "not supported by this source");
  const full = await playlist(p);
  return {
    tracks: full.tracks.slice(offset),
    more: false,
    total: offset < full.tracks.length ? full.trackCount : 0
  };
}
async function isLiked({ ids }) {
  const result = Object.fromEntries(ids.map((n) => [n, false]));
  requireAccount();
  const songs = ids.filter((n) => !trackIdentity(n).program);
  if (songs.length) {
    const liked2 = new Set(await likedIDs(true));
    for (const n of songs) result[n] = liked2.has(n);
  }
  const episodes = ids.filter((n) => trackIdentity(n).program);
  for (let i2 = 0; i2 < episodes.length; i2 += 100) {
    const batch = episodes.slice(i2, i2 + 100);
    const response = await eapi(
      "/api/resource/commentInfo/list",
      {
        resourceType: "1",
        resourceIds: "[" + batch.map((n) => trackIdentity(n).program).join(",") + "]"
      }
    );
    const likes = new Map((response.data || []).map((p) => [String(p.resourceId), !!p.liked]));
    for (const n of batch) result[n] = likes.get(trackIdentity(n).program) || false;
  }
  return result;
}
var writes = Promise.resolve();
function playlistEdit(edit, signal) {
  const epoch = session.epoch;
  const result = writes.then(() => {
    if (epoch !== session.epoch) throw Error(tr("The account changed. Reload this page."));
    if (signal?.aborted) throw Error(tr("Cancelled"));
    return edit();
  });
  writes = result.then(
    () => void 0,
    () => void 0
  );
  return result;
}
function like(args) {
  return playlistEdit(() => likeSong(args), signalOf(args));
}
async function likeSong({ id: song, on }) {
  requireAccount();
  if (trackIdentity(song).program) return likeEpisode({ id: song, on });
  await weapi("/api/song/like", { trackId: id(song), like: String(on), time: "3" }).catch(
    (e) => refused(e)
  );
  session.likesRevision++;
  session.likedCache = null;
  session.likedPending = null;
}
async function likeEpisode({ id: episode, on }) {
  requireAccount();
  const identity = trackIdentity(episode);
  await eapi(`/api/resource/${on ? "like" : "unlike"}`, {
    threadId: identity.program ? identity.thread : "A_DJ_1_" + identity.audio
  });
}
async function createPlaylist({ name }) {
  requireAccount();
  if (!name.trim()) throw new Error(tr("Playlist name cannot be empty"));
  const result = await eapi("/api/playlist/create", {
    name: name.trim(),
    privacy: "0",
    type: "NORMAL"
  });
  const p = {
    ...result.playlist,
    id: result.playlist?.id && result.playlist.id !== "0" ? result.playlist.id : result.id,
    name: result.playlist?.name || name.trim()
  };
  return { ...toPlaylist(p), mine: true, tracks: [] };
}
async function renamePlaylist({ id: pid, name }) {
  requireAccount();
  if (!name.trim()) throw new Error(tr("Playlist name cannot be empty"));
  await editablePlaylist(pid);
  await eapi("/api/playlist/update/name", { id: id(pid), name: name.trim() });
}
async function deletePlaylist({ id: pid }) {
  await editablePlaylist(pid);
  await eapi("/api/playlist/remove", { ids: "[" + id(pid) + "]" });
}
async function manipulate(op, pid, trackIds) {
  requireAccount();
  const ids = trackIds.map((n) => id(n));
  if (!ids.length) return;
  await editablePlaylist(pid);
  return writeSongs(op, pid, ids);
}
async function writeSongs(op, pid, ids) {
  const epoch = session.epoch;
  ids = ids.map(id);
  const send2 = (items) => weapi(
    "/api/playlist/manipulate/tracks",
    { op, pid: id(pid), trackIds: "[" + items.join(",") + "]", imme: "true" },
    [200, 502, 512]
  );
  let result = await send2(ids);
  if (epoch !== session.epoch) throw Error(tr("The account changed. Reload this page."));
  if (result.code === 512) result = await send2([...ids, ...ids]);
  if (result.code === 502) throw new Error(tr("This song is already in the playlist"));
  check(result, "playlist/manipulate/tracks");
}
function addToPlaylist(args) {
  return playlistEdit(() => manipulate("add", args.id, args.trackIds), signalOf(args));
}
function removeFromPlaylist(args) {
  return playlistEdit(() => manipulate("del", args.id, args.trackIds), signalOf(args));
}
function movePlaylistTrack(args) {
  return playlistEdit(() => moveAt(args), signalOf(args));
}
async function moveAt({ id: pid, from, to }) {
  const p = await editablePlaylist(pid);
  const ids = (p.trackIds || []).map((t) => id(t.id));
  if (ids.length < (p.trackCount ?? 0))
    throw new Error(tr("The track list is incomplete. Reordering was cancelled."));
  if (![from, to].every((n) => Number.isSafeInteger(n) && n >= 0 && n < ids.length))
    throw new Error(tr("Invalid track position"));
  if (from === to) return;
  ids.splice(to, 0, ids.splice(from, 1)[0]);
  await eapi("/api/playlist/manipulate/tracks", {
    pid: id(pid),
    trackIds: "[" + ids.join(",") + "]",
    op: "update"
  });
}
async function savePlaylist({ id: pid, on }) {
  await editablePlaylist(pid);
  await weapi(`/api/playlist/${on ? "subscribe" : "unsubscribe"}`, { id: id(pid) }).catch(
    (e) => refused(e)
  );
}

// node_modules/.pnpm/@noble+ciphers@2.4.0/node_modules/@noble/ciphers/_arx.js
var encodeStr = (str) => Uint8Array.from(str.split(""), (c) => c.charCodeAt(0));
var sigma16_32 = /* @__PURE__ */ (() => swap32IfBE(u32(encodeStr("expand 16-byte k"))))();
var sigma32_32 = /* @__PURE__ */ (() => swap32IfBE(u32(encodeStr("expand 32-byte k"))))();
function rotl(a, b) {
  return a << b | a >>> 32 - b;
}
var BLOCK_LEN = 64;
var BLOCK_LEN32 = 16;
var MAX_COUNTER = /* @__PURE__ */ (() => 2 ** 32 - 1)();
var U32_EMPTY = /* @__PURE__ */ Uint32Array.of();
function runCipher(core, sigma, key, nonce, data2, output, counter, rounds) {
  const len = data2.length;
  const block = new Uint8Array(BLOCK_LEN);
  const b32 = u32(block);
  const isAligned = isLE && isAligned32(data2) && isAligned32(output);
  const d32 = isAligned ? u32(data2) : U32_EMPTY;
  const o32 = isAligned ? u32(output) : U32_EMPTY;
  if (!isLE) {
    for (let pos = 0; pos < len; counter++) {
      core(sigma, key, nonce, b32, counter, rounds);
      swap32IfBE(b32);
      if (counter >= MAX_COUNTER)
        throw new Error("arx: counter overflow");
      const take = Math.min(BLOCK_LEN, len - pos);
      for (let j = 0, posj; j < take; j++) {
        posj = pos + j;
        output[posj] = data2[posj] ^ block[j];
      }
      pos += take;
    }
    return;
  }
  for (let pos = 0; pos < len; counter++) {
    core(sigma, key, nonce, b32, counter, rounds);
    if (counter >= MAX_COUNTER)
      throw new Error("arx: counter overflow");
    const take = Math.min(BLOCK_LEN, len - pos);
    if (isAligned && take === BLOCK_LEN) {
      const pos32 = pos / 4;
      if (pos % 4 !== 0)
        throw new Error("arx: invalid block position");
      for (let j = 0, posj; j < BLOCK_LEN32; j++) {
        posj = pos32 + j;
        o32[posj] = d32[posj] ^ b32[j];
      }
      pos += BLOCK_LEN;
      continue;
    }
    for (let j = 0, posj; j < take; j++) {
      posj = pos + j;
      output[posj] = data2[posj] ^ block[j];
    }
    pos += take;
  }
}
function createCipher(core, opts) {
  const { allowShortKeys, extendNonceFn, counterLength, counterRight, rounds } = checkOpts({ allowShortKeys: false, counterLength: 8, counterRight: false, rounds: 20 }, opts);
  if (typeof core !== "function")
    throw new Error("core must be a function");
  anumber(counterLength);
  anumber(rounds);
  abool(counterRight);
  abool(allowShortKeys);
  return (key, nonce, data2, output, counter = 0) => {
    abytes(key, void 0, "key");
    abytes(nonce, void 0, "nonce");
    abytes(data2, void 0, "data");
    const len = data2.length;
    const hasOutput = output !== void 0;
    output = getOutput(len, output, false);
    if (hasOutput)
      complexOverlapBytes(data2, output);
    anumber(counter);
    if (counter < 0 || counter >= MAX_COUNTER)
      throw new Error("arx: counter overflow");
    const toClean = [];
    let l = key.length;
    let k;
    let sigma;
    if (l === 32) {
      toClean.push(k = copyBytes(key));
      sigma = sigma32_32;
    } else if (l === 16 && allowShortKeys) {
      k = new Uint8Array(32);
      k.set(key);
      k.set(key, 16);
      sigma = sigma16_32;
      toClean.push(k);
    } else {
      abytes(key, 32, "arx key");
      throw new Error("invalid key size");
    }
    if (!isLE || !isAligned32(nonce))
      toClean.push(nonce = copyBytes(nonce));
    let k32 = u32(k);
    if (extendNonceFn) {
      if (nonce.length !== 24)
        throw new Error("arx: extended nonce must be 24 bytes");
      const n16 = nonce.subarray(0, 16);
      if (isLE)
        extendNonceFn(sigma, k32, u32(n16), k32);
      else {
        const sigmaRaw = swap32IfBE(Uint32Array.from(sigma));
        extendNonceFn(sigmaRaw, k32, u32(n16), k32);
        clean(sigmaRaw);
        swap32IfBE(k32);
      }
      nonce = nonce.subarray(16);
    } else if (!isLE)
      swap32IfBE(k32);
    const nonceNcLen = 16 - counterLength;
    if (nonceNcLen !== nonce.length)
      throw new Error(`arx: nonce must be ${nonceNcLen} or 16 bytes`);
    if (nonceNcLen !== 12) {
      const nc = new Uint8Array(12);
      nc.set(nonce, counterRight ? 0 : 12 - nonce.length);
      nonce = nc;
      toClean.push(nonce);
    }
    const n32 = swap32IfBE(u32(nonce));
    try {
      runCipher(core, sigma, k32, n32, data2, output, counter, rounds);
      return output;
    } finally {
      clean(...toClean);
    }
  };
}

// node_modules/.pnpm/@noble+ciphers@2.4.0/node_modules/@noble/ciphers/chacha.js
function chachaCore(s, k, n, out, cnt, rounds = 20) {
  let y00 = s[0], y01 = s[1], y02 = s[2], y03 = s[3], y04 = k[0], y05 = k[1], y06 = k[2], y07 = k[3], y08 = k[4], y09 = k[5], y10 = k[6], y11 = k[7], y12 = cnt, y13 = n[0], y14 = n[1], y15 = n[2];
  let x00 = y00, x01 = y01, x02 = y02, x03 = y03, x04 = y04, x05 = y05, x06 = y06, x07 = y07, x08 = y08, x09 = y09, x10 = y10, x11 = y11, x12 = y12, x13 = y13, x14 = y14, x15 = y15;
  for (let r = 0; r < rounds; r += 2) {
    x00 = x00 + x04 | 0;
    x12 = rotl(x12 ^ x00, 16);
    x08 = x08 + x12 | 0;
    x04 = rotl(x04 ^ x08, 12);
    x00 = x00 + x04 | 0;
    x12 = rotl(x12 ^ x00, 8);
    x08 = x08 + x12 | 0;
    x04 = rotl(x04 ^ x08, 7);
    x01 = x01 + x05 | 0;
    x13 = rotl(x13 ^ x01, 16);
    x09 = x09 + x13 | 0;
    x05 = rotl(x05 ^ x09, 12);
    x01 = x01 + x05 | 0;
    x13 = rotl(x13 ^ x01, 8);
    x09 = x09 + x13 | 0;
    x05 = rotl(x05 ^ x09, 7);
    x02 = x02 + x06 | 0;
    x14 = rotl(x14 ^ x02, 16);
    x10 = x10 + x14 | 0;
    x06 = rotl(x06 ^ x10, 12);
    x02 = x02 + x06 | 0;
    x14 = rotl(x14 ^ x02, 8);
    x10 = x10 + x14 | 0;
    x06 = rotl(x06 ^ x10, 7);
    x03 = x03 + x07 | 0;
    x15 = rotl(x15 ^ x03, 16);
    x11 = x11 + x15 | 0;
    x07 = rotl(x07 ^ x11, 12);
    x03 = x03 + x07 | 0;
    x15 = rotl(x15 ^ x03, 8);
    x11 = x11 + x15 | 0;
    x07 = rotl(x07 ^ x11, 7);
    x00 = x00 + x05 | 0;
    x15 = rotl(x15 ^ x00, 16);
    x10 = x10 + x15 | 0;
    x05 = rotl(x05 ^ x10, 12);
    x00 = x00 + x05 | 0;
    x15 = rotl(x15 ^ x00, 8);
    x10 = x10 + x15 | 0;
    x05 = rotl(x05 ^ x10, 7);
    x01 = x01 + x06 | 0;
    x12 = rotl(x12 ^ x01, 16);
    x11 = x11 + x12 | 0;
    x06 = rotl(x06 ^ x11, 12);
    x01 = x01 + x06 | 0;
    x12 = rotl(x12 ^ x01, 8);
    x11 = x11 + x12 | 0;
    x06 = rotl(x06 ^ x11, 7);
    x02 = x02 + x07 | 0;
    x13 = rotl(x13 ^ x02, 16);
    x08 = x08 + x13 | 0;
    x07 = rotl(x07 ^ x08, 12);
    x02 = x02 + x07 | 0;
    x13 = rotl(x13 ^ x02, 8);
    x08 = x08 + x13 | 0;
    x07 = rotl(x07 ^ x08, 7);
    x03 = x03 + x04 | 0;
    x14 = rotl(x14 ^ x03, 16);
    x09 = x09 + x14 | 0;
    x04 = rotl(x04 ^ x09, 12);
    x03 = x03 + x04 | 0;
    x14 = rotl(x14 ^ x03, 8);
    x09 = x09 + x14 | 0;
    x04 = rotl(x04 ^ x09, 7);
  }
  let oi = 0;
  out[oi++] = y00 + x00 | 0;
  out[oi++] = y01 + x01 | 0;
  out[oi++] = y02 + x02 | 0;
  out[oi++] = y03 + x03 | 0;
  out[oi++] = y04 + x04 | 0;
  out[oi++] = y05 + x05 | 0;
  out[oi++] = y06 + x06 | 0;
  out[oi++] = y07 + x07 | 0;
  out[oi++] = y08 + x08 | 0;
  out[oi++] = y09 + x09 | 0;
  out[oi++] = y10 + x10 | 0;
  out[oi++] = y11 + x11 | 0;
  out[oi++] = y12 + x12 | 0;
  out[oi++] = y13 + x13 | 0;
  out[oi++] = y14 + x14 | 0;
  out[oi++] = y15 + x15 | 0;
}
var chacha20 = /* @__PURE__ */ createCipher(chachaCore, {
  counterRight: false,
  counterLength: 4,
  allowShortKeys: false
});

// src/ncbl.ts
var le = (n, size = 4) => Uint8Array.from({ length: size }, (_, i2) => n >>> 8 * i2);
var bytes2 = (s) => Uint8Array.from(
  encodeURIComponent(s).replace(
    /%([A-F0-9]{2})/g,
    (_, hex) => String.fromCharCode(parseInt(hex, 16))
  ),
  (c) => c.charCodeAt(0)
);
function encode(meta, body, key, uuid2, seq) {
  const n = body.length;
  if (n + 10 > 32768 || meta.length > 65461) throw Error("Record too large");
  const packed = concatBytes(
    hexToBytes("28b52ffd"),
    n < 256 ? le(32 + (n << 8), 2) : le(96 + (n - 256 << 8), 3),
    le(n << 3 | 1, 3),
    body
  );
  key = new Uint8Array(key);
  key[0] = Math.min(key[0], 162);
  const mod = 0xfd90bd466ff9bc8a3fec2fbcf263b90d5c564879fa5d7aab89b31c1d5cb4139dn;
  const k = BigInt("0x" + bytesToHex(key));
  let v = k;
  for (let i2 = 0; i2 < 16; i2++) v = v * v % mod;
  const wrapped = hexToBytes((v * k % mod).toString(16).padStart(64, "0"));
  const nonce = uuid2.slice(0, 12), counter = new DataView(uuid2.buffer, uuid2.byteOffset, 16).getUint32(12, true) >>> 2;
  return concatBytes(
    bytes2("NCBL"),
    le(3),
    le(74 + meta.length, 2),
    uuid2,
    wrapped,
    le(seq),
    le(seq),
    le(packed.length + 6),
    le(17219, 2),
    le(meta.length, 2),
    chacha20(wrapped, nonce, meta, void 0, counter),
    le(packed.length, 2),
    le(seq),
    chacha20(key, nonce, packed, void 0, counter)
  );
}
var random = (n) => globalThis.crypto.getRandomValues(new Uint8Array(n));
function data(p, ms, seconds, ended = false) {
  const level = p.quality || "exhigh", song = id(p.track.id), list2 = p.from && /^[1-9]\d*$/.test(p.from), source = list2 ? p.from : song;
  const start = seconds === void 0;
  const ref = "[F:63][" + ms + "#" + (start ? 933 : 616) + "#3.1.17#204416#c9156c3][e][2]";
  const refs = (start ? [18, 12, 0, 5, 0] : [87, 81, 75, 69, 63]).map(
    (i2) => "[F:26][s][" + i2 + "][_ai]"
  );
  if (start)
    refs[2] = ref + "[8][cell_pc_main_tab_entrance:6|page_pc_main_tab][\u6211\u559C\u6B22\u7684\u97F3\u4E50:spm::|:::]";
  return {
    mode: "circulation",
    download: 0,
    alg: "",
    status: "front",
    id: song,
    bitrate: level === "standard" ? 128 : level === "higher" ? 192 : level === "exhigh" ? 320 : 999,
    type: "song",
    is_listentogether: 0,
    source: "list",
    is_heart: 0,
    resource_ratio: "",
    resource_time: Math.trunc(p.duration / 1e3),
    musiceffect_id: start ? "" : "1001",
    app_mode: start ? 2 : 1,
    bitrate_level: level,
    _addrefer: ref + (start ? "[23][cell_pc_songlist_song:2|page_pc_songlist_songflow|page_mine_like_music][" : "[92][btn_pc_cover_play|cell_pc_songlist_song:6|page_pc_songlist_songflow|page_mine_like_music][:::|") + song + ":song:x:x|:::|" + source + ":list::]",
    _multirefers: refs,
    vipType: "",
    fee: p.track.extra?.fee || 0,
    file: 4,
    rightSource: 0,
    sourceId: source,
    sourcetype: list2 ? "list" : "track",
    libra_abt: "",
    channel: "netease",
    curStartChannel: "",
    ...start ? {} : {
      time: seconds,
      realtime: seconds,
      end: ended ? "playend" : "ui",
      lyriceffect: "default",
      displayMode: "classic"
    }
  };
}
async function send(play, seconds, ended) {
  if (play.track.source !== "netease") throw Error("Wrong source");
  const c = load("cookies", {}), ms = Date.now();
  if (!c.MUSIC_U) throw Error("sign in first");
  if (!globalThis.crypto?.getRandomValues) throw Error("Secure randomness required for NCBL");
  const meta = {
    "JSESSIONID-WYYY": c["JSESSIONID-WYYY"] || "",
    MUSIC_U: c.MUSIC_U,
    NMTID: c.NMTID || "",
    WEVNSM: "1.0.0",
    WNMCID: c.WNMCID || bytesToHex(random(3)) + "." + ms + ".01.0",
    __csrf: c.__csrf || "",
    _iuqxldmzr_: "33",
    _ntes_nnid: c._ntes_nnid || ",",
    _ntes_nuid: c._ntes_nuid || "",
    appver: "3.1.17.204416",
    channel: "netease",
    clientSign: "",
    deviceId: deviceID(),
    mode: "",
    ntes_kaola_ad: "1",
    os: "pc",
    osver: "Microsoft-Windows-10-Professional-build-19045-64bit"
  };
  const Cookie = Object.entries(meta).map(([k, v]) => k + "=" + v + (k === "__csrf" ? "; __remember_me=true" : "")).join("; ");
  const uuid2 = random(16);
  uuid2[6] = uuid2[6] & 15 | 64;
  uuid2[8] = uuid2[8] & 63 | 128;
  const record2 = data(play, ms, seconds, ended);
  const file = encode(
    bytes2(JSON.stringify(meta)),
    bytes2(
      Math.floor(ms / 1e3) + "" + (seconds === void 0 ? "_plv" : "_pld") + "" + JSON.stringify(record2, Object.keys(record2).sort()) + "\n"
    ),
    random(32),
    uuid2,
    new DataView(random(2).buffer).getUint16(0, true)
  );
  const b = bytesToHex(random(16)), name = "op_" + (1e4 + Math.floor(Math.random() * 9e4)) + "_0_" + (1 + new DataView(random(4).buffer).getUint32(0, true));
  const body = concatBytes(
    bytes2(
      "--" + b + '\r\nContent-Disposition: form-data; name="file"; filename="' + name + '"\r\nContent-Type: multipart/form-data\r\n\r\n'
    ),
    file,
    bytes2("\r\n--" + b + "--\r\n")
  );
  for (const origin of ["https://clientlog3.music.163.com", SITE]) {
    const controller = new AbortController(), timer = setTimeout(() => controller.abort(), 15e3);
    try {
      const res = await fetch(origin + "/api/clientlog/encrypt/upload?multiupload=true", {
        method: "POST",
        signal: controller.signal,
        redirect: "error",
        headers: {
          Cookie,
          "Content-Type": "multipart/form-data; boundary=" + b,
          Referer: SITE + "/di",
          "User-Agent": EAPI_UA,
          "Accept-Language": "zh-CN,zh;q=0.8"
        },
        body: body.slice().buffer
      }).catch((e) => {
        if (origin === SITE || controller.signal.aborted) throw e;
        return null;
      });
      if (!res) continue;
      const r = await res.json();
      if (!res.ok || r.code !== 200 || !r.data?.successfiles?.includes(name))
        throw Error("Playback log refused");
      return;
    } finally {
      clearTimeout(timer);
    }
  }
}
var scrobble = {
  start: ({ play }) => send(play),
  end: ({ play, seconds, ended }) => send(play, Math.max(0, seconds), ended)
};

// src/activity.ts
function decode(s) {
  try {
    return parseResponse(s) || {};
  } catch {
    return {};
  }
}
function event(e) {
  const c = decode(e.json), name = c.event?.user?.nickname, msg = c.event && decode(c.event.json).msg;
  return {
    id: e.id,
    time: e.eventTime,
    user: userInfo(e.user),
    pictures: e.pics?.map((p) => p.squareUrl),
    likes: e.info?.likedCount,
    comments: e.info?.commentCount,
    shares: e.info?.shareCount,
    text: c.msg,
    video: c.video != null || c.mv != null,
    forwarded: msg && name ? name + "\uFF1A" + msg : msg,
    track: c.song?.id && c.song.id !== "0" ? toTrack({
      id: c.song.id,
      name: c.song.name,
      artists: c.song.artists,
      album: c.song.album,
      duration: c.song.duration
    }) : void 0,
    album: c.album ? toAlbum(c.album) : void 0,
    artist: c.artist ? toArtist(c.artist) : void 0,
    playlist: c.playlist ? toPlaylist(c.playlist) : void 0
  };
}
var social = {
  async user({ id: key }) {
    return userInfo(
      (await web("/api/v1/user/detail/" + id(key))).profile
    );
  },
  async events({ user, limit, before }) {
    const r = await web(
      "/api/event/get/" + id(user),
      { time: before, limit, getcounts: true, total: false }
    );
    return { events: r.events?.map(event), last: r.lasttime, more: r.more };
  },
  async ranking({ user }) {
    const rows = (await web(
      "/api/v1/play/record",
      { uid: user, type: 0 },
      "POST"
    )).allData || [];
    const tracks = await hydrate(rows.map((r) => r.song));
    return rows.map((r, i2) => ({ track: tracks[i2], plays: r.playCount, score: r.score }));
  },
  async listenTotal({ user }) {
    const r = await web(
      "/api/v1/user/detail/" + id(user)
    );
    return { songs: r.listenSongs || 0, days: r.createDays || 0 };
  },
  async plays({ limit }) {
    const rows = (await eapi("/api/play-record/song/list", { limit })).data?.list || [];
    const tracks = await hydrate(rows.map((r) => r.data));
    return rows.map((r, i2) => ({
      track: tracks[i2],
      at: r.playTime,
      device: r.multiTerminalInfo?.os
    }));
  }
};
var listening = {
  async listens({ cursor, size }) {
    const { data: d } = await eapi("/api/realtime/song/play/record/history/list", {
      page: JSON.stringify({ cursor, size }),
      songId: 0,
      artistId: 0,
      filterStartTime: ""
    });
    return {
      listens: (d.records || []).map((r) => ({
        track: toTrack({
          ...r.songData,
          id: r.songData?.id && r.songData.id !== "0" ? r.songData.id : r.songId
        }),
        at: r.playTime * 1e3,
        device: r.deviceName,
        deviceId: r.deviceId,
        kind: r.osIcon?.includes("dba964f324f933a592d1d98f1cf6fb13") ? "phone" : r.osIcon?.includes("30d995cdaf79a559770434df5d8b56aa") ? "pc" : "",
        effective: r.effective
      })),
      next: d.page?.more && /^-?\d+$/.test(d.page.cursor) ? String(d.page.cursor) : ""
    };
  },
  async weekMinutes({ start, current }) {
    const day = 864e5;
    const { data: d } = await eapi(
      "/api/content/activity/listen/data/" + (current ? "realtime/" : "") + "report",
      current ? { type: "week" } : { type: "week", endTime: start + 6 * day }
    );
    const block = d?.listenTimeDistributionBlock, ok = !!block && d.startTime === start;
    return {
      days: Array.from(
        { length: 7 },
        (_, i2) => ok ? block.durationDetails?.find((x2) => x2.period === date(start + i2 * day))?.duration || 0 : 0
      ),
      ok
    };
  }
};
function uploaded(f) {
  const t = f.simpleSong, key = t?.id && t.id !== "0" ? t.id : f.songId;
  return toTrack(
    {
      ...t,
      id: key,
      name: t?.name || f.songName || f.fileName,
      ar: t?.ar?.[0]?.name ? t.ar : f.artist ? [{ name: f.artist }] : [],
      al: { ...t?.al, name: t?.al?.name || f.album }
    },
    { id: key, pl: Math.max(32e4, t?.privilege?.pl || 0), cs: true, st: 0 }
  );
}
var drive = {
  async list() {
    const tracks = [], epoch = session.epoch;
    for (let offset = 0; ; offset += 200) {
      const r = await web(
        "/api/v1/cloud/get",
        { limit: 200, offset }
      );
      if (epoch !== session.epoch) throw Error("Account changed");
      tracks.push(...(r.data || []).map(uploaded));
      if (!r.hasMore || !r.data?.length)
        return { tracks, used: Number(r.size) || 0, max: Number(r.maxSize) || 0 };
    }
  },
  async delete({ ids }) {
    if (!ids.length) return [];
    const r = await eapi("/api/cloud/del", {
      songIds: "[" + ids.map(id).join() + "]"
    });
    return r.succIds ?? (r.failIds?.length ? [] : ids);
  }
};

// src/recent.ts
async function recent() {
  return (await social.plays({ limit: 100 })).map((p) => p.track);
}
async function played(_args) {
}

// src/browse.ts
async function browse({ page: page2 }) {
  const url = new URL(page2, "https://plugin.invalid/");
  const name = url.pathname.slice(1);
  const q = url.searchParams;
  const offset = offsetOf(Number(q.get("offset") || 0));
  if (name === "daily") {
    const tracks = await daily();
    return {
      title: tr("Daily Song Recommendations"),
      subtitle: tr("Daily Recommendations"),
      description: tr("{count} songs \xB7 {description}", {
        count: tracks.length,
        description: dailyBlurb()
      }),
      sections: [{ tracks }]
    };
  }
  if (name === "recommended")
    return {
      title: tr("Recommended Playlists"),
      sections: [{ playlists: (await recommendedPlaylists()).map(toPlaylist) }]
    };
  if (name === "picked-for-you") {
    requireAccount();
    return {
      title: tr("Picked for You Today"),
      sections: [{ playlists: (await pickedForYou()).map(toPlaylist) }]
    };
  }
  if (name === "charts") {
    const lists = await charts();
    return {
      title: tr("Charts"),
      subtitle: tr("Updated Daily"),
      sections: [
        { title: tr("Official Charts"), playlists: lists.slice(0, 4) },
        ...lists.length > 4 ? [{ title: tr("All Charts"), playlists: lists.slice(4) }] : []
      ]
    };
  }
  if (name === "recent")
    return { title: tr("Recently Played"), sections: [{ tracks: await recent() }] };
  if (name === "saved-albums") {
    const result = await savedAlbums({ offset });
    return {
      title: tr("Saved Albums"),
      sections: [
        { albums: result.albums },
        ...nextSection(name, { offset: offset + PAGE }, result.more && result.albums.length)
      ]
    };
  }
  if (name === "following") {
    const result = await followedArtists(offset);
    return {
      title: tr("Followed Artists"),
      sections: [
        { artists: result.artists, empty: tr("No followed artists yet") },
        { title: tr("New Releases"), links: result.artists.map(artistLink) },
        ...nextSection(name, { offset: offset + PAGE }, result.more)
      ]
    };
  }
  if (name === "subscriptions")
    return {
      title: tr("Subscribed Podcasts"),
      sections: [{ shows: await shows(), empty: tr("No subscribed podcasts yet") }]
    };
  if (name === "podcasts") {
    const generation = session.epoch;
    const [subscriptions, picks, hot] = await Promise.allSettled([
      !offset && accountNow() ? shows() : Promise.resolve([]),
      !offset ? web("/api/djradio/recommend/v1") : Promise.resolve({}),
      web("/api/djradio/hot/v1", {
        limit: PAGE,
        offset
      })
    ]);
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const sections = [];
    if (subscriptions.status === "fulfilled" && subscriptions.value.length) {
      sections.push({ title: tr("My Subscriptions"), shows: subscriptions.value });
    } else if (subscriptions.status === "rejected") {
      sections.push(retrySection(tr("My Subscriptions"), "subscriptions", subscriptions.reason));
    }
    if (picks.status === "fulfilled" && picks.value.djRadios?.length) {
      sections.push({ title: tr("Recommended Podcasts"), shows: picks.value.djRadios.map(toShow) });
    } else if (picks.status === "rejected") {
      sections.push(retrySection(tr("Recommended Podcasts"), "podcasts", picks.reason));
    }
    if (hot.status === "fulfilled") {
      if (hot.value.djRadios?.length)
        sections.push({ title: tr("Popular Podcasts"), shows: hot.value.djRadios.map(toShow) });
    } else
      sections.push(
        retrySection(tr("Popular Podcasts"), route("podcasts", { offset }), hot.reason)
      );
    return { title: tr("Podcasts"), sections };
  }
  if (name === "explore") {
    return {
      title: tr("Explore"),
      subtitle: tr("More from NetEase Cloud Music"),
      sections: [
        {
          title: tr("Recently Viewed or Searched Artists"),
          links: load("lastArtists", []).map(artistLink)
        },
        {
          title: tr("Top Comments"),
          links: load("recent", []).slice(0, 20).map((t) => ({
            title: t.name,
            subtitle: tr("Read Top Comments"),
            imageUrl: t.album?.imageUrl,
            page: route("hot-comments", { id: t.id })
          }))
        }
      ]
    };
  }
  if (name === "profile") return profilePage(requireAccount().id);
  if (name === "profile-playlists") {
    return profilePlaylistsPage(
      q.has("id") ? id(q.get("id")) : requireAccount().id,
      q.get("kind"),
      offset
    );
  }
  if (name === "user") return profilePage(id(q.get("id")));
  if (name === "artist-extra") {
    const aid = id(q.get("id")), generation = session.epoch;
    const [person2, latest, records] = await Promise.allSettled([
      artistDetail(aid),
      artistLatest(aid, offset),
      artistAlbums(aid)
    ]);
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    if (person2.status === "rejected") throw person2.reason;
    return {
      ...artistBrowseHeader(person2.value.artist),
      sections: [
        latest.status === "fulfilled" ? {
          title: tr("Latest Songs"),
          tracks: latest.value.tracks,
          empty: tr("No songs"),
          morePage: latest.value.more ? route("artist-latest", { id: aid, offset: offset + ARTIST_PAGE }) : ""
        } : retrySection(
          tr("Latest Songs"),
          route("artist-latest", { id: aid, offset }),
          latest.reason
        ),
        records.status === "fulfilled" ? {
          title: tr("Albums"),
          albums: records.value.albums,
          empty: tr("No albums"),
          morePage: records.value.more ? route("artist-albums", { id: aid, offset: PAGE }) : ""
        } : retrySection(tr("Albums"), route("artist-albums", { id: aid }), records.reason)
      ]
    };
  }
  if (name === "artist-latest" || name === "artist-albums") {
    const aid = id(q.get("id")), generation = session.epoch;
    const latest = name === "artist-latest";
    const [person2, result] = await Promise.all([
      artistDetail(aid),
      latest ? artistLatest(aid, offset) : artistAlbums(aid, offset)
    ]);
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    return {
      ...artistBrowseHeader(person2.artist),
      sections: [
        "tracks" in result ? { title: tr("Latest Songs"), tracks: result.tracks, empty: tr("No songs") } : { title: tr("Albums"), albums: result.albums, empty: tr("No albums") },
        ...nextSection(
          name,
          { id: aid, offset: offset + (latest ? ARTIST_PAGE : PAGE) },
          result.more
        )
      ]
    };
  }
  if (name === "hot-comments") {
    const result = await web(`/api/v1/resource/comments/${trackIdentity(q.get("id")).thread}`, { limit: 1, offset: 0 });
    return {
      title: tr("Top Comments"),
      subtitle: tr("Like and post comments from the Now Playing comments panel"),
      sections: (result.hotComments || []).map((c) => ({
        title: tr("{name} \xB7 {likes} likes", {
          name: c.user?.nickname || tr("Listener"),
          likes: c.likedCount || 0
        }),
        links: [
          {
            title: c.content,
            subtitle: date(c.time),
            imageUrl: picture(c.user?.avatarUrl),
            page: route("user", { id: c.user.userId })
          }
        ]
      }))
    };
  }
  throw fail("unavailable", tr("Page not found"));
}
function profileCount(value = 0) {
  if (host.language() !== "zh-CN") return String(value);
  if (value >= 1e8) return `${(value / 1e8).toFixed(1)}\u4EBF`;
  if (value >= 1e4) return `${(value / 1e4).toFixed(value < 1e6 ? 1 : 0)}\u4E07`;
  return String(value);
}
function profilePlaylistGroups(lists, uid) {
  const own = accountNow()?.id === uid;
  const visible = own ? lists : lists.filter((playlist2) => playlist2.privacy !== 10);
  return {
    created: visible.filter((playlist2) => String(playlist2.creator?.userId) === uid && playlist2.privacy !== 10).map(toPlaylist),
    saved: visible.filter((playlist2) => String(playlist2.creator?.userId) !== uid).map(toPlaylist)
  };
}
async function profilePlaylistsPage(uid, kind, offset) {
  if (kind !== "created" && kind !== "saved") throw fail("unavailable", tr("Page not found"));
  const generation = session.epoch;
  const groups = profilePlaylistGroups(await userPlaylists(uid), uid);
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const playlists2 = groups[kind];
  const own = accountNow()?.id === uid;
  return {
    title: tr(kind === "created" ? "Created Playlists" : "Saved Playlists"),
    subtitle: playlists2.length ? tr("{count} playlists", { count: playlists2.length }) : tr(kind === "created" ? "No public playlists" : "No saved playlists yet"),
    sections: [
      {
        playlists: playlists2.slice(offset, offset + PAGE),
        empty: tr(kind === "created" ? "No public playlists" : "No saved playlists yet")
      },
      ...nextSection(
        "profile-playlists",
        { ...own ? {} : { id: uid }, kind, offset: offset + PAGE },
        offset + PAGE < playlists2.length
      )
    ]
  };
}
async function profilePage(uid) {
  const generation = session.epoch;
  const own = accountNow()?.id === uid;
  const [person2, lists, subscriptions, artists] = await Promise.allSettled([
    web(`/api/v1/user/detail/${uid}`),
    userPlaylists(uid),
    own ? shows() : Promise.resolve([]),
    own ? allFollowedArtists() : Promise.resolve([])
  ]);
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  if (person2.status === "rejected") throw person2.reason;
  const p = person2.value.profile;
  if (!p) throw fail("unavailable", tr("User not found"));
  const sections = [];
  const retryPage = own ? "profile" : route("user", { id: uid });
  if (lists.status === "fulfilled") {
    const groups = profilePlaylistGroups(lists.value, uid);
    sections.push({
      title: tr("Created Playlists"),
      playlists: groups.created,
      empty: tr("No public playlists")
    });
  } else {
    sections.push(retrySection(tr("Created Playlists"), retryPage, lists.reason));
  }
  if (own) {
    sections.push(
      subscriptions.status === "fulfilled" ? {
        title: tr("Subscribed Podcasts"),
        shows: subscriptions.value,
        empty: tr("No subscribed podcasts yet")
      } : retrySection(tr("Subscribed Podcasts"), retryPage, subscriptions.reason)
    );
    sections.push(
      artists.status === "fulfilled" ? {
        title: tr("Followed Artists"),
        artists: artists.value,
        empty: tr("No followed artists yet")
      } : retrySection(tr("Followed Artists"), retryPage, artists.reason)
    );
  }
  const stats = tr("Following {following} \xB7 Followers {followers}", {
    following: profileCount(p.follows || 0),
    followers: profileCount(p.followeds || 0)
  });
  return {
    title: p.nickname,
    imageUrl: picture(p.avatarUrl),
    subtitle: tr("User"),
    description: [stats, p.signature].filter(Boolean).join("\n"),
    sections
  };
}
function artistLink(a) {
  return {
    title: a.name,
    subtitle: tr("Latest Songs / All Albums"),
    imageUrl: a.imageUrl,
    page: route("artist-extra", { id: a.id })
  };
}

// src/comments.ts
async function comments({ trackId, offset = 0 }) {
  const result = await web(`/api/v1/resource/comments/${trackIdentity(trackId).thread}`, {
    limit: 20,
    offset: offsetOf(offset)
  });
  return {
    hot: offset ? void 0 : result.hotComments?.map(toComment),
    comments: (result.comments || []).map(toComment),
    total: result.total || 0,
    more: !!result.more
  };
}
async function likeComment({
  trackId,
  commentId,
  on
}) {
  requireAccount();
  await eapi(`/api/v1/comment/${on ? "like" : "unlike"}`, {
    threadId: trackIdentity(trackId).thread,
    commentId: id(commentId)
  });
}
async function postComment({ trackId, text }) {
  requireAccount();
  if (!text.trim()) throw new Error(tr("Comment cannot be empty"));
  const result = await eapi("/api/resource/comments/add", {
    threadId: trackIdentity(trackId).thread,
    content: text.trim()
  });
  if (!result.comment)
    throw new Error(
      tr("NetEase did not return the posted comment. Refresh to check before posting again.")
    );
  return toComment(result.comment);
}

// node_modules/.pnpm/fflate@0.8.3/node_modules/fflate/esm/browser.js
var u82 = Uint8Array;
var u16 = Uint16Array;
var i32 = Int32Array;
var fleb = new u82([
  0,
  0,
  0,
  0,
  0,
  0,
  0,
  0,
  1,
  1,
  1,
  1,
  2,
  2,
  2,
  2,
  3,
  3,
  3,
  3,
  4,
  4,
  4,
  4,
  5,
  5,
  5,
  5,
  0,
  /* unused */
  0,
  0,
  /* impossible */
  0
]);
var fdeb = new u82([
  0,
  0,
  0,
  0,
  1,
  1,
  2,
  2,
  3,
  3,
  4,
  4,
  5,
  5,
  6,
  6,
  7,
  7,
  8,
  8,
  9,
  9,
  10,
  10,
  11,
  11,
  12,
  12,
  13,
  13,
  /* unused */
  0,
  0
]);
var clim = new u82([16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15]);
var freb = function(eb, start) {
  var b = new u16(31);
  for (var i2 = 0; i2 < 31; ++i2) {
    b[i2] = start += 1 << eb[i2 - 1];
  }
  var r = new i32(b[30]);
  for (var i2 = 1; i2 < 30; ++i2) {
    for (var j = b[i2]; j < b[i2 + 1]; ++j) {
      r[j] = j - b[i2] << 5 | i2;
    }
  }
  return { b, r };
};
var _a = freb(fleb, 2);
var fl = _a.b;
var revfl = _a.r;
fl[28] = 258, revfl[258] = 28;
var _b = freb(fdeb, 0);
var fd = _b.b;
var revfd = _b.r;
var rev = new u16(32768);
for (i = 0; i < 32768; ++i) {
  x = (i & 43690) >> 1 | (i & 21845) << 1;
  x = (x & 52428) >> 2 | (x & 13107) << 2;
  x = (x & 61680) >> 4 | (x & 3855) << 4;
  rev[i] = ((x & 65280) >> 8 | (x & 255) << 8) >> 1;
}
var x;
var i;
var hMap = (function(cd, mb, r) {
  var s = cd.length;
  var i2 = 0;
  var l = new u16(mb);
  for (; i2 < s; ++i2) {
    if (cd[i2])
      ++l[cd[i2] - 1];
  }
  var le2 = new u16(mb);
  for (i2 = 1; i2 < mb; ++i2) {
    le2[i2] = le2[i2 - 1] + l[i2 - 1] << 1;
  }
  var co;
  if (r) {
    co = new u16(1 << mb);
    var rvb = 15 - mb;
    for (i2 = 0; i2 < s; ++i2) {
      if (cd[i2]) {
        var sv = i2 << 4 | cd[i2];
        var r_1 = mb - cd[i2];
        var v = le2[cd[i2] - 1]++ << r_1;
        for (var m = v | (1 << r_1) - 1; v <= m; ++v) {
          co[rev[v] >> rvb] = sv;
        }
      }
    }
  } else {
    co = new u16(s);
    for (i2 = 0; i2 < s; ++i2) {
      if (cd[i2]) {
        co[i2] = rev[le2[cd[i2] - 1]++] >> 15 - cd[i2];
      }
    }
  }
  return co;
});
var flt = new u82(288);
for (i = 0; i < 144; ++i)
  flt[i] = 8;
var i;
for (i = 144; i < 256; ++i)
  flt[i] = 9;
var i;
for (i = 256; i < 280; ++i)
  flt[i] = 7;
var i;
for (i = 280; i < 288; ++i)
  flt[i] = 8;
var i;
var fdt = new u82(32);
for (i = 0; i < 32; ++i)
  fdt[i] = 5;
var i;
var flrm = /* @__PURE__ */ hMap(flt, 9, 1);
var fdrm = /* @__PURE__ */ hMap(fdt, 5, 1);
var max = function(a) {
  var m = a[0];
  for (var i2 = 1; i2 < a.length; ++i2) {
    if (a[i2] > m)
      m = a[i2];
  }
  return m;
};
var bits = function(d, p, m) {
  var o = p / 8 | 0;
  return (d[o] | d[o + 1] << 8) >> (p & 7) & m;
};
var bits16 = function(d, p) {
  var o = p / 8 | 0;
  return (d[o] | d[o + 1] << 8 | d[o + 2] << 16) >> (p & 7);
};
var shft = function(p) {
  return (p + 7) / 8 | 0;
};
var slc = function(v, s, e) {
  if (s == null || s < 0)
    s = 0;
  if (e == null || e > v.length)
    e = v.length;
  return new u82(v.subarray(s, e));
};
var ec = [
  "unexpected EOF",
  "invalid block type",
  "invalid length/literal",
  "invalid distance",
  "stream finished",
  "no stream handler",
  ,
  // determined by compression function
  "no callback",
  "invalid UTF-8 data",
  "extra field too long",
  "date not in range 1980-2099",
  "filename too long",
  "stream finishing",
  "invalid zip data"
  // determined by unknown compression method
];
var err = function(ind, msg, nt) {
  var e = new Error(msg || ec[ind]);
  e.code = ind;
  if (Error.captureStackTrace)
    Error.captureStackTrace(e, err);
  if (!nt)
    throw e;
  return e;
};
var inflt = function(dat, st, buf, dict) {
  var sl = dat.length, dl = dict ? dict.length : 0;
  if (!sl || st.f && !st.l)
    return buf || new u82(0);
  var noBuf = !buf;
  var resize = noBuf || st.i != 2;
  var noSt = st.i;
  if (noBuf)
    buf = new u82(sl * 3);
  var cbuf = function(l2) {
    var bl = buf.length;
    if (l2 > bl) {
      var nbuf = new u82(Math.max(bl * 2, l2));
      nbuf.set(buf);
      buf = nbuf;
    }
  };
  var final = st.f || 0, pos = st.p || 0, bt = st.b || 0, lm = st.l, dm = st.d, lbt = st.m, dbt = st.n;
  var tbts = sl * 8;
  do {
    if (!lm) {
      final = bits(dat, pos, 1);
      var type = bits(dat, pos + 1, 3);
      pos += 3;
      if (!type) {
        var s = shft(pos) + 4, l = dat[s - 4] | dat[s - 3] << 8, t = s + l;
        if (t > sl) {
          if (noSt)
            err(0);
          break;
        }
        if (resize)
          cbuf(bt + l);
        buf.set(dat.subarray(s, t), bt);
        st.b = bt += l, st.p = pos = t * 8, st.f = final;
        continue;
      } else if (type == 1)
        lm = flrm, dm = fdrm, lbt = 9, dbt = 5;
      else if (type == 2) {
        var hLit = bits(dat, pos, 31) + 257, hcLen = bits(dat, pos + 10, 15) + 4;
        var tl = hLit + bits(dat, pos + 5, 31) + 1;
        pos += 14;
        var ldt = new u82(tl);
        var clt = new u82(19);
        for (var i2 = 0; i2 < hcLen; ++i2) {
          clt[clim[i2]] = bits(dat, pos + i2 * 3, 7);
        }
        pos += hcLen * 3;
        var clb = max(clt), clbmsk = (1 << clb) - 1;
        var clm = hMap(clt, clb, 1);
        for (var i2 = 0; i2 < tl; ) {
          var r = clm[bits(dat, pos, clbmsk)];
          pos += r & 15;
          var s = r >> 4;
          if (s < 16) {
            ldt[i2++] = s;
          } else {
            var c = 0, n = 0;
            if (s == 16)
              n = 3 + bits(dat, pos, 3), pos += 2, c = ldt[i2 - 1];
            else if (s == 17)
              n = 3 + bits(dat, pos, 7), pos += 3;
            else if (s == 18)
              n = 11 + bits(dat, pos, 127), pos += 7;
            while (n--)
              ldt[i2++] = c;
          }
        }
        var lt = ldt.subarray(0, hLit), dt = ldt.subarray(hLit);
        lbt = max(lt);
        dbt = max(dt);
        lm = hMap(lt, lbt, 1);
        dm = hMap(dt, dbt, 1);
      } else
        err(1);
      if (pos > tbts) {
        if (noSt)
          err(0);
        break;
      }
    }
    if (resize)
      cbuf(bt + 131072);
    var lms = (1 << lbt) - 1, dms = (1 << dbt) - 1;
    var lpos = pos;
    for (; ; lpos = pos) {
      var c = lm[bits16(dat, pos) & lms], sym = c >> 4;
      pos += c & 15;
      if (pos > tbts) {
        if (noSt)
          err(0);
        break;
      }
      if (!c)
        err(2);
      if (sym < 256)
        buf[bt++] = sym;
      else if (sym == 256) {
        lpos = pos, lm = null;
        break;
      } else {
        var add = sym - 254;
        if (sym > 264) {
          var i2 = sym - 257, b = fleb[i2];
          add = bits(dat, pos, (1 << b) - 1) + fl[i2];
          pos += b;
        }
        var d = dm[bits16(dat, pos) & dms], dsym = d >> 4;
        if (!d)
          err(3);
        pos += d & 15;
        var dt = fd[dsym];
        if (dsym > 3) {
          var b = fdeb[dsym];
          dt += bits16(dat, pos) & (1 << b) - 1, pos += b;
        }
        if (pos > tbts) {
          if (noSt)
            err(0);
          break;
        }
        if (resize)
          cbuf(bt + 131072);
        var end = bt + add;
        if (bt < dt) {
          var shift = dl - dt, dend = Math.min(dt, end);
          if (shift + bt < 0)
            err(3);
          for (; bt < dend; ++bt)
            buf[bt] = dict[shift + bt];
        }
        for (; bt < end; ++bt)
          buf[bt] = buf[bt - dt];
      }
    }
    st.l = lm, st.p = lpos, st.b = bt, st.f = final;
    if (lm)
      final = 1, st.m = lbt, st.d = dm, st.n = dbt;
  } while (!final);
  return bt != buf.length && noBuf ? slc(buf, 0, bt) : buf.subarray(0, bt);
};
var et = /* @__PURE__ */ new u82(0);
var zls = function(d, dict) {
  if ((d[0] & 15) != 8 || d[0] >> 4 > 7 || (d[0] << 8 | d[1]) % 31)
    err(6, "invalid zlib data");
  if ((d[1] >> 5 & 1) == +!dict)
    err(6, "invalid zlib data: " + (d[1] & 32 ? "need" : "unexpected") + " dictionary");
  return (d[1] >> 3 & 4) + 2;
};
function unzlibSync(data2, opts) {
  return inflt(data2.subarray(zls(data2, opts && opts.dictionary), -4), { i: 2 }, opts && opts.out, opts && opts.dictionary);
}
var td = typeof TextDecoder != "undefined" && /* @__PURE__ */ new TextDecoder();
var tds = 0;
try {
  td.decode(et, { stream: true });
  tds = 1;
} catch (e) {
}
var dutf8 = function(d) {
  for (var r = "", i2 = 0; ; ) {
    var c = d[i2++];
    var eb = (c > 127) + (c > 223) + (c > 239);
    if (i2 + eb > d.length)
      return { s: r, r: slc(d, i2 - 1) };
    if (!eb)
      r += String.fromCharCode(c);
    else if (eb == 3) {
      c = ((c & 15) << 18 | (d[i2++] & 63) << 12 | (d[i2++] & 63) << 6 | d[i2++] & 63) - 65536, r += String.fromCharCode(55296 | c >> 10, 56320 | c & 1023);
    } else if (eb & 1)
      r += String.fromCharCode((c & 31) << 6 | d[i2++] & 63);
    else
      r += String.fromCharCode((c & 15) << 12 | (d[i2++] & 63) << 6 | d[i2++] & 63);
  }
};
function strFromU8(dat, latin1) {
  if (latin1) {
    var r = "";
    for (var i2 = 0; i2 < dat.length; i2 += 16384)
      r += String.fromCharCode.apply(null, dat.subarray(i2, i2 + 16384));
    return r;
  } else if (td) {
    return td.decode(dat);
  } else {
    var _a2 = dutf8(dat), s = _a2.s, r = _a2.r;
    if (r.length)
      err(8);
    return s;
  }
}

// src/playback.ts
function timedTranslations(text) {
  const out = [];
  for (const raw of text.split(/\r?\n/)) {
    const tags = [...raw.matchAll(/\[(\d+):(\d+)(?:[.:](\d+))?\]/g)];
    const last = tags.at(-1);
    if (!last) continue;
    const words = raw.slice(last.index + last[0].length).trim();
    if (words)
      for (const tag of tags)
        out.push({
          start: Number(tag[1]) * 6e4 + Number(tag[2]) * 1e3 + Number(((tag[3] || "") + "000").slice(0, 3)),
          text: words
        });
  }
  return out.sort((a, b) => a.start - b.start);
}
function parseYRC(text, translation, lrc = "") {
  const lines = [];
  for (const raw of text.split(/\r?\n/)) {
    const timing = /^\[(\d+),(\d+)\]/.exec(raw);
    if (!timing) continue;
    const words = [];
    for (const m of raw.slice(timing[0].length).matchAll(/\((\d+),(\d+),\d+\)([^(]*)/g)) {
      if (!m[3].trim()) {
        if (words.length) words[words.length - 1].text += " ";
      } else words.push({ start: Number(m[1]), end: Number(m[1]) + Number(m[2]), text: m[3] });
    }
    const lyric = words.map((w) => w.text).join("").trim();
    if (lyric)
      lines.push({
        start: Number(timing[1]),
        end: Number(timing[1]) + Number(timing[2]),
        text: lyric,
        words
      });
  }
  lines.sort((a, b) => a.start - b.start);
  const plain = timedTranslations(lrc);
  if (!lines.length && text)
    plain.forEach(
      (l, i2) => lines.push({
        ...l,
        end: Math.min(l.start + 6e3, plain[i2 + 1]?.start ?? Infinity),
        words: []
      })
    );
  const trans = timedTranslations(translation), used = /* @__PURE__ */ new Set();
  function nearest(rows, at, reach = 1500, allow = (_i) => true) {
    let best = -1;
    rows.forEach((l, i2) => {
      const gap = Math.abs(l.start - at);
      if (gap < reach && allow(i2)) {
        best = i2;
        reach = gap;
      }
    });
    return best;
  }
  const of = /* @__PURE__ */ new Map();
  trans.forEach((t, k) => {
    const j = nearest(lines, t.start);
    if (j >= 0 && !lines[j].translation) {
      lines[j].translation = t.text;
      used.add(k);
    }
    const i2 = nearest(plain, t.start);
    if (i2 >= 0 && !of.has(i2)) of.set(i2, k);
  });
  if (!trans.length || used.size === trans.length) return lines;
  function key(l) {
    return l.text.replace(/[！-～]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 65248)).toLowerCase().replace(/[^\p{L}\p{N}]/gu, "");
  }
  const from = plain.map(key), to = lines.map(key), gaps = [];
  from.forEach((s, i2) => {
    const j = to.indexOf(s);
    if (s && j >= 0 && j === to.lastIndexOf(s) && from.indexOf(s) === from.lastIndexOf(s))
      gaps.push(lines[j].start - plain[i2].start);
  });
  const shift = gaps.sort((a, b) => a - b)[Math.floor(gaps.length / 2)] || 0;
  const taken = /* @__PURE__ */ new Set(), pairs = /* @__PURE__ */ new Map();
  for (const exact of [true, false])
    from.forEach((s, i2) => {
      if (pairs.has(i2) || exact && !s) return;
      const j = nearest(
        lines,
        plain[i2].start + shift,
        exact ? 5e3 : 1500,
        (j2) => !taken.has(j2) && (!exact || to[j2] === s)
      );
      if (j >= 0) {
        taken.add(j);
        pairs.set(i2, j);
      }
    });
  for (const [i2, j] of pairs) {
    const k = of.get(i2);
    if (k !== void 0 && !used.has(k) && !lines[j].translation)
      lines[j].translation = trans[k].text;
  }
  return lines;
}
async function lyrics({ id: value }) {
  const identity = trackIdentity(value);
  if (identity.program) return build("");
  const base = await web("/api/song/lyric", {
    id: identity.audio,
    lv: 1,
    tv: -1,
    rv: -1
  });
  let words = {};
  try {
    words = await eapi("/api/song/lyric/v1", {
      id: identity.audio,
      cp: false,
      tv: 0,
      lv: 0,
      rv: 0,
      kv: 0,
      yv: 0,
      ytv: 0,
      yrv: 0
    });
  } catch {
  }
  const lrc = base.lrc?.lyric || words.lrc?.lyric || "", yrc = words.yrc?.lyric || "";
  if (!yrc && placeholder(lrc)) return cloudLyrics({ id: identity.audio }).catch(() => build(""));
  return build(
    lrc,
    yrc,
    yrc && words.ytlrc?.lyric || base.tlyric?.lyric || words.tlyric?.lyric || "",
    yrc && words.yromlrc?.lyric || base.romalrc?.lyric || words.romalrc?.lyric || ""
  );
}
function placeholder(lrc) {
  return !lrc.replace(/^(?:\s*\[[^\]\n]*\])+/gm, "").trim().replace(/^暂无歌词$/, "");
}
function build(lrc, yrc = "", translation = "", roman = "") {
  return { lrc, translation, roman, lines: yrc ? parseYRC(yrc, translation, lrc) : void 0 };
}
function decodeKrc(text) {
  text = text.trim();
  if (!text || text.startsWith("[")) return text;
  try {
    const alphabet2 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    const raw = [];
    let bits2 = 0, pending = 0;
    for (const c of text.replace(/\s|=/g, "")) {
      const v = alphabet2.indexOf(c);
      if (v < 0) return "";
      pending = pending << 6 | v;
      bits2 += 6;
      if (bits2 >= 8) {
        bits2 -= 8;
        raw.push(pending >>> bits2 & 255);
      }
    }
    if (String.fromCharCode(...raw.slice(0, 4)) !== "krc1") return "";
    const key = [64, 71, 97, 119, 94, 50, 116, 71, 81, 54, 49, 45, 206, 210, 110, 105];
    return strFromU8(
      unzlibSync(
        Uint8Array.from(raw.slice(4), (x2, i2) => x2 ^ key[i2 % 16]),
        { out: new Uint8Array(4 << 20) }
      )
    ).replace(/^\uFEFF/, "");
  } catch {
    return "";
  }
}
async function cloudLyrics({ id: id2 }) {
  const me = accountNow();
  if (!me) return build("");
  const r = await eapi(
    "/api/cloud/lyric/get",
    { userId: me.id, songId: trackIdentity(id2).audio, lv: -1, kv: -1 },
    [0, 200]
  );
  const yrc = decodeKrc(r.krc || "").split("\n").filter((l) => /^\[\d+,\d+\].*<\d+,\d+,\d+>/.test(l.trim())).map((line) => {
    const start = /^\[(\d+),/.exec(line.trim())?.[1];
    return line.trim().replace(
      /<(\d+),(\d+),\d+>/g,
      (_, offset, duration) => "(" + (Number(start) + Number(offset)) + "," + duration + ",0)"
    );
  }).join("\n");
  return build(placeholder(r.lrc || "") ? "" : r.lrc, yrc);
}
function lossless(level) {
  return ["lossless", "hires", "jymaster"].includes(level);
}
async function address(audio, level, avoid = []) {
  const path = "/api/song/enhance/player/url/v1", params = { ids: "[" + audio + "]", level, encodeType: lossless(level) ? "flac" : "mp3" };
  let item, refusal;
  try {
    item = (await eapi(path, params, [0, 200])).data?.[0];
  } catch (e) {
    if (!(e instanceof Error && "serviceCode" in e)) throw e;
    refusal = e;
  }
  if (!item?.url?.trim() && item?.freeTrialInfo == null && [0, 200].includes(item?.code || 0))
    try {
      item = (await web(path, params)).data?.[0];
    } catch (e) {
      throw refusal ?? e;
    }
  if (item?.freeTrialInfo != null) throw fail("unavailable", "");
  if (!item?.url?.trim()) {
    if (item?.code === 404) throw fail("noCopyright", tr("This song has no copyright"));
    if ([0, 200].includes(item?.code || 0)) throw fail("noStream", "");
    throw fail("unavailable", "");
  }
  const type = item.type?.trim().toLowerCase() || params.encodeType;
  if (!["mp3", "flac", "wav"].includes(type) && (lossless(level) || !["m4a", "aac", "wma"].includes(type)))
    throw fail("format", type);
  const url = new URL(item.url);
  if (!/^https?:$/.test(url.protocol)) throw fail("unavailable", "not available");
  let target = item.url;
  if (/^m\d+\.music\.126\.net$/.test(url.hostname) && avoid.includes(url.hostname)) {
    const mirror = [804, 802, 803, 702, 801, 701].map((n) => "m" + n + ".music.126.net").find((host2) => !avoid.includes(host2));
    if (mirror) target = target.replace(/^(https?:\/\/)m\d+\.music\.126\.net/i, "$1" + mirror);
  }
  return {
    ...typeof item.md5 === "string" && /^[a-f0-9]{32}$/i.test(item.md5) ? { md5: item.md5.toLowerCase() } : {},
    url: /^(\d+\.){3}\d+$|^\[/.test(url.hostname) ? item.url : https(target),
    type,
    quality: item.level && LEVELS.includes(item.level) ? item.level : level,
    size: item.size || 0,
    gain: Number(item.gain) || 0,
    peak: Number(item.peak) || 0,
    headers: { "User-Agent": UA, Referer: SITE + "/" }
  };
}
async function stream({
  id: id2,
  quality = "standard",
  avoid
}) {
  const { audio } = trackIdentity(id2), level = host.setting("quality") || (quality === "high" ? "exhigh" : quality);
  if (!LEVELS.includes(level)) throw fail("setup", tr("Invalid quality setting"));
  try {
    return await address(audio, level, avoid);
  } catch (e) {
    if (lossless(level) && e instanceof Error && "code" in e && e.code === "format")
      return address(audio, "exhigh", avoid).catch(() => {
        throw e;
      });
    throw e;
  }
}

// src/radio.ts
function coverURLs(urls) {
  return [...new Set(urls.map(https).filter((url) => url.startsWith("https://")))].slice(0, 4);
}
function stations() {
  return [{ id: "fm", name: "\u79C1\u4EBA FM" }];
}
function rememberStationCover(station, tracks, generation) {
  if (generation !== session.epoch) return;
  const [cover] = coverURLs(
    tracks.filter((track) => !track.unavailable).map((track) => track.album?.imageUrl)
  );
  if (cover) save("stationCovers", { ...load("stationCovers", {}), [station]: cover });
}
async function stationNext({ id: station }) {
  if (station === "fm") {
    const r = await eapi("/api/v1/radio/get", { mode: "", limit: 3 });
    return details((r.data || []).map((t) => t.id));
  }
  const me = requireAccount();
  const generation = session.epoch;
  if (station === "heart") {
    let state = session.heart;
    let seed;
    if (!state) {
      const p = (await userPlaylists(me.id)).find((p2) => p2.specialType === 5);
      if (!p) throw fail("unavailable", tr("Your liked-songs playlist was not found"));
      const ids = await likedIDs();
      if (generation !== session.epoch)
        throw new Error(tr("The account changed. Reload this page."));
      if (!ids.length) throw fail("unavailable", tr("Like a few songs before starting Heart mode"));
      const playable = (await details(ids)).filter((t) => !t.unavailable);
      if (generation !== session.epoch)
        throw new Error(tr("The account changed. Reload this page."));
      if (!playable.length)
        throw fail("unavailable", tr("Heart Mode can't start right now. Try again later."));
      seed = playable[Math.floor(Math.random() * playable.length)];
      state = { playlist: String(p.id), start: seed.id, current: seed.id };
    }
    const result2 = await eapi(
      "/api/playmode/intelligence/list",
      {
        songId: state.current,
        startMusicId: state.start,
        playlistId: state.playlist,
        type: "fromPlayOne",
        count: 1
      }
    );
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const more = (await hydrate((result2.data || []).map((x2) => x2.songInfo).filter(Boolean))).filter(
      (t) => !t.unavailable && t.id !== seed?.id
    );
    if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
    const tracks2 = seed ? [seed, ...more] : more;
    session.heart = { ...state, current: tracks2.at(-1)?.id || state.current };
    rememberStationCover(station, tracks2, generation);
    return tracks2;
  }
  const mode = station.replace(/^fm:/, "");
  if (!["DEFAULT", "FAMILIAR", "EXPLORE"].includes(mode))
    throw fail("unavailable", tr("Unknown station"));
  const result = await eapi("/api/v1/radio/get", { mode, limit: 3 });
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  const tracks = (await details((result.data || []).map((t) => t.id))).filter(
    (t) => !t.unavailable
  );
  if (generation !== session.epoch) throw new Error(tr("The account changed. Reload this page."));
  rememberStationCover(station, tracks, generation);
  return tracks;
}

// src/search.ts
var SEARCH = {
  users: { type: 1002, count: "userprofileCount" },
  tracks: { type: 1, count: "songCount" },
  albums: { type: 10, count: "albumCount" },
  artists: { type: 100, count: "artistCount" },
  playlists: { type: 1e3, count: "playlistCount" },
  shows: { type: 1009, count: "djRadiosCount" }
};
function resultPage(kind, items, more, total = 0) {
  return { [kind]: items, more, total };
}
async function search({
  query,
  kind = "tracks",
  offset = 0,
  limit = 30
}) {
  const shape = SEARCH[kind];
  if (!shape) throw fail("unsupported", tr("This search type is not supported."));
  offsetOf(offset);
  query = query.trim();
  if (!query) return resultPage(kind, [], false);
  const result = (await web("/api/cloudsearch/pc", {
    s: query,
    type: shape.type,
    limit: limit > 0 ? limit : 30,
    offset,
    total: true
  })).result || {};
  const total = result[shape.count] || 0;
  const more = (length) => offset + length < total;
  switch (kind) {
    case "users": {
      const items = (result.userprofiles || []).map(userInfo);
      return resultPage(kind, items, more(items.length), total);
    }
    case "tracks": {
      const songs = result.songs || [];
      return resultPage(kind, await hydrate(songs), more(songs.length), total);
    }
    case "artists": {
      const items = (result.artists || []).map(toArtist);
      if (offset === 0) save("lastArtists", items.slice(0, 20));
      return resultPage(kind, items, more(items.length), total);
    }
    case "albums": {
      const items = (result.albums || []).map(toAlbum);
      return resultPage(kind, items, more(items.length), total);
    }
    case "playlists": {
      const items = (result.playlists || []).map(toPlaylist);
      return resultPage(kind, items, more(items.length), total);
    }
    case "shows": {
      const items = (result.djRadios || []).map(toShow);
      return resultPage(kind, items, more(items.length), total);
    }
  }
}
async function suggest({ query }) {
  if (!query.trim()) return [];
  const result = (await web("/api/search/suggest/web", { s: query })).result || {};
  return (result.songs || []).map((s) => s.name);
}

// src/message-images.ts
var stickerDomains = [
  "music.126.net",
  "nos.netease.com",
  "nosdn.127.net",
  "nos-hz.163yun.com",
  "nos-jd.163yun.com",
  "nos-hz.netease.com"
];
function stickerURL(raw, cover = false) {
  if (raw.length > 2048 || /[\r\n\t]/.test(raw)) return "";
  try {
    const url = new URL(raw);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.port || url.pathname === "/")
      return "";
    if (cover) {
      if (!/^p[1-4]\.music\.126\.net$/.test(url.hostname) || url.hash) return "";
      url.search = "";
    } else if (!stickerDomains.some(
      (domain) => url.hostname === domain || url.hostname.endsWith("." + domain)
    )) {
      return "";
    }
    url.protocol = "https:";
    url.hash = "";
    return url.toString();
  } catch {
    return "";
  }
}
function stickerPic(id2) {
  if (!id2) return "";
  const key = "3go8&$8*3*3h0k(2)2";
  const input = Array.from(
    id2,
    (c, i2) => String.fromCharCode(c.charCodeAt(0) ^ key.charCodeAt(i2 % key.length))
  ).join("");
  const hex = host.crypto.md5(input);
  const bytes3 = String.fromCharCode(...(hex.match(/../g) ?? []).map((byte) => parseInt(byte, 16)));
  const hash = btoa(bytes3).replaceAll("+", "-").replaceAll("/", "_");
  return `https://p1.music.126.net/${hash}/${id2}.jpg`;
}
var derived = [
  ["[\u591A\u591A\u5927\u7B11]", "109951163626285326"],
  ["[\u591A\u591A\u800D\u9177]", "109951163626286808"],
  ["[\u591A\u591A\u6BD4\u8036]", "109951163626291112"],
  ["[\u591A\u591A\u5927\u54ED]", "109951163626288209"],
  ["[\u591A\u591A\u778C\u7761]", "109951163626285332"],
  ["[\u591A\u591A\u96BE\u8FC7]", "109951163626282475"],
  ["[\u591A\u591A\u7B11\u54ED]", "109951163626295026"],
  ["[\u591A\u591A\u53EF\u601C]", "109951163626289680"],
  ["[\u591A\u591A\u65E0\u8BED]", "109951163626291589"],
  ["[\u591A\u591A\u6342\u8138]", "109951163626287335"],
  ["[\u591A\u591A\u4EB2\u543B]", "109951163626285824"],
  ["[\u591A\u591A\u8C03\u76AE]", "109951163626288207"],
  ["[\u897F\u897F\u5FC3\u52A8]", "109951163626284860"],
  ["[\u897F\u897F\u53D1\u6012]", "109951163626291586"],
  ["[\u897F\u897F\u60CA\u8BB6]", "109951163626290613"],
  ["[\u897F\u897F\u5978\u7B11]", "109951163626285329"],
  ["[\u897F\u897F\u6655\u4E86]", "109951163626294527"],
  ["[\u897F\u897F\u673A\u667A]", "109951163626295022"],
  ["[\u897F\u897F\u60CA\u5413]", "109951163626292571"],
  ["[\u897F\u897F\u6D41\u6C57]", "109951163626281959"],
  ["[\u897F\u897F\u5455\u5410]", "109951163626287760"],
  ["[\u897F\u897F\u518D\u89C1]", "109951163626290116"],
  ["[\u897F\u897F\u7591\u95EE]", "109951163626285827"]
];
var classic = [
  ["[\u5927\u7B11]", "86"],
  ["[\u53EF\u7231]", "85"],
  ["[\u61A8\u7B11]", "359"],
  ["[\u8272]", "95"],
  ["[\u4EB2\u4EB2]", "363"],
  ["[\u60CA\u6050]", "96"],
  ["[\u6D41\u6CEA]", "356"],
  ["[\u4EB2]", "362"],
  ["[\u5446]", "352"],
  ["[\u54C0\u4F24]", "342"],
  ["[\u5472\u7259]", "343"],
  ["[\u5410\u820C]", "348"],
  ["[\u6487\u5634]", "353"],
  ["[\u6012]", "361"],
  ["[\u5978\u7B11]", "341"],
  ["[\u6C57]", "97"],
  ["[\u75DB\u82E6]", "346"],
  ["[\u60F6\u6050]", "354"],
  ["[\u751F\u75C5]", "350"],
  ["[\u53E3\u7F69]", "351"],
  ["[\u5927\u54ED]", "357"],
  ["[\u6655]", "355"],
  ["[\u53D1\u6012]", "115"],
  ["[\u5F00\u5FC3]", "360"],
  ["[\u9B3C\u8138]", "94"],
  ["[\u76B1\u7709]", "87"],
  ["[\u6D41\u611F]", "358"],
  ["[\u7231\u5FC3]", "33"],
  ["[\u5FC3\u788E]", "34"],
  ["[\u949F\u60C5]", "303"],
  ["[\u661F\u661F]", "309"],
  ["[\u751F\u6C14]", "314"],
  ["[\u4FBF\u4FBF]", "89"],
  ["[\u5F3A]", "13"],
  ["[\u5F31]", "372"],
  ["[\u62DC]", "14"],
  ["[\u7275\u624B]", "379"],
  ["[\u8DF3\u821E]", "380"],
  ["[\u7981\u6B62]", "374"],
  ["[\u8FD9\u8FB9]", "262"],
  ["[\u7231\u610F]", "106"],
  ["[\u793A\u7231]", "376"],
  ["[\u5634\u5507]", "367"],
  ["[\u72D7]", "81"],
  ["[\u732B]", "78"],
  ["[\u732A]", "100"],
  ["[\u5154\u5B50]", "459"],
  ["[\u5C0F\u9E21]", "450"],
  ["[\u516C\u9E21]", "461"],
  ["[\u5E7D\u7075]", "116"],
  ["[\u5723\u8BDE]", "411"],
  ["[\u5916\u661F]", "101"],
  ["[\u94BB\u77F3]", "52"],
  ["[\u793C\u7269]", "107"],
  ["[\u7537\u5B69]", "0"],
  ["[\u5973\u5B69]", "1"],
  ["[\u86CB\u7CD5]", "337"],
  ["[18]", "186"],
  ["[\u5708]", "312"],
  ["[\u53C9]", "313"]
];
function emoji() {
  return [
    ...derived.map(([marker, id2]) => ({ marker, url: stickerPic(id2) })),
    ...classic.map(([marker, id2]) => ({
      marker,
      classic: true,
      url: "https://s1.music.126.net/style/web2/emt/emoji_" + id2 + ".png"
    }))
  ];
}

// src/messages.ts
var missingUser = { userId: 0, nickname: "" };
function person(u) {
  const p = userInfo(u);
  return Number(u.userId || 0) < 1e4 ? { ...p, system: true } : p;
}
function object(value) {
  if (typeof value === "string" && value.length <= 65536) {
    try {
      value = parseResponse(value);
    } catch {
      return;
    }
  }
  return value && typeof value === "object" && !Array.isArray(value) ? value : void 0;
}
function string(value) {
  return typeof value === "string" ? value : "";
}
function display(value, limit, singleLine = true) {
  let text = string(value).replace(/\r\n?/g, "\n").replace(
    // eslint-disable-next-line no-control-regex -- rejects control characters
    /[\u0000-\u0008\u000b-\u001f\u007f-\u009f\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/gu,
    ""
  ).trim();
  if (singleLine) text = text.replace(/\s+/g, " ");
  const points = Array.from(text);
  return points.length > limit ? points.slice(0, limit).join("") + "\u2026" : text;
}
function sticker(item, url, group = "", alternateUrl = "") {
  return {
    id: optionalID(item.emojiId),
    group: optionalID(item.emojiGroupId) || group,
    url,
    alternateUrl,
    name: display(item.emojiName || item.name, 80),
    width: milliseconds(item.width),
    height: milliseconds(item.height),
    format: string(item.format)
  };
}
function image(raw) {
  const item = object(raw);
  if (!item) return;
  for (const key of ["url", "picUrl", "imgUrl", "emojiImgUrl"]) {
    const url = stickerURL(string(item[key]));
    if (url) return sticker(item, url);
  }
}
function envelope(fields) {
  const nested = object(fields.msgBody);
  const data2 = { ...fields, ...nested };
  const body = data2.msgType === 1 || data2.msgType === "1" ? data2.body ?? fields.msgBody : void 0;
  const wrapped = object(body);
  return image(body) ?? image(wrapped?.picInfo ?? data2.picInfo) ?? image(wrapped?.emoji ?? data2.emoji);
}
var labels = { song: "\u5206\u4EAB\u6B4C\u66F2", playlist: "\u5206\u4EAB\u6B4C\u5355", album: "\u5206\u4EAB\u4E13\u8F91" };
function content(raw, outer) {
  const payload = object(raw) ?? {};
  let text = display(payload.msg, 4e3, false);
  const outerImage = outer && envelope({ ...outer, ...payload });
  if (outerImage) return { text: "[\u8868\u60C5]", sticker: outerImage };
  for (const kind2 of ["song", "playlist", "album"]) {
    const obj = object(payload[kind2]);
    if (!obj) continue;
    const artists = [obj.artists, obj.ar].find((a) => Array.isArray(a) && a.length);
    const names = artists?.map((a) => display(a?.name, 80)).filter(Boolean).slice(0, 3) ?? [];
    const albums = kind2 === "song" ? [object(obj.al), object(obj.album)] : [];
    const subtitle = display(
      names.join(" / ") || object(obj.artist)?.name || (kind2 === "playlist" ? object(obj.creator)?.nickname : albums.find((a) => a?.name)?.name),
      160
    );
    const urls = [
      kind2 === "playlist" ? obj.coverImgUrl : null,
      obj.picUrl,
      ...albums.map((a) => a?.picUrl)
    ];
    const coverUrl = urls.map((value) => stickerURL(string(value), true)).find(Boolean) ?? "";
    const title2 = display(obj.name, 120);
    const media = { kind: kind2, id: optionalID(obj.id), title: title2, subtitle, coverUrl };
    const summary2 = "[" + labels[kind2] + "]" + (title2 ? " " + title2 : "") + (text ? "\n" + text : "");
    return { text, media, summary: summary2 };
  }
  const pic = envelope(payload);
  if (pic) return { text: "[\u8868\u60C5]", sticker: pic };
  const kind = payload.msgType ?? outer?.msgType ?? 0;
  if (text && typeof payload.msg === "string" && String(kind) === "0" && (payload.type == null || ["1", "6"].includes(String(payload.type))) && !payload.resource)
    return { text, echoText: payload.msg };
  text ||= display(payload.title, 4e3, false);
  return { text: text || "\u6682\u4E0D\u652F\u6301\u7684\u6D88\u606F\u7C7B\u578B" };
}
function list(items) {
  if (!Array.isArray(items)) throw fail("", "NetEase message response is missing its list");
  return items;
}
function peer(value, self) {
  const user = id(value);
  if (user === self) throw fail("unavailable", "Invalid NetEase message recipient");
  return user;
}
function tokenFrom(raw) {
  const payload = raw.length <= 16384 && /^null\((.*)\);?$/s.exec(raw.trim());
  if (payload) {
    const result = parseResponse(payload[1]);
    if (Array.isArray(result) && result[0] === 200 && typeof result[2] === "string" && result[2])
      return result[2];
  }
  throw fail("", "NetEase sticker verification failed");
}
var messages = {
  conversations(args) {
    return withCall(args, async (call, self) => {
      const offset = offsetOf(args.offset);
      const res = await weapi(
        "/api/msg/private/users",
        { offset, limit: 30, total: "true" },
        [200],
        call
      );
      const msgs = list(res.msgs);
      const items = msgs.flatMap((row) => {
        const user = person(
          (optionalID(row.fromUser?.userId) === self ? row.toUser : row.fromUser) ?? missingUser
        );
        if (!optionalID(user.id) || user.id === self) return [];
        const preview = content(row.lastMsg);
        const count = row.newMsgCount;
        return [
          {
            user,
            summary: preview.summary ?? preview.text,
            time: milliseconds(row.lastMsgTime),
            ...typeof count === "number" && Number.isSafeInteger(count) && count >= 0 ? { unread: count } : {}
          }
        ];
      });
      return {
        items,
        more: msgs.length > 0 && res.more === true,
        next: offsetOf(offset + msgs.length)
      };
    });
  },
  history(args) {
    return withCall(args, async (call) => {
      const time = offsetOf(args.before);
      const res = await weapi(
        "/api/msg/private/history",
        { userId: id(args.user), time, limit: 30, total: "true" },
        [200],
        call,
        ["userId"]
      );
      let before = 0, timed = true;
      const items = list(res.msgs).map((row) => {
        const time2 = milliseconds(row.time);
        if (time2 <= 0) timed = false;
        else if (before === 0 || time2 < before) before = time2;
        const keyID = optionalID(row.id);
        const raw = typeof row.msg === "string" ? row.msg : JSON.stringify(row.msg ?? null);
        const key = keyID || host.crypto.md5(
          JSON.stringify([raw, row.msgType, row.body, row.msgBody, row.picInfo, row.emoji])
        );
        const decoded = content(row.msg, row);
        return {
          id: keyID,
          key,
          time: time2,
          from: person(row.fromUser ?? missingUser),
          to: person(row.toUser ?? missingUser),
          text: decoded.text,
          ...decoded.echoText && { echoText: decoded.echoText },
          ...decoded.media && { media: decoded.media },
          ...decoded.sticker && { sticker: decoded.sticker }
        };
      });
      const progressed = before > 0 && (time === 0 || before < time);
      return {
        items,
        more: res.more === true && progressed,
        before,
        authoritative: time === 0 && typeof res.more === "boolean" && timed && (!res.more || before > 0),
        exhausted: res.more === false && timed && (time === 0 || progressed)
      };
    });
  },
  send(args) {
    return withCall(args, async (call, self) => {
      const user = peer(args.user, self);
      const { kind, text, sticker: pic } = args.message;
      if (kind === "text") {
        if (typeof text !== "string" || !text.trim() || Array.from(text).length > 1e3)
          throw fail("unavailable", "Invalid NetEase message text");
        await eapi(
          "/api/msg/private/send",
          { type: "text", msg: text, userIds: "[" + user + "]" },
          [200],
          call
        );
        return null;
      }
      if (kind !== "sticker")
        throw fail("unsupported", "NetEase supports sending text and stickers");
      const url = stickerURL(pic?.url ?? "");
      if (!pic || !url || !optionalID(pic.id) || !optionalID(pic.group))
        throw fail("unavailable", "Invalid NetEase sticker");
      const senderID = id(self);
      const checkToken = await request(
        "https://ac.dun.163yun.com/v3/b?pn=YD00000558929251",
        { credentials: "omit" },
        void 0,
        void 0,
        call,
        tokenFrom
      );
      const body = JSON.stringify({
        url,
        name: pic.name,
        emojiId: pic.id,
        emojiGroupId: pic.group,
        width: offsetOf(pic.width),
        height: offsetOf(pic.height),
        format: pic.format
      });
      const msgBody = JSON.stringify({
        msgType: 1,
        body,
        unikey: uuid(),
        msgTime: Date.now(),
        status: 1,
        sendStatus: 0,
        text: { textBody: "", atBody: [] }
      });
      const sendMsgBody = JSON.stringify({
        scene: 1,
        receiverUserIds: user,
        channelId: user,
        symphonyId: "",
        refMsgBody: {}
      }).slice(0, -1) + ',"msgBody":' + msgBody.slice(0, -1) + ',"sender":{"user":{"userId":' + senderID + "}}}}";
      const reply = await eapi("/api/communication/send/msg", { checkToken, sendMsgBody }, [200], call);
      if (reply.data?.success === false || !optionalID(reply.data?.msgBody?.msgId) || milliseconds(reply.data?.msgBody?.status) < 0)
        throw fail(
          "sendRejected",
          "NetEase did not confirm the sticker. Refresh the conversation."
        );
      return null;
    });
  },
  read(args) {
    return withCall(args, async (call, self) => {
      const r = await eapi(
        "/api/communication/msg/unread/count/clean",
        { userId: peer(args.user, self) },
        [200],
        call,
        ["userId"]
      );
      if (r.data === false || r.data?.success === false)
        throw fail("", "NetEase did not confirm the read receipt");
      return null;
    });
  },
  stickerGroups(args) {
    return withCall(args, async (call) => {
      const r = await eapi(
        "/api/social/emoji/groups",
        { resourceType: 2 },
        [200],
        call
      );
      return list(r.data?.emojiGroups).flatMap((row) => {
        const id2 = optionalID(row.id);
        return id2 && row.enable !== false && row.disabled !== true ? [{ id: id2, name: display(row.name, 80) }] : [];
      });
    });
  },
  stickerPage(args) {
    return withCall(args, async (call) => {
      const group = id(args.group), cursor = args.cursor ?? "";
      const r = await eapi(
        "/api/social/emoji/groups/detail/page",
        { emojiGroupId: group, cursor, size: 10 },
        [200],
        call
      );
      const items = list(r.data?.emojis).flatMap((row) => {
        if (row.disabled === true || row.enable === false || !optionalID(row.emojiId)) return [];
        const url = stickerURL(string(row.emojiImgUrl)) || stickerURL(string(row.url));
        const fallback = stickerPic(optionalID(row.picId));
        return url || fallback ? [sticker(row, url || fallback, group, url && url !== fallback ? fallback : "")] : [];
      });
      const page2 = r.data?.page;
      return { items, cursor: page2?.more && page2.cursor !== cursor ? string(page2.cursor) : "" };
    });
  },
  emoji(args) {
    return withCall(args, emoji, false);
  }
};

// src/recognize.ts
var recognize = {
  match(args) {
    return withCall(
      args,
      async (call) => {
        const { fingerprint, duration } = args;
        if (typeof fingerprint !== "string" || !fingerprint.trim() || !Number.isSafeInteger(duration) || duration <= 0)
          throw fail("unavailable", "NetEase recognition requires a host fingerprint");
        const result = await request(
          "https://interface.music.163.com/api/music/audio/match",
          {
            method: "POST",
            credentials: "omit",
            headers: {
              Accept: "*/*",
              "Accept-Language": "zh-CN,zh-TW;q=0.9,zh;q=0.8",
              "Cache-Control": "no-cache",
              "Content-Type": "application/x-www-form-urlencoded; charset=UTF-8",
              Pragma: "no-cache",
              "Sec-CH-UA-Platform": '"Windows"',
              "Sec-Fetch-Dest": "empty",
              "Sec-Fetch-Mode": "cors",
              "Sec-Fetch-Site": "none"
            },
            body: new URLSearchParams({
              sessionId: uuid(),
              algorithmCode: "shazam_v2",
              duration: String(duration),
              rawdata: fingerprint,
              times: "2",
              decrypt: "1"
            }).toString()
          },
          void 0,
          void 0,
          call
        );
        serviceStatus(result?.code);
        return (result.data?.result ?? []).flatMap(
          (row) => row.song && optionalID(row.song.id) ? [
            {
              track: toTrack(row.song),
              ...Number.isSafeInteger(row.startTime) ? { start: row.startTime } : {}
            }
          ] : []
        );
      },
      false
    );
  }
};

// src/together.ts
var shareHost = "st.music.163.com";
var commands = ["GOTO", "NEXT", "PLAY", "PAUSE", "PROGRESS"];
var modes = ["ORDER_LOOP", "SINGLE_LOOP", "RANDOM"];
var playStatus = (playing) => playing ? "PLAY" : "PAUSE";
var songID = (song) => !song || song === "0" ? "0" : id(song);
function roomID(room) {
  if (typeof room !== "string" || !/^[\w-]+$/.test(room))
    throw fail("unavailable", "Invalid NetEase room");
  return room;
}
function toRoom(room) {
  return {
    id: room?.roomId ? roomID(room.roomId) : "",
    creator: optionalID(room?.creatorId),
    users: (room?.roomUsers ?? []).map(userInfo).filter((user) => optionalID(user.id))
  };
}
async function roomCall(call, path, params = {}) {
  const result = await eapi(
    "/api/listen/together/" + path,
    params,
    [200, 301, 488],
    call
  );
  if (result.code === 301) throw fail("roomSignIn", "NetEase session expired. Sign in again.");
  if (result.code === 488) throw fail("roomEnded", "NetEase room ended");
  if (result.data?.success === false) throw fail("", "NetEase room request rejected");
  return result.data;
}
var withRoom = (args, path, params) => withCall(args, (call) => roomCall(call, path, { roomId: roomID(args.room), ...params }));
function songList(value) {
  const items = value && typeof value === "object" && "result" in value ? value.result : value;
  if (!Array.isArray(items)) return [];
  return items.map((item) => {
    if (!item || typeof item !== "object") return optionalID(item);
    const obj = item;
    const song = optionalID(obj.songId), other = optionalID(obj.id);
    return BigInt(song || "0") >= BigInt(other || "0") ? song : other;
  }).filter(Boolean);
}
async function parseLink(text, call) {
  const invalid = () => fail("unavailable", "Invalid NetEase invitation");
  const candidate = text.match(/https?:\/\/[^\s"'<>]+/)?.[0];
  if (!candidate) throw invalid();
  let url;
  try {
    url = new URL(candidate);
  } catch {
    throw invalid();
  }
  const controller = new AbortController();
  const abort = () => controller.abort();
  const timer = setTimeout(abort, 1e4);
  call.signal.addEventListener("abort", abort);
  try {
    for (let hops = 0; ; hops++) {
      if (url.protocol !== "https:" || url.username || url.password || url.port) throw invalid();
      if (url.hostname === shareHost) break;
      if (url.hostname !== "163cn.tv" || !/^\/[\w-]+\/?$/.test(url.pathname) || hops >= 3)
        throw invalid();
      const response = await fetch(url.href, {
        credentials: "omit",
        redirect: "manual",
        signal: controller.signal
      });
      const next = response.headers.get("location");
      if (![301, 302, 303, 307, 308].includes(response.status) || !next) throw invalid();
      url = new URL(next, url);
    }
    if (/^\/listen-together\/multishare(\/index\.html)?\/?$/.test(url.pathname))
      throw fail("multiRoom", "NetEase multiplayer room");
    if (!/^\/listen-together\/share\/?$/.test(url.pathname)) throw invalid();
    return {
      room: roomID(url.searchParams.get("roomId") ?? ""),
      inviter: id(url.searchParams.get("inviterId"))
    };
  } finally {
    clearTimeout(timer);
    call.signal.removeEventListener("abort", abort);
  }
}
var nonTwoPersonRoomTypes = new Set(["MULTI_MATCH_SONG", "MULTI_PEOPLE", "FOLLOW_LISTEN"]);
var together = {
  status(args) {
    return withCall(args, async (call) => {
      const result = await roomCall(
        call,
        "status/get"
      );
      const info = result?.roomInfo;
      // NetEase's two-person status endpoint also reports active multi-person
      // and follow-listen rooms; ignore them so they don't hijack two-person restore.
      const isTwoPerson = result?.inRoom && info?.roomId && !nonTwoPersonRoomTypes.has(info.roomType);
      return {
        status: isTwoPerson ? result?.status ?? "" : "",
        ...isTwoPerson ? { room: toRoom(info) } : {}
      };
    });
  },
  create(args) {
    return withCall(args, async (call) => {
      const result = await roomCall(call, "room/create", {
        refer: "songplay_more"
      });
      if (!result?.roomInfo?.roomId) throw fail("unavailable", "Invalid NetEase room");
      return toRoom(result.roomInfo);
    });
  },
  parse(args) {
    return withCall(args, (call) => parseLink(args.text, call), false);
  },
  link(args) {
    return withCall(
      args,
      () => {
        const q = new URLSearchParams({ inviterId: id(args.inviter), roomId: roomID(args.room) });
        const song = songID(args.song ?? "");
        if (song !== "0") q.set("songId", song);
        return `https://${shareHost}/listen-together/share/?${q}`;
      },
      false
    );
  },
  async check(args) {
    const result = await withRoom(args, "room/check");
    return {
      joinable: result?.joinable === true,
      type: result?.type ?? "",
      status: result?.status ?? "",
      text: result?.copywriting ?? ""
    };
  },
  async accept(args) {
    return toRoom(
      (await withRoom(args, "play/invitation/accept", {
        inviterId: id(args.inviter),
        refer: "inbox_invite"
      }))?.roomInfo
    );
  },
  async invite(args) {
    if ((await withRoom(args, "invite/message/send", {
      acceptorId: id(args.user)
    }))?.result !== true)
      throw fail("sendRejected", "NetEase invitation was rejected");
    return null;
  },
  async sync(args) {
    const result = await withRoom(
      args,
      "sync/playlist/get"
    );
    const c = result?.playCommand, l = result?.playlist;
    const user = optionalID(c?.userId), song = optionalID(c?.targetSongId), serverSeq = milliseconds(c?.serverSeq);
    const command = c && user && song && serverSeq > 0 ? {
      user,
      song,
      serverSeq,
      type: c.commandType,
      progress: milliseconds(c.progress),
      playing: c.playStatus === "PLAY",
      former: optionalID(c.formerSongId),
      clientSeq: milliseconds(c.clientSeq)
    } : void 0;
    const list2 = l ? {
      display: songList(l.displayList),
      random: songList(l.randomList),
      mode: l.playMode ?? "",
      versions: (l.version ?? []).flatMap(
        (v) => optionalID(v.userId) ? [{ user: id(v.userId), version: milliseconds(v.version) }] : []
      )
    } : void 0;
    return { ...command && { command }, ...list2 && { list: list2 } };
  },
  async heartbeat(args) {
    const result = await withRoom(args, "heartbeat", {
      songId: songID(args.song),
      playStatus: playStatus(args.playing),
      progress: String(offsetOf(args.progress))
    });
    return {
      next: milliseconds(Math.trunc((result?.timeSpan ?? 0) * 1e3)),
      server: milliseconds(result?.time)
    };
  },
  async send(args) {
    const r = args.report;
    if (!commands.includes(r.type)) throw fail("unavailable", "Invalid NetEase room command");
    await withRoom(args, "play/command/report", {
      commandInfo: JSON.stringify({
        commandType: r.type,
        progress: offsetOf(r.progress),
        playStatus: playStatus(r.playing),
        formerSongId: r.former && r.former !== "0" ? id(r.former) : "-1",
        targetSongId: songID(r.song),
        clientSeq: offsetOf(r.seq)
      })
    });
    return null;
  },
  async replace(args) {
    const l = args.list;
    if (!modes.includes(l.mode)) throw fail("unavailable", "Invalid NetEase room mode");
    const display2 = (l.display ?? []).map(id);
    const lists = JSON.stringify({
      commandType: "REPLACE",
      anchorSongId: "",
      anchorPosition: -1,
      playMode: l.mode,
      displayList: display2,
      randomList: l.mode === "RANDOM" && l.random ? l.random.map(id) : display2
    });
    const versions = (l.versions ?? []).map(
      (v) => encodeFields({ userId: id(v.user), version: offsetOf(v.version) }, ["userId"])
    );
    await withRoom(args, "sync/list/command/report", {
      playlistParam: lists.slice(0, -1) + ',"version":[' + versions.join(",") + "]}"
    });
    return null;
  },
  async end(args) {
    const share = (await withRoom(args, "end/v2"))?.shareInfo;
    return {
      songs: milliseconds(share?.thisListenCount),
      seconds: milliseconds(share?.thisDuration),
      allSongs: milliseconds(share?.totalListenCount),
      allSeconds: milliseconds(share?.totalDuration)
    };
  }
};

// src/multi_together.ts
var multiOps = { ADD: 1, TOP: 2, LIKE: 3, SWITCH: 4 };
// multiAllowed reads a permission the server sent: what it did not say is not
// a permission, and neither is a zero or a "false".
function multiAllowed(value) {
  return value === true || value === 1 || value === "1" || value === "true";
}
// An explicit rejection overrides any state bundled with the reply.
function multiRejected(data) {
  return Number(data?.failedCode ?? 0) !== 0 ||
    [data?.result, data?.success].some((flag) => flag != null && !multiAllowed(flag));
}
function multiSucceeded(data, evidence) {
  return !multiRejected(data) && (multiAllowed(data?.result) || multiAllowed(data?.success) || !!evidence);
}
async function multiCheckToken(call) {
  return request(
    "https://ac.dun.163yun.com/v3/b?pn=YD00000558929251",
    { credentials: "omit" },
    void 0,
    void 0,
    call,
    tokenFrom
  );
}
async function multiCall(call, path, params = {}, numericKeys = []) {
  const result = await eapi(
    "/api/listen/together/" + path,
    params,
    [200, 301, 488],
    call,
    numericKeys
  );
  if (result.code === 301) throw fail("roomSignIn", "NetEase session expired. Sign in again.");
  if (result.code === 488) throw fail("roomEnded", "NetEase multi room ended");
  return result.data;
}
function toMultiUser(u) {
  if (!u || typeof u !== "object") return null;
  const uid = optionalID(u.uid ?? u.userId);
  if (!uid) return null;
  const img = u.avatar ?? u.avatarUrl ?? "";
  return {
    id: uid,
    name: u.nickname || "",
    imageUrl: typeof img === "string" ? img.replace(/^http:\/\//, "https://") : ""
  };
}
function toMultiSong(s, knownUsers) {
  if (!s || typeof s !== "object") return void 0;
  const song = optionalID(s.songId);
  if (!song) return void 0;
  const rcmdType = Number.isSafeInteger(s.rcmdType) ? s.rcmdType : 0;
  // rcmdType 3 (with an alg recommendation tag) is system-recommended; rcmdType 1/2 are user-added.
  const system = rcmdType === 3 || typeof s.alg === "string" && s.alg.length > 0 && rcmdType !== 1 && rcmdType !== 2;
  const rcmdUid = system ? "" : optionalID(s.songRcmdUid);
  const rcmdName = rcmdUid ? knownUsers?.get(rcmdUid)?.name || "" : "";
  return {
    song,
    bizId: optionalID(s.songBizId ?? s.bizId),
    ...rcmdUid ? { rcmdUid } : {},
    ...rcmdName ? { rcmdName } : {},
    ...system ? { system: true } : {}
  };
}
function fillMultiRcmd(entry, rcmdUser, expectedBizId) {
  if (!entry || entry.system || !rcmdUser) return;
  if (expectedBizId && entry.bizId && expectedBizId !== entry.bizId) return;
  if (!entry.rcmdUid) entry.rcmdUid = rcmdUser.id;
  if (!entry.rcmdName && entry.rcmdUid === rcmdUser.id && rcmdUser.name) {
    entry.rcmdName = rcmdUser.name;
  }
}
function toMultiPlayback(p, knownUsers, agg) {
  if (!p || typeof p !== "object") return void 0;
  const play = toMultiSong(p.playSong, knownUsers);
  const next = (p.nextSongs ?? []).map((item) => toMultiSong(item, knownUsers)).filter(Boolean);
  if (agg && typeof agg === "object") {
    fillMultiRcmd(play, toMultiUser(agg.playingSongRcmd), optionalID(agg.currentSongBizId));
    if (next.length > 0) {
      fillMultiRcmd(next[0], toMultiUser(agg.nextSongRcmd), optionalID(agg.nextSongBizId ?? agg.nextSongBizid));
    }
  }
  return {
    ...play ? { play } : {},
    next,
    playedMs: milliseconds(p.playedTime),
    durationMs: milliseconds(p.songDuration),
    startTime: milliseconds(p.startTime),
    version: milliseconds(p.version),
    forceSync: p.forceSync === true,
    waitCount: milliseconds(p.waitSongCount),
    likes: milliseconds(p.playingSongZanCnt)
  };
}
function toMultiState(data) {
  const snap = data?.multiLtRoomSnapshot ?? data?.multiLtRoomInfo ?? data?.multiRoomInfo;
  if (!snap?.roomId) return { status: data?.status ?? "" };
  const info = snap.multiRoomInfoDTO ?? snap.roomInfo ?? {};
  const agg = snap.multiLtRoomUserAgg ?? snap.roomUserList ?? {};
  const perm = data?.multiRoomPermission ?? {};
  // The members come as a list of the room's own, or as the aggregate's.
  const entries = Array.isArray(agg.onlineUserInfos) ? agg.onlineUserInfos : Array.isArray(snap.roomUserList) ? snap.roomUserList : [];
  const users = entries.map(toMultiUser).filter(Boolean);
  const knownUsers = new Map();
  for (const u of users) knownUsers.set(u.id, u);
  const requesters = [];
  for (const raw of [agg.playingSongRcmd, agg.nextSongRcmd]) {
    const u = toMultiUser(raw);
    if (!u) continue;
    if (!knownUsers.has(u.id)) {
      knownUsers.set(u.id, u);
      requesters.push(u);
    } else if (!knownUsers.get(u.id).name && u.name) {
      knownUsers.set(u.id, u);
      requesters.push(u);
    }
  }
  const owner = entries.find((u) => multiAllowed(u?.owner));
  const roomStatus = Number(info.roomStatus ?? 1);
  return {
    status: data?.status ?? "",
    nextAddMs: milliseconds(data?.nextAddSongDuration),
    onlineSeconds: milliseconds(data?.realOnlineTime),
    room: {
      id: roomID(snap.roomId),
      creator: optionalID(info.creatorId) || optionalID(owner?.uid ?? owner?.userId) || optionalID(info.firstUserId),
      type: info.roomType ?? "",
      closed: info.roomClosed === true || roomStatus === 2 || roomStatus === 3,
      onlineCount: Math.max(Number(agg.onlineNums ?? 0), users.length),
      users,
      ...requesters.length ? { requesters } : {},
      statusText: agg.text ?? "",
      permission: {
        // A permission the server did not give is not one: it has the last word.
        addSong: multiAllowed(perm.addSong),
        switchSong: multiAllowed(perm.switchSong),
        topSong: multiAllowed(perm.topSong),
        specialOperate: multiAllowed(perm.specialOperate)
      }
    },
    ...snap.roomPlaySongInfo ? { playback: toMultiPlayback(snap.roomPlaySongInfo, knownUsers, agg) } : {}
  };
}
async function parseMultiLink(text, call) {
  const invalid = () => fail("unavailable", "Invalid NetEase multi invitation");
  const candidate = text.match(/https?:\/\/[^\s"'<>]+/)?.[0];
  if (!candidate) throw invalid();
  let url;
  try {
    url = new URL(candidate);
  } catch {
    throw invalid();
  }
  const controller = new AbortController();
  const abort = () => controller.abort();
  const timer = setTimeout(abort, 1e4);
  call.signal.addEventListener("abort", abort);
  try {
    for (let hops = 0; ; hops++) {
      if (url.protocol !== "https:" || url.username || url.password || url.port) throw invalid();
      if (url.hostname === shareHost) break;
      if (url.hostname !== "163cn.tv" || !/^\/[\w-]+\/?$/.test(url.pathname) || hops >= 3)
        throw invalid();
      const response = await fetch(url.href, {
        credentials: "omit",
        redirect: "manual",
        signal: controller.signal
      });
      const next = response.headers.get("location");
      if (![301, 302, 303, 307, 308].includes(response.status) || !next) throw invalid();
      url = new URL(next, url);
    }
    if (!/^\/listen-together\/multishare(\/index\.html)?\/?$/.test(url.pathname)) throw invalid();
    const follow = url.searchParams.get("isFLT") === "true";
    if (follow) throw fail("followRoom", "NetEase follow-listen room");
    return {
      room: roomID(url.searchParams.get("roomId") ?? ""),
      inviter: optionalID(url.searchParams.get("inviterUid") ?? url.searchParams.get("inviterId") ?? ""),
      follow: false
    };
  } finally {
    clearTimeout(timer);
    call.signal.removeEventListener("abort", abort);
  }
}
var multiTogether = {
  status(args) {
    return withCall(args, async (call) => toMultiState(await multiCall(call, "multi/match/status/get")));
  },
  create(args) {
    return withCall(args, async (call, self) => {
      const song = id(args.song);
      const nextIds = (args.nextSongs ?? []).map(id).slice(0, 50);
      const invite = (args.invite ?? []).map(id);
      const checkToken = await multiCheckToken(call);
      const data = await multiCall(
        call,
        "multi/room/create",
        {
          type: 1,
          songId: song,
          groupIds: "[]",
          inviteUids: "[" + invite.join(",") + "]",
          from: "CREATE",
          playedTime: offsetOf(args.playedMs),
          nextSongIds: "[" + nextIds.join(",") + "]",
          checkToken
        },
        ["songId"]
      );
      if (data?.success === false) {
        if (data.failedType === "MULTI_SONG_NOT_SATISFIED" || data.failedType === "MULTI_MATCH_SONG_VALID")
          throw fail("refused", data.failedMessage || "这首歌暂不支持多人一起听，换一首试试");
        throw fail("refused", data.failedMessage || data.message || "没能建好多人房间，稍后再试");
      }
      const st = toMultiState(data);
      if (!st.room?.id) throw fail("unavailable", "Invalid NetEase multi room");
      if (!st.room.creator && self) st.room.creator = self;
      return st;
    });
  },
  parse(args) {
    return withCall(args, (call) => parseMultiLink(args.text, call), false);
  },
  link(args) {
    return withCall(
      args,
      () => {
        const q = new URLSearchParams({
          roomId: roomID(args.room),
          inviterUid: id(args.inviter),
          isFLT: "false"
        });
        return `https://${shareHost}/listen-together/multishare/?${q}`;
      },
      false
    );
  },
  join(args) {
    return withCall(args, async (call) => {
      const checkToken = await multiCheckToken(call);
      const inviter = optionalID(args.inviter);
      const data = await multiCall(call, "multi/match/ack", {
        roomId: roomID(args.room),
        checkToken,
        agree: true,
        ...inviter ? { inviterUid: inviter } : {}
      });
      if (data?.success === false)
        throw fail("refused", data.failedMessage || data.message || "加入多人房间失败");
      const st = toMultiState(data);
      if (!st.room?.id) throw fail("unavailable", "Invalid NetEase multi room");
      // A link may be forwarded by a listener who is not the room's creator.
      return st;
    });
  },
  invite(args) {
    return withCall(args, async (call) => {
      const users = (args.users ?? []).map(id);
      if (users.length === 0) return null;
      const data = await multiCall(call, "multi/invite", {
        roomId: roomID(args.room),
        groupIds: "[]",
        inviteUids: "[" + users.join(",") + "]"
      });
      const invited = data?.invitedUserIds ?? data?.inviteUids;
      if (!multiSucceeded(data, Array.isArray(invited) && users.every((uid) => invited.map(String).includes(uid))))
        throw fail("sendRejected", data?.failedMessage || data?.message || "邀请没发出去");
      return null;
    });
  },
  heartbeat(args) {
    return withCall(args, async (call) => {
      const data = await multiCall(call, "multi/match/heartbeat", {
        roomId: roomID(args.room)
      });
      const info = data?.roomInfoDTO ?? data?.roomInfo ?? {};
      const roomStatus = Number(info.roomStatus ?? 1);
      return {
        nextMs: milliseconds(Math.trunc((data?.heartBeatDuration ?? 0) * 1e3)),
        onlineSeconds: milliseconds(data?.realOnlineTime),
        nextAddMs: milliseconds(data?.nextAddSongDuration),
        closed: info.roomClosed === true || roomStatus === 2 || roomStatus === 3,
        ...data?.roomPlaySongInfo ? { playback: toMultiPlayback(data.roomPlaySongInfo) } : {}
      };
    });
  },
  operate(args) {
    return withCall(args, async (call) => {
      const op = args.op ?? {};
      const code = multiOps[op.type];
      if (!code) throw fail("unavailable", "Invalid NetEase multi song op");
      const checkToken = await multiCheckToken(call);
      const song = id(op.song);
      const bizId = optionalID(op.bizId) || "0";
      const data = await multiCall(
        call,
        "multi/match/song/operate",
        {
          roomId: roomID(args.room),
          songId: song,
          bizId,
          checkToken,
          operate: code
        },
        ["songId", "bizId"]
      );
      const playback = toMultiPlayback(data?.roomSongInfo ?? data?.roomPlaySongInfo);
      return {
        ok: multiSucceeded(data, playback?.play),
        message: data?.failedMsg ?? data?.failedMessage ?? "",
        bizId: optionalID(data?.operateSongBizId),
        nextAddMs: milliseconds(data?.nextAddSongDuration),
        ...playback ? { playback } : {}
      };
    });
  },
  leave(args) {
    return withCall(args, async (call) => {
      let data;
      try {
        data = await multiCall(call, "multi/match/exit", {
          roomId: roomID(args.room),
          exitType: "NORMAL_END"
        });
      } catch (error) {
        // A room that is already gone is one the listener has left.
        if (error?.code === "roomEnded") return null;
        throw error;
      }
      if (multiRejected(data))
        throw fail("refused", data.failedMessage || data.message || "没能退出房间");
      return null;
    });
  }
};

// src/upload.ts
var bucket = "jd-musicrep-privatecloud-audio-public";
var nosHost = "nosup-hz1.127.net";
var bitrate = "999000";
var extensions = ["mp3", "flac", "m4a", "ogg", "wav", "ape", "aac", "wma"];
function uploadOrigin(hosts) {
  for (const candidate of hosts ?? []) {
    if (candidate === "https://" + nosHost || candidate === "https://" + nosHost + "/" || candidate === "https://" + nosHost + ":443" || candidate === "https://" + nosHost + ":443/")
      return "https://" + nosHost;
  }
  throw fail("unsupported", "NetEase did not offer an approved HTTPS upload host");
}
function nosKey(key) {
  if (typeof key !== "string" || /[\\%\x00\r\n]/.test(key))
    throw fail("", "Invalid NetEase upload object");
  const parts = key.split("/");
  if (parts.some((p) => !p || p === "." || p === ".."))
    throw fail("", "Invalid NetEase upload object");
  const escaped = parts.map(
    (p) => encodeURIComponent(p).replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase()).replace(
      /%(24|26|2B|3A|3D|40)/g,
      (_m, hex) => String.fromCharCode(parseInt(hex, 16))
    )
  );
  return escaped.length === 1 ? escaped[0] : escaped[0] + "%2F" + escaped.slice(1).join("/");
}
async function hostOperation(call, run) {
  call.assertCurrent();
  try {
    const value = await run();
    call.assertCurrent();
    return value;
  } catch {
    call.assertCurrent();
    throw fail("", "NetEase upload service failed");
  }
}
function upload(args) {
  return withCall(args, async (call) => {
    const service = host.upload;
    if (!service) throw fail("unsupported", "Cloudy upload service is required");
    const { file, meta } = args;
    const { name, size, md5 } = await hostOperation(call, () => service.info(file));
    const dot = name.lastIndexOf(".");
    const ext = dot >= 0 ? name.slice(dot + 1).toLowerCase() : "";
    if (!Number.isSafeInteger(size) || size <= 0 || !/^[a-f0-9]{32}$/.test(md5) || // eslint-disable-next-line no-control-regex -- rejects control characters
    /[\\/\x00]/.test(name) || !extensions.includes(ext))
      throw fail("unavailable", "Invalid NetEase upload file");
    const filename = name.slice(0, dot).replace(/\s/g, "").replaceAll(".", "_") || "song";
    const checked = await eapi(
      "/api/cloud/upload/check",
      { bitrate, ext: "", length: size, md5, songId: "0", version: 1 },
      [],
      call,
      [],
      true
    );
    if (Number(checked?.code) !== 200 && /空间/.test((checked?.message ?? "") + (checked?.msg ?? "")))
      throw fail("cloudFull", "NetEase cloud storage is full");
    serviceStatus(checked?.code);
    const checkSong = checked.songId === "0" ? "0" : id(checked.songId);
    const alloc = await eapi(
      "/api/nos/token/alloc",
      { bucket, ext, filename, local: false, nos_product: 3, type: "audio", md5 },
      [200],
      call
    );
    const resourceId = id(alloc.result?.resourceId);
    if (checked.needUpload === true) {
      const key = nosKey(alloc.result?.objectKey ?? ""), token = alloc.result?.token;
      if (!token?.trim() || token.length > 8192 || /[\x00\r\n]/.test(token))
        throw fail("", "Invalid NetEase upload token");
      const lbs = await request(
        "https://wanproxy.127.net/lbs?version=1.0&bucketname=" + bucket,
        { credentials: "omit" },
        void 0,
        void 0,
        call
      );
      const origin = uploadOrigin(lbs?.upload);
      const url = `${origin}/${bucket}/${key}?offset=0&complete=true&version=1.0`;
      const reply = await hostOperation(
        call,
        () => service.post(file, {
          url,
          headers: {
            "x-nos-token": token,
            "Content-MD5": md5,
            "Content-Type": "audio/mpeg"
          }
        })
      );
      if (reply?.status !== 200) throw fail("", "NetEase file transfer failed");
    }
    const data2 = {
      md5,
      songid: checkSong,
      filename: name,
      song: meta?.title || filename,
      artist: meta?.artist || "\u672A\u77E5\u827A\u672F\u5BB6",
      album: meta?.album || "\u672A\u77E5\u4E13\u8F91",
      bitrate,
      resourceId
    };
    let song = "";
    for (let attempt = 1; attempt <= 6; attempt++) {
      try {
        const info = await eapi(
          "/api/upload/cloud/info/v2",
          data2,
          [200],
          call,
          ["resourceId"]
        );
        song = id(info.songId);
        break;
      } catch (error) {
        const e = error;
        if (attempt === 6 || e.serviceCode !== 409 && e.code !== "timeout") throw error;
        await wait(5e3, call);
      }
    }
    try {
      await eapi("/api/cloud/pub/v2", { songid: song }, [200, 201], call);
    } catch (error) {
      call.assertCurrent();
      const e = error;
      if (e.code === "cloudFull" || e.serviceCode !== void 0 && e.serviceCode !== 408 && e.serviceCode < 500)
        throw error;
      const page2 = await web(
        "/api/v1/cloud/get",
        { limit: 200, offset: 0 },
        "GET",
        { call }
      ).catch(() => void 0);
      if (!page2?.data?.some((item) => String(item.songId) === song))
        throw fail("publishPending", "\u53D1\u5E03\u7ED3\u679C\u5F85\u786E\u8BA4\uFF0C\u8BF7\u5148\u67E5\u770B\u4E91\u76D8");
    }
    return song;
  });
}

// src/wiki.ts
var title = (u) => u?.mainTitle?.title?.trim() || "";
var sub = (u) => u?.subTitles?.map((t) => t.title.trim()).filter(Boolean).join(" ");
var desc = (u) => u?.descriptions?.map((t) => t.description.trim()).filter(Boolean).join("\n");
var page = (songId) => eapi("/api/song/play/about/block/page", { songId });
function features(facts) {
  const f = Object.fromEntries(facts.map((t) => [t.label, t.values])), n = Number(f.BPM?.[0]);
  return {
    genres: f["\u66F2\u98CE"],
    moods: f["\u63A8\u8350\u6807\u7B7E"],
    languages: f["\u8BED\u79CD"],
    instrumental: f["\u8BED\u79CD"]?.[0] === "\u7EAF\u97F3\u4E50",
    bpm: n >= 40 && n <= 240 ? n : void 0
  };
}
function memory(r) {
  const f = r.resourceExt?.musicFirstListenDto, p = r.resourceExt?.musicTotalPlayDto;
  if (f?.date?.trim())
    return f.date.trim() + (f.season || f.period ? " \xB7 " + (f.season || "") + (f.period || "") : "");
  if (p && p.playCount > 0)
    return p.playCount + " \u6B21" + (p.text?.trim() ? " \xB7 " + p.text.trim() : "");
  return sub(r.uiElement) || desc(r.uiElement);
}
async function wiki({ id: key }) {
  const [a, b] = await Promise.allSettled([
    page(id(key)),
    eapi("/api/link/page/parent/relation/construct/info", {
      extJson: '{"states":{"playingResource":{"current":' + id(key) + ',"scene":"songWiki"}}}',
      positionCode: "songWikiMainPosition"
    })
  ]);
  if (a.status === "rejected" && b.status === "rejected") throw a.reason;
  const facts = [], awards = [], shows2 = [], albumAwards = [], moments = [], similar = [], playlists2 = [], versions = [], artists = [];
  const credits = [];
  let album2, intro = "", sheets = 0, review;
  if (a.status === "fulfilled")
    for (const block of a.value.data?.blocks || [])
      for (const c of block.creatives || []) {
        const u = c.uiElement, label = title(u), rs = c.resources || [], names = rs.map((r) => title(r.uiElement)).filter(Boolean);
        switch (block.code) {
          case "SONG_PLAY_ABOUT_SONG_BASIC": {
            switch (c.creativeType) {
              case "songAward":
                for (const r of rs)
                  if (title(r.uiElement))
                    awards.push({ title: title(r.uiElement), detail: sub(r.uiElement) });
                break;
              case "entertainment":
                shows2.push(...names);
                break;
              case "sheet":
                sheets = Math.max(
                  rs.length,
                  ...(u?.buttons || []).map((t) => Number(t.text.replace(/[个首份张]+$/, "")) || 0)
                );
                break;
              case "songComment":
                for (const r of rs) {
                  const text = desc(r.uiElement);
                  if (text) {
                    review = {
                      by: title(r.uiElement).replace(/^乐评来自/, "").trim(),
                      text
                    };
                    break;
                  }
                }
                break;
              default: {
                const values = [
                  ...(u?.textLinks || []).map((t) => t.text.trim()).filter(Boolean),
                  ...names
                ];
                if (label && values.length) facts.push({ label, values });
              }
            }
            break;
          }
          case "SONG_PLAY_ABOUT_MUSIC_MEMORY":
            if (label && !rs.length) moments.push({ title: label, detail: sub(u) });
            for (const r of rs) {
              const detail = memory(r);
              if (title(r.uiElement) && detail) moments.push({ title: title(r.uiElement), detail });
            }
            break;
          case "SONG_PLAY_ABOUT_SIMILAR_SONG":
          case "SONG_PLAY_ABOUT_RELATED_PLAYLIST":
            for (const r of rs) {
              const song = block.code.endsWith("_SONG");
              if (r.resourceType !== (song ? "SONG" : "PLAYLIST") || !/^\d+$/.test(r.resourceId) || r.resourceId === "0")
                continue;
              (song ? similar : playlists2).push({
                id: r.resourceId,
                name: title(r.uiElement),
                artist: song ? sub(r.uiElement) : void 0,
                imageUrl: r.uiElement?.images?.[0]?.imageUrl
              });
            }
        }
      }
  if (b.status === "fulfilled")
    for (const { bizCode, rnData: d } of b.value.data?.blocks || []) {
      if (!d) continue;
      switch (bizCode) {
        case "songDetailNewSongWiki": {
          if (d.albumId && d.albumId !== "0" && d.albumName)
            album2 = { id: d.albumId, name: d.albumName, imageUrl: d.coverImage };
          const rich = [], prizes = [], tv = [];
          for (const { blockCode, blockInfo: i2 } of d.blocks || []) {
            if (!i2) continue;
            if (blockCode === "wikiSubBlockSongInfoVo") intro = i2.desc?.trim();
            for (const e of i2.wikiSubElementVos || []) {
              const label = e.title?.trim(), detail = e.subTitle?.trim();
              if (!label) continue;
              const people = (e.wikiSubMetaVos || []).filter((m) => m.text?.trim()).map((m) => ({ name: m.text.trim(), id: m.id === "0" ? "" : m.id }));
              switch (blockCode) {
                case "wikiSubBlockSongInfoVo": {
                  if (!people.length) break;
                  let credit = credits.find((c) => c.role === label);
                  if (!credit) {
                    credit = { role: label, people: [] };
                    credits.push(credit);
                  }
                  for (const p of people)
                    if (!credit.people.some((q) => q.name === p.name && q.id === p.id))
                      credit.people.push(p);
                  break;
                }
                case "wikiSubBlockBaseInfoVo": {
                  const values = people.map((p) => p.name);
                  if (!values.length && e.content?.trim()) values.push(e.content.trim());
                  if (values.length) rich.push({ label, values });
                  break;
                }
                case "wikiSubBlockAwardRecordVo":
                  prizes.push({ title: label, detail });
                  break;
                case "wikiSubBlockAlbumAwardRecordVo":
                  albumAwards.push({ title: label, detail });
                  break;
                case "wikiSubBlockEntertainmentVo":
                  tv.push(label);
              }
            }
          }
          if (rich.length) facts.splice(0, facts.length, ...rich);
          if (prizes.length) awards.splice(0, awards.length, ...prizes);
          if (tv.length) shows2.splice(0, shows2.length, ...tv);
          break;
        }
        case "songWikiArtistInfo":
          for (const ar of d.artists || [])
            if (ar.artistName)
              artists.push({
                id: ar.artistId,
                name: ar.artistName,
                imageUrl: ar.artistCoverUrl,
                brief: ar.briefDesc?.trim(),
                roles: ar.artistIdentifyDto?.roleNames
              });
          break;
        case "songWikiMoreVersions":
          for (const s of d.moreVersionSongs || [])
            if (s.id && s.id !== "0" && s.name)
              versions.push({ id: s.id, name: s.name, artist: s.artistNames?.join("/") });
          break;
        case "songWikiSimPlaylist":
          if (!playlists2.length) {
            for (const p of d.simPlaylist || [])
              if (p.playlistId && p.playlistId !== "0" && p.name)
                playlists2.push({ id: p.playlistId, name: p.name, imageUrl: p.coverImgUrl });
          }
          break;
        case "songWikiSimSongs":
          if (!similar.length) {
            for (const s of d.simSongs || [])
              if (s.id && s.id !== "0" && s.name) {
                const names = (s.artists || []).map((a2) => a2.name);
                if (names.length > 3) names.splice(3, names.length, "\u7B49");
                similar.push({ id: s.id, name: s.name, artist: names.join("/") });
              }
          }
      }
    }
  return {
    album: album2,
    intro,
    credits,
    albumAwards,
    artists,
    versions,
    facts,
    awards,
    shows: shows2,
    sheets,
    review,
    memory: moments,
    similar,
    playlists: playlists2,
    features: features(facts)
  };
}
var songInfo = {
  wiki,
  async tags({ id: id2 }) {
    const genres = [], moods = [];
    for (const b of (await page(id2)).data?.blocks || [])
      if (b.code === "SONG_PLAY_ABOUT_SONG_BASIC")
        for (const c of b.creatives || []) {
          const names = (c.resources || []).map((r) => title(r.uiElement)).filter(Boolean);
          if (c.creativeType === "songTag") genres.push(...names);
          if (c.creativeType === "songBizTag") moods.push(...names);
        }
    return { genres, moods };
  },
  async choruses({ ids }) {
    const r = await web(
      "/api/song/chorus",
      { ids: "[" + ids.map(id).join() + "]" },
      "POST"
    );
    return Object.fromEntries(
      (r.chorus || []).filter((x2) => x2.startTime >= 0 && x2.endTime > x2.startTime).map((x2) => [x2.id, { start: x2.startTime, end: x2.endTime }])
    );
  },
  async redCount({ id: id2 }) {
    const { data: d } = await web(
      "/api/song/red/count",
      { songId: id2 }
    );
    return { count: d.count, description: d.countDesc };
  },
  async artistIntro({ id: id2 }) {
    const r = await eapi(
      "/api/artist/introduction",
      { id: id2 }
    );
    return {
      brief: r.briefDesc?.trim(),
      sections: (r.introduction || []).filter((s) => s.txt?.trim()).map((s) => ({ title: s.ti?.trim() || "", text: s.txt.trim() }))
    };
  }
};

// src/extensions.ts
var membership = {
  async importCookie({ text }) {
    const cookies = {};
    text = text.trim().replace(/^cookie\s*:\s*/i, "").replace(/^["\x27]+|["\x27]+$/g, "");
    if (!text.includes("=") && !/\s|;/.test(text)) cookies.MUSIC_U = text;
    else
      for (const part of text.split(/[;\r\n]/)) {
        const m = /^\s*(MUSIC_U|__csrf)\s*=\s*"?([^"\s;]+)"?\s*$/.exec(part);
        if (m) cookies[m[1]] = m[2];
      }
    if (!cookies.MUSIC_U) throw Error("sign in first");
    const generation = session.epoch;
    const { profile: p } = await web(
      "/api/nuser/account/get",
      {},
      "GET",
      {
        cookie: Object.entries(cookies).map(([k, v]) => k + "=" + v).join("; "),
        generation: -1
      }
    );
    if (!p?.userId || generation !== session.epoch) throw Error("sign in first");
    resetSession();
    save("cookies", cookies);
    const me = { id: String(p.userId), name: p.nickname, imageUrl: p.avatarUrl };
    save("account", me);
    return me;
  },
  async memberships() {
    const userId = requireAccount().id;
    const { data: d } = await eapi(
      "/api/music-vip-membership/client/vip/info",
      {
        userId
      },
      [0, 200]
    ).catch(() => web("/api/music-vip-membership/front/vip/info", { userId }));
    for (const [id2, name, color, p] of [
      ["svip", "\u9ED1\u80F6SVIP", "#ecca90", d.redplus],
      ["vip", "\u9ED1\u80F6VIP", "#2b2622", d.associator],
      ["package", "\u97F3\u4E50\u5305", "#2b2622", d.musicPackage]
    ])
      if (p && p.expireTime > (d.now || Date.now()))
        return [
          {
            id: id2,
            name,
            color,
            level: p.vipLevel || (name === "\u97F3\u4E50\u5305" ? 0 : d.redVipLevel),
            expires: p.expireTime
          }
        ];
    return [];
  }
};
function style(c) {
  return {
    id: c?.categoryId || "",
    name: c?.categoryName || "",
    tags: c?.tagVOList?.map((t) => ({ id: t.tagId, name: t.tagName, category: t.categoryId }))
  };
}
var discover = {
  daily,
  async dislike({ id: id2 }) {
    const { data: data2 } = await eapi("/api/v2/discovery/recommend/dislike", {
      resId: id2,
      resType: 4,
      sceneType: 1
    });
    return data2?.id && data2.id !== "0" ? (await hydrate([data2]))[0] : null;
  },
  async historyDates() {
    const { data: d } = await web("/api/discovery/recommend/songs/history/recent", {}, "POST");
    const dates = (d.dates || []).sort().reverse();
    return { dates, note: dates.length ? d.description : d.noHistoryMessage };
  },
  async historyDaily({ date: date2 }) {
    return hydrate(
      (await web(
        "/api/discovery/recommend/songs/history/detail",
        { date: date2 },
        "POST"
      )).data.songs
    );
  },
  async styles() {
    return ((await eapi("/api/homepage/daily/song/config/get")).data.categorys || []).map(style);
  },
  async styleDaily() {
    const { data: d } = await eapi(
      "/api/homepage/category/daily/song/list"
    );
    return { picked: style(d.tags), tracks: await hydrate(d.dailySongs) };
  },
  async saveStyleTags({ category, tags }) {
    await eapi("/api/homepage/daily/song/tag/save", {
      tags: '{"categoryId":' + id(category) + ',"tagIds":[' + tags.map(id).join(",") + "]}"
    });
  },
  async featured({ limit }) {
    return ((await web("/api/personalized/playlist", { limit })).result || []).map(toPlaylist);
  },
  async recommended() {
    return (await pickedForYou()).map(
      (p) => toPlaylist({ ...p, playCount: p.playcount ?? p.playCount })
    );
  },
  async charts() {
    return ((await web("/api/toplist/detail")).list || []).map((p) => ({
      ...toPlaylist(p),
      preview: p.tracks?.map(({ first, second }) => ({ first, second }))
    }));
  },
  async highQuality({ limit }) {
    return ((await web("/api/playlist/highquality/list", {
      cat: "\u5168\u90E8",
      limit,
      lasttime: 0
    })).playlists || []).map(toPlaylist);
  },
  async category({ category, limit }) {
    return ((await web("/api/playlist/list", {
      cat: category,
      order: "hot",
      limit,
      offset: 0,
      total: true
    })).playlists || []).map(toPlaylist);
  },
  async suggestions({ query }) {
    const { result: r } = await web("/api/search/suggest/web", { s: query });
    const valid = (a) => a.id && String(a.id) !== "0" && a.name?.trim();
    const artists = (r?.artists || []).filter(valid);
    const order = (r?.order || []).map((k) => k === "songs" ? "tracks" : k);
    if (!artists.length) {
      const found = await web(
        "/api/cloudsearch/pc",
        {
          s: query,
          type: 100,
          limit: 3,
          offset: 0,
          total: true
        },
        "GET",
        { timeout: 800 }
      ).catch(() => null);
      const candidate = found?.result?.artists?.find(valid);
      if (candidate) {
        artists.push(candidate);
        order.unshift("artists");
      }
    }
    return {
      tracks: r?.songs?.map(
        ({ id: id2, name, artists: artists2, album: album2, duration }) => toTrack({ id: id2, name, artists: artists2, album: album2, duration })
      ),
      albums: r?.albums?.map(toAlbum),
      artists: artists.map(basic),
      playlists: r?.playlists?.map(toPlaylist),
      order
    };
  }
};
var radio = {
  async fm({ mode = "" } = {}) {
    return details(
      ((await eapi("/api/v1/radio/get", { mode, limit: 3 })).data || []).map((t) => t.id)
    );
  },
  async trash({ id: id2 }) {
    await eapi("/api/radio/trash/add", { songId: id2, alg: "RT", time: "25" });
  },
  async heartMode({ song, start, playlist: playlist2 }) {
    const r = await eapi(
      "/api/playmode/intelligence/list",
      { songId: song, startMusicId: start, playlistId: playlist2, type: "fromPlayOne", count: 1 }
    );
    return hydrate((r.data || []).flatMap((d) => d.songInfo ? [d.songInfo] : []));
  }
};
async function summary(pid, fresh = false) {
  const r = await web("/api/v6/playlist/detail", {
    id: id(pid),
    n: 0,
    ...fresh ? { t: Date.now() } : {}
  });
  if (String(r.playlist?.id) !== pid) throw Error("Playlist not found");
  return toPlaylist({ ...r.playlist, tracks: void 0 });
}
var library = {
  async userPlaylists({ user }) {
    const ps = (await userPlaylists(user)).map(toPlaylist);
    return { made: ps.filter((p) => !p.saved), saved: ps.filter((p) => p.saved) };
  },
  summary: ({ id: id2 }) => summary(id2),
  async moveTracks(args) {
    const { playlist: playlist2, ids, before } = args;
    return playlistEdit(async () => {
      const epoch = session.epoch;
      requireAccount();
      const p = await summary(playlist2, true), had = p.trackIds || [];
      if (p.trackCount > had.length || session.epoch !== epoch) throw Error("Incomplete playlist");
      const present = new Set(had), selected = new Set(ids.filter((k) => present.has(k))), moved = [...selected], want = had.filter((k) => !selected.has(k));
      const at = before === "-1" ? 0 : before ? want.indexOf(before) : want.length;
      if (at < 0) throw Error("Invalid destination");
      want.splice(at, 0, ...moved);
      if (had.join() === want.join()) return had;
      await eapi("/api/playlist/manipulate/tracks", {
        op: "update",
        pid: playlist2,
        trackIds: "[" + want.map(id).join() + "]"
      });
      let got;
      for (let i2 = 0; i2 < 5; i2++) {
        if (i2) await new Promise((done) => setTimeout(done, 700));
        if (epoch !== session.epoch) break;
        const check2 = await summary(playlist2, true).catch(() => void 0);
        got = check2 && check2.trackCount <= (check2.trackIds?.length || 0) ? check2.trackIds || [] : void 0;
        if (got?.join() === want.join()) return got;
      }
      if (got && epoch === session.epoch) {
        const retained = new Set(got), lost = want.filter((key) => !retained.has(key));
        if (lost.length) await writeSongs("add", playlist2, lost);
      }
      throw Error("Playlist order could not be verified");
    });
  },
  async likedIds({ user }) {
    return ((await eapi("/api/song/like/get", { uid: user })).ids || []).map(
      String
    );
  },
  // A song whose privilege didn't come back had its access unchecked.
  details: async ({ ids }) => (await details(ids)).map((t) => ({
    ...t,
    availabilityUnknown: t.extra?.privilege ? void 0 : true
  })),
  async artistSongs({ id: id2, limit, offset }) {
    const r = await web(
      "/api/v1/artist/songs",
      { id: id2, limit, offset, order: "time" },
      "POST"
    ), songs = r.songs || [];
    return {
      tracks: await details(songs.map((t) => t.id)),
      total: r.total,
      more: !!songs.length && (r.more || offset + songs.length < r.total)
    };
  },
  artistAlbums: ({ id: id2, limit, offset }) => artistAlbums(id2, offset, limit),
  followedArtists: allFollowedArtists
};
var threads = {
  async comments({ thread, offset, limit }) {
    const r = await web("/api/v1/resource/comments/" + encodeURIComponent(thread), { offset, limit });
    return {
      comments: r.comments?.map(toComment),
      hot: offset ? void 0 : r.hotComments?.map(toComment),
      more: r.more,
      total: r.total
    };
  },
  async post({ thread, text }) {
    text = text.trim();
    if (!text) throw Error("Comment cannot be empty");
    const { comment } = await eapi("/api/resource/comments/add", {
      threadId: thread,
      content: text
    }).catch((e) => refused(e, true));
    if (!comment) throw Error("Comment not returned");
    return toComment(comment);
  },
  async delete({ thread, id: id2 }) {
    await eapi("/api/resource/comments/delete", { threadId: thread, commentId: id2 }).catch(
      (e) => refused(e, true)
    );
  },
  async like({ thread, id: id2, on }) {
    await eapi("/api/v1/comment/" + (on ? "like" : "unlike"), { threadId: thread, commentId: id2 });
  },
  async counts({ thread }) {
    if (!thread.startsWith("R_AL_3_")) throw Error("not supported by this source");
    const r = await web(
      "/api/album/detail/dynamic",
      { id: id(thread.slice(7)) }
    );
    return { saved: r.subCount, comments: r.commentCount, shares: r.shareCount };
  }
};
var podcasts = {
  async recommended() {
    return ((await web("/api/djradio/recommend/v1")).djRadios || []).map(toShow);
  },
  async hot({ limit, offset }) {
    const r = await web("/api/djradio/hot/v1", { limit, offset });
    return { shows: (r.djRadios || []).map(toShow), more: !!r.hasMore };
  },
  async created({ user }) {
    return ((await web("/api/djradio/get/byuser", { userId: user })).djRadios || []).map(
      toShow
    );
  },
  async liked({ episodes }) {
    const r = await eapi(
      "/api/resource/commentInfo/list",
      { resourceType: "1", resourceIds: "[" + episodes.map(id).join() + "]" }
    );
    return Object.fromEntries((r.data || []).map((p) => [p.resourceId, !!p.liked]));
  },
  async episodes({ show: s, limit, offset }) {
    const r = await show({ id: s, limit, offset });
    return { tracks: r.episodes, more: r.more, total: r.show.episodeCount };
  }
};
var cloudy = {
  messages,
  together,
  multiTogether,
  recognize,
  membership,
  discover,
  radio,
  library,
  threads,
  songInfo,
  podcasts,
  social,
  cloud: { ...drive, lyrics: cloudLyrics, upload },
  scrobble,
  listening,
  download: { stream }
};
export {
  account,
  addToPlaylist,
  album,
  artist,
  browse,
  cloudy,
  comments,
  createPlaylist,
  deletePlaylist,
  followArtist,
  home,
  isLiked,
  like,
  likeComment,
  likeEpisode,
  liked,
  lyrics,
  movePlaylistTrack,
  played,
  playlist,
  playlists,
  postComment,
  recent,
  removeFromPlaylist,
  renamePlaylist,
  saveAlbum,
  savePlaylist,
  savedAlbums,
  search,
  setSetting,
  show,
  shows,
  signIn,
  signOut,
  stationNext,
  stations,
  stream,
  subscribeShow,
  suggest
};
