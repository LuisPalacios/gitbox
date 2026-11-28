import './style.css'
// The modal kit precedes every component stylesheet (see the file header).
import './lib/modals/modals.css'
import { mount } from 'svelte'
import Window from './Window.svelte'

const target = document.getElementById('app')
if (!target) throw new Error('missing #app mount point in index.html')

const app = mount(Window, { target })

export default app
