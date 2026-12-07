<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { api, readBase64File, readTextFile, textToBase64 } from './api';
import type {
  Customer,
  Dashboard,
  InspectResult,
  IssueRequest,
  IssueResult,
  KeyInfo,
  LicenseRecord,
  MachineProfile,
  Settings,
} from './types';

type TabKey = 'issue' | 'customers' | 'inspect';
type ExpiryFilter = 'expiring' | 'expired' | 'all';

function defaultSettings(): Settings {
  return {
    defaultPrivateKeyHex: '',
    defaultEdition: 'single',
    defaultDesktopClients: 1,
    defaultMobile: false,
    defaultMobileClients: 0,
    defaultValidity: '1y',
    defaultStartOffsetDays: 1,
    defaultMachineMode: 'none',
  };
}

function dateString(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

const activeTab = ref<TabKey>('issue');
const expiryFilter = ref<ExpiryFilter>('expiring');

const keyInfo = ref<KeyInfo | null>(null);
const privateKeyHex = ref('');
const settings = ref<Settings | null>(null);
const settingsOpen = ref(false);
const settingsKeyInfo = ref<KeyInfo | null>(null);
const settingsKeyError = ref('');
const settingsDraft = reactive<Settings>(defaultSettings());

const machine = ref<MachineProfile | null>(null);
const machineInput = ref('');

const customers = ref<Customer[]>([]);
const licenses = ref<LicenseRecord[]>([]);
const dashboard = ref<Dashboard | null>(null);
const issued = ref<IssueResult | null>(null);

const inspectBase64 = ref('');
const inspectPublicKey = ref('');
const inspectResult = ref<InspectResult | null>(null);
const inspectMachineProfile = ref<MachineProfile | null>(null);
const inspectMachineName = ref('');

const busy = ref<string | null>(null);
const error = ref('');
const note = ref('');

const form = reactive({
  customerMode: 'new' as 'new' | 'existing',
  customerId: '',
  customerName: '',
  contact: '',
  phone: '',
  email: '',
  saveCustomer: true,
  licenseId: '',
  edition: 'single',
  mobile: false,
  desktopClients: 1,
  mobileClients: 0,
  machineMode: 'none',
  validity: '1y',
  startDate: '',
  expiresAt: '',
  note: '',
});

const customerDraft = reactive({
  name: '',
  contact: '',
  phone: '',
  email: '',
  note: '',
});
const editingCustomerId = ref('');

const dataPath = computed(() => dashboard.value?.dataPath ?? '');
const alertText = computed(() => {
  const count = dashboard.value?.expiringIn30Days ?? 0;
  if (count <= 0) return '';
  return `${count} 个授权将在 ${dashboard.value?.horizonDays ?? 30} 天内到期，请及时联系客户续期。`;
});

const filteredLicenses = computed(() => {
  const now = Math.floor(Date.now() / 1000);
  if (expiryFilter.value === 'expiring') {
    return licenses.value.filter(
      (record) =>
        record.expiresAt != null &&
        record.expiresAt >= now &&
        record.expiresAt <= now + 30 * 86400,
    );
  }
  if (expiryFilter.value === 'expired') {
    return licenses.value.filter(
      (record) => record.expiresAt != null && record.expiresAt < now,
    );
  }
  return licenses.value;
});

onMounted(() => {
  void initialize();
});

async function initialize(): Promise<void> {
  try {
    const loaded = await api.getSettings();
    settings.value = loaded;
    Object.assign(settingsDraft, loaded);
    applySettings(loaded);
    if (loaded.defaultPrivateKeyHex.trim()) {
      privateKeyHex.value = normalizeHex(loaded.defaultPrivateKeyHex);
      await loadKey(true);
    }
  } catch (loadError) {
    setError(errorText(loadError));
  }
  await reloadAll();
}

function applySettings(value: Settings): void {
  form.edition = value.defaultEdition === 'multi' ? 'multi' : 'single';
  form.desktopClients = Math.max(1, value.defaultDesktopClients || 1);
  form.mobile = form.edition === 'multi' && Boolean(value.defaultMobile);
  form.mobileClients = Math.max(0, value.defaultMobileClients || 0);
  form.machineMode = ['none', 'strict', 'flexible'].includes(value.defaultMachineMode)
    ? value.defaultMachineMode
    : 'none';
  form.validity = ['1y', '6m', '3m', 'permanent'].includes(value.defaultValidity)
    ? value.defaultValidity
    : '1y';
  const offset = Math.max(0, value.defaultStartOffsetDays || 0);
  form.startDate = dateString(new Date(Date.now() - offset * 86_400_000));
  computeExpiry();
}

function computeExpiry(): void {
  if (form.validity === 'permanent') {
    form.expiresAt = '';
    return;
  }
  const start = form.startDate
    ? new Date(`${form.startDate}T00:00:00`)
    : new Date();
  const end = new Date(start);
  if (form.validity === '1y') {
    end.setFullYear(end.getFullYear() + 1);
  } else if (form.validity === '6m') {
    end.setMonth(end.getMonth() + 6);
  } else {
    end.setMonth(end.getMonth() + 3);
  }
  form.expiresAt = dateString(end);
}

async function reloadAll(): Promise<void> {
  await Promise.all([loadCustomers(), loadDashboard(), loadLicenses()]);
}

async function loadCustomers(): Promise<void> {
  try {
    customers.value = await api.listCustomers();
  } catch (loadError) {
    setError(errorText(loadError));
  }
}

async function loadDashboard(): Promise<void> {
  try {
    dashboard.value = await api.dashboard();
  } catch (loadError) {
    setError(errorText(loadError));
  }
}

async function loadLicenses(): Promise<void> {
  try {
    licenses.value = await api.listLicenses();
  } catch (loadError) {
    setError(errorText(loadError));
  }
}

function setError(message: string): void {
  error.value = message;
  if (message) note.value = '';
}

function setNote(message: string): void {
  note.value = message;
  if (message) error.value = '';
}

function errorText(value: unknown): string {
  return value instanceof Error ? value.message : String(value);
}

function normalizeHex(value: string): string {
  return value
    .trim()
    .replace(/^0x/i, '')
    .replace(/\s+/g, '')
    .toLowerCase();
}

async function loadKey(silent = false): Promise<void> {
  const hex = normalizeHex(privateKeyHex.value);
  if (!hex) {
    if (!silent) setError('请先在设置中配置默认私钥');
    return;
  }
  busy.value = 'key';
  try {
    keyInfo.value = await api.loadKey(hex);
    privateKeyHex.value = hex;
    if (!silent) setNote('默认私钥已加载，可以生成授权文件');
  } catch (loadError) {
    keyInfo.value = null;
    setError(errorText(loadError));
  } finally {
    busy.value = null;
  }
}

function openSettings(): void {
  const value = settings.value ?? defaultSettings();
  Object.assign(settingsDraft, value);
  settingsKeyInfo.value = keyInfo.value;
  settingsKeyError.value = '';
  settingsOpen.value = true;
}

function closeSettings(): void {
  settingsOpen.value = false;
}

async function onSettingsKeyFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  settingsDraft.defaultPrivateKeyHex = normalizeHex(await readTextFile(file));
  await parseSettingsKey();
}

