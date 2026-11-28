import { invoke } from '@tauri-apps/api/core';
import { isTauriRuntime, normalizeServerUrl } from './transport';

/**
 * LAN discovery over UDP broadcast. The Rust side owns the socket because a
 * WebView cannot send raw UDP. Manual entry stays available for WAN or
 * port-forwarded servers, and the browser dev fallback simply reports none.
 */

export const DISCOVERY_PORT = 47777;

export interface DiscoveredServer {
  name: string;
  url: string;
  urls: string[];
  serverVersion: string;
  address: string;
}

interface RawDiscoveredServer {
  name?: unknown;
  url?: unknown;
  urls?: unknown;
  serverVersion?: unknown;
  address?: unknown;
}

const DEFAULT_TIMEOUT_MS = 2500;

function toServer(raw: RawDiscoveredServer): DiscoveredServer | null {
  if (typeof raw.url !== 'string') {
    return null;
  }
  const url = normalizeServerUrl(raw.url);
  if (!/^https?:\/\//i.test(url)) {
    return null;
  }
  const urls = Array.isArray(raw.urls)
    ? raw.urls
        .filter((value): value is string => typeof value === 'string')
        .map((value) => normalizeServerUrl(value))
        .filter((value) => /^https?:\/\//i.test(value))
    : [];
  return {
    name: typeof raw.name === 'string' && raw.name.trim() ? raw.name.trim() : 'StockForge',
    url,
    urls: urls.length > 0 ? urls : [url],
    serverVersion: typeof raw.serverVersion === 'string' ? raw.serverVersion : '',
    address: typeof raw.address === 'string' ? raw.address : '',
  };
}

/** Returns discovered servers, deduplicated by URL. */
export async function discoverServers(
  timeoutMs = DEFAULT_TIMEOUT_MS,
): Promise<DiscoveredServer[]> {
  if (!isTauriRuntime()) {
    return [];
  }
  let raw: RawDiscoveredServer[];
  try {
    raw = await invoke<RawDiscoveredServer[]>('discover_servers', { timeoutMs });
  } catch (error: unknown) {
    const message =
      typeof error === 'string'
        ? error
        : error instanceof Error
          ? error.message
          : '局域网扫描失败';
    throw new Error(message);
  }
  const seen = new Set<string>();
  const servers: DiscoveredServer[] = [];
  for (const item of raw ?? []) {
    const server = toServer(item);
    if (server && !seen.has(server.url)) {
      seen.add(server.url);
      servers.push(server);
    }
  }
  return servers;
}
