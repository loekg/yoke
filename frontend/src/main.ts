import './style.css'
import {mount} from 'svelte'
import App from './App.svelte'
import {applyTheme, getTheme} from './lib/theme'

applyTheme(getTheme())

// never let a stray drop navigate the webview to the dropped file;
// wails' own drop-target handling still receives its events
window.addEventListener('dragover', (e) => e.preventDefault())
window.addEventListener('drop', (e) => e.preventDefault())

const app = mount(App, {
  target: document.getElementById('app')!,
})

export default app
