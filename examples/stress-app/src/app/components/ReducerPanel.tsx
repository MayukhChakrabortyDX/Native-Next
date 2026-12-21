"use client";
import { useReducer, useId, useEffect } from "react";
import styles from "../styles.module.css";

function counterReducer(state: number, action: string) {
  if (action === "inc") return state + 1;
  if (action === "dec") return state - 1;
  return 0;
}

export default function ReducerPanel() {
  const [count, dispatch] = useReducer(counterReducer, 0);
  const id = useId();

  useEffect(() => {
    const t = setTimeout(() => {}, 0);
    return () => clearTimeout(t);
  }, [count]);

  return (
    <div id={id} className={styles.panel}>
      <h3>Reducer Counter: {count}</h3>
      <button onClick={() => dispatch("inc")}>+1</button>
      <button onClick={() => dispatch("dec")}>-1</button>
      <button onClick={() => dispatch("reset")}>Reset</button>
    </div>
  );
}
