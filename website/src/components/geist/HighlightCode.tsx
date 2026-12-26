import type { ReactNode } from "react";

type Language = "ts" | "sh";

interface Token {
  type:
    | "plain"
    | "keyword"
    | "string"
    | "number"
    | "comment"
    | "fn"
    | "type"
    | "tag"
    | "punct"
    | "runtime"
    | "flag";
  value: string;
}

const TOKEN_CLASSES: Record<Token["type"], string> = {
  plain: "text-[#d8d8dc]",
  keyword: "text-[#7da0ff]",
  string: "text-[#a3c9a0]",
  number: "text-[#e5b887]",
  comment: "text-[#5f636b] italic",
  fn: "text-[#c9b3f5]",
  type: "text-[#9cb3d8]",
  tag: "text-[#7da0ff]",
  punct: "text-[#7a7a85]",
  runtime: "text-[#c4b5fd]",
  flag: "text-[#e5b887]",
};

const TS_KEYWORDS = new Set([
  "import",
  "from",
  "export",
  "default",
  "function",
  "const",
  "let",
  "var",
  "return",
  "as",
  "true",
  "false",
  "null",
  "undefined",
  "if",
  "else",
  "new",
]);

const TS_TYPES = new Set([
  "Record",
  "string",
  "number",
  "boolean",
  "any",
  "void",
  "Element",
  "HTMLElement",
  "Node",
]);

const RUNTIME_PRIMITIVES = new Set(["$f", "$g", "$s", "$w", "$e", "$d", "$q", "$ql", "$qp", "$fl", "$cx", "$ses", "$unmount", "$dispose"]);

const SH_COMMANDS = new Set(["go", "nat", "vercel", "npm", "pnpm", "bun"]);

function tokenizeTS(code: string): Token[] {
  const tokens: Token[] = [];
  let i = 0;

  while (i < code.length) {
    const ch = code[i];

    // Line comment
    if (ch === "/" && code[i + 1] === "/") {
      const end = code.indexOf("\n", i);
      const slice = end === -1 ? code.slice(i) : code.slice(i, end);
      tokens.push({ type: "comment", value: slice });
      i += slice.length;
      continue;
    }

    // String literal ("..." or '...' or `...`)
    if (ch === '"' || ch === "'" || ch === "`") {
      let j = i + 1;
      while (j < code.length) {
        if (code[j] === "\\") {
          j += 2;
          continue;
        }
        if (code[j] === ch) {
          j++;
          break;
        }
        j++;
      }
      tokens.push({ type: "string", value: code.slice(i, j) });
      i = j;
      continue;
    }

    // JSX / HTML closing or opening tag name like <button or </button
    if (ch === "<" && (code[i + 1] === "/" || /[a-zA-Z]/.test(code[i + 1] ?? ""))) {
      const isClosing = code[i + 1] === "/";
      const nameStart = isClosing ? i + 2 : i + 1;
      let j = nameStart;
      while (j < code.length && /[a-zA-Z0-9_-]/.test(code[j])) j++;
      if (j > nameStart) {
        tokens.push({ type: "punct", value: isClosing ? "</" : "<" });
        tokens.push({ type: "tag", value: code.slice(nameStart, j) });
        i = j;
        continue;
      }
    }

    // Numbers
    if (/[0-9]/.test(ch)) {
      let j = i + 1;
      while (j < code.length && /[0-9._]/.test(code[j])) j++;
      tokens.push({ type: "number", value: code.slice(i, j) });
      i = j;
      continue;
    }

    // Identifiers
    if (/[a-zA-Z_$]/.test(ch)) {
      let j = i + 1;
      while (j < code.length && /[a-zA-Z0-9_$]/.test(code[j])) j++;
      const word = code.slice(i, j);
      const nextNonSpace = code[j];

      if (RUNTIME_PRIMITIVES.has(word)) {
        tokens.push({ type: "runtime", value: word });
      } else if (TS_KEYWORDS.has(word)) {
        tokens.push({ type: "keyword", value: word });
      } else if (TS_TYPES.has(word)) {
        tokens.push({ type: "type", value: word });
      } else if (nextNonSpace === "(") {
        tokens.push({ type: "fn", value: word });
      } else {
        tokens.push({ type: "plain", value: word });
      }
      i = j;
      continue;
    }

    // Whitespace
    if (/\s/.test(ch)) {
      let j = i + 1;
      while (j < code.length && /\s/.test(code[j])) j++;
      tokens.push({ type: "plain", value: code.slice(i, j) });
      i = j;
      continue;
    }

    // Punctuation & operators
    if (/[{}()[\].,;:?!|=><+\-*/&]/.test(ch)) {
      tokens.push({ type: "punct", value: ch });
      i++;
      continue;
    }

    tokens.push({ type: "plain", value: ch });
    i++;
  }

  return tokens;
}

function tokenizeSH(code: string): Token[] {
  const tokens: Token[] = [];
  const lines = code.split("\n");

  lines.forEach((line, lineIndex) => {
    if (line.trimStart().startsWith("#")) {
      tokens.push({ type: "comment", value: line });
    } else {
      const parts = line.split(/(\s+)/);
      let firstWordSeen = false;
      for (const part of parts) {
        if (/^\s+$/.test(part) || part === "") {
          tokens.push({ type: "plain", value: part });
          continue;
        }
        if (!firstWordSeen && SH_COMMANDS.has(part)) {
          tokens.push({ type: "keyword", value: part });
          firstWordSeen = true;
        } else if (part.startsWith("-")) {
          tokens.push({ type: "flag", value: part });
          firstWordSeen = true;
        } else if (part.startsWith("./") || part.startsWith(".")) {
          tokens.push({ type: "string", value: part });
          firstWordSeen = true;
        } else if (/^[0-9]+$/.test(part)) {
          tokens.push({ type: "number", value: part });
          firstWordSeen = true;
        } else {
          tokens.push({ type: firstWordSeen ? "plain" : "fn", value: part });
          firstWordSeen = true;
        }
      }
    }

    if (lineIndex < lines.length - 1) {
      tokens.push({ type: "plain", value: "\n" });
    }
  });

  return tokens;
}

export function HighlightCode({
  code,
  lang = "ts",
}: {
  code: string;
  lang?: Language;
}): ReactNode {
  const tokens = lang === "sh" ? tokenizeSH(code) : tokenizeTS(code);

  return (
    <code>
      {tokens.map((token, idx) =>
        token.type === "plain" ? (
          token.value
        ) : (
          <span key={idx} className={TOKEN_CLASSES[token.type]}>
            {token.value}
          </span>
        )
      )}
    </code>
  );
}
