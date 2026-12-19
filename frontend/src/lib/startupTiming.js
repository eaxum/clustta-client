const MARK_PREFIX = 'clustta:';

// Records a performance mark and logs elapsed ms from page navigation start.
export function markStartup(stage) {
  try {
    performance.mark(`${MARK_PREFIX}${stage}`);
  } catch {
    // Ignore environments without User Timing support.
  }
  const elapsed = typeof performance?.now === 'function' ? performance.now().toFixed(1) : '?';
  console.log(`[startup] ${stage}: ${elapsed}ms`);
}
