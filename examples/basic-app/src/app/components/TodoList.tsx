"use client";
import { useState } from "react";

interface Todo {
  id: number;
  text: string;
}

export default function TodoList() {
  const [todos, setTodos] = useState<Todo[]>([
    { id: 1, text: "Ship Native Next compiler" },
    { id: 2, text: "Deploy .vercel/output v3" },
  ]);
  const [input, setInput] = useState("");

  return (
    <div className="card">
      <h2>Todos</h2>
      <div className="row">
        <input
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Add a task..."
        />
        <button
          onClick={() => {
            if (!input.trim()) return;
            setTodos((prev) => [...prev, { id: Date.now(), text: input.trim() }]);
            setInput("");
          }}
        >
          Add
        </button>
      </div>
      {todos.length === 0 ? (
        <p className="muted">No tasks yet.</p>
      ) : (
        <ul>
          {todos.map((item) => (
            <li key={item.id}>
              <span>{item.text}</span>
              <button onClick={() => setTodos((prev) => prev.filter((t) => t.id !== item.id))}>
                Done
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
