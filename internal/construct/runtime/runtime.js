// Native Next Micro-Runtime (@native-next/runtime)
// Zero-dependency, fine-grained signal reactivity + <template> DOM primitives.
// Target size: < 2.5 KB gzipped.

let currentObserver = null;
let currentOwner = null;
let batchDepth = 0;
const pendingEffects = new Set();

function runWithOwner(owner, fn) {
  const prevOwner = currentOwner;
  currentOwner = owner;
  try {
    return fn();
  } finally {
    currentOwner = prevOwner;
  }
}

// Ensure delegated event dispatcher (`el.$$click`, `el.$$input`, etc.) is always installed
// even when HTML was emitted without an inline `<head>` bootstrap (e.g. raw SSG/RSC pages).
// Note: check `window.__nn.reg` rather than `!window.__nn` because `<div id="__nn">` creates
// a truthy named property `window.__nn` on the Window object per HTML5 spec!
if (typeof document !== "undefined" && typeof window !== "undefined" && !(window.__nn && typeof window.__nn.reg === "function") && !window.__nnDelegated) {
  window.__nnDelegated = true;
  const evs = ["click", "input", "keydown", "keyup", "change", "submit", "pointerdown", "pointerup"];
  const dispatch = (e) => {
    let n = e.target;
    const prop = "$$" + e.type;
    while (n && n !== document) {
      if (typeof n[prop] === "function") {
        n[prop](e);
        if (e.cancelBubble) return;
      }
      n = n.parentNode;
    }
  };
  for (let i = 0; i < evs.length; i++) document.addEventListener(evs[i], dispatch);
}

// --- Flat State Tree ($T) — O(1) numeric-slot state frames (zero per-signal closures) ---

let _stFrameId = 0;
let _stCurWatch = null;
export const $T = Object.create(null);

export function $f(initVals) {
  const id = ++_stFrameId;
  const frame = { id, v: initVals || [], s: new Map(), c: [] };
  $T[id] = frame;
  onCleanup(() => $d(frame));
  return frame;
}

export function $g(frame, idx) {
  if (_stCurWatch) {
    let subs = frame.s.get(idx);
    if (!subs) {
      subs = new Set();
      frame.s.set(idx, subs);
    }
    if (!subs.has(_stCurWatch)) {
      subs.add(_stCurWatch);
      _stCurWatch._deps.push([frame, idx]);
    }
  }
  return frame.v[idx];
}

export function $s(frame, idx, next) {
  const val = typeof next === "function" ? next(frame.v[idx]) : next;
  if (Object.is(val, frame.v[idx])) return;
  frame.v[idx] = val;
  const subs = frame.s.get(idx);
  if (subs && subs.size > 0) {
    const list = Array.from(subs);
    for (let i = 0; i < list.length; i++) list[i]();
  }
}

export function $w(frame, fn) {
  let cl = null;
  const clearDeps = (w) => {
    for (let i = 0; i < w._deps.length; i++) {
      const [df, di] = w._deps[i];
      const set = df.s.get(di);
      if (set) set.delete(w);
    }
    w._deps.length = 0;
  };
  const run = () => {
    if (run._disposed) return;
    if (typeof cl === "function") {
      try { cl(); } catch {}
      cl = null;
    }
    clearDeps(run);
    const prev = _stCurWatch;
    _stCurWatch = run;
    try {
      cl = fn();
    } finally {
      _stCurWatch = prev;
    }
  };
  run._deps = [];
  run._disposed = false;
  run();
  if (run._deps.length === 0 && typeof cl !== "function") return;
  const dispose = () => {
    run._disposed = true;
    clearDeps(run);
    if (typeof cl === "function") {
      try { cl(); } catch {}
      cl = null;
    }
  };
  if (frame) frame.c.push(dispose);
  else onCleanup(dispose);
}

export function untrack(fn) {
  const prev = _stCurWatch;
  _stCurWatch = null;
  try {
    return fn();
  } finally {
    _stCurWatch = prev;
  }
}

export function $e(frame, slots, fn) {
  let cl = null;
  const run = () => {
    if (typeof cl === "function") { try { cl(); } catch {} cl = null; }
    cl = untrack(fn);
  };
  for (let i = 0; i < slots.length; i++) {
    let subs = frame.s.get(slots[i]);
    if (!subs) { subs = new Set(); frame.s.set(slots[i], subs); }
    subs.add(run);
  }
  frame.c.push(() => {
    for (let i = 0; i < slots.length; i++) {
      const subs = frame.s.get(slots[i]);
      if (subs) subs.delete(run);
    }
    if (typeof cl === "function") { try { cl(); } catch {} cl = null; }
  });
  run();
}

export function $d(frame) {
  if (!frame || frame._disposed) return;
  frame._disposed = true;
  for (let i = frame.c.length - 1; i >= 0; i--) {
    try { frame.c[i](); } catch {}
  }
  frame.c.length = 0;
  frame.s.clear();
  delete $T[frame.id];
}

let _idSeq = 0;
export function $id() {
  return `_r_${(_idSeq++).toString(32)}_`;
}

export function $ref(el, r, val = el) {
  if (!el) return;
  const prev = el.__nnRef;
  if (prev === r && (r == null || Object.is(el.__nnRefVal, val))) return;
  if (typeof el.__nnRefClean === "function") {
    const cl = el.__nnRefClean;
    el.__nnRefClean = null;
    try { cl(); } catch {}
  } else if (typeof prev === "function") {
    try { prev(null); } catch {}
  } else if (prev && typeof prev === "object") {
    prev.current = null;
  }
  el.__nnRef = r || null;
  el.__nnRefVal = r ? val : undefined;
  if (typeof r === "function") {
    const clean = r(val);
    if (typeof clean === "function") el.__nnRefClean = clean;
  } else if (r && typeof r === "object") {
    r.current = val;
  }
}

