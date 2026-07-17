<script lang="ts">
  import {getTheme, setTheme, type Theme} from './theme'

  let theme: Theme = $state(getTheme())

  const next: Record<Theme, Theme> = {system: 'light', light: 'dark', dark: 'system'}
  const titles: Record<Theme, string> = {
    system: 'Theme: follow system',
    light: 'Theme: light',
    dark: 'Theme: dark',
  }

  function cycle() {
    theme = next[theme]
    setTheme(theme)
  }
</script>

<button class="btn btn-ghost btn-sm px-2" title={titles[theme]} onclick={cycle}>
  <svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
    {#if theme === 'light'}
      <circle cx="12" cy="12" r="4"/>
      <path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/>
      <path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/>
    {:else if theme === 'dark'}
      <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>
    {:else}
      <rect x="2" y="3" width="20" height="14" rx="2"/>
      <path d="M8 21h8"/><path d="M12 17v4"/>
    {/if}
  </svg>
</button>
