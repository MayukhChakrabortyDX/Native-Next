// Native Next — Zero-VDOM React Compat Layer (@native-next/react-compat)
// Aliased transparently for `react`, `react-dom`, and `react-dom/client`
// so third-party npm packages (e.g. lucide-react, icon/UI helpers) work out of the box.
// Returns real DOM Nodes directly (with SVG namespace support) — zero Fiber, zero VDOM.
// Completely tree-shaken away (0 bytes) if no imported package references React.

import { template, $reconcile, toNodes, pushCtx, popCtx, snapCtx, runCtx, onCleanup, applyDocAttrs, $fl, $flSync, $id, $ref, $unmount, $trEnter, $trExit, $onTrEnd, $addTrType, $getTrTypes, $defer, $formCtx, $formAct, $formBtnAct, requestFormReset, $actHidden, $actEnterHidden, $actExitHidden, $suspendTree, $resumeTree, $cprop, $hoistHead, prefetchDNS, preconnect, preload, preloadModule, preinit, preinitModule } from "@native-next/runtime";

function _shallowEqual(a, b) {
  if (Object.is(a, b)) return true;
  if (!a || !b || typeof a !== "object" || typeof b !== "object") return false;
  const ka = Object.keys(a);
  const kb = Object.keys(b);
  if (ka.length !== kb.length) return false;
  for (let i = 0; i < ka.length; i++) {
    const k = ka[i];
    if (!Object.prototype.hasOwnProperty.call(b, k) || !Object.is(a[k], b[k])) return false;
  }
  return true;
}

const SVG_NS = "http://www.w3.org/2000/svg";
const UNITLESS_STYLES = /^(opacity|zIndex|fontWeight|lineHeight|flex|flexGrow|flexShrink|order|scale|columnCount|fillOpacity|strokeOpacity|zoom)$/;
const SVG_TAGS = new Set([
  "svg", "path", "circle", "rect", "line", "polyline", "polygon",
  "ellipse", "g", "defs", "clipPath", "mask", "linearGradient",
  "radialGradient", "stop", "use", "symbol", "text", "tspan", "pattern",
  "filter", "feGaussianBlur", "feDisplacementMap", "feColorMatrix",
  "feBlend", "feComposite", "feMerge", "feMergeNode", "feOffset",
  "feFlood", "foreignObject", "title", "desc", "image",
]);

// Callable Fragment function: works both as `createElement(Fragment, ...)` sentinel
// and when compiled Native Next code invokes `<Fragment key={...}>` directly as `Fragment(props)`.
export function Fragment(props) {
  return props && props.children !== undefined ? props.children : null;
}

let _idCounter = 0;
let _currentInst = null;
let _renderOwner = null;
const _errorBoundaryStack = [];

function _instFirstLiveNode(inst) {
  if (!inst) return null;
  if (inst.anchor && inst.anchor.parentNode) return inst.anchor;
  const ns = inst.nodes;
  if (!ns) return null;
  for (let i = 0; i < ns.length; i++) {
    const n = ns[i];
    if (!n) continue;
    if (n.parentNode) return n;
    if (n.__nnInst && n.__nnInst !== inst) {
      const sub = _instFirstLiveNode(n.__nnInst);
      if (sub) return sub;
    }
  }
  return null;
}

function _findAnchorBoundary(inst) {
  if (inst.anchor && inst.anchor.parentNode) {
    return { parent: inst.anchor.parentNode, refNode: inst.anchor, hasAnchor: true };
  }
  const live = _collectLiveNodes(inst.nodes, null, inst);
  for (let i = live.length - 1; i >= 0; i--) {
    if (live[i] && live[i].parentNode) {
      return { parent: live[i].parentNode, refNode: live[i].nextSibling, hasAnchor: false };
    }
  }
  return null;
}

function _markTreeReused(inst) {
  if (!inst || inst.disposed) return;
  inst._reused = true;
  if (inst._children) {
    for (let i = 0; i < inst._children.length; i++) _markTreeReused(inst._children[i]);
  }
}

function _evalChildren(inst, out) {
  inst._prevChildren = inst._children || [];
  for (let i = 0; i < inst._prevChildren.length; i++) {
    if (inst._prevChildren[i]) inst._prevChildren[i]._reused = false;
  }
  inst._children = [];
  inst._childCursor = 0;
  const prevOwner = _renderOwner;
  _renderOwner = inst;
  let nodes = null;
  try {
    nodes = toNodes(out);
    return nodes;
  } finally {
    _renderOwner = prevOwner;
    const prev = inst._prevChildren;
    if (prev && prev.length) {
      for (let i = 0; i < prev.length; i++) {
        const c = prev[i];
        if (!c || c._reused) continue;
        // Cached Pure AOT subtrees return their live DOM nodes directly without re-invoking
        // nested compat constructors. Preserve any child instance whose live anchor or node
        // is still contained in the returned nodes instead of disposing it.
        const probe = _instFirstLiveNode(c);
        if (nodes && probe) {
          let stillPresent = false;
          for (let j = 0; j < nodes.length; j++) {
            const n = nodes[j];
            if (n === probe || (n && n.nodeType === 1 && n.contains(probe))) {
              stillPresent = true;
              break;
            }
          }
          if (stillPresent) {
            _markTreeReused(c);
            inst._children.push(c);
            continue;
          }
        }
        if (c.anchor && typeof c.anchor.__nnDispose === "function") {
          c.anchor.__nnDispose();
        }
      }
    }
    inst._prevChildren = null;
  }
}

function _depsChanged(prev, next) {
  if (!prev || !next || prev.length !== next.length) return true;
  for (let i = 0; i < prev.length; i++) {
    if (!Object.is(prev[i], next[i])) return true;
  }
  return false;
}

function _collectLiveNodes(nodes, parent, owner, seen = new Set(), out = []) {
  if (!nodes) return out;
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i];
    if (!n) continue;
    const childInst = n.__nnInst;
    if (childInst && childInst !== owner && n === childInst.anchor) {
      _collectLiveNodes(childInst.nodes, parent, childInst, seen, out);
    }
    if ((!parent || n.parentNode === parent) && !seen.has(n)) {
      seen.add(n);
      out.push(n);
    }
  }
  return out;
}

function _disposeNodes(nodes) {
  if (!nodes) return;
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i];
    if (n) $unmount(n);
  }
}

const _insertionEffectQueue = [];
const _layoutEffectQueue = [];
const _passiveEffectQueue = [];
let _effectFlushScheduled = false;

function _runEffectList(inst, list) {
  if (inst.disposed || list.length === 0) return;
  for (let i = 0; i < list.length; i++) {
    const h = list[i];
    if (typeof h.cleanup === "function") {
      try { h.cleanup(); } catch {}
      h.cleanup = null;
    }
    try {
      const cl = h.fn();
      if (typeof cl === "function") h.cleanup = cl;
    } catch (err) {
      console.error("[native-next] compat effect error:", err);
    }
  }
}

function _flushEffects(inst) {
  if (inst.disposed) return;
  if (inst.pendingInsertionEffects && inst.pendingInsertionEffects.length > 0) {
    _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
  }
  if (inst.pendingLayoutEffects && inst.pendingLayoutEffects.length > 0) {
    _runEffectList(inst, inst.pendingLayoutEffects.splice(0, inst.pendingLayoutEffects.length));
  }
  if (inst.pendingEffects && inst.pendingEffects.length > 0) {
    _runEffectList(inst, inst.pendingEffects.splice(0, inst.pendingEffects.length));
  }
}

function _queueEffects(inst) {
  if (inst.pendingInsertionEffects && inst.pendingInsertionEffects.length > 0) {
    _insertionEffectQueue.push(inst);
  }
  if (inst.pendingLayoutEffects && inst.pendingLayoutEffects.length > 0) {
    _layoutEffectQueue.push(inst);
  }
  if (inst.pendingEffects && inst.pendingEffects.length > 0) {
    _passiveEffectQueue.push(inst);
  }
  if (!_effectFlushScheduled && (_insertionEffectQueue.length > 0 || _layoutEffectQueue.length > 0 || _passiveEffectQueue.length > 0)) {
    _effectFlushScheduled = true;
    queueMicrotask(() => {
      _effectFlushScheduled = false;
      if (_insertionEffectQueue.length > 0) {
        const list = _insertionEffectQueue.splice(0, _insertionEffectQueue.length);
        for (let i = 0; i < list.length; i++) {
          const cur = list[i];
          if (cur && !cur.disposed && cur.pendingInsertionEffects.length > 0) {
            _runEffectList(cur, cur.pendingInsertionEffects.splice(0, cur.pendingInsertionEffects.length));
          }
        }
      }
      if (_layoutEffectQueue.length > 0) {
        const list = _layoutEffectQueue.splice(0, _layoutEffectQueue.length);
        for (let i = 0; i < list.length; i++) {
          const cur = list[i];
          if (cur && !cur.disposed && cur.pendingLayoutEffects.length > 0) {
            _runEffectList(cur, cur.pendingLayoutEffects.splice(0, cur.pendingLayoutEffects.length));
          }
        }
      }
      if (_passiveEffectQueue.length > 0) {
        const list = _passiveEffectQueue.splice(0, _passiveEffectQueue.length);
        for (let i = 0; i < list.length; i++) {
          const cur = list[i];
          if (cur && !cur.disposed && cur.pendingEffects.length > 0) {
            _runEffectList(cur, cur.pendingEffects.splice(0, cur.pendingEffects.length));
          }
        }
      }
    });
  }
}

let _rerenderBurst = 0;
let _burstResetScheduled = false;
const MAX_RERENDER_BURST = 50;

let _suppressRefs = 0;

function _attachRefs(node) {
  if (!node) return;
  if (node.__nnRefPending !== undefined) {
    const r = node.__nnRefPending;
    node.__nnRefPending = undefined;
    $ref(node, r);
  } else if (node.__nnRef && !node.__nnRefAttached) {
    const r = node.__nnRef;
    node.__nnRef = null;
    $ref(node, r);
    node.__nnRefAttached = true;
  }
  if (node.childNodes) {
    for (let i = 0; i < node.childNodes.length; i++) _attachRefs(node.childNodes[i]);
  }
}

function _tagOwner(nodes, inst) {
  if (!nodes) return;
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i];
    if (n && n !== inst.anchor && !n.__nnOwnerInst) n.__nnOwnerInst = inst;
  }
}

function _transferOwnership(oldNode, newNode) {
  const oldOwner = oldNode.__nnOwnerInst;
  const newOwner = newNode.__nnOwnerInst;
  if (oldOwner && oldOwner !== newOwner && oldOwner.nodes) {
    const oi = oldOwner.nodes.indexOf(oldNode);
    if (oi !== -1) oldOwner.nodes[oi] = null;
  }
  if (newOwner && newOwner.nodes) {
    const ni = newOwner.nodes.indexOf(newNode);
    if (ni !== -1) newOwner.nodes[ni] = oldNode;
    oldNode.__nnOwnerInst = newOwner;
  }
}

