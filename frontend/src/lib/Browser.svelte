<script lang="ts">
  import {List, Disconnect} from '../../wailsjs/go/main/App'
  import type {profiles, s3} from '../../wailsjs/go/models'

  let {
    profile,
    ondisconnect,
  }: {profile: profiles.Profile; ondisconnect: () => void} = $props()

  let prefix = $state('')
  let entries: s3.Entry[] = $state([])
  let nextToken = $state('')
  let hasMore = $state(false)
  let loading = $state(false)
  let error = $state('')

  const crumbs = $derived(
    prefix
      .split('/')
      .filter(Boolean)
      .map((name, i, parts) => ({name, prefix: parts.slice(0, i + 1).join('/') + '/'}))
  )

  async function open(newPrefix: string) {
    prefix = newPrefix
    entries = []
    nextToken = ''
    hasMore = false
    error = ''
    loading = true
    try {
      const page = await List(newPrefix, '')
      entries = page.entries ?? []
      nextToken = page.nextToken
      hasMore = page.hasMore
    } catch (e) {
      error = String(e)
    } finally {
      loading = false
    }
  }

  async function loadMore() {
    loading = true
    error = ''
    try {
      const page = await List(prefix, nextToken)
      entries = [...entries, ...(page.entries ?? [])]
      nextToken = page.nextToken
      hasMore = page.hasMore
    } catch (e) {
      error = String(e)
    } finally {
      loading = false
    }
  }

  open('')

  function disconnect() {
    Disconnect()
    ondisconnect()
  }

  function fmtSize(n: number): string {
    if (n === 0) return '0 B'
    const units = ['B', 'KB', 'MB', 'GB', 'TB']
    const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1)
    const v = n / 1024 ** i
    return `${i === 0 ? v : v.toFixed(1)} ${units[i]}`
  }

  function fmtDate(iso: string): string {
    if (!iso) return ''
    return new Date(iso).toLocaleString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  }
</script>

<div class="h-full flex flex-col bg-base-100">
  <header class="navbar bg-base-200 border-b border-base-300 min-h-12 px-4">
    <div class="flex-1 flex items-center gap-3">
      <span class="font-bold">Yoke</span>
      <span class="badge badge-ghost badge-sm">{profile.name} · {profile.bucket}</span>
    </div>
    <button class="btn btn-ghost btn-sm" onclick={disconnect}>Disconnect</button>
  </header>

  <nav class="px-4 py-2 border-b border-base-300 flex items-center">
    <div class="breadcrumbs text-sm flex-1 py-0">
      <ul>
        <li><button class="link link-hover font-medium" onclick={() => open('')}>{profile.bucket}</button></li>
        {#each crumbs as crumb (crumb.prefix)}
          <li><button class="link link-hover" onclick={() => open(crumb.prefix)}>{crumb.name}</button></li>
        {/each}
      </ul>
    </div>
    <button class="btn btn-ghost btn-xs" title="Refresh" onclick={() => open(prefix)}>Refresh</button>
  </nav>

  <main class="flex-1 overflow-y-auto">
    {#if error}
      <div class="p-4">
        <div class="alert alert-error text-sm">
          <span>{error}</span>
          <button class="btn btn-sm" onclick={() => open(prefix)}>Retry</button>
        </div>
      </div>
    {/if}

    {#if entries.length === 0 && !loading && !error}
      <div class="h-full flex items-center justify-center text-base-content/40">
        This folder is empty
      </div>
    {:else}
      <table class="table table-sm table-pin-rows">
        <thead>
          <tr>
            <th>Name</th>
            <th class="w-28 text-right">Size</th>
            <th class="w-44">Modified</th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry (entry.key)}
            <tr class="hover:bg-base-200">
              <td>
                {#if entry.isFolder}
                  <button class="flex items-center gap-2 cursor-pointer w-full text-left" onclick={() => open(entry.key)}>
                    <svg class="w-4 h-4 text-primary shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>
                    </svg>
                    <span class="font-medium">{entry.name}</span>
                  </button>
                {:else}
                  <div class="flex items-center gap-2">
                    <svg class="w-4 h-4 text-base-content/40 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/>
                      <path d="M14 2v4a2 2 0 0 0 2 2h4"/>
                    </svg>
                    <span>{entry.name}</span>
                  </div>
                {/if}
              </td>
              <td class="text-right text-base-content/60 tabular-nums">
                {entry.isFolder ? '' : fmtSize(entry.size)}
              </td>
              <td class="text-base-content/60">{entry.isFolder ? '' : fmtDate(entry.lastModified)}</td>
            </tr>
          {/each}
        </tbody>
      </table>

      {#if hasMore}
        <div class="p-3 text-center">
          <button class="btn btn-sm btn-ghost" disabled={loading} onclick={loadMore}>
            {#if loading}<span class="loading loading-spinner loading-xs"></span>{/if}
            Load more
          </button>
        </div>
      {/if}
    {/if}

    {#if loading && entries.length === 0}
      <div class="h-full flex items-center justify-center">
        <span class="loading loading-spinner loading-lg text-base-content/30"></span>
      </div>
    {/if}
  </main>

  <footer class="px-4 py-1.5 border-t border-base-300 text-xs text-base-content/50">
    {entries.length}{hasMore ? '+' : ''} items
  </footer>
</div>
