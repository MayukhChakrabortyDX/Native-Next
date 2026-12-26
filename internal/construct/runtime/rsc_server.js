// Native Next — Zero-Dependency React 19 RSC Server Renderer (Node 22 / Bun / Deno)
// Executes Server Components exclusively on the server, emits `<nn-island>` placeholders
// for `"use client"` boundaries, and streams settled Promise props across the boundary.

import { AsyncLocalStorage } from "node:async_hooks";
import { createHmac, randomBytes, timingSafeEqual } from "node:crypto";

const _cacheALS = new AsyncLocalStorage();
const _ACTION_SECRET = process.env.NN_ACTION_SECRET || randomBytes(32).toString("hex");
function _signBound(id, bound) {
  return createHmac("sha256", _ACTION_SECRET).update(id + ":" + JSON.stringify(bound || [])).digest("base64url");
}
export function __nnVerifyActionBound(id, bound, sig) {
  if (!sig || typeof sig !== "string") return false;
  const expected = _signBound(id, bound);
  const a = Buffer.from(sig);
  const b = Buffer.from(expected);
  return a.length === b.length && timingSafeEqual(a, b);
}
const _NEG_ZERO = Symbol("neg0");
const _MEMO_SENTINEL = Symbol.for("react.memo_cache_sentinel");

const VOID_TAGS = new Set([
  "area", "base", "br", "col", "embed", "hr", "img", "input",
  "link", "meta", "param", "source", "track", "wbr",
]);

const UNITLESS_STYLES = /^(opacity|zIndex|fontWeight|lineHeight|flex|flexGrow|flexShrink|order|scale|columnCount|fillOpacity|strokeOpacity|zoom)$/;