function _morphNode(oldNode, newNode) {
  if (oldNode === newNode) return oldNode;
  if (!oldNode || !newNode || oldNode.nodeType !== newNode.nodeType) return null;
  if (oldNode.nodeType === 3) {
    if (oldNode.data !== newNode.data) oldNode.data = newNode.data;
    _transferOwnership(oldNode, newNode);
    return oldNode;
  }
  if (oldNode.nodeType === 8) {
    // Keep existing reused component anchor in place without disposing it.
    if (newNode.__nnReuseOf === oldNode) return oldNode;
    // Comment anchors (nested compat instances / portals): replace if different instance
    return null;
  }
  if (oldNode.nodeType !== 1 || oldNode.tagName !== newNode.tagName || oldNode.namespaceURI !== newNode.namespaceURI) {
    return null;
  }
  if (typeof newNode.__nnDispose === "function") {
    const fn = newNode.__nnDispose;
    newNode.__nnDispose = null;
    try { fn(); } catch {}
  }
  _transferOwnership(oldNode, newNode);
  // Sync attributes in-place
  const oldAttrs = oldNode.attributes;
  const newAttrs = newNode.attributes;
  if (oldAttrs.length > 0 || newAttrs.length > 0) {
    for (let i = oldAttrs.length - 1; i >= 0; i--) {
      const name = oldAttrs[i].name;
      if (!newNode.hasAttribute(name)) oldNode.removeAttribute(name);
    }
    for (let i = 0; i < newAttrs.length; i++) {
      const a = newAttrs[i];
      if (oldNode.getAttribute(a.name) !== a.value) oldNode.setAttribute(a.name, a.value);
    }
  }
  // Sync DOM properties only on form elements (avoids 3 prototype-chain `in` lookups on every SVG/div/span)
  const tag = oldNode.tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || tag === "OPTION") {
    if (oldNode.value !== newNode.value) oldNode.value = newNode.value;
    if (tag === "INPUT" && oldNode.checked !== newNode.checked) oldNode.checked = newNode.checked;
    if (tag === "OPTION" && oldNode.selected !== newNode.selected) oldNode.selected = newNode.selected;
  }
  // Sync indirected event handlers in-place (zero listener churn)
  const oldEvs = oldNode.__nnEvs;
  const newEvs = newNode.__nnEvs;
  if (oldEvs) {
    for (const ev in oldEvs) {
      if (!newEvs || !(ev in newEvs)) oldEvs[ev] = null;
    }
  }
  if (newEvs) {
    if (!oldNode.__nnEvs) oldNode.__nnEvs = Object.create(null);
    for (const evKey in newEvs) {
      if (!(evKey in oldNode.__nnEvs)) {
        const isCap = evKey.endsWith(":capture");
        const domEv = isCap ? evKey.slice(0, -8) : evKey;
        oldNode.addEventListener(domEv, (e) => {
          const fn = oldNode.__nnEvs && oldNode.__nnEvs[evKey];
          if (typeof fn === "function") fn(e);
        }, isCap);
      }
      oldNode.__nnEvs[evKey] = newEvs[evKey];
    }
  }
  // Sync ref on reused DOM node: detaches old ref (running React 19 cleanup or null) and attaches new ref if identity changed.
  const nextRef = newNode.__nnRefPending !== undefined ? newNode.__nnRefPending : (newNode.__nnRef || null);
  newNode.__nnRefPending = undefined;
  if (nextRef !== (oldNode.__nnRef || null)) {
    $ref(oldNode, nextRef);
    oldNode.__nnRefAttached = !!nextRef;
  }
  // If oldNode hosts React portals (e.g. Recharts ZIndexSvgPortal <g> layers) and newNode has
  // no direct React children, preserve the portaled DOM subtree instead of wiping it out.
  if (oldNode.__nnPortalTarget && newNode.childNodes.length === 0) {
    return oldNode;
  }
  // Morph children in-place using boundary-preserving reconciliation
  _reconcileNodes(oldNode, Array.from(oldNode.childNodes), Array.from(newNode.childNodes), null);
  return oldNode;
}

function _reconcileNodes(parent, prevNodes, nextNodes, anchor, ownerInst) {
  const prev = prevNodes || [];
  const rawNext = nextNodes || [];
  const prevSet = new Set(prev);
  const resolvedNext = [];
  const nextSet = new Set();
  for (let i = 0; i < rawNext.length; i++) {
    const n = rawNext[i] && rawNext[i].__nnReuseOf ? rawNext[i].__nnReuseOf : rawNext[i];
    if (!n) continue;
    // If a cached Pure AOT subtree returns a live component anchor that is already in `parent`
    // without re-invoking that component, expand its currently live owned nodes before the anchor
    // so dynamically-mounted portals / child updates are preserved instead of disposed.
    if (!rawNext[i].__nnReuseOf && n.__nnInst && n === n.__nnInst.anchor && !n.__nnInst.disposed) {
      const owned = _collectLiveNodes(n.__nnInst.nodes, parent, n.__nnInst);
      for (let k = 0; k < owned.length; k++) {
        const ok = owned[k];
        if (ok && ok !== n && !nextSet.has(ok)) {
          resolvedNext.push(ok);
          nextSet.add(ok);
        }
      }
    }
    if (!nextSet.has(n)) {
      resolvedNext.push(n);
      nextSet.add(n);
    }
  }

  // Phase 1: Match each desired node against either its exact reused node or an available
  // morphable previous node (never stealing a node owned by a different reused component).
  const finalNodes = [];
  const newlyInserted = [];
  const usedPrev = new Set();
  let prevCursor = 0;

  for (let i = 0; i < resolvedNext.length; i++) {
    const nk = resolvedNext[i];
    if (!nk) continue;
    if (prevSet.has(nk)) {
      usedPrev.add(nk);
      finalNodes.push(nk);
      continue;
    }
    let patched = null;
    if (nk.nodeType === 1 || nk.nodeType === 3) {
      // Find next unused, non-reused-anchor previous node that is compatible for in-place morphing.
      for (let j = prevCursor; j < prev.length; j++) {
        const pk = prev[j];
        if (!pk || usedPrev.has(pk) || nextSet.has(pk)) continue;
        if (pk.__nnInst && pk.__nnInst._reused) continue;
        if (pk.__nnOwnerInst && pk.__nnOwnerInst._reused && pk.__nnOwnerInst !== nk.__nnOwnerInst) continue;
        if (pk.nodeType === nk.nodeType && (pk.nodeType === 3 || (pk.tagName === nk.tagName && pk.namespaceURI === nk.namespaceURI))) {
          patched = _morphNode(pk, nk);
          if (patched) {
            usedPrev.add(pk);
            if (j === prevCursor) prevCursor = j + 1;
            break;
          }
        }
      }
    }
    if (patched) {
      finalNodes.push(patched);
    } else {
      finalNodes.push(nk);
      newlyInserted.push(nk);
    }
  }

  // Phase 2: Dispose and remove obsolete previous nodes not kept in finalNodes.
  const finalSet = new Set(finalNodes);
  for (let i = prev.length - 1; i >= 0; i--) {
    const pk = prev[i];
    if (!pk || finalSet.has(pk)) continue;
    if (pk.__nnInst && pk.__nnInst._reused) continue;
    if (pk.__nnOwnerInst && pk.__nnOwnerInst._reused) continue;
    if (ownerInst && pk.__nnOwnerInst === ownerInst && ownerInst.anchor && pk.__nnDispose === ownerInst.anchor.__nnDispose) {
      pk.__nnDispose = null;
    }
    $unmount(pk);
  }

  // Phase 3: Position finalNodes in exact order back-to-front before `anchor`.
  // Walking back-to-front guarantees `refNode` is always either `null` or a child of `parent`,
  // preventing NotFoundError on insertBefore and preventing comment boundary interleaving.
  let refNode = anchor && anchor.parentNode === parent ? anchor : null;
  for (let i = finalNodes.length - 1; i >= 0; i--) {
    const n = finalNodes[i];
    if (n.parentNode !== parent || n.nextSibling !== refNode) {
      parent.insertBefore(n, refNode);
    }
    refNode = n;
  }

  // Phase 4: Attach refs only on newly-inserted DOM nodes.
  for (let i = 0; i < newlyInserted.length; i++) {
    _attachRefs(newlyInserted[i]);
  }
  return finalNodes;
}

const MAX_GLOBAL_BURST = 500;

const _pendingRerenders = new Set();

function _runRerender(inst) {
  if (!inst.scheduled) return;
  inst.scheduled = false;
  _pendingRerenders.delete(inst);
  if (inst.disposed) return;
  const boundary = _findAnchorBoundary(inst);
  if (!boundary) return;
  runCtx(inst.ctxSnap, () => {
    const isForce = Boolean(inst._forceUpdate);
    inst._forceUpdate = false;
    const prevP = inst.classInst ? inst.classPrevProps : null;
    const prevS = inst.classInst ? inst.classPrevState : null;
    if (inst.classInst) {
      const nextP = inst.getProps ? inst.getProps() : inst.classInst.props;
      if (typeof inst.type.getDerivedStateFromProps === "function") {
        const derived = inst.type.getDerivedStateFromProps(nextP, inst.classInst.state);
        if (derived && typeof derived === "object") {
          inst.classInst.state = { ...(inst.classInst.state || {}), ...derived };
        }
      }
      const nextS = inst.classInst.state;
      if (!isForce) {
        if (typeof inst.classInst.shouldComponentUpdate === "function") {
          if (!inst.classInst.shouldComponentUpdate(nextP, nextS)) {
            inst.classInst.props = nextP;
            inst.classPrevProps = nextP;
            inst.classPrevState = nextS;
            if (inst.classCallbacks && inst.classCallbacks.length > 0) {
              const cbs = inst.classCallbacks.splice(0, inst.classCallbacks.length);
              for (let i = 0; i < cbs.length; i++) { try { cbs[i](); } catch {} }
            }
            return;
          }
        } else if (inst.classInst.isPureReactComponent) {
          if (_shallowEqual(prevP, nextP) && _shallowEqual(prevS, nextS)) {
            inst.classInst.props = nextP;
            inst.classPrevProps = nextP;
            inst.classPrevState = nextS;
            if (inst.classCallbacks && inst.classCallbacks.length > 0) {
              const cbs = inst.classCallbacks.splice(0, inst.classCallbacks.length);
              for (let i = 0; i < cbs.length; i++) { try { cbs[i](); } catch {} }
            }
            return;
          }
        }
      }
    }
    const prevNodes = inst.nodes;
    const prevInst = _currentInst;
    _currentInst = inst;
    inst.idx = 0;
    const pushedEB = Boolean(inst._ebEntry);
    if (pushedEB) _errorBoundaryStack.push(inst._ebEntry);
    let out;
    let nextNodes;
    try {
      out = inst.invoke();
      // Tier 2 Block AOT fast path: same compiled block -> patch dynamic slots in-place,
      // skipping _evalChildren, _reconcileNodes, and _morphNode completely!
      if (inst._blk && out && out.$$blk === inst._blk.def) {
        inst._blk.def.p(inst._blk, out.v);
        if (inst.pendingInsertionEffects && inst.pendingInsertionEffects.length > 0) {
          _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
        }
        if (inst.pendingLayoutEffects && inst.pendingLayoutEffects.length > 0) {
          _runEffectList(inst, inst.pendingLayoutEffects.splice(0, inst.pendingLayoutEffects.length));
        }
        if (inst.pendingEffects && inst.pendingEffects.length > 0) {
          _queueEffects(inst);
        }
        return;
      }
      if (inst._blk) {
        _disposeBlk(inst._blk);
        inst._blk = null;
      }
      if (out && out.$$blk) {
        const b = out.$$blk.m(out.v);
        inst._blk = b;
        nextNodes = [b.root];
      } else {
        _suppressRefs++;
        try {
          nextNodes = _evalChildren(inst, out);
        } finally {
          _suppressRefs--;
        }
      }
    } catch (err) {
      const isThenable = err && typeof err.then === "function";
      if (!isThenable) {
        if (inst._ebEntry && inst._ebEntry(err)) return;
        if (inst._errorBoundary && inst._errorBoundary(err)) return;
      }
      console.error("[native-next] compat rerender error:", err);
      return;
    } finally {
      if (pushedEB) _errorBoundaryStack.pop();
      _currentInst = prevInst;
    }
    const snapshot = (inst.classInst && typeof inst.classInst.getSnapshotBeforeUpdate === "function")
      ? inst.classInst.getSnapshotBeforeUpdate(prevP, prevS)
      : undefined;
    const parent = boundary.parent;
    const refNode = boundary.refNode;
    const livePrev = parent ? _collectLiveNodes(prevNodes, parent, inst) : prevNodes;
    if (inst.pendingInsertionEffects && inst.pendingInsertionEffects.length > 0) {
      _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
    }
    if (parent) {
      _tagOwner(nextNodes, inst);
      inst.nodes = _reconcileNodes(parent, livePrev, nextNodes, refNode, inst);
      _tagOwner(inst.nodes, inst);
      if (!boundary.hasAnchor && inst.nodes.length === 0) {
        parent.insertBefore(inst.anchor, refNode && refNode.parentNode === parent ? refNode : null);
      }
    }
    if (inst.pendingInsertionEffects && inst.pendingInsertionEffects.length > 0) {
      _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
    }
    if (inst.pendingLayoutEffects && inst.pendingLayoutEffects.length > 0) {
      _runEffectList(inst, inst.pendingLayoutEffects.splice(0, inst.pendingLayoutEffects.length));
    }
    if (inst.pendingEffects && inst.pendingEffects.length > 0) {
      _queueEffects(inst);
    }
    if (inst.classInst) {
      inst.classPrevProps = inst.classInst.props;
      inst.classPrevState = inst.classInst.state;
      if (typeof inst.classInst.componentDidUpdate === "function") {
        try {
          inst.classInst.componentDidUpdate(prevP, prevS, snapshot);
        } catch (err) {
          if (!(inst._errorBoundary && inst._errorBoundary(err))) {
            console.error("[native-next] componentDidUpdate error:", err);
          }
        }
      }
      if (inst.classCallbacks && inst.classCallbacks.length > 0) {
        const cbs = inst.classCallbacks.splice(0, inst.classCallbacks.length);
        for (let i = 0; i < cbs.length; i++) {
          try { cbs[i](); } catch {}
        }
      }
    }
  });
}

