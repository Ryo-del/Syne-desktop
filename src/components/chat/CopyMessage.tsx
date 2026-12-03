import { useState } from "react";
import "./copy-message.css";

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    return;
  } catch {
    // Older webviews may not expose the Clipboard API.
    const active = document.activeElement as HTMLElement | null;
    const selection = window.getSelection();
    const ranges = selection ? Array.from({ length: selection.rangeCount }, (_, i) => selection.getRangeAt(i).cloneRange()) : [];
    const field = document.createElement("textarea");
    field.value = text;
    field.readOnly = true;
    field.style.cssText = "position:fixed;left:-9999px;top:0;opacity:0";
    document.body.appendChild(field);
    try {
      field.select();
      if (!document.execCommand("copy")) throw new Error("Copy failed");
    } finally {
      field.remove();
      active?.focus({ preventScroll: true });
      selection?.removeAllRanges();
      ranges.forEach((range) => selection?.addRange(range));
    }
  }
}

export default function CopyMessage({ text, onNotify }: {
  text: string;
  onNotify: (message: string, kind?: "info" | "error") => void;
}) {
  const [copying, setCopying] = useState(false);
  return (
    <button type="button" className="msg-copy" title="Копировать сообщение" aria-label="Копировать сообщение" disabled={copying} onClick={async () => {
      setCopying(true);
      try {
        await copyText(text);
        onNotify("Сообщение скопировано", "info");
      } catch {
        onNotify("Не удалось скопировать сообщение", "error");
      } finally {
        setCopying(false);
      }
    }}>
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
        <rect x="8" y="8" width="12" height="12" rx="2" />
        <path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3" />
      </svg>
    </button>
  );
}
