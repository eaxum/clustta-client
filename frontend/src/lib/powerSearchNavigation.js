import { AssetService, CollectionService, FSService, ProjectService } from '@/services';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';
import { useStageStore } from '@/stores/stages';
import { navigateToBrowserItemById } from '@/lib/itemNavigation';

async function resolveResultProject(result) {
  const project = await ProjectService.ProjectInfo(result.project_uri);
  if (project.id !== result.project_id) throw new Error('The result project is no longer available.');
  return project;
}

export async function openPowerSearchResult(result) {
  const projects = useProjectStore();
  const users = useUserStore();
  const stage = useStageStore();
  const accountID = users.user?.id;
  const project = await resolveResultProject(result);
  if (users.user?.id !== accountID) return false;

  const matchesStudio = (studio) => result.studio_id
    ? studio?.id === result.studio_id
    : studio?.name === result.studio_name;
  if (!matchesStudio(projects.selectedStudio)) {
    const studio = projects.studios.find(matchesStudio);
    if (!studio) throw new Error('The result studio is unavailable.');
    if (!await projects.selectStudio(studio)) return false;
    if (users.user?.id !== accountID || !matchesStudio(projects.selectedStudio)) return false;
  }

  const listed = projects.projects.find((entry) => entry.id === project.id && entry.uri === project.uri);
  const safeProject = {
    ...listed, ...project,
    role: listed?.role || project.role,
    owner_name: listed?.owner_name || project.owner_name,
    is_downloaded: true, is_tracked: true, valid: true,
  };
  if (await projects.gotoProject(safeProject) === false) return false;
  if (users.user?.id !== accountID || projects.activeProject?.uri !== project.uri || stage.selectedStage !== 'browser') return false;
  if (result.item_type === 'project') return true;

  const item = await navigateToBrowserItemById(result.id, result.item_type, {
    projectUri: project.uri,
    switchStage: true,
    scroll: true,
  });
  if (!item) throw new Error("The result is no longer available.");
  return true;
}

export async function launchPowerSearchResult(result, launchAssetForProject) {
  if (result.item_type === 'project') return openPowerSearchResult(result);

  const users = useUserStore();
  const accountID = users.user?.id;
  const project = await resolveResultProject(result);
  const assertAccount = () => {
    if (users.user?.id !== accountID) throw new Error('The search account changed.');
  };
  assertAccount();
  const studio = { id: result.studio_id, name: result.studio_name };
  const remoteURL = project.remote || '';

  if (result.item_type === 'asset') {
    const asset = await AssetService.GetAssetByID(project.uri, result.id);
    await launchAssetForProject(asset, { project, studio, remoteURL, accountID });
    return;
  }

  let collection = await CollectionService.GetCollectionByID(project.uri, result.id);
  let path = collection.local_path || collection.file_path;
  if (!await FSService.Exists(path)) {
    assertAccount();
    await CollectionService.FetchForProject(project.uri, remoteURL, result.id, accountID);
    collection = await CollectionService.GetCollectionByID(project.uri, result.id);
    path = collection.local_path || collection.file_path;
  }
  assertAccount();
  if (!await FSService.Exists(path)) throw new Error('The collection could not be fetched.');
  assertAccount();
  await FSService.LaunchFile(path);
}
