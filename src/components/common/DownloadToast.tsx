import { useEffect, useState } from "react";
import { invoke } from "@tauri-apps/api/core";

type DownloadNotice = { name: string; path: string };
const EVENT = "syne:chat-file-downloaded";

export function notifyChatDownload(name: string, path: string) {
  window.dispatchEvent(new CustomEvent<DownloadNotice>(EVENT, { detail: { name, path } }));
}

export default function DownloadToast() {
  const [download, setDownload] = useState<DownloadNotice | null>(null);
  const [error, setError] = useState("");
  const [opening, setOpening] = useState(false);
  useEffect(() => {
    const receive = (event: Event) => { setDownload((event as CustomEvent<DownloadNotice>).detail); setError(""); };
    window.addEventListener(EVENT, receive);
    return () => window.removeEventListener(EVENT, receive);
  }, []);
  if (!download) return null;
  const folder = download.path.replace(/\\/g, "/").split("/").slice(0, -1).pop() || "Загрузки";
  const folderName = folder.toLowerCase() === "downloads" ? "Загрузки" : folder;
  return <div className="error-toast info download-toast" role="status" aria-live="polite">
    <span className="error-toast-title">Файл загружен</span>
    <p>Файл {download.name} загружен в папку «{folderName}».</p>
    <div className="download-toast-actions">
      <button type="button" className="Btnsend" disabled={opening} onClick={async () => {
        setOpening(true); setError("");
        try { await invoke("open_download_folder", { path: download.path }); }
        catch (err) { setError(`Не удалось открыть папку: ${String(err)}`); }
        finally { setOpening(false); }
      }}>{opening ? "Открываем…" : "Открыть папку"}</button>
      <button type="button" className="Btnsend" onClick={() => setDownload(null)}>Закрыть</button>
    </div>
    {error && <p role="alert">{error}</p>}
  </div>;
}