function _runLayoutDisposesTree(node) {
  if (!node || node.nodeType === 3) return;
  if (typeof node.__nnLayoutDispose === "function") {
    const fn = node.__nnLayoutDispose;
    node.__nnLayoutDispose = null;
    try { fn(); } catch {}
  }
  if (node.nodeType === 1 || node.nodeType === 11) {
    let ch = node.firstChild;
    while (ch) {
      const next = ch.nextSibling;
      _runLayoutDisposesTree(ch);
      ch = next;
    }
  }
}

function _detachRefsTree(node) {
  if (!node || node.nodeType === 3) return;
  if (node.__nnRef || node.__nnRefClean) $ref(node, null);
  if (node.nodeType === 1 || node.nodeType === 11) {
    let ch = node.firstChild;
    while (ch) {
      const next = ch.nextSibling;
      _detachRefsTree(ch);
      ch = next;
    }
  }
}

function _disposeTree(node) {
  if (!node || node.nodeType === 3) return;
  if (typeof node.__nnDispose === "function") {
    const fn = node.__nnDispose;
    node.__nnDispose = null;
    try { fn(); } catch {}
  }
  if (node.nodeType === 1 || node.nodeType === 11) {
    let ch = node.firstChild;
    while (ch) {
      const next = ch.nextSibling;
      _disposeTree(ch);
      ch = next;
    }
  }
}

export function $unmount(node) {
  if (!node) return;
  if (node.nodeType !== 3) {
    _runLayoutDisposesTree(node);
    _detachRefsTree(node);
    _disposeTree(node);
  }
  if (node.parentNode) node.remove();
}

export function $depsChanged(prev, next) {
  if (!prev || !next || prev.length !== next.length) return true;
  for (let i = 0; i < prev.length; i++) {
    if (!Object.is(prev[i], next[i])) return true;
  }
  return false;
}

export function $cx(ctx, onChange) {
  if (!ctx) return [undefined, null];
  const stack = ctx._cellStack;
  const cell = stack && stack.length > 0 ? stack[stack.length - 1] : null;
  if (!cell) return [ctx._value, null];
  cell.s.add(onChange);
  return [cell.v, () => cell.s.delete(onChange)];
}

export function $ses(subscribe, getSnapshot, onChange) {
  const v = typeof getSnapshot === "function" ? getSnapshot() : undefined;
  const u = typeof subscribe === "function" ? subscribe(onChange) : null;
  return [v, typeof u === "function" ? u : null];
}

let _trDepth = 0;
const _trEnd = new Set();
export function $trEnter() {
  _trDepth++;
}
export function $trExit() {
  if (_trDepth > 0 && --_trDepth === 0 && _trEnd.size > 0) {
    const cbs = Array.from(_trEnd);
    _trEnd.clear();
    for (let i = 0; i < cbs.length; i++) {
      try { cbs[i](); } catch {}
    }
  }
}
export function $onTrEnd(fn) {
  if (_trDepth > 0 && typeof fn === "function") _trEnd.add(fn);
}
export function $defer(fn, prev) {
  if (prev) clearTimeout(prev);
  return setTimeout(fn, 0);
}

const _FORM_IDLE = Object.freeze({ pending: false, data: null, method: null, action: null });
export const $formCtx = { _value: _FORM_IDLE, _cellStack: [] };

function _notifyFormCell(cell, next) {
  if (!cell) return;
  cell.v = next;
  if (cell.s && cell.s.size > 0) {
    for (const fn of cell.s) {
      try { fn(next); } catch {}
    }
  }
}

export function $formAct(el, fn, cell) {
  if (!el) return;
  if (typeof fn !== "function") {
    el.$$nnFormFn = null;
    el.$$nnFormCell = cell || null;
    if (fn == null || fn === false) el.removeAttribute("action");
    else el.setAttribute("action", String(fn));
    return;
  }
  el.$$nnFormFn = fn;
  el.$$nnFormCell = cell || null;
  if (el.$$nnFormBound) return;
  el.$$nnFormBound = true;
  el.$$nnFormSeq = 0;
  el.addEventListener("submit", (e) => {
    const curFn = el.$$nnFormFn;
    if (typeof curFn !== "function") return;
    e.preventDefault();
    const curCell = el.$$nnFormCell;
    const seq = ++el.$$nnFormSeq;
    const fd = typeof FormData !== "undefined" ? new FormData(el, e.submitter || undefined) : null;
    const method = (el.getAttribute("method") || "get").toLowerCase();
    _notifyFormCell(curCell, { pending: true, data: fd, method, action: curFn });
    $trEnter();
    const finish = () => {
      if (el.$$nnFormSeq === seq) _notifyFormCell(curCell, _FORM_IDLE);
      $trExit();
    };
    try {
      const res = curFn(fd);
      if (res && typeof res.then === "function") {
        res.then(finish, finish);
        return;
      }
    } catch (err) {
      finish();
      throw err;
    }
    finish();
  });
}

// Shared microtask flush queue for compile-time Bitmask-reduced components.
// Drains all Phase 1/2 state+DOM flushes first, then drains passive effects (`$qp`)
// in child-before-parent FIFO order (capped at 50 passes for React 19 loop safety).
let _flQ = new Set();
let _flSwap = new Set();
let _peQ = [];
let _peSwap = [];
let _flDraining = false;
export function $q(fn) {
  if (!_flDraining && _flQ.size === 0 && _peQ.length === 0) queueMicrotask($fl);
  _flQ.add(fn);
}
export function $qp(fn) {
  if (!_flDraining && _flQ.size === 0 && _peQ.length === 0) queueMicrotask($fl);
  _peQ.push(fn);
}
export function $flSync() {
  if (_flDraining || _flQ.size === 0) return;
  _flDraining = true;
  try {
    let passes = 0;
    while (_flQ.size > 0) {
      if (++passes > 50) {
        _flQ.clear();
        console.error("[native-next] Maximum update depth exceeded in layout flush.");
        break;
      }
      const q = _flQ;
      _flQ = _flSwap;
      _flSwap = q;
      try {
        for (const fn of q) fn();
      } finally {
        q.clear();
      }
    }
  } finally {
    _flDraining = false;
    if (_peQ.length > 0) queueMicrotask($fl);
  }
}

