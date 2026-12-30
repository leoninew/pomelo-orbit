import { createPinia } from 'pinia';
import { createApp } from 'vue';
import './style.css';
import '@vue-flow/core/dist/style.css';
import '@vue-flow/core/dist/theme-default.css';
import '@vue-flow/controls/dist/style.css';
import '@vue-flow/minimap/dist/style.css';
import App from './App.vue';
import router from './router';
import i18n from './i18n';
import { useAuthStore } from './stores/auth';
import { useProjectStore } from './stores/project';
import { useProjectInitializationStore } from './stores/projectInitialization';
import {
  registerUnauthorizedHandlers,
  registerUnauthorizedRouter,
} from './utils/handle-unauthorized';
import { registerRequestTokenProvider } from './utils/request';
import { install as VueMonacoEditorPlugin } from '@guolao/vue-monaco-editor';

const app = createApp(App);
app.use(createPinia());
registerRequestTokenProvider(() => useAuthStore().syncToken());
registerUnauthorizedHandlers({
  getToken: () => useAuthStore().syncToken(),
  clearSession: () => {
    useAuthStore().clearToken();
    useProjectStore().clearProjects();
    useProjectInitializationStore().clear();
  },
});
registerUnauthorizedRouter(router);
app.use(router);
app.use(i18n);
app.use(VueMonacoEditorPlugin, {
  paths: {
    vs: '/monaco/vs',
  },
});
app.mount('#app');
