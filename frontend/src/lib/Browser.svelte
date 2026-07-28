<script lang="ts">
  import {
    List,
    Disconnect,
    UploadFiles,
    UploadPaths,
    DownloadObjects,
    DownloadPrefix,
    DeleteObjects,
    DeletePrefix,
    StatPrefix,
    RenameObject,
    CreateFolder,
    ShareLink,
  } from '../../wailsjs/go/main/App'
  import {OnFileDrop, OnFileDropOff, ClipboardSetText} from '../../wailsjs/runtime/runtime'
  import {SvelteSet} from 'svelte/reactivity'
  import type {profiles, s3} from '../../wailsjs/go/models'
  import TransfersPanel from './TransfersPanel.svelte'
  import FileIcon from './FileIcon.svelte'
  import ImagePreview from './ImagePreview.svelte'
  import ThemeToggle from './ThemeToggle.svelte'
  import {fmtSize, fmtDate} from './format'
  import {isPreviewable} from './filetype'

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
  let toast = $state('')
  let toastTimer: ReturnType<typeof setTimeout> | undefined

  type Modal =
    | {type: 'newFolder'}
    | {type: 'rename'; entry: s3.Entry}
    | {type: 'delete'; entry: s3.Entry}
    | {type: 'deleteSelected'; files: s3.Entry[]; folders: s3.Entry[]}
  let modal: Modal | null = $state(null)
  let modalInput = $state('')
  let modalStats: {count: number; size: number} | null = $state(null)
  let modalFolderCounts: number[] = $state([])
  let modalBusy = $state(false)
  let modalError = $state('')

  const selected = new SvelteSet<string>()
  const selectedFiles = $derived(entries.filter((e) => !e.isFolder && selected.has(e.key)))
  const selectedFolders = $derived(entries.filter((e) => e.isFolder && selected.has(e.key)))
  const allSelected = $derived(entries.length > 0 && entries.every((e) => selected.has(e.key)))

  function toggleAll() {
    if (allSelected) {
      selected.clear()
    } else {
      for (const e of entries) selected.add(e.key)
    }
  }

  // shift-click anchor: index of the last individually clicked row
  let anchorIndex: number | null = null

  function clickSelect(index: number, e: MouseEvent) {
    if (e.shiftKey && anchorIndex !== null && anchorIndex < entries.length) {
      const lo = Math.min(anchorIndex, index)
      const hi = Math.max(anchorIndex, index)
      // extend the anchor's state across the range
      const selecting = selected.has(entries[anchorIndex].key)
      for (let i = lo; i <= hi; i++) {
        if (selecting) selected.add(entries[i].key)
        else selected.delete(entries[i].key)
      }
      return
    }
    const key = entries[index].key
    if (selected.has(key)) selected.delete(key)
    else selected.add(key)
    anchorIndex = index
  }

  const crumbs = $derived(
    prefix
      .split('/')
      .filter(Boolean)
      .map((name, i, parts) => ({name, prefix: parts.slice(0, i + 1).join('/') + '/'}))
  )

  // --- preview ---

  // index into previewImages; null while the lightbox is closed
  let previewIndex: number | null = $state(null)
  const previewImages = $derived(entries.filter((e) => !e.isFolder && isPreviewable(e.name)))

  function openPreview(entry: s3.Entry) {
    const i = previewImages.findIndex((e) => e.key === entry.key)
    if (i >= 0) previewIndex = i
  }

  // a refresh (or a delete from the transfers panel) can shrink the
  // list out from under an open lightbox
  $effect(() => {
    if (previewIndex !== null && previewIndex >= previewImages.length) previewIndex = null
  })

  // --- navigation history ---

  // visited prefixes, driving the back/forward arrows and the
  // side buttons on a mouse
  let history: string[] = $state([''])
  let historyIndex = $state(0)
  const canBack = $derived(historyIndex > 0)
  const canForward = $derived(historyIndex < history.length - 1)

  function back() {
    if (!canBack) return
    historyIndex -= 1
    open(history[historyIndex], false)
  }

  function forward() {
    if (!canForward) return
    historyIndex += 1
    open(history[historyIndex], false)
  }

  // Mouse buttons 3 and 4 are back and forward on most mice. The
  // webview would otherwise try to navigate the page itself, so the
  // presses are swallowed whether or not we act on them.
  function onMouseNav(e: MouseEvent) {
    if (e.button !== 3 && e.button !== 4) return
    e.preventDefault()
    if (e.type !== 'mouseup') return
    if (previewIndex !== null) {
      // back leaves the lightbox before it leaves the folder
      if (e.button === 3) previewIndex = null
      return
    }
    if (modal) return
    if (e.button === 3) back()
    else forward()
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      modal = null
      return
    }
    // arrows belong to the lightbox while it is open
    if (previewIndex !== null || modal || !e.altKey) return
    if (e.key === 'ArrowLeft') {
      e.preventDefault()
      back()
    } else if (e.key === 'ArrowRight') {
      e.preventDefault()
      forward()
    }
  }

  // record is false when back/forward already moved the cursor, and
  // a re-open of the current folder (Refresh, Retry) never records
  async function open(newPrefix: string, record = true) {
    if (record && newPrefix !== history[historyIndex]) {
      history = [...history.slice(0, historyIndex + 1), newPrefix]
      historyIndex = history.length - 1
    }
    prefix = newPrefix
    previewIndex = null
    selected.clear()
    anchorIndex = null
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
      // drop selections that no longer exist
      for (const key of [...selected]) {
        if (!entries.some((e) => e.key === key)) selected.delete(key)
      }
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

  // wails clears its own drop highlight on the DOM drop event, but with
  // DisableWebViewDrop the webview never dispatches one, so the ring around
  // the file pane would stay for good once the upload started
  function clearDropHighlight() {
    for (const el of Array.from(document.getElementsByClassName('wails-drop-target-active'))) {
      el.classList.remove('wails-drop-target-active')
    }
  }

  $effect(() => {
    OnFileDrop((_x, _y, paths) => {
      clearDropHighlight()
      if (paths?.length) run(() => UploadPaths(prefix, paths))
    }, true)
    return () => OnFileDropOff()
  })

  async function run(action: () => Promise<unknown>) {
    error = ''
    try {
      await action()
    } catch (e) {
      error = String(e)
    }
  }

  function closeMenu() {
    ;(document.activeElement as HTMLElement | null)?.blur()
  }

  function showToast(message: string) {
    toast = message
    clearTimeout(toastTimer)
    toastTimer = setTimeout(() => (toast = ''), 3000)
  }

  async function share(entry: s3.Entry) {
    closeMenu()
    error = ''
    try {
      const url = await ShareLink(entry.key, 7)
      await ClipboardSetText(url)
      showToast('Download link copied, valid for 7 days')
    } catch (e) {
      error = String(e)
    }
  }

  function openNewFolder() {
    modalInput = ''
    modalError = ''
    modal = {type: 'newFolder'}
  }

  function openRename(entry: s3.Entry) {
    closeMenu()
    modalInput = entry.name
    modalError = ''
    modal = {type: 'rename', entry}
  }

  function openDelete(entry: s3.Entry) {
    closeMenu()
    modalError = ''
    modalStats = null
    modal = {type: 'delete', entry}
    if (entry.isFolder) {
      StatPrefix(entry.key).then(
        (s) => (modalStats = s),
        (e) => (modalError = String(e))
      )
    }
  }

  function openDeleteSelected() {
    modalError = ''
    modalStats = null
    modalFolderCounts = []
    const files = selectedFiles
    const folders = selectedFolders
    modal = {type: 'deleteSelected', files, folders}
    const fileCount = files.length
    const fileSize = files.reduce((sum, e) => sum + e.size, 0)
    if (folders.length === 0) {
      modalStats = {count: fileCount, size: fileSize}
      return
    }
    Promise.all(folders.map((f) => StatPrefix(f.key))).then(
      (stats) => {
        modalFolderCounts = stats.map((s) => s.count)
        modalStats = {
          count: fileCount + stats.reduce((sum, s) => sum + s.count, 0),
          size: fileSize + stats.reduce((sum, s) => sum + s.size, 0),
        }
      },
      (e) => (modalError = String(e))
    )
  }

  async function confirmModal() {
    if (!modal) return
    modalBusy = true
    modalError = ''
    try {
      if (modal.type === 'newFolder') {
        await CreateFolder(prefix, modalInput)
      } else if (modal.type === 'rename') {
        await RenameObject(modal.entry.key, modalInput)
      } else if (modal.type === 'delete' && modal.entry.isFolder) {
        await DeletePrefix(modal.entry.key, modalStats?.count ?? 0)
        showToast(`Deleting ${modal.entry.name}, see transfers`)
      } else if (modal.type === 'delete') {
        await DeleteObjects([modal.entry.key])
      } else if (modal.type === 'deleteSelected') {
        if (modal.files.length > 0) {
          await DeleteObjects(modal.files.map((f) => f.key))
        }
        for (let i = 0; i < modal.folders.length; i++) {
          await DeletePrefix(modal.folders[i].key, modalFolderCounts[i] ?? 0)
        }
        if (modal.folders.length > 0) showToast('Deleting folders, see transfers')
        selected.clear()
      }
      modal = null
      await refresh()
    } catch (e) {
      modalError = String(e)
    } finally {
      modalBusy = false
    }
  }

  function disconnect() {
    Disconnect()
    ondisconnect()
  }

  $effect(() => {
    if (modal && (modal.type === 'newFolder' || modal.type === 'rename')) {
      setTimeout(() => document.querySelector<HTMLInputElement>('.modal input')?.focus(), 0)
    }
  })
</script>

<svelte:window onkeydown={onKeydown} onmousedown={onMouseNav} onmouseup={onMouseNav} onauxclick={onMouseNav} />

<div class="h-full flex flex-col bg-base-100">
  <header class="navbar bg-base-200 border-b border-base-300 min-h-12 px-4">
    <div class="flex-1 flex items-center gap-3">
      <span class="font-bold">Yoke</span>
      <span class="badge badge-ghost badge-sm">{profile.name} · {profile.bucket}</span>
    </div>
    <ThemeToggle />
    <button class="btn btn-ghost btn-sm" onclick={disconnect}>Disconnect</button>
  </header>

  <nav class="px-4 py-2 border-b border-base-300 flex items-center gap-2">
    <div class="join shrink-0">
      <button
        class="btn btn-ghost btn-xs join-item px-2 text-base leading-none"
        title="Back (mouse back button, Alt+Left)"
        aria-label="Back"
        disabled={!canBack}
        onclick={back}>‹</button
      >
      <button
        class="btn btn-ghost btn-xs join-item px-2 text-base leading-none"
        title="Forward (mouse forward button, Alt+Right)"
        aria-label="Forward"
        disabled={!canForward}
        onclick={forward}>›</button
      >
    </div>
    <div class="breadcrumbs text-sm flex-1 py-0 min-w-0">
      <ul>
        <li><button class="link link-hover font-medium" onclick={() => open('')}>{profile.bucket}</button></li>
        {#each crumbs as crumb (crumb.prefix)}
          <li><button class="link link-hover" onclick={() => open(crumb.prefix)}>{crumb.name}</button></li>
        {/each}
      </ul>
    </div>
    {#if selected.size > 0}
      <span class="text-xs text-base-content/60">{selected.size} selected</span>
      {#if selectedFolders.length === 0}
        <button class="btn btn-ghost btn-xs" onclick={() => run(() => DownloadObjects(selectedFiles.map((f) => f.key)))}>
          Download
        </button>
      {/if}
      <button class="btn btn-error btn-xs" onclick={openDeleteSelected}>Delete</button>
      <div class="divider divider-horizontal mx-0"></div>
    {/if}
    <button class="btn btn-primary btn-xs" onclick={() => run(() => UploadFiles(prefix))}>Upload</button>
    <button class="btn btn-ghost btn-xs" onclick={openNewFolder}>New folder</button>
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
            <th class="w-8">
              <input type="checkbox" class="checkbox checkbox-xs align-middle" checked={allSelected} onchange={toggleAll} />
            </th>
            <th>Name</th>
            <th class="w-28 text-right">Size</th>
            <th class="w-44">Modified</th>
            <th class="w-32"></th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry, i (entry.key)}
            <tr class="hover:bg-base-200 group">
              <td class="select-none">
                <input
                  type="checkbox"
                  class="checkbox checkbox-xs align-middle"
                  checked={selected.has(entry.key)}
                  onclick={(e) => clickSelect(i, e)}
                />
              </td>
              <!-- dblclick as well as click: both open images, matching
                   the muscle memory people bring from a file manager -->
              <td ondblclick={() => !entry.isFolder && openPreview(entry)}>
                {#if entry.isFolder}
                  <button class="flex items-center gap-2 cursor-pointer w-full text-left" onclick={() => open(entry.key)}>
                    <svg class="w-4 h-4 text-primary shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                      <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>
                    </svg>
                    <span class="font-medium">{entry.name}</span>
                  </button>
                {:else if isPreviewable(entry.name)}
                  <button
                    class="flex items-center gap-2 cursor-pointer w-full text-left"
                    title="Preview"
                    onclick={() => openPreview(entry)}
                  >
                    <FileIcon name={entry.name} />
                    <span>{entry.name}</span>
                  </button>
                {:else}
                  <div class="flex items-center gap-2">
                    <FileIcon name={entry.name} />
                    <span>{entry.name}</span>
                  </div>
                {/if}
              </td>
              <td class="text-right text-base-content/60 tabular-nums">
                {entry.isFolder ? '' : fmtSize(entry.size)}
              </td>
              <td class="text-base-content/60">{entry.isFolder ? '' : fmtDate(entry.lastModified)}</td>
              <td class="text-right whitespace-nowrap">
                <button
                  class="btn btn-ghost btn-xs invisible group-hover:visible"
                  onclick={() =>
                    run(() => (entry.isFolder ? DownloadPrefix(entry.key) : DownloadObjects([entry.key])))}
                >
                  Download
                </button>
                <div class="dropdown dropdown-end {i >= entries.length - 2 && entries.length > 4 ? 'dropdown-top' : ''}">
                  <!-- div+tabindex, not button: WKWebView doesn't focus buttons on click -->
                  <div tabindex="0" role="button" class="btn btn-ghost btn-xs text-base-content/50">⋯</div>
                  <ul tabindex="0" class="dropdown-content menu menu-sm bg-base-100 rounded-box shadow-md border border-base-300 w-40 z-10">
                    {#if !entry.isFolder}
                      <li><button onclick={() => share(entry)}>Share link</button></li>
                      <li><button onclick={() => openRename(entry)}>Rename</button></li>
                    {/if}
                    <li><button class="text-error" onclick={() => openDelete(entry)}>Delete</button></li>
                  </ul>
                </div>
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

  <TransfersPanel onchanged={refresh} />

  <footer class="px-4 py-1.5 border-t border-base-300 text-xs text-base-content/50">
    {entries.length}{hasMore ? '+' : ''} items
  </footer>

  {#if previewIndex !== null}
    <ImagePreview
      images={previewImages}
      index={previewIndex}
      onnavigate={(i) => (previewIndex = i)}
      ondownload={(entry) => run(() => DownloadObjects([entry.key]))}
      onclose={() => (previewIndex = null)}
    />
  {/if}

  {#if toast}
    <div class="toast toast-bottom toast-center z-20">
      <div class="alert alert-success text-sm py-2">{toast}</div>
    </div>
  {/if}

  {#if modal}
    <div class="modal modal-open">
      <div class="modal-box max-w-sm">
        {#if modal.type === 'newFolder'}
          <h3 class="font-bold text-base mb-3">New folder</h3>
          <input
            class="input w-full"
            placeholder="folder name"
            bind:value={modalInput}
            onkeydown={(e) => e.key === 'Enter' && confirmModal()}
          />
        {:else if modal.type === 'rename'}
          <h3 class="font-bold text-base mb-3">Rename {modal.entry.name}</h3>
          <input
            class="input w-full"
            bind:value={modalInput}
            onkeydown={(e) => e.key === 'Enter' && confirmModal()}
          />
        {:else if modal.type === 'delete'}
          <h3 class="font-bold text-base mb-3">Delete {modal.entry.isFolder ? 'folder' : 'file'}</h3>
          {#if modal.entry.isFolder}
            {#if modalStats}
              <p class="text-sm">
                Permanently delete <span class="font-medium">{modal.entry.name}</span> and everything in it?
                This removes <span class="font-medium">{modalStats.count} objects</span>
                ({fmtSize(modalStats.size)}) and cannot be undone.
              </p>
            {:else}
              <p class="text-sm flex items-center gap-2">
                <span class="loading loading-spinner loading-xs"></span>
                Counting objects in {modal.entry.name}...
              </p>
            {/if}
          {:else}
            <p class="text-sm">
              Permanently delete <span class="font-medium">{modal.entry.name}</span>? This cannot be undone.
            </p>
          {/if}
        {:else if modal.type === 'deleteSelected'}
          <h3 class="font-bold text-base mb-3">Delete {modal.files.length + modal.folders.length} items</h3>
          {#if modalStats}
            <p class="text-sm">
              Permanently delete
              {#if modal.files.length > 0}<span class="font-medium">{modal.files.length} files</span>{/if}
              {#if modal.files.length > 0 && modal.folders.length > 0}and{/if}
              {#if modal.folders.length > 0}<span class="font-medium">{modal.folders.length} folders</span>{/if}?
              This removes <span class="font-medium">{modalStats.count} objects</span>
              ({fmtSize(modalStats.size)}) and cannot be undone.
            </p>
          {:else}
            <p class="text-sm flex items-center gap-2">
              <span class="loading loading-spinner loading-xs"></span>
              Counting objects...
            </p>
          {/if}
        {/if}

        {#if modalError}
          <div class="alert alert-error text-sm mt-3 py-2"><span>{modalError}</span></div>
        {/if}

        <div class="modal-action">
          <button class="btn btn-ghost btn-sm" onclick={() => (modal = null)}>Cancel</button>
          <button
            class="btn btn-sm {modal.type === 'delete' || modal.type === 'deleteSelected' ? 'btn-error' : 'btn-primary'}"
            disabled={modalBusy ||
              (modal.type === 'delete' && modal.entry.isFolder && !modalStats) ||
              (modal.type === 'deleteSelected' && !modalStats)}
            onclick={confirmModal}
          >
            {#if modalBusy}<span class="loading loading-spinner loading-xs"></span>{/if}
            {modal.type === 'rename' ? 'Rename' : modal.type === 'newFolder' ? 'Create' : 'Delete'}
          </button>
        </div>
      </div>
      <button class="modal-backdrop" onclick={() => (modal = null)} aria-label="close"></button>
    </div>
  {/if}
</div>

<style>
  :global(.drop-target.wails-drop-target-active) {
    box-shadow: inset 0 0 0 2px var(--color-primary);
  }
</style>
