export interface Card {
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
