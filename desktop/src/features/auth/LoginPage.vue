<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Alert, Button, Input } from 'ant-design-vue';
import { useSessionStore } from '@/stores/session';
import { errorMessage } from '@/api/client';
import { isTauriRuntime } from '@/api/transport';
import { discoverServers, type DiscoveredServer } from '@/api/discovery';
import { APP_VERSION_LABEL } from '@/app/version';
import { t } from '@/i18n';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();

const serverUrl = ref(session.serverUrl || 'http://127.0.0.1:8080');
const username = ref('');
const password = ref('');
const localError = ref<string | null>(null);
const scanning = ref(false);
const discovered = ref<DiscoveredServer[]>([]);
const scanMessage = ref<string | null>(null);

const displayError = computed(() => localError.value ?? session.error);
const isSubmitting = computed(() => session.submitting);
const runtimeLabel = computed(() =>
  isTauriRuntime() ? '安全桌面客户端' : '浏览器调试模式',
);
const redirectTarget = computed(() => {
  const redirect = route.query.redirect;
  if (typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')) {
    return redirect;
  }
  return '/dashboard';
});

watch([serverUrl, username, password], () => {
  localError.value = null;
  session.clearError();
});

async function scanLan(): Promise<void> {
  scanning.value = true;
  scanMessage.value = null;
  discovered.value = [];
  try {
    const servers = await discoverServers();
    discovered.value = servers;
    if (servers.length === 1) {
      serverUrl.value = servers[0].url;
    } else if (servers.length === 0) {
      scanMessage.value = isTauriRuntime()
        ? t('login.scanEmpty')
        : t('login.scanBrowser');
    }
  } catch (error: unknown) {
    scanMessage.value = errorMessage(error);
  } finally {
    scanning.value = false;
  }
}

function useDiscovered(server: DiscoveredServer): void {
  serverUrl.value = server.url;
  scanMessage.value = null;
}

async function submit(): Promise<void> {
  localError.value = null;

  if (!serverUrl.value.trim()) {
    localError.value = t('login.fillServer');
    return;
  }
  if (!username.value.trim()) {
    localError.value = t('login.fillUsername');
    return;
  }
  if (!password.value) {
    localError.value = t('login.fillPassword');
    return;
  }

  try {
    await session.login(serverUrl.value, username.value, password.value);
    password.value = '';
    await router.replace(redirectTarget.value);
  } catch (loginError: unknown) {
    localError.value = errorMessage(loginError);
  }
}
</script>

