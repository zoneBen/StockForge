export interface KeyInfo {
  publicKeyHex: string;
  keyId: string;
}

export interface GeneratedKey extends KeyInfo {
  privateKeyHex: string;
}

export interface ProfileComponent {
  kind: string;
  value: string;
}

export interface MachineProfile {
  machine_id: string;
  os: string;
  arch: string;
  collected_at: number;
  components: ProfileComponent[];
}

export interface MachineComponent {
  kind: string;
  value: string;
  weight: number;
}

export interface MachineBinding {
  mode: 'none' | 'strict' | 'flexible';
  threshold_bp?: number;
  machine_id?: string;
  components: MachineComponent[];
}

export interface MetadataLimits {
  desktop_clients: number;
  mobile_clients: number;
}

export interface LicenseMetadata {
  customer: string;
  edition: string;
  limits: MetadataLimits;
  note: string;
}

export interface LicensePayload {
  fmt: number;
  license_id: string;
  product: string;
  issued_at: number;
  not_before: number;
  expires_at?: number;
  modules: string[];
  machine?: MachineBinding;
  limits?: { max_resets?: number; max_clock_skew_secs?: number };
  metadata?: LicenseMetadata;
}

export interface Customer {
  id: string;
  name: string;
  contact: string;
  phone: string;
  email: string;
  note: string;
  createdAt: number;
  updatedAt: number;
}

export interface LicenseRecord {
  id: string;
  licenseId: string;
  customerId: string;
  customerName: string;
  contact: string;
  phone: string;
  email: string;
  product: string;
  edition: string;
  modules: string[];
  desktopClients: number;
  mobileClients: number;
  notBefore: number;
  expiresAt?: number;
  issuedAt: number;
  machineMode: string;
  machineId: string;
  keyId: string;
  fileName: string;
  size: number;
  note: string;
  createdAt: number;
}

export interface Dashboard {
  total: number;
  expiringIn30Days: number;
  expired: number;
  permanent: number;
  expiring: LicenseRecord[];
  recent: LicenseRecord[];
  horizonDays: number;
  dataPath: string;
  generatedAt: number;
}

export interface IssueResult {
  record: LicenseRecord;
  fileName: string;
  licenseBase64: string;
  licenseId: string;
  keyId: string;
  size: number;
  payload: LicensePayload;
  modules: string[];
  edition: string;
  notBefore: number;
  expiresAt?: number;
}

export interface InspectResult {
  keyId: string;
  signatureValid: boolean;
  size: number;
  payload: LicensePayload;
}

export interface IssueRequest {
  privateKeyHex: string;
  licenseId: string;
  product: string;
  edition: string;
  mobile: boolean;
  desktopClients: number;
  mobileClients: number;
  notBefore?: number;
  expiresAt?: number;
  validity: string;
  machineMode: string;
  machineProfile?: MachineProfile | null;
  machineId: string;
  note: string;
  customerId: string;
  customerName: string;
  contact: string;
  phone: string;
  email: string;
  saveCustomer: boolean;
}

export interface Settings {
  defaultPrivateKeyHex: string;
  defaultEdition: string;
  defaultDesktopClients: number;
  defaultMobile: boolean;
  defaultMobileClients: number;
  defaultValidity: string;
  defaultStartOffsetDays: number;
  defaultMachineMode: string;
}