let _compatRerenderScheduled = false;

function _drainCompatSync(includePassive) {
  let passes = 0;
  while (passes++ < 50 && (_pendingRerenders.size > 0 || _insertionEffectQueue.length > 0 || _layoutEffectQueue.length > 0 || (includePassive && _passiveEffectQueue.length > 0))) {
    if (_pendingRerenders.size > 0) {
      const list = Array.from(_pendingRerenders);
      for (let i = 0; i < list.length; i++) _runRerender(list[i]);
    }
    if (_insertionEffectQueue.length > 0) {
      const list = _insertionEffectQueue.splice(0, _insertionEffectQueue.length);
      for (let i = 0; i < list.length; i++) {
        const cur = list[i];
        if (cur && !cur.disposed && cur.pendingInsertionEffects.length > 0) {
          _runEffectList(cur, cur.pendingInsertionEffects.splice(0, cur.pendingInsertionEffects.length));
        }
      }
    }
    if (_layoutEffectQueue.length > 0) {
      const list = _layoutEffectQueue.splice(0, _layoutEffectQueue.length);
      for (let i = 0; i < list.length; i++) {
        const cur = list[i];
        if (cur && !cur.disposed && cur.pendingLayoutEffects.length > 0) {
          _runEffectList(cur, cur.pendingLayoutEffects.splice(0, cur.pendingLayoutEffects.length));
        }
      }
    }
    if (includePassive && _passiveEffectQueue.length > 0) {
      const list = _passiveEffectQueue.splice(0, _passiveEffectQueue.length);
      for (let i = 0; i < list.length; i++) {
        const cur = list[i];
        if (cur && !cur.disposed && cur.pendingEffects.length > 0) {
          _runEffectList(cur, cur.pendingEffects.splice(0, cur.pendingEffects.length));
        }
      }
    }
  }
}

function _scheduleRerender(inst) {
  if (inst.disposed || inst.scheduled) return;
  if (!_burstResetScheduled) {
    _burstResetScheduled = true;
    setTimeout(() => { _rerenderBurst = 0; _burstResetScheduled = false; }, 0);
  }
  if (++_rerenderBurst > MAX_GLOBAL_BURST) {
    if (_rerenderBurst === MAX_GLOBAL_BURST + 1) {
      console.error("[native-next] Global re-render burst limit exceeded; halting loop.", inst.name || "");
    }
    return;
  }
  if (!inst._burstReset) {
    inst._burstReset = true;
    setTimeout(() => { inst._burst = 0; inst._burstReset = false; }, 0);
  }
  inst._burst = (inst._burst || 0) + 1;
  if (inst._burst > MAX_RERENDER_BURST) {
    if (inst._burst === MAX_RERENDER_BURST + 1) {
      console.error("[native-next] Maximum update depth exceeded; halting re-render loop.", inst.name || "");
    }
    return;
  }
  inst.scheduled = true;
  _pendingRerenders.add(inst);
  if (!_compatRerenderScheduled) {
    _compatRerenderScheduled = true;
    queueMicrotask(() => {
      _compatRerenderScheduled = false;
      while (_pendingRerenders.size > 0) {
        const list = Array.from(_pendingRerenders);
        for (let i = 0; i < list.length; i++) _runRerender(list[i]);
      }
    });
  }
}

function applyProp(el, key, val, isSVG) {
  if (key === "children" || key === "key" || key === "ref") return;
  if (key === "className") {
    if (val == null || val === false) el.removeAttribute("class");
    else el.setAttribute("class", String(val));
    return;
  }
  if (key === "htmlFor") {
    if (val == null || val === false) el.removeAttribute("for");
    else el.setAttribute("for", String(val));
    return;
  }
  if (key === "dangerouslySetInnerHTML" && val && val.__html != null) {
    el.innerHTML = String(val.__html);
    return;
  }
  if (key === "style") {
    if (typeof val === "string") el.setAttribute("style", val);
    else if (val && typeof val === "object") {
      for (const sk in val) {
        const sv = val[sk];
        if (sv == null) el.style.removeProperty(sk);
        else if (sk.startsWith("--")) el.style.setProperty(sk, String(sv));
        else el.style[sk] = (typeof sv === "number" && sv !== 0 && !UNITLESS_STYLES.test(sk)) ? sv + "px" : String(sv);
      }
    }
    return;
  }
  const isCustom = !isSVG && el.tagName.includes("-");
  if (key.startsWith("on") && typeof val === "function") {
    let rawName = key.slice(2);
    let isCap = false;
    if (rawName.endsWith("Capture") && rawName.length > 7) {
      isCap = true;
      rawName = rawName.slice(0, -7);
    }
    const rawEv = rawName.toLowerCase();
    const isNativeChange = el.tagName === "SELECT" || (el.tagName === "INPUT" && (el.type === "checkbox" || el.type === "radio" || el.type === "file"));
    const ev = isCustom
      ? (rawEv === "click" || rawEv === "input" || rawEv === "change" || rawEv === "focus" || rawEv === "blur" ? rawEv : rawName)
      : (rawEv === "change" ? (isNativeChange ? "change" : "input") : rawEv === "doubleclick" ? "dblclick" : rawEv);
    const evKey = isCap ? ev + ":capture" : ev;
    if (!el.__nnEvs) el.__nnEvs = Object.create(null);
    if (!(evKey in el.__nnEvs)) {
      el.addEventListener(ev, (e) => {
        const fn = el.__nnEvs && el.__nnEvs[evKey];
        if (typeof fn === "function") fn(e);
      }, isCap);
    }
    el.__nnEvs[evKey] = val;
    return;
  }
  if (key === "action" && el.tagName === "FORM") {
    $formAct(el, val, el.$$nnFormCell);
    return;
  }
  if (key === "formAction" && (el.tagName === "BUTTON" || el.tagName === "INPUT")) {
    $formBtnAct(el, val);
    return;
  }
  if (isCustom) {
    $cprop(el, key, val);
    return;
  }
  if (!isSVG && (key === "value" || key === "checked" || key === "selected")) {
    el[key] = val == null ? "" : val;
    return;
  }
  if (val == null || val === false) {
    el.removeAttribute(key);
  } else {
    // Normalize camelCase SVG props (e.g. strokeWidth -> stroke-width)
    const attrName = isSVG && key !== "viewBox" && key !== "preserveAspectRatio"
      ? key.replace(/[A-Z]/g, (m) => "-" + m.toLowerCase())
      : key;
    el.setAttribute(attrName, val === true ? "" : String(val));
  }
}