export function $fl() {
  if (_flDraining || (_flQ.size === 0 && _peQ.length === 0)) return;
  _flDraining = true;
  try {
    let passes = 0;
    while (_flQ.size > 0 || _peQ.length > 0) {
      if (++passes > 50) {
        _flQ.clear();
        _peQ.length = 0;
        console.error("[native-next] Maximum update depth exceeded in bitmask flush.");
        break;
      }
      if (_flQ.size > 0) {
        const q = _flQ;
        _flQ = _flSwap;
        _flSwap = q;
        try {
          for (const fn of q) fn();
        } finally {
          q.clear();
        }
      }
      if (_flQ.size === 0 && _peQ.length > 0) {
        const pe = _peQ;
        _peQ = _peSwap;
        _peSwap = pe;
        try {
          for (let i = 0; i < pe.length; i++) pe[i]();
        } finally {
          pe.length = 0;
        }
      }
    }
  } finally {
    _flDraining = false;
  }
}

export function createRoot(fn) {
  const owner = { cleanups: [], children: [], parent: currentOwner };
  if (currentOwner) currentOwner.children.push(owner);
  const dispose = () => {
    if (owner.parent) {
      const idx = owner.parent.children.indexOf(owner);
      if (idx >= 0) owner.parent.children.splice(idx, 1);
      owner.parent = null;
    }
    disposeOwner(owner);
  };
  return runWithOwner(owner, () => fn(dispose));
}

function disposeOwner(owner) {
  for (let i = 0; i < owner.children.length; i++) {
    disposeOwner(owner.children[i]);
  }
  owner.children.length = 0;
  for (let i = 0; i < owner.cleanups.length; i++) {
    owner.cleanups[i]();
  }
  owner.cleanups.length = 0;
}

export function onCleanup(fn) {
  if (currentOwner) currentOwner.cleanups.push(fn);
}

function cleanupObserver(obs) {
  for (const dep of obs.deps) dep.subs.delete(obs);
  obs.deps.clear();
  if (obs.userCleanup) {
    obs.userCleanup();
    obs.userCleanup = null;
  }
}

function flushEffects() {
  const list = Array.from(pendingEffects);
  pendingEffects.clear();
  for (let i = 0; i < list.length; i++) {
    runEffect(list[i]);
  }
}

function notifySubs(subs) {
  const copy = Array.from(subs);
  for (let i = 0; i < copy.length; i++) {
    const sub = copy[i];
    if (sub.isMemo) {
      const prevVal = sub.value;
      const hadVal = sub.hasValue;
      sub.dirty = true;
      if (sub.subs.size > 0) {
        const nextVal = sub.read ? sub.read() : undefined;
        if (!hadVal || !sub.equals(nextVal, prevVal)) {
          notifySubs(sub.subs);
        }
      }
    } else if (batchDepth > 0) {
      pendingEffects.add(sub);
    } else {
      runEffect(sub);
    }
  }
}

function runEffect(eff) {
  if (eff.disposed) return;
  cleanupObserver(eff);
  const prev = currentObserver;
  currentObserver = eff;
  try {
    const res = eff.fn();
    if (typeof res === "function") eff.userCleanup = res;
  } finally {
    currentObserver = prev;
  }
}

export function signal(initial) {
  const node = { value: initial, subs: new Set() };
  const read = () => {
    if (currentObserver) {
      node.subs.add(currentObserver);
      currentObserver.deps.add(node);
    }
    return node.value;
  };
  const write = (next) => {
    const val = typeof next === "function" ? next(node.value) : next;
    if (Object.is(val, node.value)) return;
    node.value = val;
    notifySubs(node.subs);
  };
  return [read, write];
}

export function memo(fn, equals = Object.is) {
  const node = {
    fn,
    equals,
    value: undefined,
    hasValue: false,
    dirty: true,
    isMemo: true,
    subs: new Set(),
    deps: new Set(),
    read: null,
  };
  const read = () => {
    if (node.dirty) {
      for (const dep of node.deps) dep.subs.delete(node);
      node.deps.clear();
      const prev = currentObserver;
      currentObserver = node;
      try {
        const next = node.fn();
        if (!node.hasValue || !equals(next, node.value)) {
          node.value = next;
          node.hasValue = true;
        }
      } finally {
        currentObserver = prev;
      }
      node.dirty = false;
    }
    if (currentObserver) {
      node.subs.add(currentObserver);
      currentObserver.deps.add(node);
    }
    return node.value;
  };
  node.read = () => {
    const prev = currentObserver;
    currentObserver = null;
    try { return read(); } finally { currentObserver = prev; }
  };
  onCleanup(() => {
    for (const dep of node.deps) dep.subs.delete(node);
    node.deps.clear();
  });
  return read;
}

export function effect(fn) {
  const eff = { fn, deps: new Set(), userCleanup: null, disposed: false };
  onCleanup(() => {
    eff.disposed = true;
    cleanupObserver(eff);
  });
  runEffect(eff);
}

export function batch(fn) {
  batchDepth++;
  try {
    return fn();
  } finally {
    batchDepth--;
    if (batchDepth === 0 && pendingEffects.size > 0) {
      flushEffects();
    }
  }
}

