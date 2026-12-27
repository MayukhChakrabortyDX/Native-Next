// Native Next — Minimal Next.js 16 App Router Shims
import { signal, effect, on, attr, prop, template, toNodes, hydrateIslands, hydrateStaticIslands, ensureStreamRegistry } from "@native-next/runtime";

const [pathname, setPathnameRaw] = signal(
  typeof window !== "undefined" ? window.location.pathname : "/"
);
const [search, setSearchRaw] = signal(
  typeof window !== "undefined" ? window.location.search : ""
);
const [params, setParamsRaw] = signal({});
const [refreshTick, setRefreshTick] = signal(0);
let _isSoftNav = false;
let _prefetchHandler = null;

// External-store subscriptions so Tier 1 Pure Bitmask AOT components calling
// usePathname / useSearchParams / useParams subscribe directly via $ses.
const _pathSubs = new Set();
const _searchSubs = new Set();
const _paramSubs = new Set();
let _cachedSearchStr = null;
let _cachedSearchParams = null;

function setPathname(v) {
  setPathnameRaw(v);
  for (const cb of _pathSubs) cb();
}
function setSearch(v) {
  setSearchRaw(v);
  for (const cb of _searchSubs) cb();
}
function setParams(v) {
  setParamsRaw(v);
  for (const cb of _paramSubs) cb();
}

export function __nnSubPathname(cb) { _pathSubs.add(cb); return () => _pathSubs.delete(cb); }
export function __nnGetPathname() { return pathname(); }
export function __nnSubSearch(cb) { _searchSubs.add(cb); return () => _searchSubs.delete(cb); }
export function __nnGetSearchParams() {
  const s = search();
  if (_cachedSearchStr !== s || !_cachedSearchParams) {
    _cachedSearchStr = s;
    _cachedSearchParams = new URLSearchParams(s);
  }
  return _cachedSearchParams;
}
export function __nnSubParams(cb) { _paramSubs.add(cb); return () => _paramSubs.delete(cb); }
export function __nnGetParams() { return params(); }

export const __nnRouter = {
  push: (href) => navigate(href, { replace: false }),
  replace: (href) => navigate(href, { replace: true }),
  back: () => window.history.back(),
  forward: () => window.history.forward(),
  refresh: () => setRefreshTick((n) => n + 1),
  prefetch: (href) => { if (_prefetchHandler && href) _prefetchHandler(href); },
};

if (typeof window !== "undefined") {
  window.addEventListener("popstate", () => {
    _isSoftNav = false;
    setPathname(window.location.pathname);
    setSearch(window.location.search);
  });
}

export function navigate(href, { replace = false, scroll = true } = {}) {
  if (typeof window === "undefined") return;
  _isSoftNav = true;
  const url = new URL(href, window.location.origin);
  const pathChanged = url.pathname !== window.location.pathname || url.search !== window.location.search;
  if (replace) window.history.replaceState(null, "", url.pathname + url.search + url.hash);
  else window.history.pushState(null, "", url.pathname + url.search + url.hash);
  setPathname(url.pathname);
  setSearch(url.search);
  if (scroll && pathChanged && !url.hash) {
    window.scrollTo(0, 0);
  }
}

export function __setParams(next) {
  setParams(next || {});
}

export function usePathname() {
  return pathname();
}

export function useSearchParams() {
  return new URLSearchParams(search());
}

export function useParams() {
  return params();
}

export function useSelectedLayoutSegments() {
  const p = pathname() || "/";
  return p.split("/").filter(Boolean);
}

export function useSelectedLayoutSegment() {
  const segs = useSelectedLayoutSegments();
  return segs.length > 0 ? segs[0] : null;
}

export function useServerInsertedHTML(cb) {
  if (typeof window === "undefined" && typeof cb === "function") {
    try { cb(); } catch {}
  }
}

export function useRouter() {
  return __nnRouter;
}

const _linkTmpl = template("<a></a>");

