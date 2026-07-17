<script lang="ts">
  let {name}: {name: string} = $props()

  type Kind = 'image' | 'video' | 'audio' | 'archive' | 'pdf' | 'doc' | 'sheet' | 'code' | 'text' | 'file'

  const kinds: Record<string, Kind> = {}
  const register = (kind: Kind, exts: string) => {
    for (const ext of exts.split(' ')) kinds[ext] = kind
  }
  register('image', 'jpg jpeg png gif webp svg bmp tiff tif heic avif ico raw cr2 nef')
  register('video', 'mp4 mov avi mkv webm m4v mpg mpeg wmv flv')
  register('audio', 'mp3 wav flac aac ogg m4a opus aiff')
  register('archive', 'zip tar gz tgz bz2 xz 7z rar iso dmg deb rpm')
  register('pdf', 'pdf')
  register('doc', 'doc docx odt rtf')
  register('sheet', 'xls xlsx ods csv')
  register('code', 'js ts jsx tsx go py rb rs c cpp h java php sh bash yaml yml json toml html css scss svelte vue sql')
  register('text', 'txt md log ini conf cfg')

  const colors: Record<Kind, string> = {
    image: 'text-emerald-500',
    video: 'text-violet-500',
    audio: 'text-pink-500',
    archive: 'text-amber-500',
    pdf: 'text-red-500',
    doc: 'text-blue-500',
    sheet: 'text-teal-500',
    code: 'text-cyan-600',
    text: 'text-slate-500',
    file: 'text-base-content/40',
  }

  const kind: Kind = $derived.by(() => {
    const dot = name.lastIndexOf('.')
    if (dot < 0) return 'file'
    return kinds[name.slice(dot + 1).toLowerCase()] ?? 'file'
  })
</script>

<svg
  class="w-4 h-4 shrink-0 {colors[kind]}"
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
>
  {#if kind === 'image'}
    <rect x="3" y="3" width="18" height="18" rx="2" ry="2"/>
    <circle cx="9" cy="9" r="2"/>
    <path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/>
  {:else if kind === 'video'}
    <rect x="3" y="3" width="18" height="18" rx="2"/>
    <path d="M7 3v18"/><path d="M17 3v18"/>
    <path d="M3 7.5h4"/><path d="M3 16.5h4"/>
    <path d="M17 7.5h4"/><path d="M17 16.5h4"/>
    <path d="M3 12h18"/>
  {:else if kind === 'audio'}
    <path d="M9 18V5l12-2v13"/>
    <circle cx="6" cy="18" r="3"/>
    <circle cx="18" cy="16" r="3"/>
  {:else if kind === 'archive'}
    <rect x="2" y="3" width="20" height="5" rx="1"/>
    <path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/>
    <path d="M10 12h4"/>
  {:else if kind === 'pdf' || kind === 'doc' || kind === 'text'}
    <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/>
    <path d="M14 2v4a2 2 0 0 0 2 2h4"/>
    <path d="M16 13H8"/><path d="M16 17H8"/><path d="M10 9H8"/>
  {:else if kind === 'sheet'}
    <rect x="3" y="3" width="18" height="18" rx="2"/>
    <path d="M3 9h18"/><path d="M3 15h18"/><path d="M12 3v18"/>
  {:else if kind === 'code'}
    <path d="m16 18 6-6-6-6"/>
    <path d="m8 6-6 6 6 6"/>
  {:else}
    <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/>
    <path d="M14 2v4a2 2 0 0 0 2 2h4"/>
  {/if}
</svg>