// --- DOM Primitives ---

export function template(html, isSVG) {
  let cached;
  return () => {
    if (!cached) {
      const t = document.createElement("template");
      t.innerHTML = html;
      cached = isSVG ? t.content.firstChild.firstChild : t.content.firstChild;
    }
    return cached.cloneNode(true);
  };
}

export function text(node, fn) {
  if (typeof fn === "function") {
    effect(() => {
      const v = fn();
      node.data = v == null || v === false ? "" : String(v);
    });
  } else {
    node.data = fn == null || fn === false ? "" : String(fn);
  }
}

export function insert(anchor, val, prev, mode) {
  if (mode === undefined) mode = anchor && anchor.nodeType === 1 ? 1 : 0;
  const isSole = mode === 1;
  const isContainer = mode === 1 || mode === 2;
  while (val && val.$$nn) val = val.__nnRender();
  if (val == null || val === false || val === true) {
    if (prev && prev.length) {
      for (let i = 0; i < prev.length; i++) $unmount(prev[i]);
      prev.length = 0;
    }
    if (isSole) anchor.textContent = "";
    return prev || [];
  }
  if (typeof val === "string" || typeof val === "number") {
    const s = String(val);
    if (isSole) {
      if (prev && prev.length) {
        for (let i = 0; i < prev.length; i++) $unmount(prev[i]);
        prev.length = 0;
      }
      if (anchor.textContent !== s) anchor.textContent = s;
      return prev || [];
    }
    if (prev && prev.length === 1 && prev[0].nodeType === 3) {
      if (prev[0].data !== s) prev[0].data = s;
      return prev;
    }
    if (prev && prev.length) {
      for (let i = 0; i < prev.length; i++) $unmount(prev[i]);
      prev.length = 0;
    }
    const tn = document.createTextNode(s);
    if (isContainer) anchor.appendChild(tn);
    else if (anchor && anchor.parentNode) anchor.parentNode.insertBefore(tn, anchor);
    const out = prev || [];
    out.push(tn);
    return out;
  }
  if (val instanceof Node && val.nodeType !== 11) {
    const n = val.parentNode && (!prev || !prev.includes(val)) ? val.cloneNode(true) : val;
    if (prev && prev.length) {
      for (let i = 0; i < prev.length; i++) {
        if (prev[i] !== n) $unmount(prev[i]);
      }
      prev.length = 0;
    } else if (isSole && anchor.firstChild && anchor.firstChild !== n) {
      anchor.textContent = "";
    }
    const out = prev || [];
    const parent = isContainer ? anchor : (anchor ? anchor.parentNode : null);
    const refNode = isContainer ? null : anchor;
    if (parent) {
      if (n.parentNode !== parent || n.nextSibling !== refNode) parent.insertBefore(n, refNode);
      out.push(n);
    }
    return out;
  }
  const next = [];
  const pushOne = (item) => {
    while (item && item.$$nn) item = item.__nnRender();
    if (item == null || item === false || item === true) return;
    if (Array.isArray(item)) {
      for (let i = 0; i < item.length; i++) pushOne(item[i]);
    } else if (item instanceof DocumentFragment) {
      let c = item.firstChild;
      while (c) {
        const nx = c.nextSibling;
        next.push(c);
        c = nx;
      }
    } else if (item instanceof Node) {
      next.push(item.parentNode && (!prev || !prev.includes(item)) ? item.cloneNode(true) : item);
    } else {
      next.push(document.createTextNode(String(item)));
    }
  };
  pushOne(val);
  if (prev && prev.length) {
    for (let i = 0; i < prev.length; i++) {
      if (!next.includes(prev[i])) {
        $unmount(prev[i]);
      }
    }
    prev.length = 0;
  } else if (isSole && anchor.firstChild) {
    anchor.textContent = "";
  }
  const out = prev || [];
  const parent = isContainer ? anchor : (anchor ? anchor.parentNode : null);
  const refNode = isContainer ? null : anchor;
  if (parent) {
    for (let i = 0; i < next.length; i++) {
      parent.insertBefore(next[i], refNode);
      out.push(next[i]);
    }
  }
  return out;
}

export function attr(el, name, fn) {
  const apply = (v) => {
    if (v == null || v === false) el.removeAttribute(name);
    else el.setAttribute(name, v === true ? "" : String(v));
  };
  if (typeof fn === "function") effect(() => apply(fn()));
  else apply(fn);
}

export function prop(el, name, fn) {
  const apply = (v) => {
    el[name] = v == null ? "" : v;
  };
  if (typeof fn === "function") effect(() => apply(fn()));
  else apply(fn);
}

export function style(el, fn) {
  let prev = {};
  const apply = (next) => {
    if (!next || typeof next !== "object") return;
    for (const k in prev) {
      if (!(k in next)) el.style[k] = "";
    }
    for (const k in next) {
      el.style[k] = next[k] == null ? "" : String(next[k]);
    }
    prev = next;
  };
  if (typeof fn === "function") effect(() => apply(fn()));
  else apply(fn);
}

function _setIndirectedEv(el, evKey, domEv, handler, isCap) {
  if (!el.__nnEvs) el.__nnEvs = Object.create(null);
  if (!(evKey in el.__nnEvs)) {
    el.addEventListener(domEv, (e) => {
      const fn = el.__nnEvs && el.__nnEvs[evKey];
      if (typeof fn === "function") fn(e);
    }, isCap);
  }
  el.__nnEvs[evKey] = handler;
}

export function on(el, event, handler) {
  if (typeof handler !== "function") return;
  _setIndirectedEv(el, event, event, handler, false);
  onCleanup(() => {
    if (el.__nnEvs && el.__nnEvs[event] === handler) el.__nnEvs[event] = null;
  });
}

