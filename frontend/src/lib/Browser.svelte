<script lang="ts">
  import {
    List,
    Disconnect,
    UploadFiles,
    PlanUpload,
    StartUpload,
    CancelUpload,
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
  import type {main, profiles, s3} from '../../wailsjs/go/models'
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

  // --- filter and sort ---

  // both work on what is loaded: S3 hands out keys in lexicographic
  // order only, so there is nothing to sort or search server-side
  let filter = $state('')
  let filterInput: HTMLInputElement | null = $state(null)

  type SortKey = 'name' | 'size' | 'modified'
  let sortKey: SortKey = $state('name')
  let sortAsc = $state(true)

  function sortBy(key: SortKey) {
    if (sortKey === key) sortAsc = !sortAsc
    else {
      sortKey = key
      // names read best A-Z, sizes and dates biggest/newest first
      sortAsc = key === 'name'
    }
  }

  const time = (e: s3.Entry) => {
    const t = Date.parse(e.lastModified)
    return Number.isNaN(t) ? 0 : t
  }

  const visible = $derived.by(() => {
    const q = filter.trim().toLowerCase()
    const rows = q ? entries.filter((e) => e.name.toLowerCase().includes(q)) : [...entries]
    const dir = sortAsc ? 1 : -1
    return rows.sort((a, b) => {
      // folders keep to their own group at the top, as in a file manager
      if (a.isFolder !== b.isFolder) return a.isFolder ? -1 : 1
      switch (sortKey) {
        case 'size':
          // raw byte counts, so 1 GB outranks 2 MB
          return dir * (a.size - b.size)
        case 'modified':
          return dir * (time(a) - time(b))
        default:
          return dir * a.name.localeCompare(b.name, undefined, {numeric: true, sensitivity: 'base'})
      }
    })
  })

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
  // the header checkbox covers what is on screen, not what a filter
  // is hiding
  const allSelected = $derived(visible.length > 0 && visible.every((e) => selected.has(e.key)))

  function toggleAll() {
    if (allSelected) {
      for (const e of visible) selected.delete(e.key)
    } else {
      for (const e of visible) selected.add(e.key)
    }
  }

  // shift-click anchor: the last individually clicked row, held by key
  // so re-sorting or filtering cannot slide it onto another row
  let anchorKey: string | null = null

  function clickSelect(index: number, e: MouseEvent) {
    const anchor = anchorKey === null ? -1 : visible.findIndex((row) => row.key === anchorKey)
    if (e.shiftKey && anchor >= 0) {
      const lo = Math.min(anchor, index)
      const hi = Math.max(anchor, index)
      // extend the anchor's state across the range
      const selecting = selected.has(visible[anchor].key)
      for (let i = lo; i <= hi; i++) {
        if (selecting) selected.add(visible[i].key)
        else selected.delete(visible[i].key)
      }
      return
    }
    const key = visible[index].key
    if (selected.has(key)) selected.delete(key)
    else selected.add(key)
    anchorKey = key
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
  // follows the filtered, sorted order, so the lightbox steps through
  // the images in the order they are on screen
  const previewImages = $derived(visible.filter((e) => !e.isFolder && isPreviewable(e.name)))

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
    if (modal || conflict) return
    if (e.button === 3) back()
    else forward()
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      if (modal) modal = null
      else if (conflict) cancelUpload()
      else if (filter) filter = ''
      return
    }
    // ctrl/cmd+F goes to the filter box, as in a browser
    if (e.key === 'f' && (e.metaKey || e.ctrlKey) && !modal && !conflict) {
      e.preventDefault()
      filterInput?.focus()
      filterInput?.select()
      return
    }
    // arrows belong to the lightbox while it is open
    if (previewIndex !== null || modal || conflict || !e.altKey) return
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
    anchorKey = null
    filter = ''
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
      if (paths?.length) upload(PlanUpload(prefix, paths))
    }, true)
    return () => OnFileDropOff()
  })

  // --- uploads ---

  // an upload only starts once nothing it would overwrite is left
  // unanswered; a second drop while the prompt is up waits its turn
  let plans: main.UploadPlan[] = $state([])
  let conflictIndex = $state(0)
  let applyToAll = $state(false)
  let skipKeys: string[] = []

  const plan = $derived(plans[0] ?? null)
  const conflict = $derived(plan?.conflicts?.[conflictIndex] ?? null)
  const conflictsLeft = $derived(plan ? plan.conflicts.length - conflictIndex : 0)

  async function upload(planned: Promise<main.UploadPlan>) {
    error = ''
    try {
      const p = await planned
      if (p.warning) showToast(p.warning)
      if (p.conflicts?.length) plans = [...plans, p]
    } catch (e) {
      error = String(e)
    }
  }

  function resolveConflict(replace: boolean) {
    if (!plan) return
    const answered = applyToAll ? plan.conflicts.slice(conflictIndex) : [plan.conflicts[conflictIndex]]
    if (!replace) skipKeys.push(...answered.map((c) => c.key))
    const next = conflictIndex + answered.length
    if (next < plan.conflicts.length) {
      conflictIndex = next
      return
    }
    const {id} = plan
    const skip = skipKeys
    nextPlan()
    run(() => StartUpload(id, skip))
  }

  function cancelUpload() {
    if (!plan) return
    CancelUpload(plan.id)
    nextPlan()
  }

  function nextPlan() {
    plans = plans.slice(1)
    conflictIndex = 0
    applyToAll = false
    skipKeys = []
  }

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
    <label class="input input-xs input-bordered flex items-center gap-1 w-44 shrink-0">
      <input
        bind:this={filterInput}
        bind:value={filter}
        type="text"
        class="grow min-w-0"
        placeholder="Filter"
        spellcheck="false"
        aria-label="Filter this folder"
      />
      {#if filter}
        <button class="text-base-content/50 hover:text-base-content" title="Clear filter" onclick={() => (filter = '')}>
          ✕
        </button>
      {/if}
    </label>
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
    <button class="btn btn-primary btn-xs" onclick={() => upload(UploadFiles(prefix))}>Upload</button>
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
    {:else if visible.length === 0 && !loading}
      <div class="py-16 flex flex-col items-center justify-center gap-2 text-base-content/40">
        <span>Nothing loaded here matches "{filter}"</span>
        <button class="btn btn-ghost btn-xs" onclick={() => (filter = '')}>Clear filter</button>
      </div>
    {:else}
      <table class="table table-sm table-pin-rows">
        <thead>
          <tr>
            <th class="w-8">
              <input type="checkbox" class="checkbox checkbox-xs align-middle" checked={allSelected} onchange={toggleAll} />
            </th>
            <th>
              <button class="inline-flex items-center gap-1 cursor-pointer" onclick={() => sortBy('name')}>
                Name<span class="text-[9px] {sortKey === 'name' ? '' : 'invisible'}">{sortAsc ? '▲' : '▼'}</span>
              </button>
            </th>
            <th class="w-28 text-right">
              <button class="inline-flex items-center gap-1 cursor-pointer" onclick={() => sortBy('size')}>
                Size<span class="text-[9px] {sortKey === 'size' ? '' : 'invisible'}">{sortAsc ? '▲' : '▼'}</span>
              </button>
            </th>
            <th class="w-44">
              <button class="inline-flex items-center gap-1 cursor-pointer" onclick={() => sortBy('modified')}>
                Modified<span class="text-[9px] {sortKey === 'modified' ? '' : 'invisible'}">{sortAsc ? '▲' : '▼'}</span>
              </button>
            </th>
            <th class="w-32"></th>
          </tr>
        </thead>
        <tbody>
          {#each visible as entry, i (entry.key)}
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
                <div class="dropdown dropdown-end {i >= visible.length - 2 && visible.length > 4 ? 'dropdown-top' : ''}">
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
    {/if}

    {#if hasMore}
      <div class="p-3 text-center">
        <button class="btn btn-sm btn-ghost" disabled={loading} onclick={loadMore}>
          {#if loading}<span class="loading loading-spinner loading-xs"></span>{/if}
          Load more
        </button>
        {#if filter}
          <!-- the filter can only see what has been listed so far -->
          <span class="text-xs text-base-content/50 ml-2">filtering the loaded {entries.length} only</span>
        {/if}
      </div>
    {/if}

    {#if loading && entries.length === 0}
      <div class="h-full flex items-center justify-center">
        <span class="loading loading-spinner loading-lg text-base-content/30"></span>
      </div>
    {/if}
  </main>

  <TransfersPanel onchanged={refresh} />

  <footer class="px-4 py-1.5 border-t border-base-300 text-xs text-base-content/50">
    {#if filter}
      {visible.length} of {entries.length}{hasMore ? '+' : ''} items
    {:else}
      {entries.length}{hasMore ? '+' : ''} items
    {/if}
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

  {#if conflict && plan}
    <div class="modal modal-open">
      <div class="modal-box max-w-md">
        <h3 class="font-bold text-base mb-3">
          Replace existing file?
          {#if plan.conflicts.length > 1}
            <span class="font-normal text-sm text-base-content/50">
              ({conflictIndex + 1} of {plan.conflicts.length})
            </span>
          {/if}
        </h3>
        <p class="text-sm">
          <span class="font-medium break-all">{conflict.name}</span> is already in this folder.
        </p>
        <div class="text-xs text-base-content/60 mt-3 space-y-1">
          <div>
            In the bucket: {fmtSize(conflict.remoteSize)}
            {#if conflict.remoteModified}· {fmtDate(conflict.remoteModified)}{/if}
          </div>
          <div>Uploading: {fmtSize(conflict.size)}</div>
        </div>

        {#if conflictsLeft > 1}
          <label class="label cursor-pointer justify-start gap-2 mt-3">
            <input type="checkbox" class="checkbox checkbox-xs" bind:checked={applyToAll} />
            <span class="label-text text-sm">Do the same for all {conflictsLeft} remaining files</span>
          </label>
        {/if}

        <div class="modal-action">
          <button class="btn btn-ghost btn-sm" onclick={cancelUpload}>Cancel upload</button>
          <button class="btn btn-sm" onclick={() => resolveConflict(false)}>Skip</button>
          <button class="btn btn-primary btn-sm" onclick={() => resolveConflict(true)}>Replace</button>
        </div>
      </div>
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
