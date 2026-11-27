import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  errorMessage,
  getAuthStatus,
  login as apiLogin,
  logout as apiLogout,
  refresh as apiRefresh,
} from '@/api/client';
import {
  getServerUrl,
  normalizeServerUrl,
  setAccessToken as setTransportAccessToken,
  setServerUrl as setTransportServerUrl,
} from '@/api/transport';
import { useCapabilitiesStore } from './capabilities';
import type { LoginResult, SessionUser } from '@/api/types';

const SERVER_URL_KEY = 'stockforge.desktop.serverUrl';

export const useSessionStore = defineStore('session', () => {
  const capabilities = useCapabilitiesStore();

  const serverUrl = ref(readInitialServerUrl());
  const accessToken = ref<string | null>(null);
  const tokenExpiresAt = ref<number | null>(null);
  const authenticated = ref(false);
  const ready = ref(false);
  const restoring = ref(false);
  const submitting = ref(false);
  const error = ref<string | null>(null);
  const capabilityWarning = ref<string | null>(null);

  let restorePromise: Promise<void> | null = null;

  const configured = computed(() => serverUrl.value.trim().length > 0);
  const user = computed<SessionUser | null>(() => {
    const current = capabilities.user;
    if (!current) {
      return null;
    }
    return {
      id: current.id,
      displayName: current.display_name,
      roles: current.roles ?? [],
    };
  });
  const displayName = computed(() => user.value?.displayName ?? '未登录');
  const roleLabel = computed(() =>
    user.value?.roles.length ? user.value.roles.join(' · ') : '等待能力集',
  );

  function updateServerUrl(value: string): string {
    const normalized = setTransportServerUrl(value);
    serverUrl.value = normalized;
    persistServerUrl(normalized);
    return normalized;
  }

  function setTokens(result: LoginResult): void {
    accessToken.value = result.accessToken;
    tokenExpiresAt.value =
      result.expiresIn > 0 ? Date.now() + result.expiresIn * 1000 : null;
  }

  async function login(
    serverUrlInput: string,
    username: string,
    password: string,
  ): Promise<void> {
    submitting.value = true;
    error.value = null;
    capabilityWarning.value = null;
    try {
      const result = await apiLogin({
        serverUrl: serverUrlInput,
        username,
        password,
      });
      updateServerUrl(serverUrlInput);
      setTokens(result);
      authenticated.value = true;
      ready.value = true;
      await loadCapabilitiesSafely();
    } catch (loginError: unknown) {
      authenticated.value = false;
      accessToken.value = null;
      tokenExpiresAt.value = null;
      setTransportAccessToken(null);
      error.value = errorMessage(loginError);
      throw loginError;
    } finally {
      submitting.value = false;
    }
  }

  async function logout(): Promise<void> {
    submitting.value = true;
    error.value = null;
    try {
      await apiLogout();
    } catch (logoutError: unknown) {
      // Local credentials are cleared by the API layer even if the remote
      // revocation fails. Surface the problem so the user can retry later.
      error.value = errorMessage(logoutError);
    } finally {
      accessToken.value = null;
      tokenExpiresAt.value = null;
      authenticated.value = false;
      ready.value = true;
      capabilityWarning.value = null;
      capabilities.reset();
      submitting.value = false;
    }
  }

  async function restore(): Promise<void> {
    if (ready.value) {
      return;
    }
    if (restorePromise) {
      return restorePromise;
    }

    restorePromise = (async () => {
      restoring.value = true;
      error.value = null;
      capabilityWarning.value = null;

      const baseUrl = setTransportServerUrl(serverUrl.value);
      if (!baseUrl) {
        authenticated.value = false;
        ready.value = true;
        restoring.value = false;
        return;
      }

      try {
        const status = await getAuthStatus(baseUrl);
        authenticated.value = status.authenticated;
        if (status.serverUrl) {
          serverUrl.value = normalizeServerUrl(status.serverUrl);
        }
        if (status.authenticated) {
          await loadCapabilitiesSafely();
        } else {
          capabilities.reset();
        }
      } catch (restoreError: unknown) {
        // An unreachable server must not crash the router guard.
        authenticated.value = false;
        capabilities.reset();
        error.value = errorMessage(restoreError);
      } finally {
        ready.value = true;
        restoring.value = false;
        restorePromise = null;
      }
    })();

    return restorePromise;
  }

  async function ensureReady(): Promise<void> {
    if (!ready.value) {
      await restore();
    }
  }

  async function refreshSession(): Promise<void> {
    const result = await apiRefresh();
    setTokens(result);
    authenticated.value = true;
  }

  async function loadCapabilitiesSafely(): Promise<void> {
    capabilityWarning.value = null;
    try {
      await capabilities.load();
    } catch (loadError: unknown) {
      capabilityWarning.value = errorMessage(loadError);
    }
  }

  function clearError(): void {
    error.value = null;
  }

  return {
    serverUrl,
    accessToken,
    tokenExpiresAt,
    authenticated,
    ready,
    restoring,
    submitting,
    error,
    capabilityWarning,
    configured,
    user,
    displayName,
    roleLabel,
    updateServerUrl,
    login,
    logout,
    restore,
    ensureReady,
    refreshSession,
    loadCapabilitiesSafely,
    clearError,
  };
});

function readInitialServerUrl(): string {
  const fallback = getServerUrl();
  try {
    const stored = window.localStorage.getItem(SERVER_URL_KEY);
    return normalizeServerUrl(stored ?? fallback);
  } catch {
    return normalizeServerUrl(fallback);
  }
}

function persistServerUrl(value: string): void {
  try {
    window.localStorage.setItem(SERVER_URL_KEY, value);
  } catch {
    // Non-secret UI preference. In-memory configuration still works if the
    // WebView blocks localStorage.
  }
}