async function parseSettingsKey(): Promise<void> {
  const hex = normalizeHex(settingsDraft.defaultPrivateKeyHex);
  settingsKeyError.value = '';
  if (!hex) {
    settingsKeyInfo.value = null;
    return;
  }
  try {
    settingsKeyInfo.value = await api.loadKey(hex);
  } catch (keyError) {
    settingsKeyInfo.value = null;
    settingsKeyError.value = errorText(keyError);
  }
}

function onDefaultEditionChange(): void {
  if (settingsDraft.defaultEdition === 'single') {
    settingsDraft.defaultMobile = false;
  }
}

async function saveAppSettings(): Promise<void> {
  const keyHex = normalizeHex(settingsDraft.defaultPrivateKeyHex);
  if (keyHex) {
    try {
      await api.loadKey(keyHex);
    } catch (keyError) {
      setError(`默认私钥无效：${errorText(keyError)}`);
      return;
    }
  }
  busy.value = 'settings';
  try {
    const saved = await api.saveSettings({
      ...settingsDraft,
      defaultPrivateKeyHex: keyHex,
      defaultDesktopClients: Math.max(1, Number(settingsDraft.defaultDesktopClients) || 1),
      defaultMobileClients: Math.max(0, Number(settingsDraft.defaultMobileClients) || 0),
      defaultStartOffsetDays: Math.max(0, Number(settingsDraft.defaultStartOffsetDays) || 0),
    });
    settings.value = saved;
    Object.assign(settingsDraft, saved);
    applySettings(saved);
    if (saved.defaultPrivateKeyHex.trim()) {
      privateKeyHex.value = normalizeHex(saved.defaultPrivateKeyHex);
      await loadKey(true);
    } else {
      privateKeyHex.value = '';
      keyInfo.value = null;
    }
    settingsOpen.value = false;
    setNote('默认参数已保存');
  } catch (settingsError) {
    setError(errorText(settingsError));
  } finally {
    busy.value = null;
  }
}

async function savePublicKey(): Promise<void> {
  if (!keyInfo.value) return;
  await saveGenerated('issuer.pub', `${keyInfo.value.publicKeyHex}\n`);
}

async function saveKeyId(): Promise<void> {
  if (!keyInfo.value) return;
  await saveGenerated('issuer.keyid', `${keyInfo.value.keyId}\n`);
}

async function saveGenerated(name: string, text: string): Promise<void> {
  try {
    await api.saveFile(name, textToBase64(text));
  } catch (saveError) {
    setError(errorText(saveError));
  }
}

async function onMachineFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  busy.value = 'machine';
  try {
    machine.value = await api.parseMachineFile(await readBase64File(file));
    machineInput.value = JSON.stringify(machine.value, null, 2);
    setNote('机器码文件已解密并解析');
  } catch (machineError) {
    machine.value = null;
    setError(errorText(machineError));
  } finally {
    busy.value = null;
  }
}

async function parseMachine(): Promise<void> {
  const raw = machineInput.value.trim();
  if (!raw) {
    setError('请粘贴机器码或机器档案 JSON');
    return;
  }
  busy.value = 'machine';
  try {
    machine.value = await api.parseMachine(
      raw.startsWith('{') ? raw : '',
      raw.startsWith('{') ? '' : normalizeHex(raw),
    );
    setNote('机器码已解析，签发时会写入硬件绑定');
  } catch (machineError) {
    machine.value = null;
    setError(errorText(machineError));
  } finally {
    busy.value = null;
  }
}

