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
import { registerUnauthorizedRouter } from './utils/handle-unauthorized';
import { install as VueMonacoEditorPlugin } from '@guolao/vue-monaco-editor';

const app = createApp(App);
app.use(createPinia());
registerUnauthorizedRouter(router);
app.use(router);
app.use(i18n);
app.use(VueMonacoEditorPlugin, {
  paths: {
    vs: '/monaco/vs',
  },
});
app.mount('#app');
