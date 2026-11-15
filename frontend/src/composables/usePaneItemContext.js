import { computed } from 'vue';
import { useAssetStore } from '@/stores/assets';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';

export function usePaneAssetContext() {
  const assets = useAssetStore();
  const panes = usePaneStore();
  const stage = useStageStore();

  return computed(() => (
    stage.activeStage === 'codeEditor' ? panes.contextItem : assets.selectedAsset
  ));
}

export function usePaneUntrackedItemContext() {
  const panes = usePaneStore();
  const projects = useProjectStore();
  const stage = useStageStore();

  return computed(() => (
    stage.activeStage === 'codeEditor' ? panes.contextItem : projects.selectedUntrackedItem
  ));
}