export function createElement(type, props, ...rest) {
  const p = props ? { ...props } : {};
  const children = rest.length > 0 ? (rest.length === 1 ? rest[0] : rest) : p.children;
  if (rest.length > 0) p.children = children;

  if (type === Fragment || type == null) {
    return {
      $$nn: true,
      type: Fragment,
      props: p,
      __nnRender() {
        return toNodes(children);
      },
    };
  }

  if (typeof type === "function" || (typeof type === "object" && type.__nnForwardRef)) {
    return {
      $$nn: true,
      type,
      props: p,
      __nnRender() {
        let callProps = p;
        const isClass = Boolean(type.prototype && type.prototype.isReactComponent);
        let classInst = null;
        const invoke = () => {
          if (isClass) {
            const ctxVal = type.contextType ? useContext(type.contextType) : undefined;
            if (!classInst) {
              classInst = new type(callProps, ctxVal);
              if (type.contextType) classInst.context = ctxVal;
              if (typeof type.getDerivedStateFromProps === "function") {
                const derived = type.getDerivedStateFromProps(callProps, classInst.state);
                if (derived && typeof derived === "object") {
                  classInst.state = { ...(classInst.state || {}), ...derived };
                }
              }
              classInst._nnInst = inst;
            } else {
              classInst.props = callProps;
              if (type.contextType) classInst.context = ctxVal;
            }
            return classInst.render();
          }
          if (type.__nnForwardRef) return type.__nnForwardRef(callProps, callProps.ref || null);
          return type(callProps);
        };
        // Context.Provider, Suspense, and Fragment don't use component hooks; run directly.
        if (type === Suspense || type === Fragment || (type && type._isContextProvider)) {
          return invoke();
        }

        // Reuse existing child component instance across parent re-renders (preserving hooks,
        // state, refs, and mount effects) when (type, key, position) matches.
        const parentOwner = _renderOwner;
        const elemKey = p.key !== undefined ? p.key : null;
        let reused = null;
        if (parentOwner && parentOwner._prevChildren && parentOwner._prevChildren.length > 0) {
          const prevList = parentOwner._prevChildren;
          if (elemKey !== null) {
            for (let i = 0; i < prevList.length; i++) {
              const cand = prevList[i];
              if (cand && !cand._reused && !cand.disposed && cand.type === type && cand.key === elemKey) {
                reused = cand;
                break;
              }
            }
          } else {
            for (let i = 0; i < prevList.length; i++) {
              const cand = prevList[i];
              if (cand && !cand._reused && !cand.disposed && cand.type === type && cand.key === null) {
                reused = cand;
                break;
              }
            }
          }
        }
        if (reused) {
          reused._reused = true;
          parentOwner._children.push(reused);
          parentOwner._childCursor++;
          reused.setProps(callProps);
          reused.ctxSnap = snapCtx();
          const prevInst = _currentInst;
          _currentInst = reused;
          reused.idx = 0;
          let out;
          try {
            out = reused.invoke();
          } finally {
            _currentInst = prevInst;
          }
          _suppressRefs++;
          let nextNodes;
          try {
            nextNodes = _evalChildren(reused, out);
          } finally {
            _suppressRefs--;
          }
          // Never return the live `reused.anchor` directly into a newly-built parent element
          // (appending it to `newEl` would steal it out of `oldEl` before `_morphNode` runs).
          // Instead return a lightweight marker carrying `__nnReuseOf = reused.anchor` so
          // `_morphNode` preserves `reused.anchor` in-place and `_transferOwnership` updates `reused.nodes`.
          reused.nodes = nextNodes;
          _tagOwner(nextNodes, reused);
          if (reused.pendingLayoutEffects.length > 0 || reused.pendingEffects.length > 0) {
            _queueEffects(reused);
          }
          if (reused.anchor && reused.anchor.parentNode) {
            const keepMarker = document.createComment("");
            keepMarker.__nnReuseOf = reused.anchor;
            return [...nextNodes, keepMarker];
          }
          return nextNodes.length > 0 ? nextNodes : [reused.anchor];
        }

        const inst = {
          name: (type && (type.displayName || type.name)) || "",
          type,
          key: elemKey,
          _parentOwner: parentOwner || null,
          _reused: false,
          _children: [],
          _prevChildren: null,
          _childCursor: 0,
          hooks: [],
          idx: 0,
          pendingInsertionEffects: [],
          pendingLayoutEffects: [],
          pendingEffects: [],
          unsubs: [],
          ctxSubs: null,
          classInst: null,
          classPrevProps: callProps,
          classPrevState: null,
          _errorBoundary: _errorBoundaryStack.length > 0 ? _errorBoundaryStack[_errorBoundaryStack.length - 1] : null,
          _ebEntry: null,
          _forceUpdate: false,
          anchor: null,
          nodes: [],
          ctxSnap: null,
          scheduled: false,
          disposed: false,
          getProps() { return callProps; },
          setProps(np) { callProps = np; },
          invoke,
        };

        const initAnchor = () => {
          inst.ctxSnap = snapCtx();
          inst.anchor = document.createComment("");
          inst.anchor.__nnInst = inst;
          inst.anchor.__nnUpdateProps = (nextProps) => {
            callProps = nextProps ? { ...nextProps } : {};
            _scheduleRerender(inst);
          };
          inst.anchor.__nnSuspend = () => {
            if (inst.disposed) return;
            for (let i = 0; i < inst.hooks.length; i++) {
              const h = inst.hooks[i];
              if (h && typeof h.fn === "function" && typeof h.cleanup === "function") {
                try { h.cleanup(); } catch {}
                h.cleanup = null;
              }
            }
            for (let i = 0; i < inst._children.length; i++) {
              const ch = inst._children[i];
              if (ch && ch.anchor && typeof ch.anchor.__nnSuspend === "function") ch.anchor.__nnSuspend();
            }
          };
          inst.anchor.__nnResume = () => {
            if (inst.disposed) return;
            for (let i = 0; i < inst.hooks.length; i++) {
              const h = inst.hooks[i];
              if (h && typeof h.fn === "function" && h.kind) {
                if (h.kind === "insertion") inst.pendingInsertionEffects.push(h);
                else if (h.kind === "layout") inst.pendingLayoutEffects.push(h);
                else inst.pendingEffects.push(h);
              }
            }
            if (inst.pendingInsertionEffects.length > 0) {
              _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
            }
            if (inst.pendingLayoutEffects.length > 0) {
              _runEffectList(inst, inst.pendingLayoutEffects.splice(0, inst.pendingLayoutEffects.length));
            }
            if (inst.pendingEffects.length > 0) {
              _queueEffects(inst);
            }
            for (let i = 0; i < inst._children.length; i++) {
              const ch = inst._children[i];
              if (ch && ch.anchor && typeof ch.anchor.__nnResume === "function") ch.anchor.__nnResume();
            }
          };
          inst.anchor.__nnDispose = () => {
            if (inst.disposed) return;
            inst.disposed = true;
            if (inst.classInst && typeof inst.classInst.componentWillUnmount === "function") {
              try { inst.classInst.componentWillUnmount(); } catch {}
            }
            if (inst._children && inst._children.length) {
              for (let i = 0; i < inst._children.length; i++) {
                const ch = inst._children[i];
                if (ch && ch.anchor && typeof ch.anchor.__nnDispose === "function") ch.anchor.__nnDispose();
              }
              inst._children.length = 0;
            }
            for (let i = 0; i < inst.unsubs.length; i++) {
              try { inst.unsubs[i](); } catch {}
            }
            inst.unsubs.length = 0;
            for (let i = 0; i < inst.hooks.length; i++) {
              const h = inst.hooks[i];
              if (h && typeof h.cleanup === "function") {
                try { h.cleanup(); } catch {}
              }
            }
            if (inst._blk) {
              _disposeBlk(inst._blk);
              inst._blk = null;
            }
            _disposeNodes(_collectLiveNodes(inst.nodes, inst.anchor ? inst.anchor.parentNode : null, inst));
            inst.nodes = [];
          };
          onCleanup(inst.anchor.__nnDispose);
        };

        // Fast path: non-class component with no hooks & no context subscriptions skips
        // comment-node creation, ctxSnap, and cleanup registration completely.
        if (!isClass) {
          const prevInst = _currentInst;
          _currentInst = inst;
          let out;
          try {
            out = invoke();
          } finally {
            _currentInst = prevInst;
          }
          if (inst.hooks.length === 0 && !inst.ctxSubs && (parentOwner || Object.keys(callProps).length === 0)) {
            if (out && out.$$blk) {
              const b = out.$$blk.m(out.v);
              b.root.__nnDispose = () => _disposeBlk(b);
              return b.root;
            }
            return out;
          }
          initAnchor();
          if (parentOwner) {
            parentOwner._children.push(inst);
            parentOwner._childCursor++;
          }
          let nodes;
          if (out && out.$$blk) {
            const b = out.$$blk.m(out.v);
            inst._blk = b;
            nodes = [b.root];
          } else {
            nodes = _evalChildren(inst, out);
          }
          inst.nodes = nodes;
          _tagOwner(nodes, inst);
          if ($actHidden()) {
            inst.pendingInsertionEffects.length = 0;
            inst.pendingLayoutEffects.length = 0;
            inst.pendingEffects.length = 0;
          } else {
            if (inst.pendingInsertionEffects.length > 0) {
              _runEffectList(inst, inst.pendingInsertionEffects.splice(0, inst.pendingInsertionEffects.length));
            }
            if (inst.pendingLayoutEffects.length > 0 || inst.pendingEffects.length > 0) {
              _queueEffects(inst);
            }
          }
          if (nodes.length > 0) {
            if (parentOwner) return nodes;
            const last = nodes[nodes.length - 1];
            if (last && !last.__nnUpdateProps && !last.__nnDispose) {
              last.__nnUpdateProps = inst.anchor.__nnUpdateProps;
              last.__nnDispose = inst.anchor.__nnDispose;
              if (!last.__nnSuspend) last.__nnSuspend = inst.anchor.__nnSuspend;
              if (!last.__nnResume) last.__nnResume = inst.anchor.__nnResume;
              return nodes;
            }
          }
          return [...nodes, inst.anchor];
        }

        initAnchor();
        const isErrorBoundary = isClass && (typeof type.getDerivedStateFromError === "function" || (type.prototype && typeof type.prototype.componentDidCatch === "function"));
        const renderWithBoundary = () => {
          const prevInst = _currentInst;
          _currentInst = inst;
          inst.idx = 0;
          let ebEntry = null;
          if (isErrorBoundary) {
            ebEntry = (err) => {
              if (inst.disposed || !inst.classInst) return false;
              if (typeof type.getDerivedStateFromError === "function") {
                const derived = type.getDerivedStateFromError(err);
                if (derived && typeof derived === "object") {
                  inst.classInst.state = { ...(inst.classInst.state || {}), ...derived };
                }
              }
              if (typeof inst.classInst.componentDidCatch === "function") {
                try { inst.classInst.componentDidCatch(err, { componentStack: "" }); } catch {}
              }
              _scheduleRerender(inst);
              return true;
            };
            inst._ebEntry = ebEntry;
            _errorBoundaryStack.push(ebEntry);
          }
          let out;
          try {
            out = invoke();
            if (classInst) {
              inst.classInst = classInst;
              inst.classPrevState = classInst.state;
            }
            return _evalChildren(inst, out);
          } catch (err) {
            // Inline React ErrorBoundary support (getDerivedStateFromError / componentDidCatch)
            const isThenable = err && typeof err.then === "function";
            if (!isThenable && isClass && classInst && (typeof type.getDerivedStateFromError === "function" || typeof classInst.componentDidCatch === "function")) {
              if (typeof type.getDerivedStateFromError === "function") {
                const derived = type.getDerivedStateFromError(err);
                if (derived && typeof derived === "object") {
                  classInst.state = { ...(classInst.state || {}), ...derived };
                }
              }
              if (typeof classInst.componentDidCatch === "function") {
                try { classInst.componentDidCatch(err, { componentStack: "" }); } catch {}
              }
              return _evalChildren(inst, classInst.render());
            }
            throw err;
          } finally {
            if (ebEntry) _errorBoundaryStack.pop();
            _currentInst = prevInst;
          }
        };

        if (parentOwner) {
          parentOwner._children.push(inst);
          parentOwner._childCursor++;
        }
        const nodes = renderWithBoundary();
        inst.nodes = nodes;
        _tagOwner(nodes, inst);
        if (classInst && typeof classInst.componentDidMount === "function") {
          queueMicrotask(() => {
            if (!inst.disposed) {
              try { classInst.componentDidMount(); } catch (err) { console.error("[native-next] componentDidMount error:", err); }
            }
          });
        }
        if (nodes.length > 0) {
          if (parentOwner) return nodes;
          const last = nodes[nodes.length - 1];
          if (last && !last.__nnUpdateProps && !last.__nnDispose) {
            last.__nnUpdateProps = inst.anchor.__nnUpdateProps;
            last.__nnDispose = inst.anchor.__nnDispose;
            return nodes;
          }
        }
        return [...nodes, inst.anchor];
      },
    };
  }

  if (typeof type === "string") {
    return {
      $$nn: true,
      type,
      props: p,
      __nnRender() {
        if (type === "html") {
          applyDocAttrs(p, null);
          const frag = document.createDocumentFragment();
          const nodes = toNodes(children);
          for (let i = 0; i < nodes.length; i++) frag.appendChild(nodes[i]);
          return frag;
        }
        if (type === "body") {
          applyDocAttrs(null, p);
          const frag = document.createDocumentFragment();
          const nodes = toNodes(children);
          for (let i = 0; i < nodes.length; i++) frag.appendChild(nodes[i]);
          return frag;
        }
        const isSVG = SVG_TAGS.has(type);
        const el = isSVG ? document.createElementNS(SVG_NS, type) : document.createElement(type);
        const isForm = !isSVG && type === "form";
        let formCell = null;
        if (isForm) {
          formCell = { v: $formCtx._value, s: new Set() };
          el.$$nnFormCell = formCell;
          $formCtx._cellStack.push(formCell);
        }
        try {
          for (const k in p) applyProp(el, k, p[k], isSVG);
          // Per React DOM spec, never mount live DOM children (e.g. `<style>`) inside
          // `<noscript>` when executing in a JS-enabled browser environment.
          if (type !== "noscript") {
            const nodes = toNodes(children);
            for (let i = 0; i < nodes.length; i++) el.appendChild(nodes[i]);
          }
        } finally {
          if (isForm) $formCtx._cellStack.pop();
        }
        if (p.ref) {
          if (_suppressRefs === 0) {
            $ref(el, p.ref);
            el.__nnRefAttached = true;
          } else {
            el.__nnRefPending = p.ref;
          }
        }
        if (!isSVG && (type === "title" || type === "meta" || type === "link" || (type === "style" && p.href && p.precedence != null) || (type === "script" && p.async && p.src)) && !p.itemProp) {
          const cl = $hoistHead(el);
          if (typeof cl === "function") onCleanup(cl);
          return null;
        }
        return el;
      },
    };
  }

  return document.createTextNode("");
}

export function cloneElement(el, props, ...rest) {
  if (el && el.$$nn && !el.type && typeof el.__nnRender === "function") {
    el = el.__nnRender();
  }
  if (el && el.$$nn) {
    const nextProps = { ...(el.props || {}), ...(props || {}) };
    if (rest.length > 0) nextProps.children = rest.length === 1 ? rest[0] : rest;
    return createElement(el.type, nextProps);
  }
  if (!(el instanceof Element)) return el;
  const clone = el.cloneNode(true);
  const isSVG = clone.namespaceURI === SVG_NS;
  if (props) {
    for (const k in props) applyProp(clone, k, props[k], isSVG);
    if (props.ref != null) clone.__nnRef = props.ref;
  }
  if (rest.length > 0) {
    const nodes = toNodes(rest);
    clone.replaceChildren(...nodes);
  }
  return clone;
}

