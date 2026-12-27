import { mount } from 'svelte';

import App from './App.svelte';
import { applyAppearance, rememberedAppearance } from './lib/theme';
import './style.css';

// Paint before the settings load: Daylight, or with night mode on, last
// time's mode (R108).
applyAppearance(rememberedAppearance());

const target = document.getElementById('app');
if (!target) {
  throw new Error('index.html is missing the #app mount point');
}

export default mount(App, { target });