<template>
  <div class="login">
    <section class="login-manifesto" aria-label="StockForge 简介">
      <div class="manifesto-top">
        <span class="brand-mark">SF</span>
        <span class="manifesto-kicker">{{ t('login.manifestoKicker') }}</span>
      </div>

      <div class="manifesto-copy">
        <p class="manifesto-index">{{ t('login.manifestoIndex') }}</p>
        <h1>
          {{ t('login.headlineA') }}
          <em>{{ t('login.headlineB') }}</em>
        </h1>
        <p class="manifesto-lead">
          {{ t('login.lead') }}
        </p>
      </div>

      <ol class="manifesto-points">
        <li>
          <span>01</span>
          <div>
            <strong>{{ t('login.point1Title') }}</strong>
            <p>{{ t('login.point1Body') }}</p>
          </div>
        </li>
        <li>
          <span>02</span>
          <div>
            <strong>{{ t('login.point2Title') }}</strong>
            <p>{{ t('login.point2Body') }}</p>
          </div>
        </li>
        <li>
          <span>03</span>
          <div>
            <strong>{{ t('login.point3Title') }}</strong>
            <p>{{ t('login.point3Body') }}</p>
          </div>
        </li>
      </ol>

      <div class="manifesto-foot">
        <span class="live-dot" />
        <span>{{ runtimeLabel }}</span>
        <span class="manifesto-foot__version">桌面客户端 · {{ APP_VERSION_LABEL }}</span>
      </div>
    </section>

    <main class="login-panel">
      <div class="login-card">
        <div class="login-card__head">
          <p class="eyebrow">{{ t('login.secureSignIn') }}</p>
          <h2>{{ t('login.cardTitle') }}</h2>
          <p>{{ t('login.cardHint') }}</p>
        </div>

        <form class="login-form" novalidate @submit.prevent="submit">
          <div class="field">
            <label for="server-url">{{ t('login.server') }}</label>
            <div class="server-row">
              <Input
                id="server-url"
                v-model:value="serverUrl"
                size="large"
                placeholder="http://127.0.0.1:8080"
                autocomplete="url"
                :disabled="isSubmitting"
              />
              <Button
                size="large"
                :loading="scanning"
                :disabled="isSubmitting"
                @click="scanLan"
              >
                {{ scanning ? t('login.scanning') : t('login.scan') }}
              </Button>
            </div>
            <span class="field__hint">
              {{ t('login.serverHint') }}
            </span>
            <ul v-if="discovered.length > 0" class="discovered-list">
              <li v-for="server in discovered" :key="server.url">
                <button type="button" @click="useDiscovered(server)">
                  <strong>{{ server.name }}</strong>
                  <span>{{ server.url }}</span>
                  <em v-if="server.serverVersion">v{{ server.serverVersion }}</em>
                </button>
              </li>
            </ul>
            <p v-if="scanMessage" class="scan-message">{{ scanMessage }}</p>
          </div>

          <div class="field-grid">
            <div class="field">
              <label for="username">{{ t('login.username') }}</label>
              <Input
                id="username"
                v-model:value="username"
                size="large"
                :placeholder="t('login.username')"
                autocomplete="username"
                :disabled="isSubmitting"
              />
            </div>
            <div class="field">
              <label for="password">{{ t('login.password') }}</label>
              <Input
                id="password"
                v-model:value="password"
                type="password"
                size="large"
                :placeholder="t('login.password')"
                autocomplete="current-password"
                :disabled="isSubmitting"
                @press-enter="submit"
              />
            </div>
          </div>

          <Alert
            v-if="displayError"
            class="login-alert"
            type="error"
            :message="displayError"
            :show-icon="false"
          />

          <Button
            type="primary"
            html-type="submit"
            size="large"
            block
            :loading="isSubmitting"
          >
            {{ isSubmitting ? t('login.submitting') : t('login.submit') }}
          </Button>
        </form>

        <div class="login-meta">
          <div>
            <span class="tag">接口</span>
            <span>{{ serverUrl || t('login.waitingConfig') }}</span>
          </div>
          <p>
            {{ t('login.metaNote') }}
          </p>
        </div>
      </div>

      <footer class="login-footer">
        <span>{{ t('login.footerBrand') }}</span>
        <span>{{ t('login.footerNote') }}</span>
      </footer>
    </main>
  </div>
</template>

<style scoped>
.login {
  display: grid;
  min-height: 100vh;
  grid-template-columns: minmax(0, 1.08fr) minmax(460px, 0.92fr);
}

.login-manifesto {
  position: relative;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: clamp(30px, 4vw, 58px);
  background:
    radial-gradient(circle at 22% 16%, rgba(43, 90, 156, 0.5), transparent 28rem),
    linear-gradient(145deg, #1b324c 0%, #24405f 55%, #172a40 100%);
  background-size: 160% 160%, 100% 100%;
  animation: login-flow 18s ease-in-out infinite alternate;
  color: var(--ink-inverse);
}

.login-manifesto::before {
  position: absolute;
  top: 0;
  right: 9%;
  width: 1px;
  height: 100%;
  background: linear-gradient(
    180deg,
    transparent,
    rgba(255, 255, 255, 0.22) 20%,
    rgba(255, 255, 255, 0.05) 75%,
    transparent
  );
  content: '';
}

.login-manifesto::after {
  position: absolute;
  right: -9rem;
  bottom: -9rem;
  width: 30rem;
  height: 30rem;
  border: 1px solid rgba(120, 170, 225, 0.35);
  border-radius: 50%;
  box-shadow:
    0 0 0 4rem rgba(120, 170, 225, 0.06),
    0 0 0 9rem rgba(120, 170, 225, 0.035);
  content: '';
  pointer-events: none;
}

@keyframes login-flow {
  from {
    background-position: 0 0, 0 0;
  }
  to {
    background-position: 100% 100%, 0 0;
  }
}

.manifesto-top {
  display: flex;
  align-items: center;
  gap: 14px;
}

.brand-mark {
  display: grid;
  width: 43px;
  height: 43px;
  border-radius: 10px 10px 10px 2px;
  background: var(--forge-orange);
  color: var(--paper);
  font-family: var(--font-mono);
  font-size: 0.82rem;
  font-weight: 800;
  letter-spacing: -0.06em;
  place-items: center;
}

.manifesto-kicker {
  color: rgba(247, 243, 234, 0.48);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  letter-spacing: 0.17em;
}

.manifesto-copy {
  max-width: 630px;
  margin: auto 0;
  padding: 54px 0;
}

.manifesto-index {
  margin: 0 0 18px;
  color: var(--forge-orange-soft);
  font-family: var(--font-mono);
  font-size: 0.66rem;
  letter-spacing: 0.17em;
}

.manifesto-copy h1 {
  margin: 0;
  color: var(--ink-inverse);
  font-family: var(--font-editorial);
  font-size: clamp(2.6rem, 3.4vw + 1rem, 5.4rem);
  font-weight: 500;
  letter-spacing: -0.055em;
  line-height: 1.08;
}

.manifesto-copy h1 em {
  display: block;
  color: var(--forge-orange);
  font-style: normal;
}

.manifesto-lead {
  max-width: 50ch;
  margin: 26px 0 0;
  color: rgba(247, 243, 234, 0.6);
  font-size: 0.94rem;
  line-height: 1.8;
}

.manifesto-points {
  display: grid;
  gap: 1px;
  margin: 0;
  padding: 0;
  border-top: 1px solid var(--line-inverse);
  list-style: none;
}

.manifesto-points li {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr);
  gap: 12px;
  padding: 15px 0;
  border-bottom: 1px solid var(--line-inverse);
}

