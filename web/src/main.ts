import { i18n } from "./locales";
import Root from "./Root.vue";
import { createApp } from "vue";
import { router } from "./router";
import "./style.css";
createApp(Root).use(i18n).use(router).mount("#app");
