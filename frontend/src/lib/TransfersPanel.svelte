<script lang="ts">
  import {EventsOn} from '../../wailsjs/runtime/runtime'
  import {GetTransfers, CancelTransfer, RetryTransfer, ClearFinishedTransfers} from '../../wailsjs/go/main/App'
  import type {transfers} from '../../wailsjs/go/models'
  import {fmtSize} from './format'

  let {onchanged}: {onchanged: () => void} = $props()

  let items: transfers.View[] = $state([])
  let collapsed = $state(false)
  const seenDone = new Set<string>()

  // speed is derived on the frontend from successive snapshots and
  // smoothed with an exponential moving average
  const speeds = new Map<string, {done: number; time: number; speed: number}>()

  function trackSpeeds(snapshot: transfers.View[]) {
    const now = performance.now()
    for (const t of snapshot) {
      if (t.status !== 'active') {
        speeds.delete(t.id)
        continue
      }
      const prev = speeds.get(t.id)
      if (!prev) {
        speeds.set(t.id, {done: t.done, time: now, speed: 0})
        continue
      }
      const dt = (now - prev.time) / 1000
      if (dt < 0.1) continue
      const inst = (t.done - prev.done) / dt
      const speed = prev.speed > 0 ? prev.speed * 0.7 + inst * 0.3 : inst
      speeds.set(t.id, {done: t.done, time: now, speed})
    }
  }

  function speedOf(t: transfers.View): string {
    const s = speeds.get(t.id)?.speed ?? 0
    if (s <= 0) return ''
    return t.kind === 'delete' ? ` · ${Math.round(s)} obj/s` : ` · ${fmtSize(s)}/s`
  }

  function apply(snapshot: transfers.View[]) {
    trackSpeeds(snapshot ?? [])
    items = snapshot ?? []
    let bucketChanged = false
    for (const t of items) {
      if (t.status === 'done' && !seenDone.has(t.id)) {
        seenDone.add(t.id)
        if (t.kind === 'upload' || t.kind === 'delete') bucketChanged = true
      }
    }
    if (bucketChanged) onchanged()
  }

  GetTransfers().then(apply)

  $effect(() => {
    const off = EventsOn('transfers', apply)
    return off
  })

  const active = $derived(items.filter((t) => t.status === 'queued' || t.status === 'active'))
  const finished = $derived(items.length - active.length)

  // active on top, queued below, finished at the bottom; stable within groups
  const rank = (s: string) => (s === 'active' ? 0 : s === 'queued' ? 1 : 2)
  const sorted = $derived(
    items
      .map((t, i) => ({t, i}))
      .sort((a, b) => rank(a.t.status) - rank(b.t.status) || a.i - b.i)
      .map((x) => x.t)
  )

  const totalSpeed = $derived.by(() => {
    let sum = 0
    for (const t of items) {
      if (t.status === 'active' && t.kind !== 'delete') sum += speeds.get(t.id)?.speed ?? 0
    }
    return sum
  })

  function pct(t: transfers.View): number {
    if (t.size <= 0) return t.status === 'done' ? 100 : 0
    return Math.min(100, (t.done / t.size) * 100)
  }
</script>

{#if items.length > 0}
  <div class="border-t border-base-300 bg-base-200">
    <button
      class="w-full flex items-center gap-2 px-4 py-1.5 text-xs cursor-pointer hover:bg-base-300"
      onclick={() => (collapsed = !collapsed)}
    >
      <span class="font-medium">Transfers</span>
      {#if active.length > 0}
        <span class="badge badge-primary badge-xs">{active.length} active</span>
        {#if totalSpeed > 0}
          <span class="text-base-content/50">{fmtSize(totalSpeed)}/s</span>
        {/if}
      {:else}
        <span class="badge badge-ghost badge-xs">idle</span>
      {/if}
      <span class="flex-1"></span>
      <span class="text-base-content/50">{collapsed ? '▲' : '▼'}</span>
    </button>

    {#if !collapsed}
      <div class="max-h-48 overflow-y-auto px-4 pb-2">
        {#each sorted as t (t.id)}
          <div class="flex items-center gap-3 py-1.5 text-sm">
            <span class="w-4 text-center shrink-0" title={t.kind}>
              {t.kind === 'upload' ? '↑' : t.kind === 'download' ? '↓' : '🗑'}
            </span>
            <div class="flex-1 min-w-0">
              <div class="flex items-baseline gap-2">
                <span class="truncate">{t.name}</span>
                <span class="text-xs text-base-content/50 shrink-0">
                  {#if t.status === 'active'}
                    {#if t.kind === 'delete'}
                      {t.done} / {t.size} objects{speedOf(t)}
                    {:else}
                      {fmtSize(t.done)} / {fmtSize(t.size)}{speedOf(t)}
                    {/if}
                  {:else if t.status === 'failed'}
                    <span class="text-error" title={t.error}>failed: {t.error}</span>
                  {:else}
                    {t.status}
                  {/if}
                </span>
              </div>
              {#if t.status === 'active' || t.status === 'queued'}
                <progress class="progress progress-primary w-full h-1.5" value={pct(t)} max="100"></progress>
              {/if}
            </div>
            {#if t.status === 'queued' || t.status === 'active'}
              <button class="btn btn-ghost btn-xs" title="Cancel" onclick={() => CancelTransfer(t.id)}>✕</button>
            {:else if t.status === 'failed' || t.status === 'cancelled'}
              <!-- nothing is resumed: the transfer starts over -->
              <button class="btn btn-ghost btn-xs" title="Try again" onclick={() => RetryTransfer(t.id)}>↻</button>
            {/if}
          </div>
        {/each}

        {#if finished > 0}
          <div class="text-right pb-1">
            <button class="btn btn-ghost btn-xs" onclick={() => ClearFinishedTransfers()}>Clear finished</button>
          </div>
        {/if}
      </div>
    {/if}
  </div>
{/if}