.manifesto-points li > span {
  color: var(--forge-orange);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  padding-top: 4px;
}

.manifesto-points strong {
  color: var(--ink-inverse);
  font-size: 0.83rem;
  font-weight: 640;
}

.manifesto-points p {
  margin: 4px 0 0;
  color: rgba(247, 243, 234, 0.44);
  font-size: 0.74rem;
  line-height: 1.6;
}

.manifesto-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  color: rgba(247, 243, 234, 0.4);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.07em;
}

.live-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--forge-orange);
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.16);
}

.manifesto-foot__version {
  margin-left: auto;
}

.login-panel {
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: clamp(24px, 4vw, 64px);
}

.login-card {
  width: min(470px, 100%);
  margin: 0 auto;
  padding: clamp(26px, 3vw, 40px);
  border: 1px solid var(--line);
  border-radius: var(--radius-xl) var(--radius-xl) var(--radius-xl) 4px;
  background: var(--surface);
  box-shadow: var(--shadow-lg);
}

.login-card__head h2 {
  margin: 8px 0 6px;
  color: var(--ink-strong);
  font-size: 1.7rem;
  font-weight: 720;
  letter-spacing: -0.04em;
}

.login-card__head > p:last-child {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.84rem;
  line-height: 1.65;
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: 18px;
  margin-top: 28px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.field label {
  color: var(--ink-muted);
  font-size: 0.74rem;
  font-weight: 650;
  letter-spacing: 0.03em;
}

.field__hint {
  color: var(--ink-faint);
  font-size: 0.67rem;
  line-height: 1.4;
}

.server-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
}

.scan-message {
  margin: 2px 0 0;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.45;
}

.discovered-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 4px 0 0;
  padding: 0;
  list-style: none;
}

.discovered-list button {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 2px 10px;
  width: 100%;
  padding: 9px 11px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface-soft, transparent);
  color: var(--ink);
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--duration-fast, 120ms) ease,
    transform var(--duration-fast, 120ms) ease;
}

.discovered-list button:hover,
.discovered-list button:focus-visible {
  border-color: var(--forge-orange);
  transform: translateY(-1px);
}

.discovered-list strong {
  font-size: 0.78rem;
}

.discovered-list span {
  grid-column: 1;
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.67rem;
}

.discovered-list em {
  grid-row: 1;
  grid-column: 2;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-style: normal;
}

.field-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.login-alert {
  border-radius: var(--radius-sm);
}

.login-meta {
  margin-top: 26px;
  padding-top: 18px;
  border-top: 1px solid var(--line);
}

.login-meta > div {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow: hidden;
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.65rem;
  white-space: nowrap;
}

.login-meta p {
  margin: 12px 0 0;
  color: var(--ink-faint);
  font-size: 0.68rem;
  line-height: 1.65;
}

.login-footer {
  display: flex;
  width: min(470px, 100%);
  justify-content: space-between;
  gap: 12px;
  margin: 24px auto 0;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  letter-spacing: 0.06em;
}

@media (max-width: 1020px) {
  .login {
    grid-template-columns: 1fr;
  }

  .login-manifesto {
    min-height: auto;
    padding: 28px;
  }

  .manifesto-copy {
    margin: 42px 0 34px;
    padding: 0;
  }

  .manifesto-copy h1 {
    font-size: clamp(2.1rem, 7vw, 3.3rem);
  }

  .manifesto-points,
  .manifesto-foot {
    display: none;
  }

  .login-panel {
    padding: 26px 18px 40px;
  }
}

@media (max-width: 560px) {
  .field-grid {
    grid-template-columns: 1fr;
  }

  .login-card {
    padding: 24px 18px;
  }

  .login-footer {
    flex-direction: column;
  }
}
</style>
