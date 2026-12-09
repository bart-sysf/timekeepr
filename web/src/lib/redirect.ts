/** Only same-site paths survive: anything else becomes "/". */
export function safeRedirect(value: unknown): string {
  if (typeof value !== 'string' || !value.startsWith('/')) return '/'
  if (value.startsWith('//') || value.startsWith('/\\')) return '/'
  if (value.startsWith('/login')) return '/'
  // Browsers drop tabs and newlines inside a URL, so "/\t/host" could turn into "//host".
  if (/[\u0000-\u001f\u007f]/.test(value)) return '/'
  return value
}
