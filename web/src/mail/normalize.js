// Server response shapes for /folders and /messages/{id}/delivery are mapped here.
export function normalizeFolders(d) {
  const raw = Array.isArray(d) ? d : Array.isArray(d?.folders) ? d.folders : ['inbox', 'sent']
  return raw
    .map((f) => (typeof f === 'string' ? { name: f } : f))
    .filter((f) => f && typeof f.name === 'string')
    .map((f) => ({
      name: f.name,
      unread: Number.isFinite(f.unread) ? f.unread : null,
    }))
}

export function normalizeDelivery(d) {
  const raw = Array.isArray(d) ? d
    : Array.isArray(d?.deliveries) ? d.deliveries
    : Array.isArray(d?.delivery) ? d.delivery
    : d ? [d] : []
  return raw.map((x) => ({
    peer: x.peer ?? x.peer_host ?? x.host ?? x.to ?? '',
    status: String(x.status ?? x.state ?? 'unknown'),
    attempts: x.attempts ?? null,
    error: x.last_error ?? x.error ?? '',
  }))
}
