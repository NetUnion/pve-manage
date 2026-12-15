// One unresolved operation per account and VM endpoint in this tab. Never
// persist request bodies (which may contain a password) or response data.
type Intent = { fingerprint: string; key: string; expires: number }
const pending = new Map<string, Intent>()
let account = ''

export function setVMAccount(username: string) {
  account = username
}

function hex(bytes: Uint8Array) {
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

function read(slot: string): Intent | undefined {
  try {
    const raw = sessionStorage.getItem(slot)
    if (raw) return JSON.parse(raw)
  } catch { /* Storage can be disabled. */ }
  return pending.get(slot)
}

export async function beginVMIntent(path: string, method: string | undefined, body: unknown, headers: Headers) {
  if (!method || !['PATCH', 'POST', 'DELETE'].includes(method.toUpperCase()) ||
      !/^\/api\/(?:admin\/)?vms(?:\/\d+(?:\/(?:adopt|power|restore|delete-now))?)?$/.test(path)) return

  const slot = 'vm-intent:' + JSON.stringify([account, path])
  const input = JSON.stringify([method, body])
  // On plain HTTP without SubtleCrypto only retain retries in memory.
  const digest = globalThis.crypto.subtle
  const fingerprint = digest
    ? hex(new Uint8Array(await digest.digest('SHA-256', new TextEncoder().encode(input))))
    : input
  const prior = read(slot)
  const now = Date.now()
  const intent = prior && prior.expires > now && prior.fingerprint === fingerprint
    ? prior
    : { fingerprint, key: hex(crypto.getRandomValues(new Uint8Array(16))), expires: now + 86400000 }
  headers.set('Idempotency-Key', intent.key)
  pending.set(slot, intent)
  try {
    if (digest) sessionStorage.setItem(slot, JSON.stringify(intent))
  } catch { /* Keep the in-memory fallback. */ }

  // Called only after the response body has been consumed. Clear the key only
  // after a 2xx response. Timeouts, lost responses and every non-2xx response
  // (including failed rollbacks and a 409 for a duplicate key) keep the key and
  // fingerprint: a rolled-back failure can safely retry with the same key, and
  // an already-committed 409 must keep reusing that key so a third retry does
  // not generate a new key and duplicate the create or task submission.
  return (status: number) => {
    if (status < 200 || status >= 300) return
    if (read(slot)?.key !== intent.key) return
    pending.delete(slot)
    try { sessionStorage.removeItem(slot) } catch { /* Storage disabled. */ }
  }
}
