import { api } from './api';

export interface SessionState {
  connected: boolean;
  /** Valorizzato quando si arriva dal link del bot: esito da mostrare all'utente. */
  linkError?: string;
  fromLink: boolean;
}

const LEGACY_CHAT_ID_KEY = 'deckdrop_telegram_chat_id';

/** Accetta sia il codice sia l'intero link incollato dal messaggio del bot. */
export function extractCode(input: string): string {
  const trimmed = input.trim();
  const at = trimmed.indexOf('#link=');
  return at >= 0 ? trimmed.slice(at + '#link='.length) : trimmed;
}

function takeLinkCodeFromUrl(): string {
  const url = new URL(window.location.href);
  const code = url.hash.startsWith('#link=') ? url.hash.slice('#link='.length) : '';
  const hadChatId = url.searchParams.has('chat_id');
  if (code || hadChatId) {
    // Il codice è una credenziale: via subito dalla barra degli indirizzi e dalla cronologia.
    url.searchParams.delete('chat_id');
    if (code) url.hash = '';
    window.history.replaceState({}, '', url.pathname + url.search + url.hash);
  }
  return code;
}

async function boot(): Promise<SessionState> {
  try {
    localStorage.removeItem(LEGACY_CHAT_ID_KEY);
  } catch {
    // ignore
  }
  const code = takeLinkCodeFromUrl();
  if (!code) {
    const { connected } = await api.getSession();
    return { connected, fromLink: false };
  }
  try {
    const { connected } = await api.connect(code);
    return { connected, fromLink: true };
  } catch (err) {
    const linkError = err instanceof Error ? err.message : 'Connection failed';
    const { connected } = await api.getSession();
    return { connected, linkError, fromLink: true };
  }
}

let booted: Promise<SessionState> | null = null;

/** Eseguito una sola volta per caricamento: il codice è monouso e StrictMode ripete gli effetti. */
export function bootSession(): Promise<SessionState> {
  booted ??= boot();
  return booted;
}
