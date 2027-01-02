export interface Card {
  Frame?: { selected: string[]; available: string[]; sandbox: string; allow: string; custom: boolean };
  AddedOrder?: number;
  ID: string;
  AppID?: string;
  Version?: string;
  PackageSource?: "native" | "converted" | "legacy";
  CompatibleLocal?: boolean;
  NetworkPolicy?: string;
  Compatible?: boolean;
  TrustConfirmed?: boolean;
  Kind: "local" | "online";
  Name: string;
  Icon: string;
  IconID?: string;
  Description: string;
  Entry: string;
  URL: string;
  Warning: boolean;
}
export interface Preview {
  entries: string[];
  suggested: string;
  warning: boolean;
  warnings?: string[];
  digest: string;
  suggestedAppID?: string;
  manifest?: {
    appId: string;
    version: string;
    appInfo: { appName: string; description?: string };
  } | null;
  oldVersion?: string;
  newVersion?: string;
  appId?: string;
  source?: Card["PackageSource"];
}
export interface Session {
  csrf: string;
  setup?: boolean;
}
export interface EmbedConfig {
  enabled: boolean;
  origins: string[];
}

export interface NetworkPolicy {
  enabled: boolean;
  origins: string[];
}

export type FooterConfig = { text: string; url: string };

export type VersionInfo = {
  current: string;
  latest?: string;
  status: "available" | "no-release" | "unavailable";
  updateAvailable: boolean;
  checkedAt?: string;
  projectUrl: string;
  guideUrl: string;
};
