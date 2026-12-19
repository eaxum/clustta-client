import { computed, onUnmounted, ref, watch } from 'vue';
import { Events } from '@wailsio/runtime';
import { ProjectService } from '@/services';
import { useUserStore } from '@/stores/users';

const SEARCH_DEBOUNCE_MS = 200;
let nextSession = 0;

function sessionID() {
  nextSession += 1;
  return `power-search-${Date.now()}-${nextSession}`;
}

export function usePowerSearch(query, scope, enabled) {
  const userStore = useUserStore();
  const results = ref([]);
  const loading = ref(false);
  const incomplete = ref(false);
  const hasMore = ref(false);
  const truncated = ref(false);
  const error = ref('');
  const active = computed(() => enabled.value && Boolean(query.value.trim()));
  const scopeKey = computed(() => JSON.stringify(scope.value));

  let owner = sessionID();
  let generation = 0;
  let timer = null;
  let pending = null;
  let disposed = false;
  let hasSession = false;

  const cancelPending = () => {
    generation += 1;
    clearTimeout(timer);
    pending?.cancel?.();
    pending = null;
  };

  const clearResults = () => {
    results.value = [];
    hasMore.value = false;
    truncated.value = false;
    incomplete.value = false;
    error.value = '';
  };

  const closeSession = () => {
    const closedOwner = owner;
    owner = sessionID();
    if (hasSession && ProjectService.ClosePowerSearch) {
      hasSession = false;
      ProjectService.ClosePowerSearch(closedOwner).catch((err) => console.warn('Unable to close power search:', err));
    }
  };

  const search = async (append = false) => {
    if (!active.value || disposed) return;
    const current = ++generation;
    loading.value = true;
    error.value = '';
    const request = {
      ...scope.value,
      session_id: owner,
      query: query.value.trim(),
      offset: append ? results.value.length : 0,
    };
    try {
      hasSession = true;
      pending = ProjectService.PowerSearch(request);
      const page = await pending;
      if (current !== generation || disposed) return;
      results.value = append ? [...results.value, ...page.results] : page.results;
      hasMore.value = page.has_more;
      truncated.value = page.truncated;
      incomplete.value = page.incomplete;
    } catch (err) {
      if (current !== generation || disposed) return;
      clearResults();
      error.value = String(err?.message || err);
    } finally {
      if (current === generation && !disposed) {
        pending = null;
        loading.value = false;
      }
    }
  };

  const schedule = (reset = false) => {
    cancelPending();
    if (reset) clearResults();
    if (!active.value) {
      clearResults();
      loading.value = false;
      closeSession();
      return;
    }
    loading.value = true;
    hasMore.value = false;
    error.value = '';
    timer = setTimeout(() => search(), SEARCH_DEBOUNCE_MS);
  };

  watch([query, scopeKey, () => userStore.user?.id, enabled], (values, previous) => {
    const scopeChanged = values.slice(1).some((value, index) => value !== previous?.[index + 1]);
    if (scopeChanged && active.value) closeSession();
    schedule(scopeChanged);
  }, { immediate: true });

  const unsubscribe = Boolean(ProjectService.PowerSearch) && Events.On('power-search-invalidated', () => {
    if (active.value) schedule(true);
  });

  const loadMore = () => {
    if (hasMore.value && !loading.value) search(true);
  };

  onUnmounted(() => {
    disposed = true;
    cancelPending();
    closeSession();
    if (unsubscribe) unsubscribe();
  });

  return { active, results, loading, incomplete, hasMore, truncated, error, loadMore, retry: () => schedule(true) };
}