export function applyDocAttrs(htmlAttrs, bodyAttrs) {
  if (typeof document === "undefined") return;
  const apply = (el, attrs) => {
    if (!el || !attrs || typeof attrs !== "object") return;
    for (const k in attrs) {
      const v = attrs[k];
      if (v == null || v === false || k === "suppressHydrationWarning") continue;
      if (k === "className" || k === "class") {
        const parts = String(v).trim().split(/\s+/).filter(Boolean);
        for (let i = 0; i < parts.length; i++) el.classList.add(parts[i]);
      } else if (k === "style") {
        if (typeof v === "string") el.setAttribute("style", v);
        else if (typeof v === "object") Object.assign(el.style, v);
      } else {
        el.setAttribute(k, v === true ? "" : String(v));
      }
    }
  };
  apply(document.documentElement, htmlAttrs);
  apply(document.body, bodyAttrs);
}

export function spread(el, getProps) {
  let prevProps = {};
  let prevEvKeys = [];
  const allowSpreadChildren = el && el.childNodes && el.childNodes.length === 0;
  let prevChildren = undefined;
  effect(() => {
    const props = (typeof getProps === "function" ? getProps() : getProps) || {};
    const nextEvKeys = [];
    for (const k in prevProps) {
      if (!(k in props) && k !== "children" && k !== "key" && !k.startsWith("on")) {
        if (k === "ref") $ref(el, null);
        else if (k === "className") el.removeAttribute("class");
        else el.removeAttribute(k);
      }
    }
    for (let i = 0; i < prevEvKeys.length; i++) {
      if (el.__nnEvs) el.__nnEvs[prevEvKeys[i]] = null;
    }
    const tag = el && el.tagName;
    const isTextInput = tag === "TEXTAREA" || (tag === "INPUT" && el.type !== "checkbox" && el.type !== "radio");
    for (const [k, v] of Object.entries(props)) {
      if (k === "children" || k === "key") continue;
      if (k === "ref") {
        $ref(el, v);
        continue;
      }
      if (k.startsWith("on") && typeof v === "function") {
        let ev = k.slice(2).toLowerCase();
        let isCap = false;
        if (ev.endsWith("capture") && ev.length > 7) {
          ev = ev.slice(0, -7);
          isCap = true;
        }
        if (ev === "doubleclick") ev = "dblclick";
        if (ev === "change" && isTextInput) ev = "input";
        const evKey = isCap ? ev + ":capture" : ev;
        _setIndirectedEv(el, evKey, ev, v, isCap);
        nextEvKeys.push(evKey);
      } else if (k === "className") {
        el.setAttribute("class", v == null ? "" : String(v));
      } else if (k === "style" && v && typeof v === "object") {
        Object.assign(el.style, v);
      } else if (k in el && k !== "list" && k !== "form") {
        el[k] = v;
      } else if (v == null || v === false) {
        el.removeAttribute(k);
      } else {
        el.setAttribute(k, v === true ? "" : String(v));
      }
    }
    if (allowSpreadChildren && "children" in props && props.children !== prevChildren) {
      prevChildren = props.children;
      const nodes = toNodes(props.children);
      el.replaceChildren(...nodes);
    }
    prevProps = props;
    prevEvKeys = nextEvKeys;
  });
}

// --- Structural Primitives (Comment-Anchor Mounted, Owner-Scoped) ---

export function when(anchor, cond, renderThen, renderElse) {
  let activeKey = undefined;
  let activeDispose = null;
  let activeNodes = [];

  const clear = () => {
    if (activeDispose) {
      activeDispose();
      activeDispose = null;
    }
    for (let i = 0; i < activeNodes.length; i++) {
      activeNodes[i].remove();
    }
    activeNodes = [];
  };

  onCleanup(clear);

  effect(() => {
    const nextKey = Boolean(cond());
    if (nextKey === activeKey) return;
    clear();
    activeKey = nextKey;
    const render = nextKey ? renderThen : renderElse;
    if (!render) return;
    createRoot((dispose) => {
      activeDispose = dispose;
      const out = render();
      activeNodes = insertBeforeAnchor(anchor, out);
    });
  });
}