function onEditionChange(): void {
  if (form.edition === 'single') {
    form.mobile = false;
    form.mobileClients = 0;
  }
}

function onCustomerModeChange(): void {
  if (form.customerMode === 'new') {
    form.customerId = '';
    form.customerName = '';
    form.contact = '';
    form.phone = '';
    form.email = '';
    form.saveCustomer = true;
    return;
  }
  if (customers.value.length > 0) {
    form.customerId = customers.value[0].id;
    fillCustomer(customers.value[0]);
  }
}

function onCustomerSelect(): void {
  const customer = customers.value.find((item) => item.id === form.customerId);
  if (customer) {
    fillCustomer(customer);
  }
}

function fillCustomer(customer: Customer): void {
  form.customerName = customer.name;
  form.contact = customer.contact;
  form.phone = customer.phone;
  form.email = customer.email;
  form.saveCustomer = false;
}

function dateToUnix(value: string, endOfDay: boolean): number | undefined {
  if (!value) return undefined;
  const date = new Date(`${value}${endOfDay ? 'T23:59:59' : 'T00:00:00'}`);
  if (Number.isNaN(date.getTime())) return undefined;
  return Math.floor(date.getTime() / 1000);
}

const canIssue = computed(() => {
  if (!privateKeyHex.value.trim()) return false;
  if (!form.customerName.trim()) return false;
  if (form.machineMode !== 'none' && !machine.value) return false;
  return busy.value !== 'issue';
});

async function issueLicense(): Promise<void> {
  if (!canIssue.value) {
    if (!privateKeyHex.value.trim()) setError('请先加载签发私钥');
    else if (!form.customerName.trim()) setError('请填写或选择客户名称');
    else if (form.machineMode !== 'none' && !machine.value) setError('请先解析服务器机器码');
    return;
  }
  const notBefore = dateToUnix(form.startDate, false);
  const expiresAt =
    form.validity === 'permanent' ? undefined : dateToUnix(form.expiresAt, true);
  if (expiresAt && notBefore && expiresAt <= notBefore) {
    setError('到期日期必须晚于生效日期');
    return;
  }
  const request: IssueRequest = {
    privateKeyHex: normalizeHex(privateKeyHex.value),
    licenseId: form.licenseId.trim(),
    product: 'stockforge',
    edition: form.edition,
    mobile: form.edition === 'multi' && form.mobile,
    desktopClients: Number(form.desktopClients || 0),
    mobileClients: Number(form.mobileClients || 0),
    notBefore,
    expiresAt,
    validity: form.validity,
    machineMode: form.machineMode,
    machineProfile: form.machineMode === 'none' ? null : machine.value,
    machineId: machine.value?.machine_id ?? '',
    note: form.note.trim(),
    customerId: form.customerMode === 'existing' ? form.customerId : '',
    customerName: form.customerName.trim(),
    contact: form.contact.trim(),
    phone: form.phone.trim(),
    email: form.email.trim(),
    saveCustomer: form.customerMode === 'new' && form.saveCustomer,
  };

  busy.value = 'issue';
  try {
    const result = await api.issueLicense(request);
    issued.value = result;
    try {
      const path = await api.saveFile(result.fileName, result.licenseBase64);
      setNote(
        path
          ? `授权已生成并保存到 ${path}`
          : '授权已生成，保存对话框已取消；可点击下方按钮再次保存',
      );
    } catch (saveError) {
      setError(`授权已生成，但保存失败：${errorText(saveError)}`);
    }
    await Promise.all([loadDashboard(), loadLicenses(), loadCustomers()]);
  } catch (issueError) {
    setError(errorText(issueError));
  } finally {
    busy.value = null;
  }
}

async function saveIssued(): Promise<void> {
  if (!issued.value) return;
  try {
    const path = await api.saveFile(issued.value.fileName, issued.value.licenseBase64);
    if (path) setNote(`已保存到 ${path}`);
  } catch (saveError) {
    setError(errorText(saveError));
  }
}

async function onInspectFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  inspectBase64.value = await readBase64File(file);
  setNote(`已选择 ${file.name}`);
}

async function inspectLicense(): Promise<void> {
  if (!inspectBase64.value) {
    setError('请选择要检查的 .sigil 文件');
    return;
  }
  busy.value = 'inspect';
  try {
    inspectResult.value = await api.inspectLicense(
      inspectBase64.value,
      normalizeHex(inspectPublicKey.value),
    );
    setNote('已读取授权文件');
  } catch (inspectError) {
    inspectResult.value = null;
    setError(errorText(inspectError));
  } finally {
    busy.value = null;
  }
}

async function onInspectMachineFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  busy.value = 'inspect-machine';
  try {
    inspectMachineProfile.value = await api.parseMachineFile(await readBase64File(file));
    inspectMachineName.value = file.name;
    setNote(`机器码文件已解密：${file.name}`);
  } catch (machineError) {
    inspectMachineProfile.value = null;
    inspectMachineName.value = '';
    setError(errorText(machineError));
  } finally {
    busy.value = null;
  }
}

function editCustomer(customer: Customer): void {
  editingCustomerId.value = customer.id;
  customerDraft.name = customer.name;
  customerDraft.contact = customer.contact;
  customerDraft.phone = customer.phone;
  customerDraft.email = customer.email;
  customerDraft.note = customer.note;
}

