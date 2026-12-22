import { mount } from 'svelte';

import App from './App.svelte';
import { applyAppearance, rememberedAppearance } from './lib/theme';
import './style.css';

// Paint in last time's mode until the settings load (R76).
applyAppearance(rememberedAppearance());

const target = document.getElementById('app');
if (!target) {
  throw new Error('index.html is missing the #app mount point');
}

export default mount(App, { target });