export function each(anchor, getItems, keyFn, renderItem, mode) {
  if (mode === undefined) mode = anchor && anchor.nodeType === 1 ? 1 : 0;
  const isSole = mode === 1;
  const isContainer = mode === 1 || mode === 2;
  let entries = []; // { key, nodes, dispose, setItem, setIndex }

  const disposeAll = () => {
    for (let i = 0; i < entries.length; i++) {
      entries[i].dispose();
      if (!isSole) {
        for (let j = 0; j < entries[i].nodes.length; j++) {
          entries[i].nodes[j].remove();
        }
      }
    }
    if (isSole && entries.length > 0) anchor.textContent = "";
    entries = [];
  };

  onCleanup(disposeAll);

  effect(() => {
    const list = getItems() || [];
    if (list.length === 0) {
      disposeAll();
      return;
    }

    const prevByKey = new Map();
    for (let i = 0; i < entries.length; i++) {
      prevByKey.set(entries[i].key, entries[i]);
    }

    const nextEntries = new Array(list.length);
    const seen = new Set();
    let reusedCount = 0;

    // Batch signal dispatches (setItem + setIndex) so item effects flush once (1.5x-2.3x faster).
    batch(() => {
      for (let i = 0; i < list.length; i++) {
        const item = list[i];
        const key = keyFn ? keyFn(item, i) : i;
        seen.add(key);
        let entry = prevByKey.get(key);
        if (entry) {
          reusedCount++;
          entry.setItem(item);
          entry.setIndex(i);
        } else {
          const [itemGet, itemSet] = signal(item);
          const [idxGet, idxSet] = signal(i);
          let nodes = [];
          let dispose;
          createRoot((d) => {
            dispose = d;
            const out = renderItem(itemGet, idxGet);
            nodes = toNodeArray(out);
          });
          entry = { key, nodes, dispose, setItem: itemSet, setIndex: idxSet };
        }
        nextEntries[i] = entry;
      }
    });

    // Fast batched DOM mount / full replace using single native C++ call (replaceChildren / append / before).
    if (reusedCount === 0) {
      const allNodes = [];
      for (let i = 0; i < nextEntries.length; i++) {
        const ns = nextEntries[i].nodes;
        for (let j = 0; j < ns.length; j++) allNodes.push(ns[j]);
      }
      if (isSole) {
        for (let i = 0; i < entries.length; i++) entries[i].dispose();
        if (allNodes.length <= 8192) {
          anchor.replaceChildren(...allNodes);
        } else {
          const f = document.createDocumentFragment();
          for (let i = 0; i < allNodes.length; i++) f.appendChild(allNodes[i]);
          anchor.replaceChildren(f);
        }
        entries = nextEntries;
        return;
      }
      if (entries.length === 0 && allNodes.length > 0 && allNodes.length <= 8192) {
        if (isContainer) anchor.append(...allNodes);
        else if (anchor && anchor.parentNode) anchor.before(...allNodes);
        entries = nextEntries;
        return;
      }
    }

    // Dispose removed entries synchronously
    for (let i = 0; i < entries.length; i++) {
      if (!seen.has(entries[i].key)) {
        entries[i].dispose();
        for (let j = 0; j < entries[i].nodes.length; j++) {
          entries[i].nodes[j].remove();
        }
      }
    }

    // Minimal backward anchor insertion to guarantee exact order
    let refNode = isContainer ? null : anchor;
    const parent = isContainer ? anchor : (anchor ? anchor.parentNode : null);
    if (parent) {
      for (let i = nextEntries.length - 1; i >= 0; i--) {
        const nodes = nextEntries[i].nodes;
        for (let j = nodes.length - 1; j >= 0; j--) {
          if (nodes[j].nextSibling !== refNode) {
            parent.insertBefore(nodes[j], refNode);
          }
          refNode = nodes[j];
        }
      }
    }

    entries = nextEntries;
  });
}

// Context snapshot registry so async components and Suspense boundaries retain
// enclosing Context.Provider values (e.g. ToastProvider, TenantProvider) when resuming.
const _activeCtx = new Map();
let _ctxSnapCache = null;

export function pushCtx(ctx, val) {
  _ctxSnapCache = null;
  const prev = ctx._value;
  ctx._value = val;
  _activeCtx.set(ctx, val);
  return prev;
}

export function popCtx(ctx, prev, hadPrev) {
  _ctxSnapCache = null;
  ctx._value = prev;
  if (hadPrev) _activeCtx.set(ctx, prev);
  else _activeCtx.delete(ctx);
}

export function snapCtx() {
  if (_activeCtx.size === 0) return null;
  if (_ctxSnapCache !== null) return _ctxSnapCache;
  const m = new Map(_activeCtx);
  let owners = null;
  let cells = null;
  for (const [ctx] of _activeCtx) {
    if (ctx && ctx._ownerStack && ctx._ownerStack.length > 0) {
      if (!owners) owners = new Map();
      owners.set(ctx, ctx._ownerStack[ctx._ownerStack.length - 1]);
    }
    if (ctx && ctx._cellStack && ctx._cellStack.length > 0) {
      if (!cells) cells = new Map();
      cells.set(ctx, ctx._cellStack[ctx._cellStack.length - 1]);
    }
  }
  if (owners) m._owners = owners;
  if (cells) m._cells = cells;
  m._shared = true;
  _ctxSnapCache = m;
  return m;
}

export function runCtx(snap, fn) {
  if (!snap || snap.size === 0) return fn();
  _ctxSnapCache = null;
  const saved = [];
  const pushedOwners = [];
  const pushedCells = [];
  const owners = snap._owners;
  const cells = snap._cells;
  for (const [ctx, val] of snap) {
    const had = _activeCtx.has(ctx);
    saved.push([ctx, ctx._value, had]);
    ctx._value = val;
    _activeCtx.set(ctx, val);
    if (owners && owners.has(ctx) && ctx._ownerStack) {
      ctx._ownerStack.push(owners.get(ctx));
      pushedOwners.push(ctx);
    }
    if (cells && cells.has(ctx) && ctx._cellStack) {
      ctx._cellStack.push(cells.get(ctx));
      pushedCells.push(ctx);
    }
  }
  try {
    return fn();
  } finally {
    _ctxSnapCache = null;
    for (let i = pushedCells.length - 1; i >= 0; i--) {
      pushedCells[i]._cellStack.pop();
    }
    for (let i = pushedOwners.length - 1; i >= 0; i--) {
      pushedOwners[i]._ownerStack.pop();
    }
    for (let i = saved.length - 1; i >= 0; i--) {
      const [ctx, prev, had] = saved[i];
      ctx._value = prev;
      if (had) _activeCtx.set(ctx, prev);
      else _activeCtx.delete(ctx);
    }
  }
}

const _nnNodeCache = new WeakMap();