export function isValidElement(x) {
  if (x instanceof Element) {
    if (x.props === undefined) x.props = {};
    return true;
  }
  if (x && x.$$nn && !x.type && typeof x.__nnRender === "function") {
    if (x.props === undefined) x.props = {};
    return true;
  }
  return Boolean(x && x.$$nn && x.type !== undefined && x.props !== undefined);
}

function flattenChildren(c, out = []) {
  if (c == null || typeof c === "boolean") return out;
  if (Array.isArray(c)) {
    for (let i = 0; i < c.length; i++) flattenChildren(c[i], out);
    return out;
  }
  // Unwrap wrapper-only lazy children descriptors (no .type) so Children.only sees the inner element.
  if (c && c.$$nn && !c.type && typeof c.__nnRender === "function") {
    return flattenChildren(c.__nnRender(), out);
  }
  // Ensure real DOM Elements passed from compiled Native Next components into Radix Slot/Presence
  // have a `.props` object so `Object.getOwnPropertyDescriptor(el.props, "ref")` never throws.
  if (c instanceof Element && c.props === undefined) {
    c.props = {};
  }
  // Preserve { $$nn: true, type, props } elements intact so Radix/UI libs can inspect child.props & ref.
  out.push(c);
  return out;
}

export const Children = {
  toArray: (c) => flattenChildren(c),
  map: (c, fn) => flattenChildren(c).map(fn),
  forEach: (c, fn) => flattenChildren(c).forEach(fn),
  count: (c) => flattenChildren(c).length,
  only: (c) => {
    const arr = flattenChildren(c);
    if (arr.length !== 1) throw new Error("React.Children.only expected a single child");
    return arr[0];
  },
};

export function forwardRef(render) {
  const wrapper = (props) => render(props, props?.ref || null);
  wrapper.__nnForwardRef = render;
  return wrapper;
}

export function memo(comp) {
  return comp;
}

export function createContext(defaultValue) {
  // Callable function object supports both `<Ctx.Provider value={v}>` and React 19 `<Ctx value={v}>`.
  const ctx = function ContextProvider(props) {
    return ctx.Provider(props);
  };
  ctx._value = defaultValue;
  ctx._subsByOwner = new WeakMap();
  ctx._lastValByOwner = new WeakMap();
  ctx._cellByOwner = new WeakMap();
  ctx._ownerStack = [];
  ctx._cellStack = [];

  const notifyCell = (cell, ownerKey, nextVal) => {
    if (Object.is(cell.v, nextVal)) return;
    cell.v = nextVal;
    if (cell.s.size > 0) {
      const cbs = Array.from(cell.s);
      for (let i = 0; i < cbs.length; i++) cbs[i](nextVal);
    }
    const compatSubs = ownerKey ? ctx._subsByOwner.get(ownerKey) : null;
    if (compatSubs && compatSubs.size > 0) {
      const list = Array.from(compatSubs);
      for (let i = 0; i < list.length; i++) {
        const sub = list[i];
        if (sub !== _currentInst && !sub.disposed) {
          const hadVal = sub.ctxSnap ? sub.ctxSnap.get(ctx) : undefined;
          if (!Object.is(hadVal, nextVal)) {
            if (sub.ctxSnap) {
              if (sub.ctxSnap._shared) {
                const copy = new Map(sub.ctxSnap);
                if (sub.ctxSnap._owners) copy._owners = sub.ctxSnap._owners;
                if (sub.ctxSnap._cells) copy._cells = sub.ctxSnap._cells;
                sub.ctxSnap = copy;
              }
              sub.ctxSnap.set(ctx, nextVal);
            }
            _scheduleRerender(sub);
          }
        }
      }
    }
  };

  ctx.Provider = (props) => {
    const nextVal = props ? props.value : undefined;
    const owner = _currentInst || _renderOwner || null;
    let cell;
    let existingSubs = null;
    if (owner) {
      cell = ctx._cellByOwner.get(owner);
      if (!cell) {
        cell = { v: nextVal, s: new Set() };
        ctx._cellByOwner.set(owner, cell);
      }
      const hadLast = ctx._lastValByOwner.has(owner);
      const prevProvided = ctx._lastValByOwner.get(owner);
      ctx._lastValByOwner.set(owner, nextVal);
      if (hadLast && !Object.is(nextVal, prevProvided)) {
        cell.v = nextVal;
        if (cell.s.size > 0) {
          const cbs = Array.from(cell.s);
          for (let i = 0; i < cbs.length; i++) cbs[i](nextVal);
        }
        const ownerSubs = ctx._subsByOwner.get(owner);
        if (ownerSubs && ownerSubs.size > 0) {
          existingSubs = Array.from(ownerSubs);
        }
      }
    } else {
      // Pure AOT Provider instance: owns a dedicated cell pushed in-place via `__nnProv`.
      cell = { v: nextVal, s: new Set() };
    }
    const ownerKey = owner || cell;
    const hadPrev = ctx._nnDepth > 0;
    ctx._nnDepth = (ctx._nnDepth || 0) + 1;
    ctx._ownerStack.push(ownerKey);
    ctx._cellStack.push(cell);
    const prev = pushCtx(ctx, nextVal);
    try {
      const nodes = toNodes(props ? props.children : null);
      if (existingSubs) {
        for (let i = 0; i < existingSubs.length; i++) {
          const sub = existingSubs[i];
          if (sub !== _currentInst && !sub.disposed) {
            const hadVal = sub.ctxSnap ? sub.ctxSnap.get(ctx) : undefined;
            if (!Object.is(hadVal, nextVal)) {
              if (sub.ctxSnap) {
                if (sub.ctxSnap._shared) {
                  const copy = new Map(sub.ctxSnap);
                  if (sub.ctxSnap._owners) copy._owners = sub.ctxSnap._owners;
                  if (sub.ctxSnap._cells) copy._cells = sub.ctxSnap._cells;
                  sub.ctxSnap = copy;
                }
                sub.ctxSnap.set(ctx, nextVal);
              }
              _scheduleRerender(sub);
            }
          }
        }
      }
      if (!owner) {
        const target = nodes.length > 0 ? nodes[nodes.length - 1] : document.createComment("");
        if (nodes.length === 0) nodes.push(target);
        if (!target.__nnProv) target.__nnProv = new Map();
        const pushUpdate = () => notifyCell(cell, cell, props ? props.value : undefined);
        target.__nnProv.set(ctx, pushUpdate);
        target.__nnProv.set(ctx.Provider, pushUpdate);
      }
      return nodes.length === 1 ? nodes[0] : nodes;
    } finally {
      ctx._cellStack.pop();
      ctx._ownerStack.pop();
      ctx._nnDepth--;
      popCtx(ctx, prev, hadPrev);
    }
  };
  ctx._isContextProvider = true;
  ctx.Provider._isContextProvider = true;
  ctx.__nnNative = true;
  ctx.Provider.__nnNative = true;
  ctx.Consumer = (props) => (typeof props.children === "function" ? props.children(ctx._value) : null);
  return ctx;
}

function _subscribeContext(ctx) {
  const inst = _currentInst;
  if (!inst || !ctx || !ctx._subsByOwner || !ctx._ownerStack || ctx._ownerStack.length === 0) return;
  const owner = ctx._ownerStack[ctx._ownerStack.length - 1];
  if (!owner || owner === inst) return;
  inst.ctxSubs = true;
  let ownerSubs = ctx._subsByOwner.get(owner);
  if (!ownerSubs) {
    ownerSubs = new Set();
    ctx._subsByOwner.set(owner, ownerSubs);
  }
  if (!ownerSubs.has(inst)) {
    ownerSubs.add(inst);
    inst.unsubs.push(() => ownerSubs.delete(inst));
  }
}

export function useContext(ctx) {
  _subscribeContext(ctx);
  return ctx ? ctx._value : undefined;
}

// React 19 use(resource): reads a Context directly (with reactive subscription),
// or suspends via thrown thenable until settled.
export function use(resource) {
  if (resource && typeof resource.then === "function") {
    const st = resource._nnStatus || resource.status;
    if (st === "fulfilled") return "_nnValue" in resource ? resource._nnValue : resource.value;
    if (st === "rejected") throw ("_nnReason" in resource ? resource._nnReason : resource.reason);
    if (!resource._nnTracked) {
      resource._nnTracked = true;
      resource.then(
        (v) => {
          resource._nnStatus = "fulfilled";
          resource._nnValue = v;
          if (!resource.status) { resource.status = "fulfilled"; resource.value = v; }
        },
        (e) => {
          resource._nnStatus = "rejected";
          resource._nnReason = e;
          if (!resource.status) { resource.status = "rejected"; resource.reason = e; }
        },
      );
    }
    throw resource;
  }
  if (resource && (typeof resource === "object" || typeof resource === "function") && "_value" in resource) {
    _subscribeContext(resource);
    return resource._value;
  }
  return resource;
}

// Reactive hooks for third-party React packages (Radix UI, @atomity/ui, @dnd-kit, framer-motion).
export function useState(init) {
  const inst = _currentInst;
  if (!inst) {
    const val = typeof init === "function" ? init() : init;
    const box = { v: val };
    return [box.v, (next) => { box.v = typeof next === "function" ? next(box.v) : next; }];
  }
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const val = typeof init === "function" ? init() : init;
    const h = { v: val };
    h.set = (next) => {
      const nv = typeof next === "function" ? next(h.v) : next;
      if (Object.is(nv, h.v)) return;
      h.v = nv;
      _scheduleRerender(inst);
    };
    inst.hooks.push(h);
  }
  const h = inst.hooks[idx];
  return [h.v, h.set];
}

export function useReducer(reducer, init, initArg) {
  const inst = _currentInst;
  if (!inst) {
    const val = typeof initArg === "function" ? initArg(init) : init;
    const box = { v: val };
    return [box.v, (action) => { box.v = reducer(box.v, action); }];
  }
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const val = typeof initArg === "function" ? initArg(init) : init;
    const h = { v: val, reducer };
    h.dispatch = (action) => {
      if (inst.disposed) return;
      const nv = h.reducer(h.v, action);
      if (Object.is(nv, h.v)) return;
      h.v = nv;
      _scheduleRerender(inst);
    };
    inst.hooks.push(h);
  }
  const h = inst.hooks[idx];
  h.reducer = reducer;
  return [h.v, h.dispatch];
}

export function useRef(init) {
  const inst = _currentInst;
  if (!inst) return { current: init };
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    inst.hooks.push({ current: init });
  }
  return inst.hooks[idx];
}

export function useMemo(fn, deps) {
  const inst = _currentInst;
  if (!inst) return fn();
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const h = { v: fn(), deps };
    inst.hooks.push(h);
    return h.v;
  }
  const h = inst.hooks[idx];
  if (!deps || _depsChanged(h.deps, deps)) {
    h.v = fn();
    h.deps = deps;
  }
  return h.v;
}

export function useCallback(fn, deps) {
  return useMemo(() => fn, deps);
}

function _registerEffect(fn, deps, isLayout) {
  const inst = _currentInst;
  if (!inst) {
    if (typeof fn === "function") fn();
    return;
  }
  const idx = inst.idx++;
  const queue = isLayout === "insertion" ? inst.pendingInsertionEffects : (isLayout ? inst.pendingLayoutEffects : inst.pendingEffects);
  if (idx >= inst.hooks.length) {
    const kind = isLayout === "insertion" ? "insertion" : (isLayout ? "layout" : "passive");
    const h = { fn, deps, cleanup: null, kind };
    inst.hooks.push(h);
    queue.push(h);
    return;
  }
  const h = inst.hooks[idx];
  h.fn = fn;
  if (!deps || _depsChanged(h.deps, deps)) {
    h.deps = deps;
    queue.push(h);
  }
}

export function useEffect(fn, deps) {
  _registerEffect(fn, deps, false);
}

export function useLayoutEffect(fn, deps) {
  _registerEffect(fn, deps, true);
}