export function Link(props = {}) {
  const el = _linkTmpl();
  attr(el, "href", () => (typeof props.href === "function" ? props.href() : props.href));
  if (props.className) attr(el, "class", () => props.className);
  if (props.style) {
    if (typeof props.style === "string") el.setAttribute("style", props.style);
    else if (typeof props.style === "object") Object.assign(el.style, props.style);
  }
  for (const k in props) {
    if (k === "href" || k === "className" || k === "style" || k === "children" || k === "replace" || k === "prefetch" || k === "scroll" || k === "key" || k === "ref") continue;
    if (k.startsWith("on") && typeof props[k] === "function") {
      const ev = k.slice(2).toLowerCase();
      el.addEventListener(ev === "change" ? "input" : ev, props[k]);
    } else if (props[k] != null && props[k] !== false) {
      el.setAttribute(k, props[k] === true ? "" : String(props[k]));
    }
  }
  el.$$click = (e) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
    const href = typeof props.href === "function" ? props.href() : props.href;
    if (!href || /^(?:[a-z]+:|\/\/|#)/i.test(href)) return;
    e.preventDefault();
    navigate(href, { replace: Boolean(props.replace), scroll: props.scroll !== false });
  };
  if (props.prefetch !== false) {
    const triggerPrefetch = () => {
      if (!_prefetchHandler) return;
      const href = typeof props.href === "function" ? props.href() : props.href;
      if (href && !/^(?:[a-z]+:|\/\/|#)/i.test(href)) _prefetchHandler(href);
    };
    el.addEventListener("pointerenter", triggerPrefetch, { passive: true, once: true });
    el.addEventListener("focus", triggerPrefetch, { passive: true, once: true });
  }
  if (props.children != null) {
    el.append(...toNodes(props.children));
  }
  return el;
}

const _imgTmpl = template("<img>");

const _IMG_INTERNAL = new Set([
  "src", "alt", "width", "height", "fill", "loader", "quality", "priority",
  "loading", "placeholder", "blurDataURL", "unoptimized", "overrideSrc",
  "onLoadingComplete", "layout", "objectFit", "objectPosition", "lazyBoundary",
  "lazyRoot", "className", "style", "children", "key", "ref",
]);

export function Image(props = {}) {
  const el = _imgTmpl();
  const srcObj = props.src && typeof props.src === "object" ? props.src : null;
  attr(el, "src", () => (typeof props.src === "string" ? props.src : srcObj?.src || ""));
  attr(el, "alt", () => props.alt || "");
  if (props.fill) {
    Object.assign(el.style, {
      position: "absolute",
      height: "100%",
      width: "100%",
      inset: "0px",
      color: "transparent",
    });
  } else {
    const w = props.width != null ? props.width : srcObj?.width;
    const h = props.height != null ? props.height : srcObj?.height;
    if (w != null) attr(el, "width", () => w);
    if (h != null) attr(el, "height", () => h);
  }
  if (props.className) attr(el, "class", () => props.className);
  if (props.style) {
    if (typeof props.style === "string") el.setAttribute("style", el.getAttribute("style") ? `${el.getAttribute("style")};${props.style}` : props.style);
    else if (typeof props.style === "object") Object.assign(el.style, props.style);
  }
  attr(el, "loading", () => props.loading || (props.priority ? "eager" : "lazy"));
  attr(el, "decoding", () => props.decoding || "async");
  if (props.priority) attr(el, "fetchpriority", "high");
  for (const k in props) {
    if (_IMG_INTERNAL.has(k)) continue;
    const v = props[k];
    if (k.startsWith("on") && typeof v === "function") {
      el.addEventListener(k.slice(2).toLowerCase(), v);
    } else if (v != null && v !== false) {
      el.setAttribute(k, v === true ? "" : String(v));
    }
  }
  return el;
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

export function googleFont(opts = {}) {
  const family = opts && opts.family ? String(opts.family) : "";
  if (family && typeof document !== "undefined") {
    const varName = opts.variable ? String(opts.variable) : "";
    const weights = Array.isArray(opts.weight) ? opts.weight.join(";") : (opts.weight ? String(opts.weight) : "400;500;600;700");
    const href = `https://fonts.googleapis.com/css2?family=${encodeURIComponent(family).replace(/%20/g, "+")}:wght@${weights}&display=${opts.display || "swap"}`;
    const id = `__nn_gfont_${family.replace(/[^a-zA-Z0-9_]/g, "_")}`;
    if (!document.getElementById(id)) {
      const link = document.createElement("link");
      link.id = id;
      link.rel = "stylesheet";
      link.href = href;
      document.head.appendChild(link);
    }
    const key = _fontKey(opts);
    if (varName && !document.getElementById(id + "_var")) {
      const st = document.createElement("style");
      st.id = id + "_var";
      st.textContent = `.__nn_var_${key}{${varName}:'${family}',system-ui,sans-serif;}.__nn_cls_${key}{font-family:'${family}',system-ui,sans-serif;}`;
      document.head.appendChild(st);
    }
    return {
      className: `__nn_cls_${key}`,
      variable: `__nn_var_${key}`,
      style: { fontFamily: `'${family}', system-ui, sans-serif` },
    };
  }
  return localFont(opts);
}

export function redirect(url) {
  if (typeof window !== "undefined") {
    window.history.pushState(null, "", url);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }
  const err = new Error(`NEXT_REDIRECT:${url}`);
  err.url = url;
  err.status = 307;
  throw err;
}

export function permanentRedirect(url) {
  if (typeof window !== "undefined") {
    window.history.replaceState(null, "", url);
    window.dispatchEvent(new PopStateEvent("popstate"));
  }
  const err = new Error(`NEXT_REDIRECT:${url}`);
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

export function Script(props) {
  if (typeof document === "undefined") return document.createComment("script");
  const s = document.createElement("script");
  if (props.src) s.src = props.src;
  if (props.id) s.id = props.id;
  if (props.type) s.type = props.type;
  if (props.strategy === "lazyOnload") s.defer = true;
  else s.async = true;
  if (props.children && !props.src) s.textContent = String(props.children);
  if (typeof props.onLoad === "function") s.addEventListener("load", props.onLoad);
  document.head.appendChild(s);
  return document.createComment("script");
}

export function dynamic(loader, opts = {}) {
  return (props) => {
    const anchor = document.createComment("nn-dyn");
    let loadingNode = null;
    if (typeof opts.loading === "function") {
      loadingNode = opts.loading();
    }
    loader().then((mod) => {
      const Comp = mod.default || mod;
      const el = Comp(props);
      if (loadingNode && loadingNode.parentNode) loadingNode.replaceWith(el);
      else if (anchor.parentNode) anchor.replaceWith(el);
    });
    return loadingNode || anchor;
  };
}

export function createRouter(routes, rootTarget, islands) {
  // Delegated soft-navigation for raw pre-rendered `<a href="...">` links inside static SSG HTML
  // so static pages never need to load JS or attach per-link click handlers.
  if (rootTarget && typeof window !== "undefined") {
    rootTarget.addEventListener("click", (e) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      const a = e.target && e.target.closest ? e.target.closest("a[href]") : null;
      if (!a || (a.target && a.target !== "_self") || a.hasAttribute("download")) return;
      const href = a.getAttribute("href");
      if (!href || /^(?:[a-z]+:|\/\/|#)/i.test(href)) return;
      e.preventDefault();
      navigate(href);
    });
  }
  // Separate O(1) static route lookup from dynamic regex routes (jump-table dispatch)
  // and keep soft-navigation-only intercepting routes separate from canonical routes.
  const staticTable = Object.create(null);
  const interceptStaticTable = Object.create(null);
  const dynamicRoutes = [];
  const interceptDynamicRoutes = [];
  for (let i = 0; i < routes.length; i++) {
    const r = routes[i];
    if (!r.paramNames || r.paramNames.length === 0) {
      if (r.intercept) interceptStaticTable[r.path] = i;
      else staticTable[r.path] = i;
    } else {
      const entry = { id: i, regex: new RegExp(r.pattern), paramNames: r.paramNames };
      if (r.intercept) interceptDynamicRoutes.push(entry);
      else dynamicRoutes.push(entry);
    }
  }

  const matchPath = (path, soft) => {
    let routeId;
    const routeParams = {};
    if (soft) {
      routeId = interceptStaticTable[path];
      if (routeId === undefined) {
        for (let i = 0; i < interceptDynamicRoutes.length; i++) {
          const m = interceptDynamicRoutes[i];
          const res = m.regex.exec(path);
          if (res) {
            routeId = m.id;
            for (let j = 0; j < m.paramNames.length; j++) {
              const raw = res[j + 1] || "";
              try { routeParams[m.paramNames[j]] = decodeURIComponent(raw); } catch { routeParams[m.paramNames[j]] = raw; }
            }
            break;
          }
        }
      }
    }
    if (routeId === undefined) {
      routeId = staticTable[path];
      if (routeId === undefined) {
        for (let i = 0; i < dynamicRoutes.length; i++) {
          const m = dynamicRoutes[i];
          const res = m.regex.exec(path);
          if (res) {
            routeId = m.id;
            for (let j = 0; j < m.paramNames.length; j++) {
              const raw = res[j + 1] || "";
              try { routeParams[m.paramNames[j]] = decodeURIComponent(raw); } catch { routeParams[m.paramNames[j]] = raw; }
            }
            break;
          }
        }
      }
    }
    return { matched: routeId !== undefined ? routes[routeId] : null, routeParams };
  };

  // Deduplicated chunk prefetcher for <Link> hover/focus & router.prefetch()
  const prefetched = new Set();
  _prefetchHandler = (href) => {
    try {
      const url = new URL(href, window.location.origin);
      if (prefetched.has(url.pathname)) return;
      prefetched.add(url.pathname);
      const { matched } = matchPath(url.pathname, true);
      if (matched && typeof matched.load === "function") {
        void matched.load();
      }
    } catch {}
  };

  let activeDispose = null;
  let navToken = 0;

  const renderRoute = async () => {
    const tok = ++navToken;
    const path = pathname();
    const { matched, routeParams } = matchPath(path, _isSoftNav);

    const mountStatusBoundary = async (loader, fallbackText) => {
      if (loader) {
        const bMod = await loader();
        if (tok !== navToken) return;
        setParams(routeParams);
        if (activeDispose) { activeDispose(); activeDispose = null; }
        if (rootTarget.firstElementChild && rootTarget.firstElementChild.__nnDispose) rootTarget.firstElementChild.__nnDispose();
        activeDispose = bMod.mount(rootTarget, { params: routeParams });
      } else {
        setParams(routeParams);
        if (activeDispose) { activeDispose(); activeDispose = null; }
        rootTarget.textContent = fallbackText;
      }
    };

    const mountNotFound = () => mountStatusBoundary(routes._notFound, "404 — Not Found");
    const mountForbidden = () => mountStatusBoundary(routes._forbidden, "403 — Forbidden");
    const mountUnauthorized = () => mountStatusBoundary(routes._unauthorized, "401 — Unauthorized");

    const handleRouteError = (err) => {
      if (!err) return;
      const msg = String(err.message || "");
      if (msg.startsWith("NEXT_REDIRECT:") && err.url && err.url !== path) {
        if (typeof window !== "undefined") {
          window.history.replaceState(null, "", err.url);
          setPathname(window.location.pathname);
        }
        return;
      }
      if (err.status === 404 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;404")) {
        void mountNotFound();
        return;
      }
      if (err.status === 403 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;403")) {
        void mountForbidden();
        return;
      }
      if (err.status === 401 || msg.includes("NEXT_HTTP_ERROR_FALLBACK;401")) {
        void mountUnauthorized();
        return;
      }
      console.error("[native-next] route render error:", err);
    };

    if (!matched) {
      await mountNotFound();
      return;
    }

    // Full Raw HTML SSG Route: hydrate ONLY interactive `<nn-h>` islands in-place via
    // `querySelectorAll("nn-h")` — never downloading static page/layout/footer JS chunks!
    if (!matched.rsc && islands && rootTarget && rootTarget.dataset) {
      if (rootTarget.dataset.nnSsg === "1") {
        delete rootTarget.dataset.nnSsg;
        setParams(routeParams);
        activeDispose = await hydrateStaticIslands(rootTarget, islands);
        return;
      }
      if (!matched.paramNames || matched.paramNames.length === 0) {
        try {
          const res = await fetch(path, { headers: { Accept: "text/html" }, credentials: "same-origin" });
          if (tok !== navToken) return;
          if (res.ok) {
            const html = await res.text();
            if (tok !== navToken) return;
            const doc = new DOMParser().parseFromString(html, "text/html");
            const nextRoot = doc.getElementById("__nn");
            if (nextRoot && nextRoot.dataset && nextRoot.dataset.nnSsg === "1") {
              setParams(routeParams);
              if (activeDispose) { activeDispose(); activeDispose = null; }
              if (doc.title) document.title = doc.title;
              rootTarget.dataset.nnRoute = path;
              rootTarget.innerHTML = nextRoot.innerHTML;
              activeDispose = await hydrateStaticIslands(rootTarget, islands);
              return;
            }
          }
        } catch {
          // Fall through to client route bundle on network/parse error
        }
      }
    }

    // RSC Server Route: hydrate initial server-rendered islands on first load,
    // or fetch `?__nn_data=1` payload on soft navigation / `router.refresh()`.
    if (matched.rsc) {
      setParams(routeParams);
      if (rootTarget.dataset && rootTarget.dataset.nnRsc === "1") {
        delete rootTarget.dataset.nnRsc;
        if (routes._islands) {
          activeDispose = await hydrateIslands(rootTarget, routes._islands);
        }
        return;
      }
      try {
        const qs = search();
        const dataURL = path + (qs ? qs + "&__nn_data=1" : "?__nn_data=1");
        const res = await fetch(dataURL, {
          headers: { Accept: "application/vnd.nn+json" },
          credentials: "same-origin",
        });
        if (tok !== navToken) return;
        if (res.redirected && res.url) {
          const u = new URL(res.url, window.location.origin);
          window.history.replaceState(null, "", u.pathname + u.search + u.hash);
          setPathname(u.pathname);
          setSearch(u.search);
          return;
        }
        if (res.status === 404) {
          await mountNotFound();
          return;
        }
        if (res.status === 403) {
          await mountForbidden();
          return;
        }
        if (res.status === 401) {
          await mountUnauthorized();
          return;
        }
        const payload = await res.json();
        if (tok !== navToken) return;
        if (activeDispose) { activeDispose(); activeDispose = null; }
        if (payload.title) document.title = payload.title;
        if (payload.promises && typeof window !== "undefined") {
          const reg = ensureStreamRegistry();
          if (reg && reg.p) {
            reg.p.clear();
            for (const k of Object.keys(payload.promises)) {
              const id = Number(k);
              const item = payload.promises[k];
              if (item && item.ok) reg.resolve(id, item.value);
              else reg.reject(id, item ? item.error : "RSC promise failed");
            }
          }
        }
        rootTarget.innerHTML = payload.html || "";
        if (routes._islands) {
          activeDispose = await hydrateIslands(rootTarget, routes._islands);
        }
      } catch (err) {
        handleRouteError(err);
      }
      return;
    }

    const mod = await matched.load();
    if (tok !== navToken) return;
    setParams(routeParams);
    if (activeDispose) {
      activeDispose();
      activeDispose = null;
    }
    if (rootTarget.firstElementChild && rootTarget.firstElementChild.__nnDispose) {
      rootTarget.firstElementChild.__nnDispose();
    }
    if (matched.title) document.title = matched.title;
    // In-place hydration: if SSR/SSG pre-rendered this exact route, pass its DOM node ($h)
    // to attach signals & listeners without re-creating the DOM.
    const canHydrate =
      rootTarget.dataset &&
      rootTarget.dataset.nnRoute === path &&
      rootTarget.firstElementChild;
    try {
      if (canHydrate) {
        delete rootTarget.dataset.nnRoute;
        activeDispose = mod.mount(rootTarget, { params: routeParams }, rootTarget.firstElementChild);
      } else {
        activeDispose = mod.mount(rootTarget, { params: routeParams });
      }
    } catch (err) {
      handleRouteError(err);
    }
  };

  effect(() => {
    void pathname();
    void refreshTick();
    renderRoute();
  });
}

export function useLinkStatus() {
  return { pending: false };
}

export { effect, prop };
