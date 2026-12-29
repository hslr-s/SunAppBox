<script setup lang="ts">
import { ui } from "./locales";
import { dark } from "./preferences";
import { darkTheme, NConfigProvider, NMessageProvider } from "naive-ui";
// App Desk SVG: cream foreground window and indigo background gradient.
const lightThemeOverrides = {
  common: {
    primaryColor: "#2945ce",
    primaryColorHover: "#3158f3",
    primaryColorPressed: "#202ab3",
    primaryColorSuppl: "#2945ce",
    borderRadius: "9px",
    cardColor: "#fffefa",
    modalColor: "#fffefa",
    borderColor: "#e2cbae",
    textColorBase: "#222742",
    hoverColor: "#eef1ff",
  },
  Menu: {
    itemColorActive: "#e4eaff",
    itemColorActiveCollapsed: "#e4eaff",
    itemColorActiveHover: "#dbe3ff",
    itemTextColorActive: "#202ab3",
    itemTextColorActiveHover: "#10248c",
  },
};
const darkThemeOverrides = {
  common: {
    borderRadius: "9px",
    primaryColor: "#b7cfff",
    primaryColorHover: "#d7efff",
    primaryColorPressed: "#98b5ff",
    primaryColorSuppl: "#b7cfff",
  },
  Menu: {
    itemColorActive: "#28365c",
    itemColorActiveCollapsed: "#28365c",
    itemColorActiveHover: "#32436d",
  },
};
</script>
<template>
  <NConfigProvider
    :theme="dark ? darkTheme : null"
    :theme-overrides="dark ? darkThemeOverrides : lightThemeOverrides"
    :locale="ui.locale"
    :date-locale="ui.date"
    ><NMessageProvider placement="bottom"><RouterView /></NMessageProvider
  ></NConfigProvider>
</template>
