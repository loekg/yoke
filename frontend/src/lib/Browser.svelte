<script lang="ts">
  import {List, Disconnect, UploadFiles, UploadPaths, DownloadObjects, DownloadPrefix} from '../../wailsjs/go/main/App'
  import {OnFileDrop, OnFileDropOff} from '../../wailsjs/runtime/runtime'
  import type {profiles, s3} from '../../wailsjs/go/models'
  import TransfersPanel from './TransfersPanel.svelte'
  import {fmtSize, fmtDate} from './format'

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

  async function refresh() {
    // reload the current folder without blanking the list first
    try {
      const page = await List(prefix, '')
      entries = page.entries ?? []
      nextToken = page.nextToken
      hasMore = page.hasMore
    } catch (e) {
      error = String(e)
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

  $effect(() => {
    OnFileDrop((_x, _y, paths) => {
      if (paths?.length) upload(() => UploadPaths(prefix, paths))
    }, true)
    return () => OnFileDropOff()
  })

  async function upload(action: () => Promise<void>) {
    error = ''
    try {
      await action()
    } catch (e) {
      error = String(e)
    }
  }

  async function download(action: () => Promise<void>) {
    error = ''
    try {
      await action()
    } catch (e) {
      error = String(e)
    }
  }

  function disconnect() {
    Disconnect()
    ondisconnect()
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

  <nav class="px-4 py-2 border-b border-base-300 flex items-center gap-2">
    <div class="breadcrumbs text-sm flex-1 py-0">
      <ul>
        <li><button class="link link-hover font-medium" onclick={() => open('')}>{profile.bucket}</button></li>
        {#each crumbs as crumb (crumb.prefix)}
          <li><button class="link link-hover" onclick={() => open(crumb.prefix)}>{crumb.name}</button></li>
        {/each}
      </ul>
    </div>
    <button class="btn btn-primary btn-xs" onclick={() => upload(() => UploadFiles(prefix))}>Upload</button>
    <button class="btn btn-ghost btn-xs" title="Refresh" onclick={() => open(prefix)}>Refresh</button>
  </nav>

  <main class="flex-1 overflow-y-auto drop-target" style="--wails-drop-target: drop">
    {#if error}
      <div class="p-4">
        <div class="alert alert-error text-sm">
          <span>{error}</span>
          <button class="btn btn-sm" onclick={() => open(prefix)}>Retry</button>
        </div>
      </div>
    {/if}

    {#if entries.length === 0 && !loading && !error}
      <div class="h-full flex flex-col items-center justify-center gap-1 text-base-content/40">
        <span>This folder is empty</span>
        <span class="text-xs">drop files here to upload</span>
      </div>
    {:else}
      <table class="table table-sm table-pin-rows">
        <thead>
          <tr>
            <th>Name</th>
            <th class="w-28 text-right">Size</th>
            <th class="w-44">Modified</th>
            <th class="w-24"></th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry (entry.key)}
            <tr class="hover:bg-base-200 group">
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
              <td class="text-right">
                <button
                  class="btn btn-ghost btn-xs invisible group-hover:visible"
                  onclick={() =>
                    download(() => (entry.isFolder ? DownloadPrefix(entry.key) : DownloadObjects([entry.key])))}
                >
                  Download
                </button>
              </td>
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

  <TransfersPanel onuploaded={refresh} />

  <footer class="px-4 py-1.5 border-t border-base-300 text-xs text-base-content/50">
    {entries.length}{hasMore ? '+' : ''} items
  </footer>
</div>

<style>
  :global(.drop-target.wails-drop-target-active) {
    box-shadow: inset 0 0 0 2px var(--color-primary);
  }
</style>
