import { mount } from 'svelte';
import '../../styles/base.css';
import App from '../../sidepanel/App.svelte';

const target = document.getElementById('app');
if (!target) throw new Error('#app not found');
export default mount(App, { target });