function escHTML(s) {
  return String(s)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function escAttr(s) {
  return escHTML(s).replace(/"/g, "&quot;");
}

function safeJSON(val) {
  return JSON.stringify(val)
    .replace(/</g, "\\u003c")
    .replace(/>/g, "\\u003e")
    .replace(/&/g, "\\u0026")
    .replace(/\u2028/g, "\\u2028")
    .replace(/\u2029/g, "\\u2029");
}

function formatStyle(obj) {
  if (typeof obj === "string") return obj;
  if (!obj || typeof obj !== "object") return "";
  let out = "";
  for (const k in obj) {
    const v = obj[k];
    if (v == null || v === false) continue;
    const cssKey = k.startsWith("--") ? k : k.replace(/[A-Z]/g, (m) => "-" + m.toLowerCase());
    const cssVal = typeof v === "number" && v !== 0 && !UNITLESS_STYLES.test(k) ? `${v}px` : String(v);
    out += `${cssKey}:${cssVal};`;
  }
  return out;
}

export function Fragment(props) {
  return props ? props.children : null;
}

export function createElement(type, props, ...children) {
  const p = props ? { ...props } : {};
  if (children.length === 1) p.children = children[0];
  else if (children.length > 1) p.children = children;
  return { $$rsc: true, type, props: p };
}

export function jsx(type, props) {
  return { $$rsc: true, type, props: props || {} };
}

export const jsxs = jsx;
export const jsxDEV = jsx;

export function Suspense(props) {
  return props ? props.children : null;
}

export function Activity(props) {
  if (props && props.mode === "hidden") return null;
  return props ? props.children : null;
}

export function ViewTransition(props) {
  return props ? props.children : null;
}

export function addTransitionType() {}

export function createContext(defaultValue) {
  const ctx = {
    _value: defaultValue,
    Provider(props) {
      const prev = ctx._value;
      ctx._value = props && "value" in props ? props.value : defaultValue;
      try {
        return props ? props.children : null;
      } finally {
        ctx._value = prev;
      }
    },
  };
  return ctx;
}

export function use(resource) {
  if (resource && typeof resource.then === "function") return resource;
  if (resource && "_value" in resource) return resource._value;
  return resource;
}

export function cacheSignal() {
  const store = _cacheALS.getStore();
  return store ? store.ac.signal : null;
}

export function cache(fn) {
  return function cachedFn() {
    const store = _cacheALS.getStore();
    if (!store) return fn.apply(this, arguments);
    let node = store.map.get(fn);
    if (!node) {
      node = { s: 0, v: undefined, o: null, p: null };
      store.map.set(fn, node);
    }
    for (let i = 0; i < arguments.length; i++) {
      const arg = arguments[i];
      if ((typeof arg === "object" && arg !== null) || typeof arg === "function") {
        let m = node.o;
        if (!m) { m = new WeakMap(); node.o = m; }
        let next = m.get(arg);
        if (!next) { next = { s: 0, v: undefined, o: null, p: null }; m.set(arg, next); }
        node = next;
      } else {
        const key = Object.is(arg, -0) ? _NEG_ZERO : arg;
        let m = node.p;
        if (!m) { m = new Map(); node.p = m; }
        let next = m.get(key);
        if (!next) { next = { s: 0, v: undefined, o: null, p: null }; m.set(key, next); }
        node = next;
      }
    }
    if (node.s === 1) return node.v;
    if (node.s === 2) throw node.v;
    try {
      const res = fn.apply(this, arguments);
      node.s = 1;
      node.v = res;
      return res;
    } catch (err) {
      node.s = 2;
      node.v = err;
      throw err;
    }
  };
}

export function captureOwnerStack() {
  return null;
}

export function c(size) {
  const arr = new Array(size);
  for (let i = 0; i < size; i++) arr[i] = _MEMO_SENTINEL;
  return arr;
}

export function memo(c) { return c; }
export function forwardRef(fn) { return (p) => fn(p || {}, p?.ref || null); }
export function lazy(loader) {
  return async (props) => {
    const mod = await loader();
    const Comp = mod.default || mod;
    return createElement(Comp, props);
  };
}

export const Children = {
  toArray(c) { return c == null ? [] : Array.isArray(c) ? c.flat() : [c]; },
  map(c, fn) { return Children.toArray(c).map(fn); },
  forEach(c, fn) { Children.toArray(c).forEach(fn); },
  count(c) { return Children.toArray(c).length; },
  only(c) { return c; },
};

export function isValidElement(x) {
  return Boolean(x && typeof x === "object" && x.$$rsc);
}

export function cloneElement(el, props, ...children) {
  if (!el || typeof el !== "object") return el;
  const merged = { ...(el.props || {}), ...(props || {}) };
  if (children.length === 1) merged.children = children[0];
  else if (children.length > 1) merged.children = children;
  return { ...el, props: merged };
}

// Standard React 19 SSR hook & class exports so shared barrel UI packages (e.g. @atomity/ui,
// Radix UI, framer-motion) imported from Server Components bundle and render cleanly on SSR.
let _ssrId = 0;
export const version = "19.0.0";
export const StrictMode = Fragment;
export const Profiler = Fragment;
export function createRef() { return { current: null }; }
export function useState(init) { return [typeof init === "function" ? init() : init, () => {}]; }
export function useReducer(_r, init, initFn) { return [typeof initFn === "function" ? initFn(init) : init, () => {}]; }
export function useRef(init) { return { current: init }; }
export function useMemo(fn) { return typeof fn === "function" ? fn() : undefined; }
export function useCallback(fn) { return fn; }
export function useEffect() {}
export function useLayoutEffect() {}
export function useInsertionEffect() {}
export function useEffectEvent(fn) { return fn; }
export function useSyncExternalStore(_sub, getSnap, getServerSnap) {
  if (typeof getServerSnap === "function") return getServerSnap();
  return typeof getSnap === "function" ? getSnap() : undefined;
}
export function useId() { return `_r_${(_ssrId++).toString(32)}_`; }
export function useContext(ctx) { return ctx && "_value" in ctx ? ctx._value : undefined; }
export function useTransition() { return [false, (fn) => { if (typeof fn === "function") fn(); }]; }
export function useDeferredValue(v, initialValue) { return arguments.length > 1 ? initialValue : v; }
export function useDebugValue() {}
export function useImperativeHandle() {}
export function useOptimistic(v) { return [v, () => {}]; }
export function useActionState(_a, init) { return [init, async () => {}, false]; }
export function useFormStatus() { return { pending: false, data: null, method: null, action: null }; }
export function requestFormReset() {}

function _pushHeadTag(key, html) {
  const store = _cacheALS.getStore();
  if (!store) return;
  if (!store.headSeen) store.headSeen = new Set();
  if (!store.headTags) store.headTags = [];
  if (store.headSeen.has(key)) return;
  store.headSeen.add(key);
  store.headTags.push(html);
}

export function prefetchDNS(href) {
  if (!href) return;
  _pushHeadTag("dns-prefetch|" + href, `<link rel="dns-prefetch" href="${escAttr(href)}">`);
}
export function preconnect(href, opts) {
  if (!href) return;
  const co = opts && opts.crossOrigin != null ? ` crossorigin="${escAttr(opts.crossOrigin)}"` : "";
  _pushHeadTag("preconnect|" + href, `<link rel="preconnect" href="${escAttr(href)}"${co}>`);
}
export function preload(href, opts) {
  if (!href) return;
  const asAttr = opts && opts.as ? ` as="${escAttr(opts.as)}"` : "";
  const co = opts && opts.crossOrigin != null ? ` crossorigin="${escAttr(opts.crossOrigin)}"` : "";
  const fp = opts && opts.fetchPriority ? ` fetchpriority="${escAttr(opts.fetchPriority)}"` : "";
  const tp = opts && opts.type ? ` type="${escAttr(opts.type)}"` : "";
  _pushHeadTag(`preload|${href}|${opts?.as || ""}`, `<link rel="preload" href="${escAttr(href)}"${asAttr}${co}${fp}${tp}>`);
}
export function preloadModule(href, opts) {
  if (!href) return;
  const co = opts && opts.crossOrigin != null ? ` crossorigin="${escAttr(opts.crossOrigin)}"` : "";
  _pushHeadTag("modulepreload|" + href, `<link rel="modulepreload" href="${escAttr(href)}"${co}>`);
}
export function preinit(href, opts) {
  if (!href || !opts) return;
  if (opts.as === "style") {
    _pushHeadTag("style|" + href, `<link rel="stylesheet" href="${escAttr(href)}">`);
  } else if (opts.as === "script") {
    _pushHeadTag("script|" + href, `<script async src="${escAttr(href)}"></script>`);
  }
}
export function preinitModule(href) {
  if (!href) return;
  _pushHeadTag("modscript|" + href, `<script type="module" async src="${escAttr(href)}"></script>`);
}
export function startTransition(fn) { if (typeof fn === "function") fn(); }
export function flushSync(fn) { return typeof fn === "function" ? fn() : undefined; }
export function unstable_batchedUpdates(fn) { return typeof fn === "function" ? fn() : undefined; }
export function createPortal(children) { return children; }
export class Component {
  constructor(props) { this.props = props || {}; this.state = {}; }
  setState() {}
  forceUpdate() {}
  render() { return null; }
}
export class PureComponent extends Component {}

// Server-side Next.js component & font shims for RSC bundles (zero DOM dependency).
export function Link(props = {}) {
  const { href, replace, prefetch, scroll, children, ...rest } = props || {};
  return createElement("a", { href: href || "", ...rest }, children);
}
export function Image(props = {}) {
  const {
    src, alt, width, height, fill, loader, quality, priority, loading,
    placeholder, blurDataURL, unoptimized, overrideSrc, onLoadingComplete,
    style, ...rest
  } = props || {};
  const srcObj = src && typeof src === "object" ? src : null;
  const url = typeof src === "string" ? src : (srcObj && srcObj.src) || "";
  const imgProps = {
    src: url,
    alt: alt || "",
    loading: loading || (priority ? "eager" : "lazy"),
    decoding: "async",
    ...rest,
  };
  if (priority) imgProps.fetchPriority = "high";
  if (fill) {
    imgProps.style = {
      position: "absolute",
      height: "100%",
      width: "100%",
      inset: "0px",
      color: "transparent",
      ...(style && typeof style === "object" ? style : {}),
    };
  } else {
    const w = width != null ? width : srcObj?.width;
    const h = height != null ? height : srcObj?.height;
    if (w != null) imgProps.width = w;
    if (h != null) imgProps.height = h;
    if (style != null) imgProps.style = style;
  }
  return createElement("img", imgProps);
}
function _fontKey(opts) {
  if (opts && opts.variable) {
    return String(opts.variable).replace(/^--/, "").replace(/[^a-zA-Z0-9_]/g, "_");
  }
  const first = Array.isArray(opts?.src) ? opts.src[0]?.path : opts?.src;
  if (first) {
    const base = String(first).split(/[\\/]/).pop().replace(/\.[^.]+$/, "");
    return base.replace(/[^a-zA-Z0-9_]/g, "_");
  }
  return "local";
}
export function localFont(opts = {}) {
  const key = _fontKey(opts);
  const family = `__nn_font_${key}`;
  const fallback = Array.isArray(opts.fallback) && opts.fallback.length
    ? opts.fallback.join(", ")
    : (typeof opts.adjustFontFallback === "string" && opts.adjustFontFallback
        ? `'${opts.adjustFontFallback}', serif`
        : "system-ui, sans-serif");
  return {
    className: `__nn_cls_${key}`,
    variable: `__nn_var_${key}`,
    style: { fontFamily: `'${family}', ${fallback}` },
  };
}
const _ssgGoogleFonts = new Map();
export function googleFont(opts = {}) {
  const family = opts && opts.family ? String(opts.family) : "";
  const res = localFont(opts);
  if (family) {
    const key = _fontKey(opts);
    const varName = opts.variable ? String(opts.variable) : "";
    const weights = Array.isArray(opts.weight) ? opts.weight.join(";") : (opts.weight ? String(opts.weight) : "400;500;600;700");
    const href = `https://fonts.googleapis.com/css2?family=${encodeURIComponent(family).replace(/%20/g, "+")}:wght@${weights}&display=${opts.display || "swap"}`;
    const css = varName
      ? `.__nn_var_${key}{${varName}:'${family}',system-ui,sans-serif;}.__nn_cls_${key}{font-family:'${family}',system-ui,sans-serif;}`
      : `.__nn_cls_${key}{font-family:'${family}',system-ui,sans-serif;}`;
    _ssgGoogleFonts.set(key, { href, css });
    return {
      className: `__nn_cls_${key}`,
      variable: `__nn_var_${key}`,
      style: { fontFamily: `'${family}', system-ui, sans-serif` },
    };
  }
  return res;
}
export function Script() { return null; }
export function dynamic(loader) { return lazy(loader); }

let _ssgPathname = "/";
export function __setSsgPathname(p) { _ssgPathname = p || "/"; }
export function usePathname() { return _ssgPathname; }
export function useSearchParams() { return new URLSearchParams(); }
export function useParams() { return {}; }
export function useSelectedLayoutSegments() { return (_ssgPathname || "/").split("/").filter(Boolean); }
export function useSelectedLayoutSegment() { const s = useSelectedLayoutSegments(); return s.length ? s[0] : null; }
export function useRouter() {
  return { push() {}, replace() {}, back() {}, forward() {}, refresh() {}, prefetch() {} };
}
export function useServerInsertedHTML() {}
export function redirect(url, type = "replace") {
  const err = new Error(`NEXT_REDIRECT:${type}:${url}`);
  err.url = url;
  err.status = 307;
  throw err;
}
export function permanentRedirect(url) {
  const err = new Error(`NEXT_REDIRECT:replace:${url}`);
  err.url = url;
  err.status = 308;
  throw err;
}
export function notFound() {
  const err = new Error("NEXT_HTTP_ERROR_FALLBACK;404");
  err.status = 404;
  throw err;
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

// Static SSG client island wrapper: renders the component's FULL initial raw HTML at compile time
// wrapped in `<nn-h style="display:contents" data-id="..." ...>` so the browser paints complete
// HTML immediately and client hydration attaches in-place via `querySelectorAll("nn-h")`.
export function __nnStaticIsland(id, exportName, RealComp) {
  if (typeof RealComp !== "function") return RealComp;
  const wrapped = (props) => ({
    $$ssgIsland: true,
    id,
    exportName: exportName || "default",
    Comp: RealComp,
    props: props || {},
  });
  wrapped.__nnStaticIslandId = id;
  wrapped.__nnStaticIslandExport = exportName || "default";
  wrapped.__nnStaticIslandComp = RealComp;
  return wrapped;
}

export default {
  version, Fragment, StrictMode, Profiler, createElement, jsx, jsxs, jsxDEV, Suspense, Activity, createContext, createRef,
  use, cache, cacheSignal, captureOwnerStack, c, memo, forwardRef, lazy, Children, isValidElement, cloneElement, Component, PureComponent,
  useState, useReducer, useRef, useMemo, useCallback, useEffect, useLayoutEffect, useInsertionEffect,
  useEffectEvent, useSyncExternalStore, useId, useContext, useTransition, useDeferredValue, useDebugValue,
  useImperativeHandle, useOptimistic, useActionState, useFormStatus, requestFormReset,
  prefetchDNS, preconnect, preload, preloadModule, preinit, preinitModule, startTransition, flushSync,
  unstable_batchedUpdates, createPortal, renderToString, renderToStaticMarkup, renderToReadableStream, prerender,
  resume, resumeAndPrerender, __nnServerAction, __nnVerifyActionBound,
};

export function renderToString(node) {
  // Synchronous HTML serialization for `react-dom/server` callers (e.g. ProseMirror/diffview).
  const walk = (n) => {
    if (n == null || typeof n === "boolean") return "";
    if (typeof n === "string" || typeof n === "number") return escHTML(n);
    if (Array.isArray(n)) return n.map(walk).join("");
    if (typeof n !== "object" || !n.$$rsc) return "";
    const { type, props } = n;
    if (type === Fragment || type === Suspense) return walk(props ? props.children : null);
    if (typeof type === "function") return walk(type(props || {}));
    if (typeof type === "string") {
      const attrs = renderTagAttrs(props || {});
      if (VOID_TAGS.has(type.toLowerCase())) return `<${type}${attrs}>`;
      const inner = props && props.dangerouslySetInnerHTML && props.dangerouslySetInnerHTML.__html != null
        ? String(props.dangerouslySetInnerHTML.__html)
        : walk(props ? props.children : null);
      return `<${type}${attrs}>${inner}</${type}>`;
    }
    return "";
  };
  return walk(node);
}

export function renderToStaticMarkup(node) {
  return renderToString(node);
}

// Standard React 19 `react-dom/server` Web Stream renderer.
export async function renderToReadableStream(reactNode, options = {}) {
  const ac = new AbortController();
  if (options.signal) {
    if (options.signal.aborted) ac.abort();
    else options.signal.addEventListener("abort", () => ac.abort(), { once: true });
  }
  const store = { map: new WeakMap(), ac };
  let html = "";
  try {
    html = await _cacheALS.run(store, async () => {
      const ctx = { nextPromiseId: 0, pending: [], htmlProps: null, bodyProps: null };
      let out = await renderNode(reactNode, ctx);
      if (ctx.pending.length > 0) {
        await Promise.allSettled(ctx.pending.map((p) => p.promise));
      }
      if (Array.isArray(options.bootstrapScripts)) {
        for (const s of options.bootstrapScripts) out += `<script src="${escAttr(s)}" async=""></script>`;
      }
      if (Array.isArray(options.bootstrapModules)) {
        for (const s of options.bootstrapModules) out += `<script type="module" src="${escAttr(s)}" async=""></script>`;
      }
      return out;
    });
  } catch (err) {
    if (typeof options.onError === "function") options.onError(err);
    throw err;
  } finally {
    ac.abort();
  }
  const encoder = new TextEncoder();
  const stream = new ReadableStream({
    start(controller) {
      controller.enqueue(encoder.encode(html));
      controller.close();
    },
  });
  stream.allReady = Promise.resolve();
  return stream;
}

// Standard React 19 `react-dom/static` prerender & React 19.2 PPR resume APIs.
export async function prerender(reactNode, options = {}) {
  const prelude = await renderToReadableStream(reactNode, options);
  return { prelude, postponed: null };
}

export async function resume(reactNode, _postponed, options = {}) {
  return renderToReadableStream(reactNode, options);
}

export async function resumeAndPrerender(reactNode, _postponed, options = {}) {
  return prerender(reactNode, options);
}

// Server Action reference wrapper for inline `'use server'` bound closures.
export function __nnServerAction(id, boundArgs = [], impl = null) {
  const fn = (...args) => (typeof impl === "function" ? impl(...boundArgs, ...args) : undefined);
  fn.$$nnActionId = id;
  fn.$$nnBoundArgs = boundArgs;
  return fn;
}

// Client island boundary marker created by Layer 4's rscClientBoundaryPlugin.
export function __nnIsland(id, exportName) {
  const stub = (props) => ({
    $$rscIsland: true,
    id,
    exportName: exportName || "default",
    props: props || {},
  });
  stub.__nnIslandId = id;
  stub.__nnIslandExport = exportName || "default";
  return stub;
}

function serializePropValue(val, ctx, depth = 0) {
  if (depth > 20 || val === undefined || typeof val === "symbol") {
    return undefined;
  }
  if (typeof val === "function") {
    if (val.$$nnActionId) {
      const bound = serializePropValue(val.$$nnBoundArgs || [], ctx, depth + 1) || [];
      return {
        $nnType: "action",
        id: val.$$nnActionId,
        bound,
        sig: _signBound(val.$$nnActionId, bound),
      };
    }
    return undefined;
  }
  if (typeof val === "bigint") {
    return { $nnType: "bigint", v: val.toString() };
  }
  if (val === null || typeof val === "string" || typeof val === "number" || typeof val === "boolean") {
    return val;
  }
  if (val instanceof Date) {
    return { $nnType: "date", v: val.toISOString() };
  }
  if (val instanceof Map) {
    return {
      $nnType: "map",
      v: Array.from(val.entries()).map(([k, v]) => [
        serializePropValue(k, ctx, depth + 1),
        serializePropValue(v, ctx, depth + 1),
      ]),
    };
  }
  if (val instanceof Set) {
    return {
      $nnType: "set",
      v: Array.from(val.values()).map((v) => serializePropValue(v, ctx, depth + 1)),
    };
  }
  if (val instanceof RegExp) {
    return { $nnType: "regexp", s: val.source, f: val.flags };
  }
  if (typeof URL !== "undefined" && val instanceof URL) {
    return { $nnType: "url", v: val.href };
  }
  if (typeof val === "object" && typeof val.then === "function") {
    const pid = ctx.nextPromiseId++;
    ctx.pending.push({ id: pid, promise: val });
    return { $nnPromise: pid };
  }
  if (Array.isArray(val)) {
    return val.map((item) => {
      const s = serializePropValue(item, ctx, depth + 1);
      return s === undefined ? null : s;
    });
  }
  if (typeof val === "object") {
    if (val.$$rsc || val.$$rscIsland) return undefined;
    const out = {};
    for (const k of Object.keys(val)) {
      const s = serializePropValue(val[k], ctx, depth + 1);
      if (s !== undefined) out[k] = s;
    }
    return out;
  }
  return undefined;
}

async function renderNode(node, ctx) {
  if (node == null || typeof node === "boolean") return "";
  if (typeof node === "string" || typeof node === "number") return escHTML(node);
  if (typeof node === "object" && typeof node.then === "function") {
    return renderNode(await node, ctx);
  }
  if (Array.isArray(node)) {
    let out = "";
    for (let i = 0; i < node.length; i++) {
      out += await renderNode(node[i], ctx);
    }
    return out;
  }
  if (typeof node !== "object") return escHTML(node);

  // Static SSG client island -> render FULL initial raw HTML inside `<nn-h style="display:contents">`
  // so the browser gets complete raw HTML and client JS hydrates in-place via `querySelectorAll("nn-h")`.
  if (node.$$ssgIsland) {
    const rawProps = node.props || {};
    const serialized = {};
    for (const k of Object.keys(rawProps)) {
      if (k === "children" || k === "key" || k === "ref") continue;
      const sv = serializePropValue(rawProps[k], ctx);
      if (sv !== undefined) serialized[k] = sv;
    }
    const innerOut = await node.Comp(rawProps);
    const innerHTML = await renderNode(innerOut, ctx);
    const propsAttr = Object.keys(serialized).length > 0 ? ` data-props="${escAttr(safeJSON(serialized))}"` : "";
    return `<nn-h data-id="${escAttr(node.id)}" data-export="${escAttr(node.exportName)}"${propsAttr} style="display:contents">${innerHTML}</nn-h>`;
  }

  // Client boundary island -> emit `<nn-island>` placeholder with serialized + streamed Promise props.
  if (node.$$rscIsland) {
    const rawProps = node.props || {};
    const serialized = {};
    for (const k of Object.keys(rawProps)) {
      if (k === "children" || k === "key" || k === "ref") continue;
      const sv = serializePropValue(rawProps[k], ctx);
      if (sv !== undefined) serialized[k] = sv;
    }
    let childrenHTML = "";
    if (rawProps.children !== undefined && rawProps.children !== null && rawProps.children !== false) {
      childrenHTML = await renderNode(rawProps.children, ctx);
    }
    const propsAttr = Object.keys(serialized).length > 0 ? ` data-props="${escAttr(safeJSON(serialized))}"` : "";
    const slotHTML = childrenHTML ? `<template data-nn-children>${childrenHTML}</template>` : "";
    return `<nn-island data-id="${escAttr(node.id)}" data-export="${escAttr(node.exportName)}"${propsAttr}>${slotHTML}</nn-island>`;
  }

  if (!node.$$rsc) return "";

  const { type, props } = node;
  if (type === Fragment || type === Suspense) {
    return renderNode(props ? props.children : null, ctx);
  }
  if (typeof type === "function") {
    if (type.__nnStaticIslandId) {
      return renderNode({
        $$ssgIsland: true,
        id: type.__nnStaticIslandId,
        exportName: type.__nnStaticIslandExport,
        Comp: type.__nnStaticIslandComp,
        props: props || {},
      }, ctx);
    }
    if (type.__nnIslandId) {
      return renderNode({
        $$rscIsland: true,
        id: type.__nnIslandId,
        exportName: type.__nnIslandExport,
        props: props || {},
      }, ctx);
    }
    const out = await type(props || {});
    return renderNode(out, ctx);
  }
  if (typeof type === "string") {
    // Capture document-level <html> / <body> attributes from RootLayout so the SSR shell emits them directly.
    if (type === "html") {
      if (props) ctx.htmlProps = { ...(ctx.htmlProps || {}), ...props };
      const ch = Children.toArray(props?.children);
      for (const c of ch) {
        if (c && c.$$rsc && c.type === "body") {
          if (c.props) ctx.bodyProps = { ...(ctx.bodyProps || {}), ...c.props };
          return renderNode(c.props?.children, ctx);
        }
      }
      return renderNode(props?.children, ctx);
    }
    if (type === "body") {
      if (props) ctx.bodyProps = { ...(ctx.bodyProps || {}), ...props };
      return renderNode(props?.children, ctx);
    }
    let html = `<${type}`;
    let innerHTML = null;
    const isCustom = type.includes("-");
    if (props) {
      for (const k of Object.keys(props)) {
        if (k === "children" || k === "key" || k === "ref") continue;
        if (k === "dangerouslySetInnerHTML") {
          if (props[k] && props[k].__html != null) innerHTML = String(props[k].__html);
          continue;
        }
        if (k.startsWith("on") && typeof props[k] === "function") continue;
        const v = props[k];
        if (v == null || v === false) continue;
        if (isCustom && (typeof v === "object" || typeof v === "function" || typeof v === "symbol")) continue;
        const attrName = k === "className" ? "class" : k === "htmlFor" ? "for" : k;
        if (attrName === "style") {
          const st = formatStyle(v);
          if (st) html += ` style="${escAttr(st)}"`;
        } else if (v === true) {
          html += ` ${attrName}`;
        } else {
          html += ` ${attrName}="${escAttr(v)}"`;
        }
      }
    }
    if (VOID_TAGS.has(type.toLowerCase())) {
      const fullTag = html + ">";
      if ((type === "meta" || type === "link") && !(props && props.itemProp)) {
        const key = type === "link" && props?.href ? `link|${props.rel || ""}|${props.href}` : `meta|${fullTag}`;
        _pushHeadTag(key, fullTag);
        return "";
      }
      return fullTag;
    }
    html += ">";
    if (innerHTML !== null) {
      html += innerHTML;
    } else if (props && props.children !== undefined) {
      html += await renderNode(props.children, ctx);
    }
    html += `</${type}>`;
    if (type === "title" && !(props && props.itemProp)) {
      _pushHeadTag("title|" + html, html);
      return "";
    }
    if (type === "style" && props && props.href && props.precedence != null) {
      _pushHeadTag("inline-style|" + props.href, html);
      return "";
    }
    if (type === "script" && props && props.async && props.src) {
      _pushHeadTag("script|" + props.src, html);
      return "";
    }
    return html;
  }
  return "";
}

const STREAM_BOOTSTRAP = `<script>(()=>{const nn=window.__nn=window.__nn||{};if(!nn.promise){const p=new Map();const g=(id)=>{let e=p.get(id);if(!e){let r,j;const pr=new Promise((res,rej)=>{r=res;j=rej;});e={pr,r,j,done:false};p.set(id,e);}return e;};nn.p=p;nn.promise=(id)=>g(id).pr;nn.resolve=(id,v)=>{const e=g(id);if(!e.done){e.done=true;e.pr._nnTracked=true;e.pr._nnStatus="fulfilled";e.pr._nnValue=v;e.r(v);}};nn.reject=(id,m)=>{const e=g(id);if(!e.done){e.done=true;const err=new Error(m);e.pr._nnTracked=true;e.pr._nnStatus="rejected";e.pr._nnReason=err;e.j(err);}};}})();</script>`;

function renderMetaTags(meta, fallbackTitle) {
  let title = fallbackTitle || "Native Next App";
  let tags = "";
  if (meta && typeof meta === "object") {
    if (typeof meta.title === "string" && meta.title) title = meta.title;
    else if (meta.title && typeof meta.title === "object" && meta.title.default) title = String(meta.title.default);
    if (typeof meta.description === "string" && meta.description) {
      tags += `<meta name="description" content="${escAttr(meta.description)}">`;
    }
    if (meta.openGraph && typeof meta.openGraph === "object") {
      if (meta.openGraph.title) tags += `<meta property="og:title" content="${escAttr(meta.openGraph.title)}">`;
      if (meta.openGraph.description) tags += `<meta property="og:description" content="${escAttr(meta.openGraph.description)}">`;
      const imgs = Array.isArray(meta.openGraph.images) ? meta.openGraph.images : (meta.openGraph.images ? [meta.openGraph.images] : []);
      for (const img of imgs) {
        const u = typeof img === "string" ? img : img?.url;
        if (u) tags += `<meta property="og:image" content="${escAttr(u)}">`;
      }
    }
    if (typeof meta.icons === "string") {
      tags += `<link rel="icon" href="${escAttr(meta.icons)}">`;
    }
  }
  return { title, tags };
}

function renderTagAttrs(props, defaults = {}) {
  const merged = { ...defaults, ...(props || {}) };
  let out = "";
  for (const k of Object.keys(merged)) {
    if (k === "children" || k === "key" || k === "ref" || k === "suppressHydrationWarning" || k === "dangerouslySetInnerHTML") continue;
    if (k.startsWith("on") && typeof merged[k] === "function") continue;
    const v = merged[k];
    if (v == null || v === false) continue;
    const attrName = k === "className" ? "class" : k === "htmlFor" ? "for" : k;
    if (attrName === "style") {
      const st = formatStyle(v);
      if (st) out += ` style="${escAttr(st)}"`;
    } else if (v === true) {
      out += ` ${attrName}`;
    } else {
      out += ` ${attrName}="${escAttr(v)}"`;
    }
  }
  return out;
}

export async function renderRSCRoute(opts) {
  const ac = new AbortController();
  const store = { map: new WeakMap(), ac };
  let keepAliveForStream = false;
  try {
    return await _cacheALS.run(store, async () => {
      const res = await _renderRSCRouteInner(opts, ac);
      if (res && res.__nnStreaming) {
        keepAliveForStream = true;
        return res.response;
      }
      return res;
    });
  } finally {
    if (!keepAliveForStream) ac.abort();
  }
}

async function _renderRSCRouteInner({ Layouts = [], Page, Slots = {}, generateMetadata, metadata, params = {}, searchParams = {}, entryJS = "", entryCSS = "", fontPreloads = [], modulePreloads = [], title = "Native Next App", dataMode = false }, ac) {
  const ctx = { nextPromiseId: 0, pending: [], htmlProps: null, bodyProps: null };
  const routeProps = {
    params: Promise.resolve(params || {}),
    searchParams: Promise.resolve(searchParams || {}),
  };

  let resolvedMeta = metadata || null;
  if (typeof generateMetadata === "function") {
    try {
      resolvedMeta = await generateMetadata(routeProps);
    } catch (e) {
      // Keep fallback metadata if generateMetadata throws non-fatal error
    }
  }
  const { title: resolvedTitle, tags: metaTags } = renderMetaTags(resolvedMeta, title);

  const slotElements = {};
  for (const sName of Object.keys(Slots || {})) {
    if (typeof Slots[sName] === "function") {
      slotElements[sName] = createElement(Slots[sName], routeProps);
    }
  }

  let tree = createElement(Page, routeProps);
  for (let i = Layouts.length - 1; i >= 0; i--) {
    const Layout = Layouts[i];
    if (typeof Layout === "function") {
      tree = createElement(Layout, { params: routeProps.params, children: tree, ...slotElements });
    }
  }

  let bodyHTML = "";
  try {
    bodyHTML = await renderNode(tree, ctx);
  } catch (err) {
    const msg = String(err?.message || "");
    if (msg.startsWith("NEXT_REDIRECT:") && err?.url) {
      return new Response(null, { status: err.status || 307, headers: { location: err.url } });
    }
    if (err?.status === 404 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;404")) {
      return new Response("Not Found", { status: 404, headers: { "content-type": "text/plain" } });
    }
    if (err?.status === 403 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;403")) {
      return new Response("Forbidden", { status: 403, headers: { "content-type": "text/plain" } });
    }
    if (err?.status === 401 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;401")) {
      return new Response("Unauthorized", { status: 401, headers: { "content-type": "text/plain" } });
    }
    throw err;
  }

  // Soft navigation & router.refresh() JSON payload mode (?__nn_data=1)
  if (dataMode) {
    const promises = {};
    if (ctx.pending.length > 0) {
      await Promise.all(
        ctx.pending.map(async ({ id, promise }) => {
          try {
            const val = await promise;
            promises[id] = { ok: true, value: val };
          } catch (e) {
            promises[id] = { ok: false, error: String(e?.message || e) };
          }
        })
      );
    }
    return new Response(JSON.stringify({ html: bodyHTML, promises, title: resolvedTitle }), {
      status: 200,
      headers: { "content-type": "application/json; charset=utf-8", "cache-control": "no-store" },
    });
  }

  // Full SSR streaming HTML response: shell flushes immediately, settled Promise scripts stream after!
  let preloadTags = "";
  for (let i = 0; i < (fontPreloads || []).length; i++) {
    const fp = fontPreloads[i];
    if (fp && fp.href) {
      const mime = fp.type ? ` type="${escAttr(fp.type)}"` : "";
      preloadTags += `<link rel="preload" href="${escAttr(fp.href)}" as="font"${mime} crossorigin="anonymous">`;
    }
  }
  for (let i = 0; i < (modulePreloads || []).length; i++) {
    const mp = modulePreloads[i];
    if (mp) preloadTags += `<link rel="modulepreload" href="${escAttr(mp)}">`;
  }
  const cssTag = entryCSS ? `<link rel="stylesheet" href="${escAttr(entryCSS)}">` : "";
  const jsTag = entryJS ? `<script type="module" src="${escAttr(entryJS)}"></script>` : "";
  const htmlAttrs = renderTagAttrs(ctx.htmlProps, { lang: "en" });
  const bodyAttrs = renderTagAttrs(ctx.bodyProps, {});
  const store = _cacheALS.getStore();
  const hoistedHead = store && store.headTags ? store.headTags.join("") : "";
  const headHTML = `<!DOCTYPE html><html${htmlAttrs}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escHTML(resolvedTitle)}</title>${metaTags}${hoistedHead}${preloadTags}${cssTag}${STREAM_BOOTSTRAP}</head><body${bodyAttrs}><div id="__nn" data-nn-rsc="1">${bodyHTML}</div>${jsTag}`;

  if (ctx.pending.length === 0) {
    return new Response(headHTML + "</body></html>", {
      status: 200,
      headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" },
    });
  }

  const encoder = new TextEncoder();
  const stream = new ReadableStream({
    async start(controller) {
      try {
        controller.enqueue(encoder.encode(headHTML));
        await Promise.all(
          ctx.pending.map(async ({ id, promise }) => {
            try {
              const val = await promise;
              controller.enqueue(encoder.encode(`<script>window.__nn.resolve(${id},${safeJSON(val)});</script>\n`));
            } catch (e) {
              controller.enqueue(encoder.encode(`<script>window.__nn.reject(${id},${safeJSON(String(e?.message || e))});</script>\n`));
            }
          })
        );
        controller.enqueue(encoder.encode("</body></html>"));
        controller.close();
      } finally {
        if (ac) ac.abort();
      }
    },
  });

  return {
    __nnStreaming: true,
    response: new Response(stream, {
      status: 200,
      headers: { "content-type": "text/html; charset=utf-8", "cache-control": "no-store" },
    }),
  };
}

// Compile-time full raw HTML renderer for static routes (SSG).
export async function renderStaticPage(opts) {
  const ac = new AbortController();
  const store = { map: new WeakMap(), ac };
  try {
    return await _cacheALS.run(store, () => _renderStaticPageInner(opts));
  } finally {
    ac.abort();
  }
}

async function _renderStaticPageInner({ urlPath = "/", Layouts = [], Page, Slots = {}, metadata, entryJS = "", entryCSS = "", fontPreloads = [], modulePreloads = [], title = "Native Next App", desc = "" }) {
  __setSsgPathname(urlPath);
  const ctx = { nextPromiseId: 0, pending: [], htmlProps: null, bodyProps: null };
  const routeProps = {
    params: Promise.resolve({}),
    searchParams: Promise.resolve({}),
  };
  const { title: resolvedTitle, tags: metaTags } = renderMetaTags(metadata, title);
  const descTag = (!metaTags.includes('name="description"') && desc)
    ? `<meta name="description" content="${escAttr(desc)}">`
    : "";

  const slotElements = {};
  for (const sName of Object.keys(Slots || {})) {
    if (typeof Slots[sName] === "function") {
      slotElements[sName] = createElement(Slots[sName], routeProps);
    }
  }

  let tree = createElement(Page, routeProps);
  for (let i = Layouts.length - 1; i >= 0; i--) {
    const Layout = Layouts[i];
    if (typeof Layout === "function") {
      tree = createElement(Layout, { params: routeProps.params, children: tree, ...slotElements });
    }
  }

  const bodyHTML = await renderNode(tree, ctx);
  let preloadTags = "";
  for (let i = 0; i < (fontPreloads || []).length; i++) {
    const fp = fontPreloads[i];
    if (fp && fp.href) {
      const mime = fp.type ? ` type="${escAttr(fp.type)}"` : "";
      preloadTags += `<link rel="preload" href="${escAttr(fp.href)}" as="font"${mime} crossorigin="anonymous">`;
    }
  }
  let gfontTags = "";
  for (const { href, css } of _ssgGoogleFonts.values()) {
    gfontTags += `<link rel="stylesheet" href="${escAttr(href)}"><style>${css}</style>`;
  }
  for (let i = 0; i < (modulePreloads || []).length; i++) {
    const mp = modulePreloads[i];
    if (mp) preloadTags += `<link rel="modulepreload" href="${escAttr(mp)}">`;
  }
  const cssTag = entryCSS ? `<link rel="stylesheet" href="${escAttr(entryCSS)}">` : "";
  const jsTag = entryJS ? `<script type="module" src="${escAttr(entryJS)}"></script>` : "";
  const htmlAttrs = renderTagAttrs(ctx.htmlProps, { lang: "en" });
  const bodyAttrs = renderTagAttrs(ctx.bodyProps, {});
  const store = _cacheALS.getStore();
  const hoistedHead = store && store.headTags ? store.headTags.join("") : "";
  const fullHTML = `<!DOCTYPE html><html${htmlAttrs}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escHTML(resolvedTitle)}</title>${descTag}${metaTags}${hoistedHead}${preloadTags}${gfontTags}${cssTag}</head><body${bodyAttrs}><div id="__nn" data-nn-ssg="1" data-nn-route="${escAttr(urlPath)}">${bodyHTML}</div>${jsTag}</body></html>`;
  return { html: fullHTML, title: resolvedTitle };
}
