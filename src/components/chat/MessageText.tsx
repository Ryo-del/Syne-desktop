import type { ReactNode } from "react";
import { isTauri, invoke } from "@tauri-apps/api/core";

/** Keep punctuation outside links and balanced parentheses inside URLs. */
export function messageTextParts(text: string): { text: string; href?: string }[] {
  const parts: { text: string; href?: string }[] = [];
  const pattern = /\b(?:https?:\/\/|www\.)[^\s<>"'\u0000-\u001f]+/gi;
  let end = 0;
  for (const match of text.matchAll(pattern)) {
    let label = match[0].replace(/[.,!?;:…]+$/, "");
    while (/[)\]}]$/.test(label)) {
      const close = label[label.length - 1];
      const open = close === ")" ? "(" : close === "]" ? "[" : "{";
      if (label.split(close).length <= label.split(open).length) break;
      label = label.slice(0, -1).replace(/[.,!?;:…]+$/, "");
    }
    const href = /^www\./i.test(label) ? `https://${label}` : label;
    try {
      const url = new URL(href);
      if (!url.hostname || !["http:", "https:"].includes(url.protocol)) continue;
    } catch { continue; }
    parts.push({ text: text.slice(end, match.index) }, { text: label, href });
    end = match.index! + label.length;
  }
  parts.push({ text: text.slice(end) });
  return parts;
}

export default function MessageText({ text, onError }: { text: string; onError: (message: string) => void }) {
  return <>{messageTextParts(text).map((part, index): ReactNode => part.href ? (
    <a key={index} href={part.href} target="_blank" rel="noopener noreferrer" onClick={(event) => {
      if (!isTauri()) return;
      event.preventDefault();
      void invoke("open_chat_url", { url: part.href }).catch(() => onError("Не удалось открыть ссылку"));
    }}>{part.text}</a>
  ) : part.text)}</>;
}