export function toNodes(out) {
  if (out == null || out === false || out === true) return [];
  if (out && out.$$nn && typeof out.__nnRender === "function") {
    if (!out.type) {
      const cached = _nnNodeCache.get(out);
      if (cached && cached.length > 0) {
        const live = cached.filter((n) => n && n.parentNode);
        if (live.length > 0) return live;
      }
      const res = toNodes(out.__nnRender());
      _nnNodeCache.set(out, res.map((n) => (n && n.__nnReuseOf ? n.__nnReuseOf : n)));
      return res;
    }
    return toNodes(out.__nnRender());
  }
  if (out instanceof DocumentFragment) {
    const res = [];
    let c = out.firstChild;
    while (c) {
      const nx = c.nextSibling;
      res.push(c);
      c = nx;
    }
    return res;
  }
  if (out instanceof Node) {
    return [out];
  }
  if (typeof out === "string" || typeof out === "number") {
    return [document.createTextNode(String(out))];
  }
  if (out && typeof out.then === "function") {
    const anchor = document.createComment("nn-async");
    const snap = snapCtx();
    out.then(
      (resolved) => {
        if (!anchor.parentNode) return;
        runCtx(snap, () => {
          anchor.replaceWith(...toNodes(resolved));
        });
      },
      (err) => {
        if (err && String(err.message || "").startsWith("NEXT_REDIRECT:") && err.url && typeof window !== "undefined") {
          window.history.replaceState(null, "", err.url);
          window.dispatchEvent(new PopStateEvent("popstate"));
        } else {
          console.error("[native-next] async component error:", err);
        }
      },
    );
    return [anchor];
  }
  if (Array.isArray(out)) {
    const res = [];
    for (let i = 0; i < out.length; i++) {
      const item = out[i];
      if (item == null || item === false || item === true) continue;
      if (item instanceof Node && item.nodeType !== 11) {
        res.push(item);
      } else if (typeof item === "string" || typeof item === "number") {
        res.push(document.createTextNode(String(item)));
      } else {
        const sub = toNodes(item);
        for (let j = 0; j < sub.length; j++) res.push(sub[j]);
      }
    }
    return res;
  }
  return [document.createTextNode(String(out))];
}

function toNodeArray(out) {
  return toNodes(out);
}

function insertBeforeAnchor(anchor, out) {
  const nodes = toNodeArray(out);
  const parent = anchor.parentNode;
  if (parent) {
    for (let i = 0; i < nodes.length; i++) {
      parent.insertBefore(nodes[i], anchor);
    }
  }
  return nodes;
}

export function mount(target, render) {
  return createRoot((dispose) => {
    let attempts = 0;
    const run = () => {
      try {
        const out = render();
        const nodes = toNodeArray(out);
        target.replaceChildren(...nodes);
      } catch (thrown) {
        if (thrown && typeof thrown.then === "function") {
          if (++attempts > 16) {
            console.error("[native-next] mount exceeded max suspense retry limit");
            return;
          }
          thrown.then(() => run(), (err) => console.error("[native-next] mount suspense error:", err));
          return;
        }
        throw thrown;
      }
    };
    run();
    return dispose;
  });
}

export function fragment(children) {
  const f = document.createDocumentFragment();
  const nodes = toNodeArray(children);
  for (let i = 0; i < nodes.length; i++) f.appendChild(nodes[i]);
  return f;
}

// Dynamic JSX tag helper for local variables that may hold either a component function or an HTML tag string (e.g. `const Tag = "h2"`).
export function dynTag(tag, props = {}) {
  if (typeof tag === "function") return tag(props);
  if (typeof tag !== "string" || typeof document === "undefined") return document.createComment("dyn");
  const el = document.createElement(tag);
  for (const k in props) {
    if (k === "children" || k === "key") continue;
    const v = props[k];
    if (v == null || v === false) continue;
    if (k === "ref") {
      $ref(el, v);
    } else if (k === "style") {
      if (typeof v === "string") el.setAttribute("style", v);
      else if (typeof v === "object") Object.assign(el.style, v);
    } else if (k === "dangerouslySetInnerHTML") {
      if (v && v.__html != null) el.innerHTML = String(v.__html);
    } else if (k.startsWith("on") && typeof v === "function") {
      let ev = k.slice(2).toLowerCase();
      let isCap = false;
      if (ev.endsWith("capture") && ev.length > 7) {
        ev = ev.slice(0, -7);
        isCap = true;
      }
      if (ev === "doubleclick") ev = "dblclick";
      if (ev === "change" && (tag === "textarea" || (tag === "input" && props.type !== "checkbox" && props.type !== "radio"))) {
        ev = "input";
      }
      _setIndirectedEv(el, isCap ? ev + ":capture" : ev, ev, v, isCap);
    } else {
      const attrName = k === "className" ? "class" : k === "htmlFor" ? "for" : k;
      el.setAttribute(attrName, v === true ? "" : String(v));
    }
  }
  if (props.children != null) {
    el.append(...toNodes(props.children));
  }
  return el;
}

// --- RSC Client Island Hydration & Streamed Promise Revival ---

export function ensureStreamRegistry() {
  if (typeof window === "undefined") return null;
  if (!window.__nn) window.__nn = {};
  if (!window.__nn.promise) {
    const p = new Map();
    const g = (id) => {
      let e = p.get(id);
      if (!e) {
        let r, j;
        const pr = new Promise((res, rej) => { r = res; j = rej; });
        e = { pr, r, j, done: false };
        p.set(id, e);
      }
      return e;
    };
    window.__nn.p = p;
    window.__nn.promise = (id) => g(id).pr;
    window.__nn.resolve = (id, v) => {
      const e = g(id);
      if (!e.done) {
        e.done = true;
        e.pr._nnTracked = true;
        e.pr._nnStatus = "fulfilled";
        e.pr._nnValue = v;
        e.r(v);
      }
    };
    window.__nn.reject = (id, m) => {
      const e = g(id);
      if (!e.done) {
        e.done = true;
        const err = new Error(m);
        e.pr._nnTracked = true;
        e.pr._nnStatus = "rejected";
        e.pr._nnReason = err;
        e.j(err);
      }
    };
  }
  return window.__nn;
}

