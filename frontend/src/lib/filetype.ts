// Extensions every webview we ship on (WKWebView, WebView2,
// webkit2gtk) renders natively in an <img>. Deliberately narrower
// than FileIcon's "image" list: tiff/raw/cr2/nef get the image icon
// but no browser can decode them, so they stay non-previewable.
const previewable = new Set('jpg jpeg png gif webp svg bmp ico avif'.split(' '))

export function isPreviewable(name: string): boolean {
  const dot = name.lastIndexOf('.')
  return dot >= 0 && previewable.has(name.slice(dot + 1).toLowerCase())
}