export function flushSync(fn) {
  const res = typeof fn === "function" ? fn() : undefined;
  let passes = 0;
  while (passes++ < 50) {
    $fl();
    if (_pendingRerenders.size === 0 && _insertionEffectQueue.length === 0 && _layoutEffectQueue.length === 0 && _passiveEffectQueue.length === 0) break;
    _drainCompatSync(true);
  }
  return res;
}

export { requestFormReset, prefetchDNS, preconnect, preload, preloadModule, preinit, preinitModule };

export function unstable_batchedUpdates(fn, arg) {
  return typeof fn === "function" ? fn(arg) : undefined;
}

export class Component {
  constructor(props, context) {
    this.props = props || {};
    this.context = context;
    this.state = null;
  }
  setState(partial, cb) {
    const next = typeof partial === "function" ? partial(this.state, this.props) : partial;
    if (next && typeof next === "object") {
      this.state = { ...(this.state || {}), ...next };
    }
    if (this._nnInst) {
      if (typeof cb === "function") {
        if (!this._nnInst.classCallbacks) this._nnInst.classCallbacks = [];
        this._nnInst.classCallbacks.push(cb);
      }
      _scheduleRerender(this._nnInst);
    } else if (typeof cb === "function") {
      cb();
    }
  }
  forceUpdate(cb) {
    if (this._nnInst) {
      this._nnInst._forceUpdate = true;
      if (typeof cb === "function") {
        if (!this._nnInst.classCallbacks) this._nnInst.classCallbacks = [];
        this._nnInst.classCallbacks.push(cb);
      }
      _scheduleRerender(this._nnInst);
    } else if (typeof cb === "function") {
      cb();
    }
  }
  render() {
    return null;
  }
}
Component.prototype.isReactComponent = {};

export class PureComponent extends Component {}
PureComponent.prototype.isPureReactComponent = true;

export function useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot) {
  const readSnap = (gs, gss) =>
    typeof document === "undefined" && typeof gss === "function" ? gss() : gs();
  const inst = _currentInst;
  if (!inst) return readSnap(getSnapshot, getServerSnapshot);
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const h = {
      v: readSnap(getSnapshot, getServerSnapshot),
      subscribe,
      getSnapshot,
      getServerSnapshot,
      unsub: null,
    };
    const attach = (subFn) => {
      if (typeof subFn !== "function" || typeof document === "undefined") return;
      const u = subFn(() => {
        const next = readSnap(h.getSnapshot, h.getServerSnapshot);
        if (!Object.is(next, h.v)) {
          h.v = next;
          _scheduleRerender(inst);
        }
      });
      if (typeof u === "function") {
        h.unsub = u;
        inst.unsubs.push(() => {
          if (h.unsub === u) {
            h.unsub = null;
            u();
          }
        });
      }
    };
    h.attach = attach;
    inst.hooks.push(h);
    attach(subscribe);
    return h.v;
  }
  const h = inst.hooks[idx];
  h.getSnapshot = getSnapshot;
  h.getServerSnapshot = getServerSnapshot;
  if (h.subscribe !== subscribe) {
    if (typeof h.unsub === "function") {
      try { h.unsub(); } catch {}
      h.unsub = null;
    }
    h.subscribe = subscribe;
    h.attach(subscribe);
  }
  h.v = readSnap(getSnapshot, getServerSnapshot);
  return h.v;
}

export function useEffectEvent(fn) {
  const inst = _currentInst;
  if (!inst) return fn;
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    const h = { fn };
    h.call = (...args) => h.fn(...args);
    inst.hooks.push(h);
  }
  const h = inst.hooks[idx];
  h.fn = fn;
  return h.call;
}

export function useInsertionEffect(fn, deps) {
  _registerEffect(fn, deps, "insertion");
}

export function useDeferredValue(value, initialValue) {
  const hasInit = arguments.length > 1;
  const [deferred, setDeferred] = useState(hasInit ? initialValue : value);
  useEffect(() => {
    if (Object.is(deferred, value)) return;
    const t = $defer(() => setDeferred(value));
    return () => $defer(null, t);
  }, [value]);
  return deferred;
}

export function useDebugValue() {}

export function useImperativeHandle(ref, create, deps) {
  const inst = _currentInst;
  if (!inst) {
    const val = typeof create === "function" ? create() : undefined;
    if (typeof ref === "function") ref(val);
    else if (ref) ref.current = val;
    return;
  }
  const idx = inst.idx++;
  const hasDeps = deps !== undefined;
  if (idx >= inst.hooks.length) {
    const holder = {};
    const h = { holder, ref, deps, val: undefined, cleanup: () => $ref(holder, null) };
    inst.hooks.push(h);
    h.val = typeof create === "function" ? create() : undefined;
    $ref(holder, ref, h.val);
    return;
  }
  const h = inst.hooks[idx];
  const depsChanged = !hasDeps || _depsChanged(h.deps, deps);
  if (depsChanged) {
    h.deps = deps;
    h.ref = ref;
    h.val = typeof create === "function" ? create() : undefined;
    $ref(h.holder, ref, h.val);
  } else if (h.ref !== ref) {
    h.ref = ref;
    $ref(h.holder, ref, h.val);
  }
}

export function cache(fn) {
  return fn;
}

export function cacheSignal() {
  return null;
}

// React 19.1 captureOwnerStack(): returns formatted owner chain during render, or null outside.
export function captureOwnerStack() {
  let cur = _currentInst || _renderOwner;
  if (!cur) return null;
  const lines = [];
  let depth = 0;
  while (cur && depth++ < 64) {
    if (cur.name) lines.push(`    at ${cur.name}`);
    cur = cur._parentOwner;
  }
  return lines.length > 0 ? "\n" + lines.join("\n") : "";
}

// React 19 Compiler runtime (`react/compiler-runtime`) memo-cache allocator.
const _MEMO_SENTINEL = Symbol.for("react.memo_cache_sentinel");
export function c(size) {
  return useMemo(() => {
    const arr = new Array(size);
    for (let i = 0; i < size; i++) arr[i] = _MEMO_SENTINEL;
    return arr;
  }, []);
}

export function createRef() {
  return { current: null };
}

export function lazy(loader) {
  return (props) => {
    const anchor = document.createComment("nn-lazy");
    const snap = snapCtx();
    loader().then((mod) => {
      if (!anchor.parentNode) return;
      runCtx(snap, () => {
        const Comp = mod.default || mod;
        const nodes = toNodes(Comp(props));
        if (nodes.length > 0) anchor.replaceWith(...nodes);
      });
    });
    return anchor;
  };
}

let _vtCount = 0;

export function ViewTransition({ name, children } = {}) {
  const nodes = toNodes(children);
  if (name) {
    for (let i = 0; i < nodes.length; i++) {
      const n = nodes[i];
      if (n && n.nodeType === 1) n.style.viewTransitionName = String(name);
    }
  }
  _vtCount++;
  onCleanup(() => { if (_vtCount > 0) _vtCount--; });
  return nodes;
}

export function addTransitionType(type) {
  $addTrType(type);
}

export function Suspense(props) {
  const tryRender = () => {
    const nodes = toNodes(props && props.children !== undefined ? props.children : null);
    if (nodes.length === 1) return nodes[0];
    const f = document.createDocumentFragment();
    for (let i = 0; i < nodes.length; i++) f.appendChild(nodes[i]);
    return f;
  };
  try {
    return tryRender();
  } catch (thrown) {
    if (!thrown || typeof thrown.then !== "function") throw thrown;
    const anchor = document.createComment("nn-suspense");
    const fallbackNodes = props && props.fallback !== undefined ? toNodes(props.fallback) : [];
    const frag = document.createDocumentFragment();
    for (const n of fallbackNodes) frag.appendChild(n);
    frag.appendChild(anchor);
    const snap = snapCtx();
    const nearestEB = _errorBoundaryStack.length > 0 ? _errorBoundaryStack[_errorBoundaryStack.length - 1] : null;
    const reportError = (err) => {
      if (nearestEB && nearestEB(err)) return;
      for (const n of fallbackNodes) {
        if (n.parentNode) n.remove();
      }
      if (anchor.parentNode) anchor.remove();
      console.error("[native-next] Uncaught Suspense error:", err);
    };
    let attempts = 0;
    const resume = (promise) => {
      if (++attempts > 20) {
        console.error("[native-next] Suspense exceeded max retry limit");
        return;
      }
      promise.then(
        () => {
          if (!anchor.parentNode) return;
          runCtx(snap, () => {
            try {
              const next = tryRender();
              const nextNodes = toNodes(next);
              for (const n of fallbackNodes) {
                if (n.parentNode) n.remove();
              }
              anchor.replaceWith(...nextNodes);
            } catch (nextThrown) {
              if (nextThrown && typeof nextThrown.then === "function") {
                resume(nextThrown);
              } else {
                reportError(nextThrown);
              }
            }
          });
        },
        (err) => {
          reportError(err);
        },
      );
    };
    resume(thrown);
    return frag;
  }
}

function _hideActivityNodes(nodes) {
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i];
    if (n && n.nodeType === 1 && !n.__nnActHidden) {
      n.__nnActHidden = true;
      n.__nnActDisp = n.style.getPropertyValue("display");
      n.__nnActPrio = n.style.getPropertyPriority("display");
      n.style.setProperty("display", "none", "important");
    }
  }
}

function _showActivityNodes(nodes) {
  for (let i = 0; i < nodes.length; i++) {
    const n = nodes[i];
    if (n && n.nodeType === 1 && n.__nnActHidden) {
      n.__nnActHidden = false;
      if (n.__nnActDisp) n.style.setProperty("display", n.__nnActDisp, n.__nnActPrio || "");
      else n.style.removeProperty("display");
    }
  }
}

// React 19.2 <Activity mode="visible" | "hidden">: hides DOM & tears down effects while
// preserving all component state (both Pure AOT bitmask state and Compat hooks + DOM inputs).
export function Activity({ mode = "visible", children }) {
  const stateRef = useRef(null);
  const isHidden = mode === "hidden";
  if (!stateRef.current) {
    let nodes;
    if (isHidden) {
      $actEnterHidden();
      try {
        nodes = toNodes(children);
      } finally {
        $actExitHidden();
      }
      _hideActivityNodes(nodes);
    } else {
      nodes = toNodes(children);
    }
    stateRef.current = { nodes, hidden: isHidden };
    return nodes;
  }
  const st = stateRef.current;
  if (st.hidden !== isHidden) {
    st.hidden = isHidden;
    if (isHidden) {
      for (let i = 0; i < st.nodes.length; i++) $suspendTree(st.nodes[i]);
      _hideActivityNodes(st.nodes);
    } else {
      _showActivityNodes(st.nodes);
      for (let i = 0; i < st.nodes.length; i++) $resumeTree(st.nodes[i]);
    }
  }
  return st.nodes;
}

export function StrictMode(props) {
  return props && props.children !== undefined ? props.children : null;
}

export function Profiler({ id, onRender, children } = {}) {
  const mountedRef = useRef(false);
  const startTime = typeof performance !== "undefined" ? performance.now() : 0;
  const out = children !== undefined ? children : null;
  if (typeof onRender === "function") {
    const phase = mountedRef.current ? "update" : "mount";
    mountedRef.current = true;
    const commitTime = typeof performance !== "undefined" ? performance.now() : 0;
    const duration = Math.max(0, commitTime - startTime);
    queueMicrotask(() => {
      try { onRender(id, phase, duration, duration, startTime, commitTime); } catch {}
    });
  }
  return out;
}

export function useId() {
  const inst = _currentInst;
  if (!inst) return $id();
  const idx = inst.idx++;
  if (idx >= inst.hooks.length) {
    inst.hooks.push($id());
  }
  return inst.hooks[idx];
}

