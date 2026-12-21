"use client";
import { useState, useMemo } from "react";

interface Task {
  id: number;
  title: string;
}

export default function TaskBoard() {
  const [tasks, setTasks] = useState<Task[]>([
    { id: 1, title: "Lower JSX into hoisted <template> elements" },
    { id: 2, title: "Unroll static loops at compile time" },
    { id: 3, title: "Emit Vercel Build Output API v3 (.vercel/output)" },
  ]);
  const [draft, setDraft] = useState("");
  const count = useMemo(() => tasks.length, [tasks]);

  return (
    <div className="card">
      <h2>Compiler Task Board ({count})</h2>
      <p className="muted">Keyed list reconciliation with controlled input and empty-state branch.</p>
      <div className="input-row">
        <input
          type="text"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder="Add a compiler task..."
        />
        <button
          className="primary"
          onClick={() => {
            if (!draft.trim()) return;
            setTasks((prev) => [...prev, { id: Date.now(), title: draft.trim() }]);
            setDraft("");
          }}
        >
          Add Task
        </button>
      </div>
      {tasks.length === 0 ? (
        <p className="muted">All tasks completed. Queue is empty.</p>
      ) : (
        <ul className="task-list">
          {tasks.map((task) => (
            <li key={task.id} className="task-item">
              <span>{task.title}</span>
              <button
                className="danger"
                onClick={() => setTasks((prev) => prev.filter((t) => t.id !== task.id))}
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
