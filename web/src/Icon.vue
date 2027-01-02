<script setup lang="ts">
const paths = {
  search: "M10 3a7 7 0 1 0 0 14 7 7 0 1 0 0-14M15 15l6 6",
  file: "M5 3h9l5 5v13H5zM14 3v6h5M9 13h6M9 17h4",
  globe:
    "M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18M3 12h18M12 3C6 9 6 15 12 21C18 15 18 9 12 3",
  info: "M12 3a9 9 0 1 0 0 18 9 9 0 1 0 0-18M12 11v6M12 7v.5",
  move: "M12 2v20M9 5l3-3 3 3M9 19l3 3 3-3M2 12h20M5 9l-3 3 3 3M19 9l3 3-3 3",
  discard: "M4 7h16M9 7V4h6v3m-9 0 1 14h10l1-14M10 11v6m4-6v6",
  library: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  grid: "M3 4h18v16H3zM12 4v16M12 12h9",
  store: "M4 10h16v10H4zM3 10l2-5h14l2 5M4 10a2 2 0 0 0 4 0 2 2 0 0 0 4 0 2 2 0 0 0 4 0 2 2 0 0 0 4 0M10 20v-6h4v6",
  columns: "M3 4h18v16H3zM9 4v16M15 4v16",
  stack: "M3 4h18v16H3zM3 12h18",
  side: "M3 4h18v16H3zM12 4v16",
  single: "M3 4h18v16H3zM3 9h18",
  equal: "M4 9h16M4 15h16",
  fold: "M14 6l-6 6 6 6",
  expand: "M10 6l6 6-6 6",
  down: "M6 9l6 6 6-6",
  right: "M9 6l6 6-6 6",
  logout: "M10 4H4v16h6M9 12h12m-5-5 5 5-5 5",
  open: "M6 10V6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2M6 8h16M2 14h13m-4-4 4 4-4 4",
  add: "M5 12h14M12 5v14",
  check: "M4 12l5 5L20 6",
  back: "M20 12H4m7-7-7 7 7 7",
  external: "M14 4h6v6M20 4 10 14M9 5H4v15h15v-5",
  upload: "M12 16V3m-5 5 5-5 5 5M4 15v5h16v-5",
  more: "M5 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2M12 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2M19 11a1 1 0 1 0 0 2 1 1 0 1 0 0-2",
  save: "M4 3h13l4 4v14H4zM8 3v6h8V3M8 21v-7h9v7",
  copyDesk: "M8 8h13v13H8zM4 16H3V3h13v1",
  createDesk: "M4 4h16v16H4zM8 12h8M12 8v8",
  rename: "M4 20l1-5L17 3l4 4L9 19zM14 6l4 4",
  deleteDesk: "M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7",
  key: "M7.5 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM11.5 12h9M16.5 12v3M19.5 12v3",
  settings: "M4 7h16M4 17h16M9 4v6M15 14v6",
};
defineProps<{ name: keyof typeof paths }>();
</script>
<template>
  <svg
    viewBox="0 0 24 24"
    width="1em"
    height="1em"
    stroke="currentColor"
    fill="none"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path :d="paths[name]" />
  </svg>
</template>
