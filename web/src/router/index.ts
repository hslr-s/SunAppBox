import { createRouter, createWebHistory } from "vue-router";
import App from "../App.vue";

// Reuse the shell across routes to keep workspace frames mounted.
export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/", component: App },
    { path: "/workspace", component: App },
    { path: "/settings", component: App },
    { path: "/store", component: App },
    { path: "/about", component: App },
    { path: "/tokens", component: App },
    { path: "/desk/:id", component: App },
  ],
});
