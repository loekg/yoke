<script lang="ts">
  import {PreviewURL} from '../../wailsjs/go/main/App'
  import type {s3} from '../../wailsjs/go/models'
  import {fmtSize, fmtDate} from './format'

  let {
    images,
    index,
    onnavigate,
    ondownload,
    onclose,
  }: {
    images: s3.Entry[]
    index: number
    onnavigate: (index: number) => void
    ondownload: (entry: s3.Entry) => void
    onclose: () => void
  } = $props()

  const entry = $derived(images[index])

  let url = $state('')
  let status: 'loading' | 'ready' | 'error' = $state('loading')
  let error = $state('')

  // presigned URLs stay valid for an hour, so stepping back and
  // forth through a folder only signs each object once
  const urls = new Map<string, string>()
  // non-reactive on purpose: it guards the effect against re-running
  // for an image that is already on screen (e.g. when a refresh
  // replaces the entries array), which would strand the spinner
  let shownKey = ''
  let request = 0

  $effect(() => {
    const current = images[index]
    if (!current || current.key === shownKey) return
    shownKey = current.key
    const id = ++request
    status = 'loading'
    error = ''

    const cached = urls.get(current.key)
    if (cached) {
      url = cached
      return
    }
    url = ''
    PreviewURL(current.key).then(
      (u) => {
        if (id !== request) return
        urls.set(current.key, u)
        url = u
      },
      (e) => {
        if (id !== request) return
        error = String(e)
        status = 'error'
      }
    )
  })

  function step(delta: number) {
    if (images.length < 2) return
    onnavigate((index + delta + images.length) % images.length)
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') onclose()
    else if (e.key === 'ArrowLeft') step(-1)
    else if (e.key === 'ArrowRight') step(1)
    else return
    e.preventDefault()
  }
</script>

<svelte:window {onkeydown} />

{#if entry}
  <div class="fixed inset-0 z-30 flex flex-col bg-black/85">
    <div class="flex items-center gap-3 px-4 py-2 shrink-0 text-white">
      <span class="font-medium truncate">{entry.name}</span>
      <span class="text-xs text-white/50 shrink-0 whitespace-nowrap">
        {fmtSize(entry.size)} · {fmtDate(entry.lastModified)}
      </span>
      {#if images.length > 1}
        <span class="text-xs text-white/50 shrink-0 tabular-nums">{index + 1} / {images.length}</span>
      {/if}
      <div class="flex-1"></div>
      <button class="btn btn-ghost btn-xs text-white" onclick={() => ondownload(entry)}>Download</button>
      <button class="btn btn-ghost btn-xs text-white text-base leading-none" onclick={onclose} aria-label="Close preview">
        ✕
      </button>
    </div>

    <div class="relative flex-1 min-h-0 flex items-center justify-center p-4">
      <!-- full-area click target so clicking beside the image closes -->
      <button class="absolute inset-0 cursor-default" onclick={onclose} aria-label="Close preview"></button>

      {#if status === 'error'}
        <div class="relative alert alert-error text-sm max-w-md">
          <span>{error || 'Could not load this image'}</span>
        </div>
      {:else}
        {#if status === 'loading'}
          <span class="absolute loading loading-spinner loading-lg text-white/40"></span>
        {/if}
        {#if url}
          <img
            src={url}
            alt={entry.name}
            class="relative max-w-full max-h-full object-contain transition-opacity {status === 'ready'
              ? 'opacity-100'
              : 'opacity-0'}"
            onload={() => (status = 'ready')}
            onerror={() => {
              error = 'Could not load this image'
              status = 'error'
            }}
          />
        {/if}
      {/if}

      {#if images.length > 1}
        <button
          class="btn btn-circle btn-sm absolute left-3 top-1/2 -translate-y-1/2 border-0 bg-white/10 text-white hover:bg-white/25"
          onclick={() => step(-1)}
          aria-label="Previous image"
        >
          ‹
        </button>
        <button
          class="btn btn-circle btn-sm absolute right-3 top-1/2 -translate-y-1/2 border-0 bg-white/10 text-white hover:bg-white/25"
          onclick={() => step(1)}
          aria-label="Next image"
        >
          ›
        </button>
      {/if}
    </div>
  </div>
{/if}