function reviveProps(val, reg) {
  if (val == null || typeof val !== "object") return val;
  if (Array.isArray(val)) return val.map((x) => reviveProps(x, reg));
  if (typeof val.$nnPromise === "number" && Object.keys(val).length === 1 && reg) {
    return reg.promise(val.$nnPromise);
  }
  const out = {};
  for (const k in val) out[k] = reviveProps(val[k], reg);
  return out;
}

export function callComp(Comp, props, hydrateEl) {
  if (typeof Comp === "function" && !Comp.__nnNative && typeof globalThis.__nnCompatCall === "function") {
    return globalThis.__nnCompatCall(Comp, props || {});
  }
  return Comp(props, hydrateEl);
}

export async function hydrateIslands(root, islands) {
  if (!root || !islands || typeof document === "undefined") return () => {};
  const reg = ensureStreamRegistry();
  const disposers = [];

  const hydrateNode = async (el, inheritedCtx = null) => {
    const id = el.getAttribute("data-id");
    const expName = el.getAttribute("data-export") || "default";
    const loader = id && islands[id];
    if (!loader) return;
    const rawProps = el.getAttribute("data-props");
    let props = {};
    if (rawProps) {
      try { props = reviveProps(JSON.parse(rawProps), reg); } catch {}
    }

    // Extract server-rendered children from `<template data-nn-children>` into a single stable
    // `<nn-slot style="display:contents">` host element created ONCE. Because `Fragment` and
    // `Context.Provider` return node arrays directly (never detaching live nodes into a
    // DocumentFragment), returning the same `<nn-slot>` on outer Provider re-renders hits
    // `_morphNode`'s `oldNode === newNode` O(1) fast-path without touching nested islands.
    const slotTmpl = el.querySelector(":scope > template[data-nn-children]");
    if (slotTmpl) {
      const slotHTML = slotTmpl.innerHTML;
      let slotHost = null;
      props.children = {
        $$nn: true,
        __nnRender() {
          if (slotHost) return slotHost;
          const ctxSnap = snapCtx();
          slotHost = document.createElement("nn-slot");
          slotHost.style.display = "contents";
          slotHost.innerHTML = slotHTML;
          const nested = Array.from(slotHost.querySelectorAll("nn-island"));
          const topNested = nested.filter((n) => !n.parentElement || !n.parentElement.closest("nn-island"));
          for (let i = 0; i < topNested.length; i++) {
            void hydrateNode(topNested[i], ctxSnap);
          }
          return slotHost;
        },
      };
    }

    try {
      const mod = await loader();
      const Comp = expName === "default" ? (mod.default || mod) : mod[expName];
      if (typeof Comp !== "function") return;
      // React 19 Suspense loop: if an island calls `use(promise)` on a pending streamed
      // RSC promise, await the thrown thenable and retry hydration seamlessly.
      for (let attempt = 0; attempt < 32; attempt++) {
        let thrown = null;
        let dispose = null;
        const exec = () => createRoot((d) => {
          const out = callComp(Comp, props);
          const nodes = toNodes(out);
          if (el.parentNode) {
            el.replaceWith(...nodes);
          }
          return d;
        });
        try {
          dispose = inheritedCtx ? runCtx(inheritedCtx, exec) : exec();
        } catch (err) {
          if (err && typeof err.then === "function") {
            thrown = err;
          } else {
            throw err;
          }
        }
        if (!thrown) {
          disposers.push(dispose);
          return;
        }
        try {
          await thrown;
        } catch {
          // Promise rejected; next attempt will surface the rejection cleanly.
        }
      }
    } catch (err) {
      console.error("[native-next] island hydration error:", id, expName, err);
    }
  };

  // Hydrate top-level `<nn-island>` elements first; nested islands hydrate inside their parent's children.
  const all = Array.from(root.querySelectorAll("nn-island"));
  const topLevel = all.filter((el) => !el.parentElement || !el.parentElement.closest("nn-island"));
  await Promise.all(topLevel.map((el) => hydrateNode(el, null)));

  return () => {
    for (let i = disposers.length - 1; i >= 0; i--) {
      try { disposers[i](); } catch {}
    }
  };
}

// In-place hydration for compile-time pre-rendered static HTML (`data-nn-ssg="1"`).
// Queries `<nn-h>` interactive island markers directly via `root.querySelectorAll("nn-h")`
// so purely static page/layout/footer HTML stays untouched in the DOM with zero JS loaded.
export async function hydrateStaticIslands(root, islands) {
  if (!root || !islands || typeof document === "undefined") return () => {};
  const disposers = [];
  const allHosts = Array.from(root.querySelectorAll("nn-h"));
  const hosts = allHosts.filter((el) => !el.parentElement || !el.parentElement.closest("nn-h"));
  await Promise.all(
    hosts.map(async (host) => {
      const id = host.getAttribute("data-id");
      const expName = host.getAttribute("data-export") || "default";
      const loader = id && islands[id];
      if (!loader) return;
      const rawProps = host.getAttribute("data-props");
      let props = {};
      if (rawProps) {
        try { props = JSON.parse(rawProps); } catch {}
      }
      try {
        const mod = await loader();
        const Comp = expName === "default" ? (mod.default || mod) : mod[expName];
        if (typeof Comp !== "function") return;
        const dispose = createRoot((d) => {
          const out = callComp(Comp, props);
          const nodes = toNodes(out);
          if (host.parentNode) {
            host.replaceWith(...nodes);
          }
          return d;
        });
        disposers.push(dispose);
      } catch (err) {
        console.error("[native-next] static island hydration error:", id, expName, err);
      }
    }),
  );
  return () => {
    for (let i = disposers.length - 1; i >= 0; i--) {
      try { disposers[i](); } catch {}
    }
  };
}
