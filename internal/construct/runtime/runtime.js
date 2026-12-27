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
    let cur = null;
    const prop = "$$" + e.type;
    Object.defineProperty(e, "currentTarget", { configurable: true, get() { return cur; } });
    try {
      while (n && n !== document) {
        if (typeof n[prop] === "function") {
          cur = n;
          n[prop](e);
          if (e.cancelBubble) return;
        }
        n = n.parentNode;
      }
    } finally {
      cur = null;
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

let _unmountGen = 0;
let _unmountDepth = 0;
let _unmountWasConn = false;

function _collectUnmountConn(node, refs, disposes) {
  const ld = node.__nnLayoutDispose;
  if (ld !== undefined && ld !== null) {
    node.__nnLayoutDispose = null;
    try { ld(); } catch {}
  }
  if (node.__nnRef !== undefined || node.__nnRefClean !== undefined) refs.push(node);
  if (node.__nnDispose !== undefined && node.__nnDispose !== null) disposes.push(node);
  if (!node.__nnLeaf) {
    for (let ch = node.firstChild; ch; ch = ch.nextSibling) {
      if (ch.nodeType !== 3) _collectUnmountConn(ch, refs, disposes);
    }
  }
}

function _collectUnmountDetached(node, gen, refs, disposes) {
  node.__nnUG = gen;
  const ld = node.__nnLayoutDispose;
  if (ld !== undefined && ld !== null) {
    node.__nnLayoutDispose = null;
    try { ld(); } catch {}
  }
  if (node.__nnRef !== undefined || node.__nnRefClean !== undefined) refs.push(node);
  if (node.__nnDispose !== undefined && node.__nnDispose !== null) disposes.push(node);
  if (!node.__nnLeaf) {
    for (let ch = node.firstChild; ch; ch = ch.nextSibling) {
      if (ch.nodeType !== 3) _collectUnmountDetached(ch, gen, refs, disposes);
    }
  }
}

export function $unmount(node) {
  if (!node) return;
  if (_unmountDepth > 0) {
    if (_unmountWasConn ? !node.isConnected : node.__nnUG === _unmountGen) return;
  }
  if (node.nodeType === 3) {
    if (_unmountDepth === 0 && node.parentNode) node.remove();
    return;
  }
  // Zero-allocation fast path for leaf-cleanup or childless nodes.
  if (node.__nnLeaf || !node.firstChild) {
    const ld = node.__nnLayoutDispose;
    if (ld !== undefined && ld !== null) {
      node.__nnLayoutDispose = null;
      try { ld(); } catch {}
    }
    if (node.__nnRef !== undefined || node.__nnRefClean !== undefined) $ref(node, null);
    if (node.parentNode) node.remove();
    const fn = node.__nnDispose;
    if (fn !== undefined && fn !== null) {
      node.__nnDispose = null;
      try { fn(); } catch {}
    }
    return;
  }
  const isTop = _unmountDepth === 0;
  const wasConn = isTop ? node.isConnected : _unmountWasConn;
  const refs = [];
  const disposes = [];
  if (wasConn) {
    _collectUnmountConn(node, refs, disposes);
  } else {
    const gen = isTop ? ++_unmountGen : _unmountGen;
    _collectUnmountDetached(node, gen, refs, disposes);
  }
  for (let i = 0; i < refs.length; i++) $ref(refs[i], null);
  if (node.parentNode) node.remove();
  if (isTop) _unmountWasConn = wasConn;
  _unmountDepth++;
  try {
    for (let i = 0; i < disposes.length; i++) {
      const n = disposes[i];
      const fn = n.__nnDispose;
      if (fn !== undefined && fn !== null) {
        n.__nnDispose = null;
        try { fn(); } catch {}
      }
    }
  } finally {
    _unmountDepth--;
    if (isTop) _unmountWasConn = false;
  }
}

// Dispose-only teardown (runs layout disposes, ref cleanups, and passive disposes WITHOUT
// calling node.remove()). Used before container.replaceChildren(...) to avoid N live removals.
export function $dispose(node) {
  if (!node || node.nodeType === 3) return;
  if (node.__nnLeaf || !node.firstChild) {
    const ld = node.__nnLayoutDispose;
    if (ld !== undefined && ld !== null) {
      node.__nnLayoutDispose = null;
      try { ld(); } catch {}
    }
    if (node.__nnRef !== undefined || node.__nnRefClean !== undefined) $ref(node, null);
    const fn = node.__nnDispose;
    if (fn !== undefined && fn !== null) {
      node.__nnDispose = null;
      try { fn(); } catch {}
    }
    return;
  }
  const gen = _unmountDepth === 0 ? ++_unmountGen : _unmountGen;
  const refs = [];
  const disposes = [];
  _collectUnmountDetached(node, gen, refs, disposes);
  for (let i = 0; i < refs.length; i++) $ref(refs[i], null);
  _unmountDepth++;
  try {
    for (let i = 0; i < disposes.length; i++) {
      const n = disposes[i];
      const fn = n.__nnDispose;
      if (fn !== undefined && fn !== null) {
        n.__nnDispose = null;
        try { fn(); } catch {}
      }
    }
  } finally {
    _unmountDepth--;
  }
}

let _actHiddenDepth = 0;
export function $actHidden() {
  return _actHiddenDepth > 0;
}
export function $actEnterHidden() {
  _actHiddenDepth++;
}
export function $actExitHidden() {
  if (_actHiddenDepth > 0) _actHiddenDepth--;
}
export function $suspendTree(node) {
  if (!node || node.nodeType === 3) return;
  if (typeof node.__nnSuspend === "function") {
    try { node.__nnSuspend(); } catch {}
  }
  if (node.__nnRef !== undefined && node.__nnRef !== null) {
    node.__nnSavedRef = node.__nnRef;
    node.__nnSavedRefVal = node.__nnRefVal;
    $ref(node, null);
  }
  if (node.firstChild) {
    let ch = node.firstChild;
    while (ch) {
      const next = ch.nextSibling;
      $suspendTree(ch);
      ch = next;
    }
  }
}
export function $resumeTree(node) {
  if (!node || node.nodeType === 3) return;
  if (node.__nnSavedRef !== undefined) {
    const sr = node.__nnSavedRef;
    const sv = node.__nnSavedRefVal;
    node.__nnSavedRef = undefined;
    node.__nnSavedRefVal = undefined;
    $ref(node, sr, sv);
  }
  if (typeof node.__nnResume === "function") {
    try { node.__nnResume(); } catch {}
  }
  if (node.firstChild) {
    let ch = node.firstChild;
    while (ch) {
      const next = ch.nextSibling;
      $resumeTree(ch);
      ch = next;
    }
  }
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
const _trTypes = [];
export function $trEnter() {
  _trDepth++;
}
export function $trExit() {
  if (_trDepth > 0 && --_trDepth === 0) {
    _trTypes.length = 0;
    if (_trEnd.size > 0) {
      const cbs = Array.from(_trEnd);
      _trEnd.clear();
      for (let i = 0; i < cbs.length; i++) {
        try { cbs[i](); } catch {}
      }
    }
  }
}
export function $addTrType(t) {
  if (_trDepth > 0 && typeof t === "string" && t) _trTypes.push(t);
}
export function $getTrTypes() {
  return _trTypes.slice();
}
export function $onTrEnd(fn) {
  if (_trDepth > 0 && typeof fn === "function") _trEnd.add(fn);
}
const _hasYield = typeof scheduler !== "undefined" && typeof scheduler.yield === "function";
let _mc = null;
let _mcQ = [];
function _scheduleDefer(tok, fn) {
  if (_hasYield) {
    scheduler.yield().then(() => {
      if (!tok.c) fn();
    });
  } else if (typeof MessageChannel !== "undefined") {
    if (!_mc) {
      _mc = new MessageChannel();
      _mc.port1.onmessage = () => {
        const q = _mcQ;
        _mcQ = [];
        for (let i = 0; i < q.length; i++) {
          if (!q[i][0].c) q[i][1]();
        }
      };
    }
    _mcQ.push([tok, fn]);
    if (_mcQ.length === 1) _mc.port2.postMessage(0);
  } else {
    tok.t = setTimeout(() => {
      if (!tok.c) fn();
    }, 0);
  }
}
export function $defer(fn, prev) {
  if (prev) {
    prev.c = true;
    if (prev.t) clearTimeout(prev.t);
  }
  if (!fn) return 0;
  const tok = { c: false, t: 0 };
  _scheduleDefer(tok, fn);
  return tok;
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

function _runFormSubmit(el, e, curFn) {
  if (typeof curFn !== "function") return;
  e.preventDefault();
  const curCell = el.$$nnFormCell || null;
  const seq = (el.$$nnFormSeq = (el.$$nnFormSeq || 0) + 1);
  const fd = typeof FormData !== "undefined" ? new FormData(el, e.submitter || undefined) : null;
  const method = (el.getAttribute("method") || "get").toLowerCase();
  _notifyFormCell(curCell, { pending: true, data: fd, method, action: curFn });
  $trEnter();
  const finish = (ok) => {
    if (ok && typeof el.reset === "function") {
      try { el.reset(); } catch {}
    }
    if (el.$$nnFormSeq === seq) _notifyFormCell(curCell, _FORM_IDLE);
    $trExit();
  };
  try {
    const res = curFn(fd);
    if (res && typeof res.then === "function") {
      res.then(() => finish(true), () => finish(false));
      return;
    }
  } catch (err) {
    finish(false);
    throw err;
  }
  finish(true);
}

let _formBtnDelegated = false;
function _ensureFormBtnDelegation() {
  if (_formBtnDelegated || typeof document === "undefined") return;
  _formBtnDelegated = true;
  document.addEventListener("submit", (e) => {
    if (e.defaultPrevented) return;
    const submitter = e.submitter;
    const form = e.target;
    if (submitter && typeof submitter.$$nnFormAction === "function" && form && form.tagName === "FORM") {
      _runFormSubmit(form, e, submitter.$$nnFormAction);
    }
  });
}

export function $formBtnAct(el, fn) {
  if (!el) return;
  if (typeof fn !== "function") {
    el.$$nnFormAction = null;
    if (fn == null || fn === false) el.removeAttribute("formaction");
    else el.setAttribute("formaction", String(fn));
    return;
  }
  el.$$nnFormAction = fn;
  el.removeAttribute("formaction");
  _ensureFormBtnDelegation();
}

export function $formAct(el, fn, cell) {
  if (!el) return;
  if (cell) el.$$nnFormCell = cell;
  if (typeof fn !== "function") {
    el.$$nnFormFn = null;
    if (fn == null || fn === false) el.removeAttribute("action");
    else el.setAttribute("action", String(fn));
    return;
  }
  el.$$nnFormFn = fn;
  if (el.$$nnFormBound) return;
  el.$$nnFormBound = true;
  el.addEventListener("submit", (e) => {
    if (e.defaultPrevented) return;
    const submitter = e.submitter;
    const curFn = (submitter && typeof submitter.$$nnFormAction === "function")
      ? submitter.$$nnFormAction
      : el.$$nnFormFn;
    if (typeof curFn !== "function") return;
    _runFormSubmit(el, e, curFn);
  });
}

export function requestFormReset(form) {
  if (!form || typeof form.reset !== "function") return;
  if (_trDepth > 0) {
    $onTrEnd(() => {
      try { form.reset(); } catch {}
    });
  } else {
    queueMicrotask(() => {
      try { form.reset(); } catch {}
    });
  }
}

// Shared microtask flush queue for compile-time Bitmask-reduced components.
// Drains all Phase 1/2 state+DOM flushes (_flQ) first, then Phase 2.5 layout effects (_leQ)
// across all components (preventing cross-component write->read layout thrashing), then
// Phase 3 passive effects (_peQ) in FIFO order (capped at 50 passes for React 19 loop safety).
let _flQ = [];
let _flSwap = [];
let _leQ = [];
let _leSwap = [];
let _peQ = [];
let _peSwap = [];
let _flDraining = false;
export function $q(fn) {
  if (!_flDraining && _flQ.length === 0 && _leQ.length === 0 && _peQ.length === 0) queueMicrotask($fl);
  _flQ.push(fn);
}
export function $ql(fn) {
  if (!_flDraining && _flQ.length === 0 && _leQ.length === 0 && _peQ.length === 0) queueMicrotask($fl);
  _leQ.push(fn);
}
export function $qp(fn) {
  if (!_flDraining && _flQ.length === 0 && _leQ.length === 0 && _peQ.length === 0) queueMicrotask($fl);
  _peQ.push(fn);
}
export function $flSync() {
  if (_flDraining || (_flQ.length === 0 && _leQ.length === 0)) return;
  _flDraining = true;
  try {
    let passes = 0;
    while (_flQ.length > 0 || _leQ.length > 0) {
      if (++passes > 50) {
        _flQ.length = 0;
        _leQ.length = 0;
        console.error("[native-next] Maximum update depth exceeded in layout flush.");
        break;
      }
      if (_flQ.length > 0) {
        const q = _flQ;
        _flQ = _flSwap;
        _flSwap = q;
        try {
          for (let i = 0; i < q.length; i++) q[i]();
        } finally {
          q.length = 0;
        }
      }
      if (_flQ.length === 0 && _leQ.length > 0) {
        const le = _leQ;
        _leQ = _leSwap;
        _leSwap = le;
        try {
          for (let i = 0; i < le.length; i++) le[i]();
        } finally {
          le.length = 0;
        }
      }
    }
  } finally {
    _flDraining = false;
    if (_peQ.length > 0) queueMicrotask($fl);
  }
}

export function $fl() {
  if (_flDraining || (_flQ.length === 0 && _leQ.length === 0 && _peQ.length === 0)) return;
  _flDraining = true;
  try {
    let passes = 0;
    while (_flQ.length > 0 || _leQ.length > 0 || _peQ.length > 0) {
      if (++passes > 50) {
        _flQ.length = 0;
        _leQ.length = 0;
        _peQ.length = 0;
        console.error("[native-next] Maximum update depth exceeded in bitmask flush.");
        break;
      }
      if (_flQ.length > 0) {
        const q = _flQ;
        _flQ = _flSwap;
        _flSwap = q;
        try {
          for (let i = 0; i < q.length; i++) q[i]();
        } finally {
          q.length = 0;
        }
      }
      if (_flQ.length === 0 && _leQ.length > 0) {
        const le = _leQ;
        _leQ = _leSwap;
        _leSwap = le;
        try {
          for (let i = 0; i < le.length; i++) le[i]();
        } finally {
          le.length = 0;
        }
      }
      if (_flQ.length === 0 && _leQ.length === 0 && _peQ.length > 0) {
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
  let ref;
  return () => {
    let cached = ref ? ref.deref() : undefined;
    if (!cached) {
      const t = document.createElement("template");
      t.innerHTML = html;
      cached = isSVG ? t.content.firstChild.firstChild : t.content.firstChild;
      ref = typeof WeakRef !== "undefined" ? new WeakRef(cached) : { deref: () => cached };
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

    // Minimal Head/Tail + LIS reconciliation to guarantee exact order with minimum DOM moves
    const refNode = isContainer ? null : anchor;
    const parent = isContainer ? anchor : (anchor ? anchor.parentNode : null);
    if (parent) {
      $reconcile(parent, entries, nextEntries, refNode, true);
    }

    entries = nextEntries;
  });
}

// Compute Longest Increasing Subsequence indices on positive values (> 0) in arr.
function _lis(arr) {
  const n = arr.length;
  const prev = new Int32Array(n);
  const tails = [];
  for (let i = 0; i < n; i++) {
    const v = arr[i];
    if (v === 0) continue;
    let lo = 0;
    let hi = tails.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (arr[tails[mid]] < v) lo = mid + 1;
      else hi = mid;
    }
    if (lo > 0) prev[i] = tails[lo - 1];
    tails[lo] = i;
  }
  let len = tails.length;
  const res = new Int32Array(len);
  let k = len > 0 ? tails[len - 1] : 0;
  for (let i = len - 1; i >= 0; i--) {
    res[i] = k;
    k = prev[k];
  }
  return res;
}

// Head/Tail trimming + LIS keyed DOM reconciler shared by each() and compiled .map() loops.
// When isMulti is false, entries have shape { k, n } (single Node).
// When isMulti is true, entries have shape { key, nodes } (Node[]).
export function $reconcile(parent, oldEntries, nextEntries, refNode, isMulti) {
  const nextLen = nextEntries.length;
  if (nextLen === 0) return;

  if (!isMulti) {
    let s = 0;
    let e1 = oldEntries.length - 1;
    let e2 = nextLen - 1;
    while (s <= e1 && s <= e2 && oldEntries[s].k === nextEntries[s].k && nextEntries[s].n.parentNode === parent) {
      s++;
    }
    while (s <= e1 && s <= e2 && oldEntries[e1].k === nextEntries[e2].k && nextEntries[e2].n.parentNode === parent) {
      refNode = nextEntries[e2].n;
      e1--;
      e2--;
    }
    if (s > e2) return;
    if (s > e1) {
      for (let i = e2; i >= s; i--) {
        const n = nextEntries[i].n;
        parent.insertBefore(n, refNode);
        refNode = n;
      }
      return;
    }
    const toMove = e2 - s + 1;
    const oldPos = new Map();
    for (let i = s; i <= e1; i++) oldPos.set(oldEntries[i].k, i + 1);
    const sources = new Int32Array(toMove);
    let moved = false;
    let maxPos = 0;
    for (let i = 0; i < toMove; i++) {
      const en = nextEntries[s + i];
      const p = en.n.parentNode === parent ? (oldPos.get(en.k) || 0) : 0;
      sources[i] = p;
      if (p > 0) {
        if (p < maxPos) moved = true;
        else maxPos = p;
      }
    }
    const seq = moved ? _lis(sources) : null;
    let j = seq ? seq.length - 1 : -1;
    for (let i = toMove - 1; i >= 0; i--) {
      const n = nextEntries[s + i].n;
      if (sources[i] === 0) {
        parent.insertBefore(n, refNode);
      } else if (moved) {
        if (j >= 0 && i === seq[j]) {
          j--;
        } else {
          parent.insertBefore(n, refNode);
        }
      }
      refNode = n;
    }
    return;
  }

  // Multi-node entries ({ key, nodes }) for each()
  let s = 0;
  let e1 = oldEntries.length - 1;
  let e2 = nextLen - 1;
  while (s <= e1 && s <= e2 && oldEntries[s].key === nextEntries[s].key) {
    const ns = nextEntries[s].nodes;
    if (ns.length > 0 && ns[0].parentNode !== parent) break;
    s++;
  }
  while (s <= e1 && s <= e2 && oldEntries[e1].key === nextEntries[e2].key) {
    const ns = nextEntries[e2].nodes;
    if (ns.length > 0 && ns[0].parentNode !== parent) break;
    if (ns.length > 0) refNode = ns[0];
    e1--;
    e2--;
  }
  if (s > e2) return;
  if (s > e1) {
    for (let i = e2; i >= s; i--) {
      const ns = nextEntries[i].nodes;
      for (let m = ns.length - 1; m >= 0; m--) {
        parent.insertBefore(ns[m], refNode);
        refNode = ns[m];
      }
    }
    return;
  }
  const toMove = e2 - s + 1;
  const oldPos = new Map();
  for (let i = s; i <= e1; i++) oldPos.set(oldEntries[i].key, i + 1);
  const sources = new Int32Array(toMove);
  let moved = false;
  let maxPos = 0;
  for (let i = 0; i < toMove; i++) {
    const en = nextEntries[s + i];
    const ns = en.nodes;
    const p = (ns.length === 0 || ns[0].parentNode === parent) ? (oldPos.get(en.key) || 0) : 0;
    sources[i] = p;
    if (p > 0) {
      if (p < maxPos) moved = true;
      else maxPos = p;
    }
  }
  const seq = moved ? _lis(sources) : null;
  let j = seq ? seq.length - 1 : -1;
  for (let i = toMove - 1; i >= 0; i--) {
    const ns = nextEntries[s + i].nodes;
    if (ns.length === 0) continue;
    const pinned = sources[i] > 0 && (!moved || (j >= 0 && i === seq[j]));
    if (pinned) {
      if (moved && j >= 0 && i === seq[j]) j--;
      refNode = ns[0];
    } else {
      for (let m = ns.length - 1; m >= 0; m--) {
        if (ns[m].parentNode !== parent || ns[m].nextSibling !== refNode) {
          parent.insertBefore(ns[m], refNode);
        }
        refNode = ns[m];
      }
    }
  }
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
  const isCustom = tag.includes("-");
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
      let rawName = k.slice(2);
      let isCap = false;
      if (rawName.endsWith("Capture") && rawName.length > 7) {
        rawName = rawName.slice(0, -7);
        isCap = true;
      }
      let ev = rawName.toLowerCase();
      if (isCustom) {
        if (ev !== "click" && ev !== "input" && ev !== "change" && ev !== "focus" && ev !== "blur") ev = rawName;
      } else {
        if (ev === "doubleclick") ev = "dblclick";
        if (ev === "change" && (tag === "textarea" || (tag === "input" && props.type !== "checkbox" && props.type !== "radio"))) {
          ev = "input";
        }
      }
      _setIndirectedEv(el, isCap ? ev + ":capture" : ev, ev, v, isCap);
    } else if (isCustom && k !== "className" && k !== "class" && k !== "htmlFor") {
      $cprop(el, k, v);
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

export function reviveProps(val, reg) {
  if (val == null || typeof val !== "object") return val;
  if (Array.isArray(val)) return val.map((x) => reviveProps(x, reg));
  if (typeof val.$nnPromise === "number" && Object.keys(val).length === 1 && reg) {
    return reg.promise(val.$nnPromise);
  }
  if (typeof val.$nnType === "string") {
    switch (val.$nnType) {
      case "date": return new Date(val.v);
      case "bigint": return BigInt(val.v);
      case "regexp": return new RegExp(val.s, val.f);
      case "url": return new URL(val.v);
      case "map": return new Map((val.v || []).map(([k, v]) => [reviveProps(k, reg), reviveProps(v, reg)]));
      case "set": return new Set((val.v || []).map((v) => reviveProps(v, reg)));
      case "action": {
        const id = val.id;
        const bound = reviveProps(val.bound || [], reg);
        return async (...args) => {
          const res = await fetch(`/_nn_action/${id}`, {
            method: "POST",
            headers: { "content-type": "application/json" },
            body: JSON.stringify([...bound, ...args]),
          });
          if (!res.ok) throw new Error(await res.text());
          return res.json();
        };
      }
    }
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
export function $cprop(el, key, val) {
  if (!el) return;
  if (key in el) {
    el[key] = val;
    return;
  }
  if (val == null || val === false) el.removeAttribute(key);
  else el.setAttribute(key, val === true ? "" : String(val));
}

// --- React 19 Resource Preloading APIs, Head Metadata Hoisting, Stylesheet Precedence & Async Script Dedup ---
const _preloadedLinks = new Set();
const _stylePrecedenceOrder = [];
const _hoistedStyles = new Map(); // href -> { el, count, precedence }
const _loadedAsyncScripts = new Set();

function _insertByPrecedence(el, precedence) {
  if (typeof document === "undefined" || !document.head) return;
  const prec = String(precedence || "default");
  el.setAttribute("data-precedence", prec);
  let idx = _stylePrecedenceOrder.indexOf(prec);
  if (idx < 0) {
    _stylePrecedenceOrder.push(prec);
    document.head.appendChild(el);
    return;
  }
  // Insert after the last element of this precedence group (or before the first element of a later group).
  const head = document.head;
  const kids = head.children;
  let lastSame = null;
  let firstLater = null;
  for (let i = 0; i < kids.length; i++) {
    const p = kids[i].getAttribute("data-precedence");
    if (!p) continue;
    const pi = _stylePrecedenceOrder.indexOf(p);
    if (pi === idx) lastSame = kids[i];
    else if (pi > idx && !firstLater) firstLater = kids[i];
  }
  if (lastSame && lastSame.nextSibling) head.insertBefore(el, lastSame.nextSibling);
  else if (firstLater) head.insertBefore(el, firstLater);
  else head.appendChild(el);
}

export function prefetchDNS(href) {
  if (!href || typeof document === "undefined" || !document.head) return;
  const key = "dns-prefetch|" + href;
  if (_preloadedLinks.has(key)) return;
  _preloadedLinks.add(key);
  const el = document.createElement("link");
  el.rel = "dns-prefetch";
  el.href = String(href);
  document.head.appendChild(el);
}

export function preconnect(href, opts) {
  if (!href || typeof document === "undefined" || !document.head) return;
  const key = "preconnect|" + href;
  if (_preloadedLinks.has(key)) return;
  _preloadedLinks.add(key);
  const el = document.createElement("link");
  el.rel = "preconnect";
  el.href = String(href);
  if (opts && opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
  document.head.appendChild(el);
}

export function preload(href, opts) {
  if (!href || typeof document === "undefined" || !document.head) return;
  const asType = opts && opts.as ? String(opts.as) : "";
  const key = "preload|" + href + "|" + asType;
  if (_preloadedLinks.has(key)) return;
  _preloadedLinks.add(key);
  const el = document.createElement("link");
  el.rel = "preload";
  el.href = String(href);
  if (asType) el.as = asType;
  if (opts) {
    if (opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
    if (opts.integrity) el.integrity = String(opts.integrity);
    if (opts.nonce) el.nonce = String(opts.nonce);
    if (opts.fetchPriority) el.setAttribute("fetchpriority", String(opts.fetchPriority));
    if (opts.type) el.type = String(opts.type);
    if (opts.imageSrcSet) el.setAttribute("imagesrcset", String(opts.imageSrcSet));
    if (opts.imageSizes) el.setAttribute("imagesizes", String(opts.imageSizes));
    if (opts.media) el.media = String(opts.media);
  }
  document.head.appendChild(el);
}

export function preloadModule(href, opts) {
  if (!href || typeof document === "undefined" || !document.head) return;
  const key = "modulepreload|" + href;
  if (_preloadedLinks.has(key)) return;
  _preloadedLinks.add(key);
  const el = document.createElement("link");
  el.rel = "modulepreload";
  el.href = String(href);
  if (opts) {
    if (opts.as) el.as = String(opts.as);
    if (opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
    if (opts.integrity) el.integrity = String(opts.integrity);
    if (opts.nonce) el.nonce = String(opts.nonce);
  }
  document.head.appendChild(el);
}

export function preinit(href, opts) {
  if (!href || !opts || typeof document === "undefined" || !document.head) return;
  if (opts.as === "style") {
    const key = "style|" + href;
    if (_hoistedStyles.has(key)) return;
    const el = document.createElement("link");
    el.rel = "stylesheet";
    el.href = String(href);
    if (opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
    if (opts.integrity) el.integrity = String(opts.integrity);
    if (opts.nonce) el.nonce = String(opts.nonce);
    if (opts.fetchPriority) el.setAttribute("fetchpriority", String(opts.fetchPriority));
    _hoistedStyles.set(key, { el, count: 1, precedence: opts.precedence || "default" });
    _insertByPrecedence(el, opts.precedence || "default");
  } else if (opts.as === "script") {
    const src = String(href);
    if (_loadedAsyncScripts.has(src)) return;
    _loadedAsyncScripts.add(src);
    const el = document.createElement("script");
    el.async = true;
    el.src = src;
    if (opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
    if (opts.integrity) el.integrity = String(opts.integrity);
    if (opts.nonce) el.nonce = String(opts.nonce);
    if (opts.fetchPriority) el.setAttribute("fetchpriority", String(opts.fetchPriority));
    document.head.appendChild(el);
  }
}

export function preinitModule(href, opts) {
  if (!href || typeof document === "undefined" || !document.head) return;
  const src = String(href);
  if (_loadedAsyncScripts.has(src)) return;
  _loadedAsyncScripts.add(src);
  const el = document.createElement("script");
  el.type = "module";
  el.async = true;
  el.src = src;
  if (opts) {
    if (opts.crossOrigin != null) el.setAttribute("crossorigin", String(opts.crossOrigin));
    if (opts.integrity) el.integrity = String(opts.integrity);
    if (opts.nonce) el.nonce = String(opts.nonce);
  }
  document.head.appendChild(el);
}

// Hoists `<title>`, `<meta>`, `<link>` (including stylesheet `precedence`), `<style href precedence>`,
// and `<script async src>` from component subtrees into `document.head` with deduplication & cleanup.
export function $hoistHead(el) {
  if (!el || typeof document === "undefined" || !document.head) return null;
  const tag = el.tagName;
  if (el.hasAttribute && el.hasAttribute("itemprop")) return null;
  if (tag === "TITLE") {
    document.head.appendChild(el);
    return () => { if (el.parentNode) el.remove(); };
  }
  if (tag === "META") {
    document.head.appendChild(el);
    return () => { if (el.parentNode) el.remove(); };
  }
  if (tag === "LINK") {
    const rel = (el.getAttribute("rel") || "").toLowerCase();
    const href = el.getAttribute("href") || "";
    const prec = el.getAttribute("precedence");
    if (rel === "stylesheet" && prec != null && href) {
      const key = "style|" + href;
      const existing = _hoistedStyles.get(key);
      if (existing) {
        existing.count++;
        if (el.parentNode) el.remove();
        return () => {
          if (--existing.count <= 0) {
            _hoistedStyles.delete(key);
            if (existing.el.parentNode) existing.el.remove();
          }
        };
      }
      el.removeAttribute("precedence");
      _hoistedStyles.set(key, { el, count: 1, precedence: prec });
      _insertByPrecedence(el, prec);
      return () => {
        const cur = _hoistedStyles.get(key);
        if (cur && --cur.count <= 0) {
          _hoistedStyles.delete(key);
          if (cur.el.parentNode) cur.el.remove();
        }
      };
    }
    document.head.appendChild(el);
    return () => { if (el.parentNode) el.remove(); };
  }
  if (tag === "STYLE") {
    const href = el.getAttribute("href");
    const prec = el.getAttribute("precedence");
    if (href && prec != null) {
      const key = "inline-style|" + href;
      const existing = _hoistedStyles.get(key);
      if (existing) {
        existing.count++;
        if (el.parentNode) el.remove();
        return () => {
          if (--existing.count <= 0) {
            _hoistedStyles.delete(key);
            if (existing.el.parentNode) existing.el.remove();
          }
        };
      }
      el.removeAttribute("precedence");
      _hoistedStyles.set(key, { el, count: 1, precedence: prec });
      _insertByPrecedence(el, prec);
      return () => {
        const cur = _hoistedStyles.get(key);
        if (cur && --cur.count <= 0) {
          _hoistedStyles.delete(key);
          if (cur.el.parentNode) cur.el.remove();
        }
      };
    }
    return null;
  }
  if (tag === "SCRIPT") {
    const src = el.getAttribute("src");
    if (src && (el.async || el.hasAttribute("async"))) {
      if (_loadedAsyncScripts.has(src)) {
        if (el.parentNode) el.remove();
        return null;
      }
      _loadedAsyncScripts.add(src);
      document.head.appendChild(el);
      return null;
    }
    return null;
  }
  return null;
}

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
