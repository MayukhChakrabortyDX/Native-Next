// Native Next — Next.js 16 Server APIs (`next/server`, `next/headers`, `next/navigation`, `next/cache`)
// Used inside Vercel Serverless / Edge `.func` bundles (API routes, Server Actions, SSR, middleware).
// Built purely on native Web Request / Response / Headers / URL.

export class NextRequest extends Request {
  constructor(input, init) {
    super(input, init);
    const parsed = new URL(this.url, "http://localhost");
    this.nextUrl = parsed;
    const parseCookies = () => {
      const raw = this.headers.get("cookie") || "";
      const map = new Map();
      const list = [];
      for (const p of raw.split(";")) {
        const i = p.indexOf("=");
        if (i > 0) {
          const k = p.slice(0, i).trim();
          const v = safeDecode(p.slice(i + 1).trim());
          map.set(k, v);
          const existing = list.find((c) => c.name === k);
          if (existing) existing.value = v;
          else list.push({ name: k, value: v });
        }
      }
      return { map, list };
    };
    const writeCookies = (list) => {
      if (list.length === 0) {
        this.headers.delete("cookie");
      } else {
        this.headers.set(
          "cookie",
          list.map((c) => `${c.name}=${encodeURIComponent(c.value)}`).join("; ")
        );
      }
    };
    const cookieApi = {
      get: (name) => {
        const { map } = parseCookies();
        return map.has(name) ? { name, value: map.get(name) } : undefined;
      },
      has: (name) => parseCookies().map.has(name),
      getAll: () => parseCookies().list.slice(),
      set: (name, value) => {
        const k = typeof name === "object" && name !== null ? String(name.name) : String(name);
        const v = typeof name === "object" && name !== null ? String(name.value ?? "") : String(value ?? "");
        const { list } = parseCookies();
        const existing = list.find((c) => c.name === k);
        if (existing) existing.value = v;
        else list.push({ name: k, value: v });
        writeCookies(list);
        return cookieApi;
      },
      delete: (name) => {
        const names = Array.isArray(name)
          ? name.map((n) => (typeof n === "object" && n !== null ? String(n.name) : String(n)))
          : [typeof name === "object" && name !== null ? String(name.name) : String(name)];
        const { map, list } = parseCookies();
        let changed = false;
        for (const k of names) {
          if (map.delete(k)) changed = true;
        }
        if (changed) {
          writeCookies(list.filter((c) => map.has(c.name)));
        }
        return changed;
      },
    };
    this.cookies = cookieApi;
  }
}

export class NextResponse extends Response {
  constructor(body, init) {
    super(body, init);
    this.cookies = {
      set: (name, value, opts = {}) => {
        let str = `${name}=${encodeURIComponent(value)}`;
        if (opts.path) str += `; Path=${opts.path}`;
        if (opts.httpOnly) str += `; HttpOnly`;
        if (opts.secure) str += `; Secure`;
        if (opts.sameSite) str += `; SameSite=${opts.sameSite}`;
        if (opts.maxAge != null) str += `; Max-Age=${opts.maxAge}`;
        this.headers.append("Set-Cookie", str);
        return this;
      },
      delete: (name) => {
        this.headers.append("Set-Cookie", `${name}=; Max-Age=0; Path=/`);
        return this;
      },
    };
  }

  static json(data, init = {}) {
    const headers = new Headers(init.headers);
    if (!headers.has("content-type")) headers.set("content-type", "application/json");
    return new NextResponse(JSON.stringify(data), { ...init, headers });
  }

  static redirect(url, init = 307) {
    const status = typeof init === "number" ? init : init.status || 307;
    const headers = new Headers(typeof init === "object" ? init.headers : undefined);
    headers.set("Location", String(url));
    return new NextResponse(null, { status, headers });
  }

  static rewrite(url, init = {}) {
    const headers = new Headers(init.headers);
    headers.set("x-middleware-rewrite", String(url));
    return new NextResponse(null, { status: 200, headers });
  }