function resetCustomerDraft(): void {
  editingCustomerId.value = '';
  customerDraft.name = '';
  customerDraft.contact = '';
  customerDraft.phone = '';
  customerDraft.email = '';
  customerDraft.note = '';
}

async function saveCustomer(): Promise<void> {
  if (!customerDraft.name.trim()) {
    setError('客户名称不能为空');
    return;
  }
  busy.value = 'customer';
  try {
    await api.saveCustomer({
      id: editingCustomerId.value,
      name: customerDraft.name.trim(),
      contact: customerDraft.contact.trim(),
      phone: customerDraft.phone.trim(),
      email: customerDraft.email.trim(),
      note: customerDraft.note.trim(),
      createdAt: 0,
      updatedAt: 0,
    });
    resetCustomerDraft();
    await loadCustomers();
    setNote('客户档案已保存');
  } catch (customerError) {
    setError(errorText(customerError));
  } finally {
    busy.value = null;
  }
}

async function deleteCustomer(customer: Customer): Promise<void> {
  if (!window.confirm(`删除客户档案「${customer.name}」？已签发的授权记录会保留。`)) return;
  try {
    await api.deleteCustomer(customer.id);
    if (form.customerId === customer.id) {
      form.customerMode = 'new';
      form.customerId = '';
      onCustomerModeChange();
    }
    await loadCustomers();
    setNote('客户档案已删除');
  } catch (customerError) {
    setError(errorText(customerError));
  }
}

async function deleteLicenseRecord(record: LicenseRecord): Promise<void> {
  if (!window.confirm(`删除授权记录「${record.licenseId}」？这只删除本地记录，不会影响已签发的文件。`)) {
    return;
  }
  try {
    await api.deleteLicense(record.id);
    await Promise.all([loadLicenses(), loadDashboard()]);
    setNote('授权记录已删除');
  } catch (recordError) {
    setError(errorText(recordError));
  }
}

async function copyText(value: string): Promise<void> {
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
    setNote('已复制到剪贴板');
  } catch {
    setError('复制失败，请手动选择文本');
  }
}

function daysLeft(expiresAt?: number): number | null {
  if (!expiresAt) return null;
  return Math.ceil((expiresAt * 1000 - Date.now()) / 86_400_000);
}

function formatDate(unix?: number): string {
  if (!unix) return '—';
  return new Date(unix * 1000).toLocaleDateString('zh-CN');
}

function expiryLabel(record: LicenseRecord): string {
  if (!record.expiresAt) return '永久';
  const days = daysLeft(record.expiresAt);
  if (days == null) return '—';
  if (days < 0) return `已过期 ${Math.abs(days)} 天`;
  if (days === 0) return '今天到期';
  return `${days} 天`;
}

function expiryTone(record: LicenseRecord): string {
  if (!record.expiresAt) return 'is-ok';
  const days = daysLeft(record.expiresAt) ?? 0;
  if (days < 0) return 'is-danger';
  if (days <= 30) return 'is-warn';
  return 'is-ok';
}

function editionLabel(value: string): string {
  return value === 'multi' ? '多机版' : '单机版';
}

function machineModeLabel(value: string): string {
  if (value === 'strict') return '严格机器码';
  if (value === 'flexible') return '弹性匹配';
  return '不绑定';
}

function moduleLabel(value: string): string {
  if (value === 'multi_machine') return '多机';
  if (value === 'mobile_app') return '手机 APP';
  return value;
}

function statusBadge(signatureValid: boolean): string {
  return signatureValid ? '签名有效' : '签名无效';
}
</script>

