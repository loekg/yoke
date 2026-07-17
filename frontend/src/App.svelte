<script lang="ts">
  import ProfileScreen from './lib/ProfileScreen.svelte'
  import Browser from './lib/Browser.svelte'
  import type {profiles} from '../wailsjs/go/models'

  let connected: profiles.Profile | null = $state(null)
</script>

{#if connected}
  <Browser profile={connected} ondisconnect={() => (connected = null)} />
{:else}
  <ProfileScreen onconnected={(p: profiles.Profile) => (connected = p)} />
{/if}