  static next(init = {}) {
    const headers = new Headers(init.headers);
    if (init && init.request && init.request.headers) {
      const reqHeaders = new Headers(init.request.headers);
      const overrideNames = [];
      reqHeaders.forEach((value, key) => {
        const lower = key.toLowerCase();
        overrideNames.push(lower);
        headers.set(`x-middleware-request-${lower}`, value);
      });
      if (overrideNames.length > 0) {
        headers.set("x-middleware-override-headers", overrideNames.join(","));
      }
    }
    headers.set("x-middleware-next", "1");
    return new NextResponse(null, { status: 200, headers });
  }
}

export function after(fn) {
  if (typeof fn === "function") Promise.resolve().then(fn);
}

export function connection() {
  return Promise.resolve();
}

export function forbidden() {
  const err = new Error("NEXT_HTTP_ERROR_FALLBACK;403");
  err.status = 403;
  throw err;
}

export function unauthorized() {
  const err = new Error("NEXT_HTTP_ERROR_FALLBACK;401");
  err.status = 401;
  throw err;
}

export function usePathname() { return "/"; }
export function useSearchParams() { return new URLSearchParams(); }
export function useParams() { return {}; }
export function useRouter() {
  return { push() {}, replace() {}, back() {}, forward() {}, refresh() {}, prefetch() {} };
}

export function userAgent(req) {
  const ua = req?.headers?.get?.("user-agent") || "";
  return { ua, isBot: /bot|crawl|spider/i.test(ua) };
}

export class RedirectError extends Error {
  constructor(url, status = 307) {
    super(`NEXT_REDIRECT:${url}`);
    this.url = url;
    this.status = status;
  }
}

export class NotFoundError extends Error {
  constructor() {
    super("NEXT_HTTP_ERROR_FALLBACK;404");
    this.status = 404;
  }
}

export function redirect(url) {
  throw new RedirectError(url, 307);
}

export function permanentRedirect(url) {
  throw new RedirectError(url, 308);
}

export function notFound() {
  throw new NotFoundError();
}

function safeDecode(v) {
  try { return decodeURIComponent(v); } catch { return v; }
}

function serializeCookie(name, value, opts = {}) {
  let str = `${name}=${encodeURIComponent(value)}`;
  if (opts.path) str += `; Path=${opts.path}`;
  else str += `; Path=/`;
  if (opts.domain) str += `; Domain=${opts.domain}`;
  if (opts.httpOnly) str += `; HttpOnly`;
  if (opts.secure) str += `; Secure`;
  if (opts.sameSite) str += `; SameSite=${opts.sameSite}`;
  if (opts.maxAge != null) str += `; Max-Age=${opts.maxAge}`;
  if (opts.expires instanceof Date) str += `; Expires=${opts.expires.toUTCString()}`;
  return str;
}

export async function cookies(req) {
  const store = globalThis.__nnReqStore?.getStore?.();
  const activeReq = req || store?.req;
  const header = activeReq?.headers?.get?.("cookie") ?? activeReq?.headers?.cookie ?? "";
  const map = new Map();
  header.split(";").forEach((pair) => {
    const idx = pair.indexOf("=");
    if (idx > 0) map.set(pair.slice(0, idx).trim(), safeDecode(pair.slice(idx + 1).trim()));
  });
  return {
    get: (name) => (map.has(name) ? { name, value: map.get(name) } : undefined),
    has: (name) => map.has(name),
    getAll: () => Array.from(map.entries()).map(([name, value]) => ({ name, value })),
    set: (name, value, opts = {}) => {
      if (typeof name === "object" && name !== null) {
        opts = name;
        value = name.value;
        name = name.name;
      }
      map.set(name, String(value));
      if (store?.setCookies) store.setCookies.push(serializeCookie(name, String(value), opts));
    },
    delete: (name) => {
      const key = typeof name === "object" && name !== null ? name.name : name;
      map.delete(key);
      if (store?.setCookies) store.setCookies.push(`${key}=; Max-Age=0; Path=/`);
    },
  };
}

