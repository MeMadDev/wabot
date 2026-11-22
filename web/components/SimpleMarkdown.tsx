import { Fragment, type ReactNode } from "react";

// SimpleMarkdown renders the tiny markdown subset an assistant reply uses — "- "/"* "
// bullets, "1. " numbered steps, **bold** and line breaks — as React elements. It never
// injects HTML (no dangerouslySetInnerHTML): model text only ever becomes text nodes,
// so a reply containing "<script>" just shows those characters.

type Block =
  | { kind: "p"; lines: string[] }
  | { kind: "ul"; items: string[] }
  | { kind: "ol"; items: string[]; start: number };

const BULLET = /^\s*[-*•]\s+(.*)$/;
const NUMBERED = /^\s*(\d{1,3})[.)]\s+(.*)$/;

function parse(text: string): Block[] {
  const blocks: Block[] = [];
  for (const raw of text.replace(/\r\n?/g, "\n").split("\n")) {
    const line = raw.trimEnd();
    const last = blocks[blocks.length - 1];
    const b = BULLET.exec(line);
    const n = NUMBERED.exec(line);
    if (b) {
      if (last?.kind === "ul") last.items.push(b[1]);
      else blocks.push({ kind: "ul", items: [b[1]] });
    } else if (n) {
      if (last?.kind === "ol") last.items.push(n[2]);
      else blocks.push({ kind: "ol", items: [n[2]], start: Number(n[1]) || 1 });
    } else if (line.trim() === "") {
      blocks.push({ kind: "p", lines: [] }); // paragraph break
    } else if (last?.kind === "p" && last.lines.length > 0) {
      last.lines.push(line);
    } else {
      blocks.push({ kind: "p", lines: [line] });
    }
  }
  return blocks.filter((b) => (b.kind === "p" ? b.lines.length > 0 : b.items.length > 0));
}

// inline renders **bold** spans; anything else stays literal text.
function inline(s: string): ReactNode[] {
  const out: ReactNode[] = [];
  const re = /\*\*(.+?)\*\*/g;
  let at = 0;
  let m: RegExpExecArray | null;
  let i = 0;
  while ((m = re.exec(s))) {
    if (m.index > at) out.push(s.slice(at, m.index));
    out.push(<strong key={i++} className="font-semibold">{m[1]}</strong>);
    at = m.index + m[0].length;
  }
  if (at < s.length) out.push(s.slice(at));
  return out;
}

export default function SimpleMarkdown({ text }: { text: string }) {
  const blocks = parse(text);
  return (
    <div className="space-y-1.5">
      {blocks.map((b, i) => {
        if (b.kind === "ul")
          return (
            <ul key={i} className="list-disc space-y-0.5 pl-4">
              {b.items.map((it, j) => <li key={j}>{inline(it)}</li>)}
            </ul>
          );
        if (b.kind === "ol")
          return (
            <ol key={i} start={b.start} className="list-decimal space-y-0.5 pl-5">
              {b.items.map((it, j) => <li key={j}>{inline(it)}</li>)}
            </ol>
          );
        return (
          <p key={i}>
            {b.lines.map((l, j) => (
              <Fragment key={j}>
                {j > 0 && <br />}
                {inline(l)}
              </Fragment>
            ))}
          </p>
        );
      })}
    </div>
  );
}
