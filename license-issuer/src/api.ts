import { invoke } from '@tauri-apps/api/core';
import type {
  Customer,
  Dashboard,
  GeneratedKey,
  InspectResult,
  IssueRequest,
  IssueResult,
  KeyInfo,
  Settings,
  LicenseRecord,
  MachineProfile,
} from './types';

export const api = {
  loadKey(privateKeyHex: string): Promise<KeyInfo> {
    return invoke<KeyInfo>('load_key', { privateKeyHex });
  },
  generateKey(): Promise<GeneratedKey> {
    return invoke<GeneratedKey>('generate_key');
  },
  parseMachine(profileJson: string, machineCode: string): Promise<MachineProfile> {
    return invoke<MachineProfile>('parse_machine', { profileJson, machineCode });
  },
  parseMachineFile(contentBase64: string): Promise<MachineProfile> {
    return invoke<MachineProfile>('parse_machine_file', { contentBase64 });
  },
  getSettings(): Promise<Settings> {
    return invoke<Settings>('get_settings');
  },
  saveSettings(settings: Settings): Promise<Settings> {
    return invoke<Settings>('save_settings', { settings });
  },
  inspectLicense(
    licenseBase64: string,
    publicKeyHex: string,
  ): Promise<InspectResult> {
    return invoke<InspectResult>('inspect_license', {
      licenseBase64,
      publicKeyHex,
    });
  },
  issueLicense(request: IssueRequest): Promise<IssueResult> {
    return invoke<IssueResult>('issue_license', { request });
  },
  listCustomers(): Promise<Customer[]> {
    return invoke<Customer[]>('list_customers');
  },
  saveCustomer(customer: Customer): Promise<Customer> {
    return invoke<Customer>('save_customer', { customer });
  },
  deleteCustomer(id: string): Promise<void> {
    return invoke<void>('delete_customer', { id });
  },
  listLicenses(): Promise<LicenseRecord[]> {
    return invoke<LicenseRecord[]>('list_licenses');
  },
  deleteLicense(id: string): Promise<void> {
    return invoke<void>('delete_license', { id });
  },
  dashboard(): Promise<Dashboard> {
    return invoke<Dashboard>('dashboard');
  },
  saveFile(suggestedName: string, contentBase64: string): Promise<string | null> {
    return invoke<string | null>('save_file', {
      suggestedName,
      contentBase64,
    });
  },
};

export function textToBase64(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let binary = '';
  const chunk = 0x8000;
  for (let index = 0; index < bytes.length; index += chunk) {
    binary += String.fromCharCode(...bytes.subarray(index, index + chunk));
  }
  return btoa(binary);
}

export function readTextFile(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.onerror = () => reject(new Error('读取文件失败'));
    reader.readAsText(file);
  });
}

export function readBase64File(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = String(reader.result ?? '');
      const comma = result.indexOf(',');
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.onerror = () => reject(new Error('读取文件失败'));
    reader.readAsDataURL(file);
  });
}