export function startTransition(fn) {
  if (typeof fn !== "function") return;
  const runBody = () => {
    $trEnter();
    try {
      const res = fn();
      if (res && typeof res.then === "function") {
        res.then($trExit, $trExit);
        return;
      }
    } catch (err) {
      $trExit();
      throw err;
    }
    $trExit();
  };
  if (_vtCount > 0 && typeof document !== "undefined" && typeof document.startViewTransition === "function") {
    try {
      document.startViewTransition(() => flushSync(runBody));
      return;
    } catch {}
  }
  runBody();
}

export function useTransition() {
  const [isPending, setPending] = useState(false);
  const activeRef = useRef(0);
  const start = useCallback((fn) => {
    if (typeof fn !== "function") return;
    $trEnter();
    try {
      const res = fn();
      if (res && typeof res.then === "function") {
        if (++activeRef.current === 1) setPending(true);
        const done = () => {
          if (--activeRef.current === 0) setPending(false);
          $trExit();
        };
        res.then(done, done);
        return;
      }
    } catch (err) {
      $trExit();
      throw err;
    }
    $trExit();
  }, []);
  return [isPending, start];
}

// React 19 react-dom useFormStatus() backed by shared $formCtx (Compat + AOT unified).
export function useFormStatus() {
  return useContext($formCtx);
}

// React 19 useActionState(action, initialState, permalink?) with sequential FIFO queue.
export function useActionState(action, initialState) {
  const [state, setState] = useState(initialState);
  const [isPending, setPending] = useState(false);
  const stateRef = useRef(initialState);
  const actionRef = useRef(action);
  actionRef.current = action;
  const qRef = useRef([]);
  const busyRef = useRef(false);
  const formAction = useCallback((payload) => {
    qRef.current.push(payload);
    if (busyRef.current) return;
    busyRef.current = true;
    setPending(true);
    $trEnter();
    (async () => {
      try {
        while (qRef.current.length > 0) {
          const p = qRef.current.shift();
          const next = await actionRef.current(stateRef.current, p);
          stateRef.current = next;
          setState(next);
        }
      } finally {
        busyRef.current = false;
        setPending(false);
        $trExit();
      }
    })();
  }, []);
  return [state, formAction, isPending];
}

// React 19 useOptimistic(passthrough, reducer?)
export function useOptimistic(passthrough, reducer) {
  const [opt, setOpt] = useState(passthrough);
  const baseRef = useRef(passthrough);
  if (!Object.is(baseRef.current, passthrough)) {
    baseRef.current = passthrough;
    setOpt(passthrough);
  }
  const addOptimistic = useCallback((action) => {
    setOpt((prev) => (typeof reducer === "function" ? reducer(prev, action) : action));
    $onTrEnd(() => setOpt(baseRef.current));
  }, [reducer]);
  return [opt, addOptimistic];
}

// react-dom / react-dom/client shims
export function createRoot(container) {
  return {
    render(node) {
      container.replaceChildren(...toNodes(node));
    },
    unmount() {
      const ch = Array.from(container.childNodes);
      for (let i = 0; i < ch.length; i++) $unmount(ch[i]);
      container.replaceChildren();
    },
  };
}

// --- Tier 2 Block AOT Runtime ($blk + Hole-3 Isolated Slots) ---
// Compact data-driven Block AOT interpreter: keeps normal Compat hook execution while
// compiling JSX returns to hoisted <template> + surgical O(1) slot patching (zero VDOM/morphDOM).
const _BUBBLING_EV = { click: 1, input: 1, keydown: 1, keyup: 1, change: 1, submit: 1, pointerdown: 1, pointerup: 1 };

function _createHoleSlot(anchor) {
  return {
    anchor,
    nodes: [],
    owner: { _children: [], _prevChildren: null, _childCursor: 0, disposed: false },
    t1Type: null,
    t1Props: null,
    t1Node: null,
    blk: null,
  };
}

function _disposeHoleSlot(slot) {
  if (!slot) return;
  if (slot.blk) {
    _disposeBlk(slot.blk);
    slot.blk = null;
  }
  if (slot.owner && slot.owner._children.length > 0) {
    for (let i = 0; i < slot.owner._children.length; i++) {
      const ch = slot.owner._children[i];
      if (ch && ch.anchor && typeof ch.anchor.__nnDispose === "function") ch.anchor.__nnDispose();
    }
    slot.owner._children.length = 0;
  }
  for (let i = 0; i < slot.nodes.length; i++) $unmount(slot.nodes[i]);
  slot.nodes.length = 0;
  slot.t1Type = null;
  slot.t1Props = null;
  slot.t1Node = null;
}

function _patchHoleSlot(slot, val) {
  const anchor = slot.anchor;
  const parent = anchor.parentNode;
  // Empty / falsy value -> unmount slot cleanly
  if (val == null || val === false || val === true) {
    if (slot.nodes.length > 0 || slot.blk) _disposeHoleSlot(slot);
    return;
  }
  // Nested Tier 2 Block inside a hole slot
  if (val.$$blk) {
    if (slot.blk && slot.blk.def === val.$$blk) {
      slot.blk.def.p(slot.blk, val.v);
      return;
    }
    _disposeHoleSlot(slot);
    const b = val.$$blk.m(val.v);
    slot.blk = b;
    slot.nodes = [b.root];
    if (parent) parent.insertBefore(b.root, anchor);
    return;
  }
  // Direct Tier-1 Pure Bitmask AOT child fast path ($u(mask) without Compat overhead)
  if (val.$$nn && typeof val.type === "function" && val.type.__nnNative && val.type.$m) {
    const np = val.props || {};
    if (slot.t1Type === val.type && slot.t1Node && typeof slot.t1Node.$u === "function") {
      const pm = val.type.$m;
      const box = slot.t1Props;
      let mask = 0;
      let canDirect = true;
      for (const k in np) {
        if (!Object.is(box[k], np[k])) {
          if (pm[k]) { box[k] = np[k]; mask |= pm[k]; }
          else { canDirect = false; break; }
        }
      }
      if (canDirect) {
        for (const k in box) {
          if (!(k in np) && box[k] !== undefined) {
            if (pm[k]) { box[k] = undefined; mask |= pm[k]; }
            else { canDirect = false; break; }
          }
        }
      }
      if (canDirect) {
        if (mask) slot.t1Node.$u(mask);
        return;
      }
    }
    _disposeHoleSlot(slot);
    const box = { ...np };
    const node = val.type(box);
    slot.t1Type = val.type;
    slot.t1Props = box;
    slot.t1Node = node;
    const ns = toNodes(node);
    slot.nodes = ns;
    if (parent) {
      for (let i = 0; i < ns.length; i++) parent.insertBefore(ns[i], anchor);
    }
    return;
  }
  // Primitive text
  if (typeof val === "string" || typeof val === "number") {
    const s = String(val);
    if (slot.nodes.length === 1 && slot.nodes[0].nodeType === 3) {
      if (slot.nodes[0].data !== s) slot.nodes[0].data = s;
      return;
    }
    _disposeHoleSlot(slot);
    const tn = document.createTextNode(s);
    slot.nodes = [tn];
    if (parent) parent.insertBefore(tn, anchor);
    return;
  }
  // General Compat child / Fragment / array -> evaluate under isolated per-slot owner (0 sibling steals!)
  if (slot.blk || slot.t1Type) _disposeHoleSlot(slot);
  const nextNodes = _evalChildren(slot.owner, val);
  if (parent) {
    slot.nodes = _reconcileNodes(parent, slot.nodes, nextNodes, anchor, slot.owner);
  } else {
    slot.nodes = nextNodes;
  }
}

function _blkEvInfo(el, k) {
  let rawName = k.slice(2);
  let isCap = false;
  if (rawName.endsWith("Capture") && rawName.length > 7) {
    isCap = true;
    rawName = rawName.slice(0, -7);
  }
  const rawEv = rawName.toLowerCase();
  const isNativeChange = el.tagName === "SELECT" || (el.tagName === "INPUT" && (el.type === "checkbox" || el.type === "radio" || el.type === "file"));
  const ev = rawEv === "change" ? (isNativeChange ? "change" : "input") : rawEv === "doubleclick" ? "dblclick" : rawEv;
  return [ev, isCap, isCap ? ev + ":capture" : ev];
}

function _applyBlkSpread(el, prev, next, isSVG) {
  const op = prev && typeof prev === "object" ? prev : null;
  const np = next && typeof next === "object" ? next : null;
  if (op) {
    for (const k in op) {
      if (np && k in np) continue;
      if (k === "children" || k === "key") continue;
      if (k === "ref") { $ref(el, null); continue; }
      if (k === "className") { el.removeAttribute("class"); continue; }
      if (k === "htmlFor") { el.removeAttribute("for"); continue; }
      if (k === "style") {
        const os = op.style;
        if (typeof os === "string") el.removeAttribute("style");
        else if (os && typeof os === "object") {
          for (const sk in os) {
            if (sk.startsWith("--")) el.style.removeProperty(sk);
            else el.style[sk] = "";
          }
        }
        continue;
      }
      if (k.startsWith("on") && k.length > 2 && k[2] >= "A" && k[2] <= "Z") {
        const [ev, isCap, evKey] = _blkEvInfo(el, k);
        if (!isCap && _BUBBLING_EV[ev]) el["$$" + ev] = null;
        else if (el.__nnEvs) el.__nnEvs[evKey] = null;
        continue;
      }
      if (!isSVG && (k === "value" || k === "checked" || k === "selected")) {
        el[k] = k === "value" ? "" : false;
        continue;
      }
      el.removeAttribute(isSVG && k !== "viewBox" && k !== "preserveAspectRatio"
        ? k.replace(/[A-Z]/g, (m) => "-" + m.toLowerCase())
        : k);
    }
  }
  if (np) {
    for (const k in np) {
      const nv = np[k];
      const ov = op ? op[k] : undefined;
      if (k === "children" || k === "key") continue;
      if (k === "ref") { $ref(el, nv); continue; }
      if (Object.is(ov, nv)) continue;
      if (k === "style") {
        if (typeof nv === "string") el.style.cssText = nv;
        else if (nv && typeof nv === "object") {
          if (ov && typeof ov === "object") {
            for (const sk in ov) {
              if (!(sk in nv)) {
                if (sk.startsWith("--")) el.style.removeProperty(sk);
                else el.style[sk] = "";
              }
            }
          }
          for (const sk in nv) {
            const sv = nv[sk];
            if (sv == null) {
              if (sk.startsWith("--")) el.style.removeProperty(sk);
              else el.style[sk] = "";
            } else if (sk.startsWith("--")) {
              el.style.setProperty(sk, String(sv));
            } else {
              el.style[sk] = (typeof sv === "number" && sv !== 0 && !UNITLESS_STYLES.test(sk)) ? sv + "px" : String(sv);
            }
          }
        } else {
          el.style.cssText = "";
        }
        continue;
      }
      if (k.startsWith("on") && k.length > 2 && k[2] >= "A" && k[2] <= "Z") {
        const [ev, isCap, evKey] = _blkEvInfo(el, k);
        if (!isCap && _BUBBLING_EV[ev]) {
          el["$$" + ev] = typeof nv === "function" ? nv : null;
        } else {
          if (!el.__nnEvs) el.__nnEvs = Object.create(null);
          if (!(evKey in el.__nnEvs)) {
            el.addEventListener(ev, (e) => {
              const fn = el.__nnEvs && el.__nnEvs[evKey];
              if (typeof fn === "function") fn(e);
            }, isCap);
          }
          el.__nnEvs[evKey] = typeof nv === "function" ? nv : null;
        }
        continue;
      }
      applyProp(el, k, nv, isSVG);
    }
  }
}

function _disposeBlkSpread(el, prev) {
  if (!el || !prev || typeof prev !== "object") return;
  for (const k in prev) {
    if (k === "ref") $ref(el, null);
    else if (k.startsWith("on") && k.length > 2 && k[2] >= "A" && k[2] <= "Z") {
      const [ev, isCap, evKey] = _blkEvInfo(el, k);
      if (!isCap && _BUBBLING_EV[ev]) el["$$" + ev] = null;
      else if (el.__nnEvs) el.__nnEvs[evKey] = null;
    }
  }
}

