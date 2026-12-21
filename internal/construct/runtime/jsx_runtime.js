// Native Next — Automatic JSX Runtime (`react/jsx-runtime` & `react/jsx-dev-runtime`)
// Routes third-party packages using the React 17+ automatic JSX transform straight
// into our zero-VDOM `createElement` compat layer.
import { createElement, Fragment } from "@native-next/react-compat";

export { Fragment };

export function jsx(type, props, key) {
  const p = key !== undefined ? { ...props, key } : props;
  return createElement(type, p);
}

export const jsxs = jsx;
export const jsxDEV = jsx;