export async function headers(req) {
  const store = globalThis.__nnReqStore?.getStore?.();
  const activeReq = req || store?.req;
  return new Headers(activeReq?.headers || {});
}

export async function draftMode() {
  return {
    isEnabled: false,
    enable() {},
    disable() {},
  };
}

// Explicit Next.js 16 Cache APIs (`'use cache'`, `cacheLife`, `cacheTag`, `updateTag`, `revalidateTag`, `revalidatePath`)
const _cache = new Map();
const _tags = new Map();
const _cacheScopeStack = [];

const CACHE_LIFE_PROFILES = {
  default: { stale: 300, revalidate: 900, expire: 4294967294 },
  seconds: { stale: 30, revalidate: 1, expire: 60 },
  minutes: { stale: 300, revalidate: 60, expire: 3600 },
  hours: { stale: 300, revalidate: 3600, expire: 86400 },
  days: { stale: 300, revalidate: 86400, expire: 604800 },
  weeks: { stale: 300, revalidate: 604800, expire: 2592000 },
  max: { stale: 300, revalidate: 2592000, expire: 4294967294 },
};

export function cacheLife(profile) {
  const scope = _cacheScopeStack[_cacheScopeStack.length - 1];
  if (!scope) return;
  if (typeof profile === "string") {
    const p = CACHE_LIFE_PROFILES[profile] || CACHE_LIFE_PROFILES.default;
    scope.revalidate = p.revalidate;
    scope.expire = p.expire;
  } else if (profile && typeof profile === "object") {
    if (typeof profile.revalidate === "number") scope.revalidate = profile.revalidate;
    if (typeof profile.expire === "number") scope.expire = profile.expire;
  }
}

export function cacheTag(...tags) {
  const scope = _cacheScopeStack[_cacheScopeStack.length - 1];
  if (scope) {
    for (const t of tags) {
      if (typeof t === "string" && t) scope.tags.add(t);
    }
  }
  return tags;
}

export function revalidateTag(tag) {
  const keys = _tags.get(tag);
  if (!keys) return;
  for (const k of keys) _cache.delete(k);
  _tags.delete(tag);
}

export function updateTag(tag) {
  revalidateTag(tag);
}

export function revalidatePath(path) {
  for (const k of Array.from(_cache.keys())) {
    if (k.startsWith(path)) _cache.delete(k);
  }
}

export function __nnUseCache(cacheId, fn) {
  return async (...args) => {
    const key = `${cacheId}:${JSON.stringify(args)}`;
    const hit = _cache.get(key);
    if (hit && (!hit.exp || hit.exp > Date.now())) {
      return hit.val;
    }
    const scope = { tags: new Set(), revalidate: 900, expire: 0 };
    _cacheScopeStack.push(scope);
    let val;
    try {
      val = await fn(...args);
    } finally {
      _cacheScopeStack.pop();
    }
    const ttlSec = scope.revalidate > 0 ? scope.revalidate : scope.expire;
    _cache.set(key, { val, exp: ttlSec > 0 ? Date.now() + ttlSec * 1000 : 0 });
    for (const t of scope.tags) {
      if (!_tags.has(t)) _tags.set(t, new Set());
      _tags.get(t).add(key);
    }
    return val;
  };
}

export function unstable_cache(fn, keyParts = [], opts = {}) {
  return async (...args) => {
    const key = JSON.stringify([keyParts, args]);
    const hit = _cache.get(key);
    if (hit && (!hit.exp || hit.exp > Date.now())) return hit.val;
    const val = await fn(...args);
    _cache.set(key, { val, exp: opts.revalidate ? Date.now() + opts.revalidate * 1000 : 0 });
    if (Array.isArray(opts.tags)) {
      for (const t of opts.tags) {
        if (!_tags.has(t)) _tags.set(t, new Set());
        _tags.get(t).add(key);
      }
    }
    return val;
  };
}