<template>
  <div class="shell">
    <header class="masthead">
      <div class="seal" aria-hidden="true">印</div>
      <div class="masthead-text">
        <p class="kicker">STOCKFORGE / SIGIL ISSUER</p>
        <h1>授权签发工作台</h1>
        <p class="lede">
          离线签发 <code>.sigil</code> 授权文件，维护客户档案并在到期前提醒。
          私钥只在本机内存中使用，联系人、手机号和邮箱只保存在本机数据文件里，不写入授权文件。
        </p>
      </div>
      <div class="masthead-actions">
        <button type="button" class="btn btn--ghost settings-btn" @click="openSettings">设置</button>
        <div class="key-status" :class="{ 'is-ready': keyInfo }">
          <span class="dot"></span>
          <span>{{ keyInfo ? `Key ${keyInfo.keyId.slice(0, 8)}…` : '尚未加载私钥' }}</span>
        </div>
      </div>
    </header>

    <nav class="tabs" aria-label="工作区">
      <button type="button" class="tab" :class="{ 'is-active': activeTab === 'issue' }" @click="activeTab = 'issue'">
        签发授权
      </button>
      <button type="button" class="tab" :class="{ 'is-active': activeTab === 'customers' }" @click="activeTab = 'customers'">
        客户与到期
        <span v-if="dashboard?.expiringIn30Days" class="tab-badge">{{ dashboard.expiringIn30Days }}</span>
      </button>
      <button type="button" class="tab" :class="{ 'is-active': activeTab === 'inspect' }" @click="activeTab = 'inspect'">
        校验授权
      </button>
    </nav>

    <p v-if="error" class="banner banner--error">{{ error }}</p>
    <p v-if="note" class="banner banner--ok">{{ note }}</p>
    <p v-if="alertText && activeTab !== 'customers'" class="banner banner--warn">{{ alertText }}</p>

    <main v-if="activeTab === 'issue'" class="workspace">
      <section class="card key-card">
        <div class="card-head">
          <div>
            <p class="eyebrow">ISSUER KEY</p>
            <h2>签发密钥</h2>
          </div>
          <span class="pill" :class="{ 'pill--ok': keyInfo }">{{ keyInfo ? `Key ${keyInfo.keyId.slice(0, 8)}…` : '未加载' }}</span>
        </div>

        <p class="hint">默认私钥在右上角「设置」中维护，启动时自动加载；下方用于核对 Key ID 与公钥。</p>

        <div class="key-info">
          <span>Key ID</span>
          <code>{{ keyInfo?.keyId ?? '—' }}</code>
        </div>
        <label class="field">
          <span>公钥（配置到服务端 / 构建 Sigil Core 时使用）</span>
          <textarea :value="keyInfo?.publicKeyHex ?? ''" rows="3" readonly spellcheck="false"></textarea>
        </label>
        <div class="actions">
          <button type="button" class="btn" @click="openSettings">打开设置</button>
          <button type="button" class="btn btn--quiet" :disabled="!keyInfo" @click="savePublicKey">导出公钥</button>
          <button type="button" class="btn btn--quiet" :disabled="!keyInfo" @click="saveKeyId">导出 Key ID</button>
          <button type="button" class="btn btn--quiet" :disabled="!keyInfo" @click="copyText(keyInfo?.publicKeyHex ?? '')">复制公钥</button>
        </div>
        <p v-if="!keyInfo" class="banner banner--error">尚未配置默认私钥，请点击右上角「设置」。</p>
        <p v-else class="hint">公钥可以公开；私钥只保存在本机数据文件中，请离线备份。</p>
      </section>

      <section class="card">
        <div class="card-head">
          <div>
            <p class="eyebrow">CUSTOMER</p>
            <h2>客户档案</h2>
          </div>
          <span class="pill pill--muted">仅本机保存</span>
        </div>

        <div class="segmented">
          <button type="button" :class="{ 'is-active': form.customerMode === 'new' }" @click="form.customerMode = 'new'; onCustomerModeChange()">
            新客户
          </button>
          <button type="button" :class="{ 'is-active': form.customerMode === 'existing' }" @click="form.customerMode = 'existing'; onCustomerModeChange()">
            已保存客户
          </button>
        </div>

        <label v-if="form.customerMode === 'existing'" class="field">
          <span>选择客户</span>
          <select v-model="form.customerId" @change="onCustomerSelect">
            <option v-if="customers.length === 0" value="">暂无客户档案</option>
            <option v-for="customer in customers" :key="customer.id" :value="customer.id">
              {{ customer.name }}
            </option>
          </select>
        </label>

        <div class="grid-2">
          <label class="field">
            <span>公司名称</span>
            <input v-model="form.customerName" type="text" placeholder="例如：某某商贸有限公司" :readonly="form.customerMode === 'existing'" />
          </label>
          <label class="field">
            <span>联系人</span>
            <input v-model="form.contact" type="text" placeholder="用于到期提醒" :readonly="form.customerMode === 'existing'" />
          </label>
        </div>
        <div class="grid-2">
          <label class="field">
            <span>手机号</span>
            <input v-model="form.phone" type="text" placeholder="用于到期提醒" :readonly="form.customerMode === 'existing'" />
          </label>
          <label class="field">
            <span>邮箱</span>
            <input v-model="form.email" type="email" placeholder="用于到期提醒" :readonly="form.customerMode === 'existing'" />
          </label>
        </div>
        <p v-if="form.customerMode === 'existing'" class="hint">客户信息在「客户与到期」中维护；这里只读显示。</p>
        <label v-if="form.customerMode === 'new'" class="check-line">
          <input v-model="form.saveCustomer" type="checkbox" />
          <span>
            <strong>保存为客户档案</strong>
            <small>联系人、手机号、邮箱只写入本机数据文件，不写入 .sigil 授权</small>
          </span>
        </label>
      </section>

      <section class="card policy-card">
        <div class="card-head">
          <div>
            <p class="eyebrow">LICENSE POLICY</p>
            <h2>授权内容</h2>
          </div>
          <span class="pill pill--muted">product · stockforge</span>
        </div>

        <label class="field">
          <span>授权编号（留空自动生成）</span>
          <input v-model="form.licenseId" type="text" placeholder="SF-20261207-XXXX" />
        </label>

        <fieldset class="field">
          <legend>版本</legend>
          <div class="radio-row">
            <label class="radio-card">
              <input v-model="form.edition" type="radio" value="single" @change="onEditionChange" />
              <span><strong>单机版</strong><small>仅允许服务器本机访问，手机 APP 不可用</small></span>
            </label>
            <label class="radio-card">
              <input v-model="form.edition" type="radio" value="multi" @change="onEditionChange" />
              <span><strong>多机版</strong><small>允许局域网 / 互联网访问，可开通手机 APP</small></span>
            </label>
          </div>
        </fieldset>

        <div class="grid-2">
          <label class="field">
            <span>桌面客户端上限</span>
            <input v-model.number="form.desktopClients" type="number" min="1" max="9999" />
          </label>
          <label class="field">
            <span>手机 APP 上限</span>
            <input v-model.number="form.mobileClients" type="number" min="0" max="9999" :disabled="form.edition === 'single' || !form.mobile" />
          </label>
        </div>

        <label class="check-line">
          <input v-model="form.mobile" type="checkbox" :disabled="form.edition === 'single'" />
          <span>
            <strong>开通手机 APP</strong>
            <small>关闭时手机客户端会被服务端直接拒绝；单机版强制关闭</small>
          </span>
        </label>

        <div class="grid-2">
          <label class="field">
            <span>生效日期（默认提前 {{ settings?.defaultStartOffsetDays ?? 1 }} 天）</span>
            <input v-model="form.startDate" type="date" @change="computeExpiry" />
          </label>
          <label class="field">
            <span>有效期</span>
            <select v-model="form.validity" @change="computeExpiry">
              <option value="1y">一年</option>
              <option value="6m">半年</option>
              <option value="3m">三个月</option>
              <option value="permanent">永久</option>
            </select>
          </label>
        </div>
        <label class="field">
          <span>到期日期</span>
          <input :value="form.validity === 'permanent' ? '永久有效' : form.expiresAt" readonly />
        </label>

        <fieldset class="field">
          <legend>硬件绑定</legend>
          <div class="radio-row radio-row--three">
            <label class="radio-card radio-card--compact">
              <input v-model="form.machineMode" type="radio" value="none" />
              <span><strong>不绑定</strong><small>部署最简单</small></span>
            </label>
            <label class="radio-card radio-card--compact">
              <input v-model="form.machineMode" type="radio" value="strict" />
              <span><strong>严格机器码</strong><small>推荐，换机需重签</small></span>
            </label>
            <label class="radio-card radio-card--compact">
              <input v-model="form.machineMode" type="radio" value="flexible" />
              <span><strong>弹性匹配</strong><small>允许更换网卡/磁盘</small></span>
            </label>
          </div>

          <div v-if="form.machineMode !== 'none'" class="machine-box">
            <label class="field">
              <span>服务器机器码文件 / 机器档案 JSON</span>
              <textarea v-model="machineInput" rows="3" spellcheck="false" placeholder="选择服务端导出的 stockforge-machine.sfm，或直接粘贴 JSON / 64 位机器码"></textarea>
            </label>
            <div class="actions">
              <input type="file" accept=".sfm,.json,.bin,application/octet-stream" @change="onMachineFile" />
              <button type="button" class="btn" :disabled="busy === 'machine'" @click="parseMachine">解析机器码</button>
            </div>
            <div v-if="machine" class="machine-result">
              <span>解析结果</span>
              <code>{{ machine.machine_id }}</code>
            </div>
          </div>
        </fieldset>

        <label class="field">
          <span>备注（写入授权文件，不参与校验）</span>
          <input v-model="form.note" type="text" placeholder="内部备注" />
        </label>

        <div class="issue-actions">
          <button type="button" class="btn btn--primary" :disabled="!canIssue" @click="issueLicense">
            {{ busy === 'issue' ? '签发中…' : '生成授权文件' }}
          </button>
          <span class="hint">点击生成后自动弹出保存对话框，默认文件名：公司名称-授权日期.sigil</span>
        </div>
      </section>

      <section v-if="issued" class="card result-card">
        <div class="card-head">
          <div>
            <p class="eyebrow">ISSUED</p>
            <h2>授权已生成</h2>
          </div>
          <span class="pill pill--ok">{{ issued.size }} bytes</span>
        </div>
        <dl class="result-facts">
          <div><dt>授权编号</dt><dd>{{ issued.licenseId }}</dd></div>
          <div><dt>Key ID</dt><dd>{{ issued.keyId }}</dd></div>
          <div><dt>版本</dt><dd>{{ editionLabel(issued.edition) }}</dd></div>
          <div><dt>到期</dt><dd>{{ issued.expiresAt ? formatDate(issued.expiresAt) : '永久' }}</dd></div>
          <div><dt>模块</dt><dd>{{ issued.modules.map(moduleLabel).join(' · ') }}</dd></div>
          <div><dt>文件名</dt><dd>{{ issued.fileName }}</dd></div>
        </dl>
        <button type="button" class="btn btn--primary" @click="saveIssued">保存 .sigil 文件</button>
        <details class="payload-details">
          <summary>查看签名载荷</summary>
          <pre>{{ JSON.stringify(issued.payload, null, 2) }}</pre>
        </details>
      </section>
    </main>

    <main v-else-if="activeTab === 'customers'" class="customers-panel">
      <div class="summary-grid">
        <div class="summary-card">
          <span>授权总数</span>
          <strong>{{ dashboard?.total ?? 0 }}</strong>
        </div>
        <div class="summary-card is-warn">
          <span>30 天内到期</span>
          <strong>{{ dashboard?.expiringIn30Days ?? 0 }}</strong>
        </div>
        <div class="summary-card is-danger">
          <span>已过期</span>
          <strong>{{ dashboard?.expired ?? 0 }}</strong>
        </div>
        <div class="summary-card">
          <span>永久授权</span>
          <strong>{{ dashboard?.permanent ?? 0 }}</strong>
        </div>
      </div>

      <p v-if="alertText" class="banner banner--warn">{{ alertText }}</p>

      <section class="card">
        <div class="card-head">
          <div>
            <p class="eyebrow">EXPIRY REMINDERS</p>
            <h2>到期提醒</h2>
          </div>
          <button type="button" class="btn btn--ghost" @click="reloadAll">刷新</button>
        </div>

        <div class="segmented">
          <button type="button" :class="{ 'is-active': expiryFilter === 'expiring' }" @click="expiryFilter = 'expiring'">即将到期</button>
          <button type="button" :class="{ 'is-active': expiryFilter === 'expired' }" @click="expiryFilter = 'expired'">已过期</button>
          <button type="button" :class="{ 'is-active': expiryFilter === 'all' }" @click="expiryFilter = 'all'">全部</button>
        </div>

        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>客户 / 授权编号</th>
                <th>版本</th>
                <th>到期</th>
                <th>剩余</th>
                <th>联系人</th>
                <th>手机 / 邮箱</th>
                <th class="align-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="filteredLicenses.length === 0">
                <td colspan="7" class="empty">暂无记录</td>
              </tr>
              <tr v-for="record in filteredLicenses" :key="record.id">
                <td>
                  <strong>{{ record.customerName || '未命名客户' }}</strong>
                  <span class="sub mono">{{ record.licenseId }}</span>
                  <span class="sub">{{ machineModeLabel(record.machineMode) }}</span>
                </td>
                <td>{{ editionLabel(record.edition) }}</td>
                <td>{{ record.expiresAt ? formatDate(record.expiresAt) : '永久' }}</td>
                <td><span class="state" :class="expiryTone(record)">{{ expiryLabel(record) }}</span></td>
                <td>{{ record.contact || '—' }}</td>
                <td>
                  <span class="sub">{{ record.phone || '—' }}</span>
                  <span class="sub">{{ record.email || '—' }}</span>
                </td>
                <td class="align-right">
                  <button type="button" class="btn btn--small btn--danger" @click="deleteLicenseRecord(record)">删除记录</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="card">
        <div class="card-head">
          <div>
            <p class="eyebrow">CUSTOMER PROFILES</p>
            <h2>客户档案</h2>
          </div>
          <span class="pill pill--muted">{{ customers.length }} 个客户</span>
        </div>

        <div class="customer-form">
          <div class="grid-2">
            <label class="field">
              <span>公司名称</span>
              <input v-model="customerDraft.name" type="text" />
            </label>
            <label class="field">
              <span>联系人</span>
              <input v-model="customerDraft.contact" type="text" />
            </label>
          </div>
          <div class="grid-2">
            <label class="field">
              <span>手机号</span>
              <input v-model="customerDraft.phone" type="text" />
            </label>
            <label class="field">
              <span>邮箱</span>
              <input v-model="customerDraft.email" type="email" />
            </label>
          </div>
          <label class="field">
            <span>备注</span>
            <input v-model="customerDraft.note" type="text" />
          </label>
          <div class="actions">
            <button type="button" class="btn btn--primary" :disabled="busy === 'customer'" @click="saveCustomer">
              {{ editingCustomerId ? '保存修改' : '新增客户' }}
            </button>
            <button v-if="editingCustomerId" type="button" class="btn btn--quiet" @click="resetCustomerDraft">取消编辑</button>
          </div>
        </div>

        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>公司</th>
                <th>联系人</th>
                <th>手机</th>
                <th>邮箱</th>
                <th>备注</th>
                <th class="align-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="customers.length === 0">
                <td colspan="6" class="empty">暂无客户档案</td>
              </tr>
              <tr v-for="customer in customers" :key="customer.id">
                <td><strong>{{ customer.name }}</strong></td>
                <td>{{ customer.contact || '—' }}</td>
                <td>{{ customer.phone || '—' }}</td>
                <td>{{ customer.email || '—' }}</td>
                <td>{{ customer.note || '—' }}</td>
                <td class="align-right">
                  <button type="button" class="btn btn--small" @click="editCustomer(customer)">编辑</button>
                  <button type="button" class="btn btn--small btn--danger" @click="deleteCustomer(customer)">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="hint">客户联系人信息只保存在本机数据文件 <code>{{ dataPath || 'issuer-data.json' }}</code>，不会写入 .sigil 授权文件。</p>
      </section>
    </main>

    <main v-else class="workspace workspace--inspect">
      <section class="card">
        <div class="card-head">
          <div>
            <p class="eyebrow">VERIFY</p>
            <h2>校验已有授权</h2>
          </div>
          <span class="pill pill--muted">只读检查</span>
        </div>
        <label class="field">
          <span>授权文件</span>
          <input type="file" accept=".sigil,application/octet-stream" @change="onInspectFile" />
        </label>
        <label class="field">
          <span>签发公钥（可选，填写后校验签名）</span>
          <textarea v-model="inspectPublicKey" rows="3" spellcheck="false" placeholder="0403..."></textarea>
        </label>
        <button type="button" class="btn" :disabled="busy === 'inspect'" @click="inspectLicense">检查授权文件</button>
      </section>

      <section v-if="inspectResult" class="card">
        <div class="card-head">
          <div>
            <p class="eyebrow">INSPECTION</p>
            <h2>检查结果</h2>
          </div>
          <span class="pill" :class="inspectPublicKey ? (inspectResult.signatureValid ? 'pill--ok' : 'pill--danger') : 'pill--muted'">
            {{ inspectPublicKey ? statusBadge(inspectResult.signatureValid) : '未校签' }}
          </span>
        </div>
        <dl class="result-facts">
          <div><dt>Key ID</dt><dd>{{ inspectResult.keyId }}</dd></div>
          <div><dt>文件大小</dt><dd>{{ inspectResult.size }} bytes</dd></div>
          <div><dt>授权编号</dt><dd>{{ inspectResult.payload.license_id }}</dd></div>
          <div><dt>到期</dt><dd>{{ inspectResult.payload.expires_at ? formatDate(inspectResult.payload.expires_at) : '永久' }}</dd></div>
        </dl>
        <pre>{{ JSON.stringify(inspectResult.payload, null, 2) }}</pre>
      </section>

      <section class="card result-card">
        <div class="card-head">
          <div>
            <p class="eyebrow">MACHINE FILE</p>
            <h2>机器码文件解密</h2>
          </div>
          <span class="pill pill--muted">.sfm</span>
        </div>
        <label class="field">
          <span>服务端导出的加密机器码文件</span>
          <input type="file" accept=".sfm,.json,.bin,application/octet-stream" @change="onInspectMachineFile" />
        </label>
        <p v-if="inspectMachineName" class="hint">已解密：{{ inspectMachineName }}</p>
        <template v-if="inspectMachineProfile">
          <dl class="result-facts">
            <div><dt>机器码</dt><dd class="mono">{{ inspectMachineProfile.machine_id }}</dd></div>
            <div><dt>系统</dt><dd>{{ inspectMachineProfile.os || '—' }}</dd></div>
            <div><dt>架构</dt><dd>{{ inspectMachineProfile.arch || '—' }}</dd></div>
          </dl>
          <pre>{{ JSON.stringify(inspectMachineProfile, null, 2) }}</pre>
        </template>
      </section>
    </main>

    <div v-if="settingsOpen" class="modal-backdrop" @click.self="closeSettings">
      <section class="modal">
        <div class="card-head">
          <div>
            <p class="eyebrow">SETTINGS</p>
            <h2>默认参数</h2>
          </div>
          <button type="button" class="btn btn--quiet modal-close" @click="closeSettings">关闭</button>
        </div>
        <p class="hint">这些默认值在启动时加载；签发时只需点击生成，保存对话框会自动弹出。</p>

        <label class="field">
          <span>默认私钥（64 位十六进制）</span>
          <textarea
            v-model="settingsDraft.defaultPrivateKeyHex"
            rows="2"
            spellcheck="false"
            placeholder="选择 issuer.key 文件或粘贴私钥"
          ></textarea>
        </label>
        <div class="actions">
          <input type="file" accept=".key,.txt,text/plain" @change="onSettingsKeyFile" />
          <button type="button" class="btn" :disabled="busy === 'key'" @click="parseSettingsKey">
            解析私钥
          </button>
        </div>
        <div v-if="settingsKeyInfo" class="key-info">
          <span>Key ID</span>
          <code>{{ settingsKeyInfo.keyId }}</code>
        </div>
        <p v-if="settingsKeyError" class="banner banner--error">{{ settingsKeyError }}</p>

        <div class="grid-2">
          <label class="field">
            <span>默认版本</span>
            <select v-model="settingsDraft.defaultEdition" @change="onDefaultEditionChange">
              <option value="single">单机版</option>
              <option value="multi">多机版</option>
            </select>
          </label>
          <label class="field">
            <span>默认桌面客户端数</span>
            <input v-model.number="settingsDraft.defaultDesktopClients" type="number" min="1" max="9999" />
          </label>
        </div>

        <label class="check-line">
          <input
            v-model="settingsDraft.defaultMobile"
            type="checkbox"
            :disabled="settingsDraft.defaultEdition === 'single'"
          />
          <span>
            <strong>默认开通手机 APP</strong>
            <small>单机版强制关闭</small>
          </span>
        </label>

        <label class="field">
          <span>默认手机 APP 数量</span>
          <input
            v-model.number="settingsDraft.defaultMobileClients"
            type="number"
            min="0"
            max="9999"
            :disabled="settingsDraft.defaultEdition === 'single' || !settingsDraft.defaultMobile"
          />
        </label>

        <div class="grid-2">
          <label class="field">
            <span>默认有效期</span>
            <select v-model="settingsDraft.defaultValidity">
              <option value="1y">一年</option>
              <option value="6m">半年</option>
              <option value="3m">三个月</option>
              <option value="permanent">永久</option>
            </select>
          </label>
          <label class="field">
            <span>默认生效日期提前天数</span>
            <input v-model.number="settingsDraft.defaultStartOffsetDays" type="number" min="0" max="30" />
          </label>
        </div>

        <label class="field">
          <span>默认硬件绑定</span>
          <select v-model="settingsDraft.defaultMachineMode">
            <option value="none">不绑定</option>
            <option value="strict">严格机器码</option>
            <option value="flexible">弹性匹配</option>
          </select>
        </label>

        <div class="actions">
          <button type="button" class="btn btn--primary" :disabled="busy === 'settings'" @click="saveAppSettings">
            保存设置
          </button>
          <button type="button" class="btn btn--quiet" @click="closeSettings">取消</button>
        </div>
      </section>
    </div>

    <footer class="foot">
      <span>Sigil / SM2 · SM3 · 数据文件 {{ dataPath || 'issuer-data.json' }}</span>
      <span>请定期备份 issuer.key 与 issuer-data.json</span>
    </footer>
  </div>
</template>
