<script lang="ts">
  import {ListProfiles, SaveProfile, DeleteProfile, Connect} from '../../wailsjs/go/main/App'
  import {profiles} from '../../wailsjs/go/models'

  let {onconnected}: {onconnected: (p: profiles.Profile) => void} = $props()

  interface ProfileForm {
    id: string
    name: string
    endpoint: string
    accessKey: string
    bucket: string
    region: string
  }

  let list: profiles.Profile[] = $state([])
  let form: ProfileForm | null = $state(null)
  let secretKey = $state('')
  let connectingId = $state('')
  let saving = $state(false)
  let error = $state('')

  async function refresh() {
    try {
      list = (await ListProfiles()) ?? []
    } catch (e) {
      error = String(e)
    }
  }

  refresh()

  function newProfile() {
    error = ''
    secretKey = ''
    form = {id: '', name: '', endpoint: 'https://', accessKey: '', bucket: '', region: 'us-east-1'}
  }

  function editProfile(p: profiles.Profile) {
    error = ''
    secretKey = ''
    form = {...p}
  }

  async function save() {
    if (!form) return
    error = ''
    saving = true
    try {
      await SaveProfile(profiles.Profile.createFrom(form), secretKey)
      form = null
      secretKey = ''
      await refresh()
    } catch (e) {
      error = String(e)
    } finally {
      saving = false
    }
  }

  async function remove(p: profiles.Profile) {
    if (!confirm(`Delete profile "${p.name}"?`)) return
    error = ''
    try {
      await DeleteProfile(p.id)
      await refresh()
    } catch (e) {
      error = String(e)
    }
  }

  async function connect(p: profiles.Profile) {
    error = ''
    connectingId = p.id
    try {
      await Connect(p.id)
      onconnected(p)
    } catch (e) {
      error = String(e)
    } finally {
      connectingId = ''
    }
  }
</script>

<div class="min-h-full flex items-center justify-center bg-base-200 p-6">
  <div class="w-full max-w-md">
    <div class="text-center mb-6">
      <h1 class="text-4xl font-bold tracking-tight">Yoke</h1>
      <p class="text-base-content/60 mt-1">carry your buckets with ease</p>
    </div>

    {#if error}
      <div class="alert alert-error mb-4 text-sm">
        <span>{error}</span>
      </div>
    {/if}

    {#if form}
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body gap-3">
          <h2 class="card-title text-lg">{form.id ? 'Edit profile' : 'New profile'}</h2>

          <label class="form-control w-full">
            <span class="label-text mb-1">Name</span>
            <input class="input input-bordered w-full" placeholder="My storage" bind:value={form.name} />
          </label>

          <label class="form-control w-full">
            <span class="label-text mb-1">Endpoint</span>
            <input class="input input-bordered w-full" placeholder="https://store01.example.com" bind:value={form.endpoint} />
          </label>

          <label class="form-control w-full">
            <span class="label-text mb-1">Bucket</span>
            <input class="input input-bordered w-full" placeholder="my-bucket" bind:value={form.bucket} />
          </label>

          <label class="form-control w-full">
            <span class="label-text mb-1">Access key</span>
            <input class="input input-bordered w-full" autocomplete="off" bind:value={form.accessKey} />
          </label>

          <label class="form-control w-full">
            <span class="label-text mb-1">Secret key</span>
            <input
              class="input input-bordered w-full"
              type="password"
              autocomplete="off"
              placeholder={form.id ? 'unchanged' : ''}
              bind:value={secretKey}
            />
            <span class="label-text-alt text-base-content/50 mt-1">stored in your system keychain</span>
          </label>

          <label class="form-control w-full">
            <span class="label-text mb-1">Region</span>
            <input class="input input-bordered w-full" bind:value={form.region} />
          </label>

          <div class="card-actions justify-end mt-2">
            <button class="btn btn-ghost" onclick={() => (form = null)}>Cancel</button>
            <button class="btn btn-primary" disabled={saving} onclick={save}>
              {#if saving}<span class="loading loading-spinner loading-sm"></span>{/if}
              Save
            </button>
          </div>
        </div>
      </div>
    {:else}
      <div class="card bg-base-100 shadow-sm">
        <div class="card-body gap-2">
          {#if list.length === 0}
            <p class="text-center text-base-content/60 py-4">No profiles yet. Add one to get started.</p>
          {:else}
            {#each list as p (p.id)}
              <div class="flex items-center gap-3 rounded-lg p-2 hover:bg-base-200">
                <button
                  class="flex items-center gap-3 flex-1 text-left cursor-pointer"
                  disabled={connectingId !== ''}
                  onclick={() => connect(p)}
                >
                  <div class="avatar avatar-placeholder">
                    <div class="bg-primary text-primary-content w-10 rounded-lg">
                      {#if connectingId === p.id}
                        <span class="loading loading-spinner loading-sm"></span>
                      {:else}
                        <span class="text-lg font-semibold">{p.name.charAt(0).toUpperCase()}</span>
                      {/if}
                    </div>
                  </div>
                  <div class="min-w-0">
                    <div class="font-medium truncate">{p.name}</div>
                    <div class="text-xs text-base-content/50 truncate">{p.bucket} · {p.endpoint}</div>
                  </div>
                </button>
                <button class="btn btn-ghost btn-xs" onclick={() => editProfile(p)}>Edit</button>
                <button class="btn btn-ghost btn-xs text-error" onclick={() => remove(p)}>Delete</button>
              </div>
            {/each}
          {/if}

          <button class="btn btn-outline btn-block mt-2" onclick={newProfile}>+ Add profile</button>
        </div>
      </div>
    {/if}
  </div>
</div>
