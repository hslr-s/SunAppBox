import { createI18n } from "vue-i18n";
import { watch, computed } from "vue";
import {
  zhCN,
  dateZhCN,
  zhTW,
  dateZhTW,
  enUS,
  dateEnUS,
  jaJP,
  dateJaJP,
  koKR,
  dateKoKR,
  esAR,
  dateEsAR,
  frFR,
  dateFrFR,
  ruRU,
  dateRuRU,
} from "naive-ui";
import zhCNMessages from "./zh-CN.json";
import zhTWMessages from "./zh-TW.json";
import enUSMessages from "./en-US.json";
import jaJPMessages from "./ja-JP.json";
import koKRMessages from "./ko-KR.json";
import esESMessages from "./es-ES.json";
import frFRMessages from "./fr-FR.json";
import ruRUMessages from "./ru-RU.json";

export const languages = {
  "zh-CN": { name: "简体中文", locale: zhCN, date: dateZhCN },
  "zh-TW": { name: "繁體中文", locale: zhTW, date: dateZhTW },
  "en-US": { name: "English", locale: enUS, date: dateEnUS },
  "ja-JP": { name: "日本語", locale: jaJP, date: dateJaJP },
  "ko-KR": { name: "한국어", locale: koKR, date: dateKoKR },
  "es-ES": { name: "Español", locale: esAR, date: dateEsAR },
  "fr-FR": { name: "Français", locale: frFR, date: dateFrFR },
  "ru-RU": { name: "Русский", locale: ruRU, date: dateRuRU },
};
const messages = {
  "zh-CN": zhCNMessages,
  "zh-TW": zhTWMessages,
  "en-US": enUSMessages,
  "ja-JP": jaJPMessages,
  "ko-KR": koKRMessages,
  "es-ES": esESMessages,
  "fr-FR": frFRMessages,
  "ru-RU": ruRUMessages,
};
export type Language = keyof typeof languages;
const fallback = "zh-CN";
function initial(): Language {
  try {
    const saved = localStorage.getItem("appbox.locale");
    if (saved && Object.hasOwn(languages, saved)) return saved as Language;
  } catch {}
  return fallback;
}
export const i18n = createI18n({
  legacy: false,
  locale: initial(),
  fallbackLocale: fallback,
  messages,
});
export const { t, locale } = i18n.global;
export const brandName = computed(() => locale.value.startsWith("zh-") ? "SunAppBox（光匣）" : "SunAppBox");
export const ui = computed(() => languages[locale.value]);
watch(
  locale,
  (value) => {
    document.documentElement.lang = value;
    document.title = t("workspace") + " · " + brandName.value;
    try {
      localStorage.setItem("appbox.locale", value);
    } catch {}
  },
  { immediate: true },
);
export function errorText(code: string) {
  if (Object.hasOwn(zhCNMessages, code)) return t(code);
  return /^HTTP \d{3}$/.test(code) ? code : t("failed");
}