function _applyBlkOp(el, op, arg, val, prev, slotHolder, idx, isSVG) {
  switch (op) {
    case 0: // OP_TEXT
      el.textContent = val == null || val === false ? "" : String(val);
      return;
    case 1: // OP_CLASS
      if (isSVG || el.namespaceURI === SVG_NS) {
        if (val == null || val === false) el.removeAttribute("class");
        else el.setAttribute("class", String(val));
      } else {
        el.className = val == null || val === false ? "" : String(val);
      }
      return;
    case 2: // OP_ATTR
      if (val == null || val === false) el.removeAttribute(arg);
      else el.setAttribute(arg, val === true ? "" : String(val));
      return;
    case 3: // OP_PROP
      el[arg] = val;
      return;
    case 4: // OP_EVENT
      if (_BUBBLING_EV[arg]) {
        el["$$" + arg] = typeof val === "function" ? val : null;
      } else {
        if (!el.__nnEvs) el.__nnEvs = Object.create(null);
        if (!(arg in el.__nnEvs)) {
          el.addEventListener(arg, (e) => {
            const fn = el.__nnEvs && el.__nnEvs[arg];
            if (typeof fn === "function") fn(e);
          });
        }
        el.__nnEvs[arg] = typeof val === "function" ? val : null;
      }
      return;
    case 5: // OP_STYLE
      if (typeof val === "string") {
        el.style.cssText = val;
      } else if (val && typeof val === "object") {
        if (prev && typeof prev === "object") {
          for (const k in prev) {
            if (!(k in val)) {
              if (k.startsWith("--")) el.style.removeProperty(k);
              else el.style[k] = "";
            }
          }
        }
        for (const k in val) {
          const sv = val[k];
          if (sv == null) {
            if (k.startsWith("--")) el.style.removeProperty(k);
            else el.style[k] = "";
          } else if (k.startsWith("--")) {
            el.style.setProperty(k, String(sv));
          } else {
            el.style[k] = (typeof sv === "number" && sv !== 0 && !UNITLESS_STYLES.test(k)) ? sv + "px" : String(sv);
          }
        }
      } else {
        el.style.cssText = "";
      }
      return;
    case 6: { // OP_HOLE (Hole-3 isolated slot)
      let sl = slotHolder[idx];
      if (!sl) {
        sl = _createHoleSlot(el);
        slotHolder[idx] = sl;
      }
      _patchHoleSlot(sl, val);
      return;
    }
    case 7: { // OP_LIST (Opaque keyed Sub-Block list via $reconcile LIS)
      el.__nnPortalTarget = true;
      const oldEntries = slotHolder[idx] || [];
      const arr = Array.isArray(val) ? val : [];
      if (arr.length === 0) {
        for (let i = 0; i < oldEntries.length; i++) _disposeBlk(oldEntries[i].b);
        if (oldEntries.length > 0) el.textContent = "";
        slotHolder[idx] = [];
        return;
      }
      const oldMap = new Map();
      for (let i = 0; i < oldEntries.length; i++) oldMap.set(oldEntries[i].k, oldEntries[i]);
      const seen = new Set();
      const nextEntries = new Array(arr.length);
      for (let i = 0; i < arr.length; i++) {
        const item = arr[i];
        const k = item.k;
        seen.add(k);
        let en = oldMap.get(k);
        if (en && en.b.def === item.$$blk) {
          en.b.def.p(en.b, item.v);
        } else {
          if (en) _disposeBlk(en.b);
          const b = item.$$blk.m(item.v);
          en = { k, n: b.root, b };
        }
        nextEntries[i] = en;
      }
      for (let i = 0; i < oldEntries.length; i++) {
        if (!seen.has(oldEntries[i].k)) {
          _disposeBlk(oldEntries[i].b);
          oldEntries[i].n.remove();
        }
      }
      $reconcile(el, oldEntries, nextEntries, null, false);
      slotHolder[idx] = nextEntries;
      return;
    }
    case 8: // OP_SPREAD
      _applyBlkSpread(el, prev, val, isSVG || el.namespaceURI === SVG_NS);
      return;
    case 9: // OP_REF
      $ref(el, val);
      return;
  }
}

function _disposeBlk(b) {
  if (!b) return;
  if (b.slots) {
    for (let i = 0; i < b.slots.length; i++) {
      const s = b.slots[i];
      if (!s) continue;
      if (Array.isArray(s)) {
        for (let j = 0; j < s.length; j++) _disposeBlk(s[j].b);
      } else {
        _disposeHoleSlot(s);
      }
    }
    b.slots = null;
  }
  const ops = b.def.ops;
  for (let i = 0; i < ops.length; i += 3) {
    const op = ops[i + 1];
    if (op === 4) {
      const el = b.els[ops[i]];
      const arg = ops[i + 2];
      if (el) {
        if (_BUBBLING_EV[arg]) el["$$" + arg] = null;
        else if (el.__nnEvs) el.__nnEvs[arg] = null;
      }
    } else if (op === 8) {
      _disposeBlkSpread(b.els[ops[i]], b.prev[i / 3]);
    } else if (op === 9) {
      $ref(b.els[ops[i]], null);
    }
  }
}

export function $blk(html, walks, ops, isSVG) {
  const tmpl = template(html, isSVG);
  const def = {
    ops,
    m(v) {
      const root = tmpl();
      const els = [root];
      for (let i = 0; i < walks.length; i += 2) {
        let cur = els[walks[i]];
        const hop = walks[i + 1];
        if (hop === -1) cur = cur.firstElementChild;
        else if (hop === -2) cur = cur.nextElementSibling;
        else if (hop === 0) cur = cur.firstChild;
        else if (hop === 1) cur = cur.nextSibling;
        else {
          for (let h = 0; h < hop; h++) cur = cur.nextSibling;
        }
        els.push(cur);
      }
      const nSlots = ops.length / 3;
      const prev = new Array(nSlots);
      const slots = new Array(nSlots);
      for (let k = 0; k < nSlots; k++) {
        const val = v[k];
        prev[k] = val;
        _applyBlkOp(els[ops[k * 3]], ops[k * 3 + 1], ops[k * 3 + 2], val, undefined, slots, k, isSVG);
      }
      return { def, root, els, prev, slots };
    },
    p(b, v) {
      const prev = b.prev;
      const els = b.els;
      const slots = b.slots;
      const nSlots = ops.length / 3;
      for (let k = 0; k < nSlots; k++) {
        const nv = v[k];
        const op = ops[k * 3 + 1];
        if (op === 6 || op === 7 || !Object.is(prev[k], nv)) {
          const ov = prev[k];
          prev[k] = nv;
          _applyBlkOp(els[ops[k * 3]], op, ops[k * 3 + 2], nv, ov, slots, k, isSVG);
        }
      }
    },
  };
  const fn = (v) => ({ $$blk: def, v });
  fn.k = (k, v) => ({ k, $$blk: def, v });
  return fn;
}

export function hydrateRoot(container, node) {
  return createRoot(container);
}

export function renderToString(node) {
  if (typeof document === "undefined") return "";
  const box = document.createElement("div");
  box.append(...toNodes(node));
  return box.innerHTML;
}

export const renderToStaticMarkup = renderToString;

const _PORTAL_TYPE = Symbol.for("nn.portal");

export function createPortal(node, container) {
  return {
    $$nn: true,
    type: _PORTAL_TYPE,
    props: { children: node, container },
    __nnRender() {
      const parentOwner = _renderOwner;
      let reused = null;
      if (parentOwner && parentOwner._prevChildren && parentOwner._prevChildren.length > 0) {
        const prevList = parentOwner._prevChildren;
        for (let i = 0; i < prevList.length; i++) {
          const cand = prevList[i];
          if (cand && !cand._reused && !cand.disposed && cand.type === _PORTAL_TYPE) {
            reused = cand;
            break;
          }
        }
      }
      if (reused) {
        reused._reused = true;
        parentOwner._children.push(reused);
        parentOwner._childCursor++;
        if (container && reused.container !== container) {
          container.__nnPortalTarget = true;
          const existing = _collectLiveNodes(reused.nodes, reused.container, reused);
          container.append(...existing, reused.portalEnd);
          reused.container = container;
        }
        _suppressRefs++;
        let nextNodes;
        try {
          nextNodes = _evalChildren(reused, node);
        } finally {
          _suppressRefs--;
        }
        if (reused.container && reused.portalEnd.parentNode === reused.container) {
          const livePrev = _collectLiveNodes(reused.nodes, reused.container, reused);
          _tagOwner(nextNodes, reused);
          reused.nodes = _reconcileNodes(reused.container, livePrev, nextNodes, reused.portalEnd);
          _tagOwner(reused.nodes, reused);
        } else if (reused.container) {
          reused.container.append(...nextNodes, reused.portalEnd);
          for (let i = 0; i < nextNodes.length; i++) _attachRefs(nextNodes[i]);
          reused.nodes = nextNodes;
          _tagOwner(reused.nodes, reused);
        } else {
          reused.nodes = nextNodes;
        }
        const keepMarker = document.createComment("");
        keepMarker.__nnReuseOf = reused.anchor;
        return keepMarker;
      }

      const portalInst = {
        type: _PORTAL_TYPE,
        key: null,
        _reused: false,
        _children: [],
        _prevChildren: null,
        _childCursor: 0,
        container,
        anchor: document.createComment(""),
        portalEnd: document.createComment(""),
        nodes: [],
        disposed: false,
      };
      portalInst.anchor.__nnInst = portalInst;
      portalInst.anchor.__nnDispose = () => {
        if (portalInst.disposed) return;
        portalInst.disposed = true;
        if (portalInst._children && portalInst._children.length) {
          for (let i = 0; i < portalInst._children.length; i++) {
            const ch = portalInst._children[i];
            if (ch && ch.anchor && typeof ch.anchor.__nnDispose === "function") ch.anchor.__nnDispose();
          }
          portalInst._children.length = 0;
        }
        _disposeNodes(_collectLiveNodes(portalInst.nodes, portalInst.container, portalInst));
        if (portalInst.portalEnd.parentNode) portalInst.portalEnd.remove();
        portalInst.nodes = [];
      };
      onCleanup(portalInst.anchor.__nnDispose);
      if (parentOwner) {
        parentOwner._children.push(portalInst);
        parentOwner._childCursor++;
      }
      const nodes = _evalChildren(portalInst, node);
      portalInst.nodes = nodes;
      _tagOwner(nodes, portalInst);
      if (container) {
        container.__nnPortalTarget = true;
        container.append(...nodes, portalInst.portalEnd);
        if (_suppressRefs > 0) {
          for (let i = 0; i < nodes.length; i++) _attachRefs(nodes[i]);
        }
      }
      return portalInst.anchor;
    },
  };
}

// Register global compat bridge so compiled Native Next components calling third-party
// React components (`@atomity/ui`, Radix UI, framer-motion) execute them inside a reactive inst.
if (typeof globalThis !== "undefined") {
  globalThis.__nnCompatCall = (type, props) => createElement(type, props);
}

export const version = "19.0.0-nn-compat";

const React = {
  Fragment,
  createElement,
  cloneElement,
  isValidElement,
  Children,
  forwardRef,
  memo,
  createContext,
  useContext,
  use,
  useState,
  useReducer,
  useRef,
  useMemo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useInsertionEffect,
  useEffectEvent,
  useSyncExternalStore,
  useDeferredValue,
  useDebugValue,
  useImperativeHandle,
  cache,
  cacheSignal,
  captureOwnerStack,
  c,
  createRef,
  lazy,
  Suspense,
  Activity,
  StrictMode,
  Profiler,
  flushSync,
  unstable_batchedUpdates,
  Component,
  PureComponent,
  useId,
  startTransition,
  useTransition,
  useFormStatus,
  useActionState,
  useOptimistic,
  requestFormReset,
  prefetchDNS,
  preconnect,
  preload,
  preloadModule,
  preinit,
  preinitModule,
  version,
};

export default React;
