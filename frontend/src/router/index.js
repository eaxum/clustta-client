import { createRouter, createWebHistory, createMemoryHistory } from "vue-router";
import { AuthService, SettingsService, AppService, ProjectService } from "@/services";
import { useUserStore } from '@/stores/users';
import { useAccountStore } from '@/stores/accounts';
import { useEntitlementStore } from '@/stores/entitlements';
import { useThemeStore } from '@/stores/theme';
import { useProjectStore } from '@/stores/projects';
import { useTrayStates } from '@/stores/TrayStates';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useSettingsStore } from '@/stores/settings';
import { useStageStore } from '@/stores/stages';
import { useCommonStore } from '@/stores/common';
import { useIconStore } from '@/stores/icons';
import emitter from '@/lib/mitt';
import { markStartup } from '@/lib/startupTiming';

const isWebMode = import.meta.env.VITE_PLATFORM === 'web';

// Track if stores have been initialized for the current session
let storesInitialized = false;

const routes = [
  {
    path: '/auth',
    component: () => import('@/instances/desktop/pages/AuthGuard.vue'),
    meta: { isAuthLayout: true },
    children: [
      {
        path: '',
        name: 'auth-default',
        redirect: () => (isWebMode ? '/auth/login' : '/auth/welcome')
      },
      {
        path: 'welcome',
        name: 'welcome',
        component: () => import('@/instances/desktop/pages/Welcome.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      },
      {
        path: 'login',
        name: 'login',
        component: () => import('@/instances/desktop/pages/Login.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      },
      {
        path: 'signup',
        name: 'signup',
        component: () => import('@/instances/desktop/pages/SignUp.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      },
      {
        path: 'studio-setup',
        name: 'studio-setup',
        component: () => import('@/instances/desktop/pages/StudioSetup.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true, allowAuthenticated: true }
      },
      {
        path: 'verify-email',
        name: 'verify-email',
        component: () => import('@/instances/desktop/pages/VerifyEmail.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      },
      {
        path: 'forgot-password',
        name: 'forgot-password',
        component: () => import('@/instances/desktop/pages/ResetPassword.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      },
      ...(isWebMode ? [{
        path: 'reset-change-password',
        name: 'reset-change-password',
        component: () => import('@/instances/web/ResetChangePassword.vue'),
        meta: { requiresAuth: false, isPublic: true, isAuthPage: true }
      }] : []),
    ]
  },
  // Legacy auth redirects (for compatibility)
  { path: '/login', redirect: '/auth/login' },
  { path: '/signup', redirect: '/auth/signup' },
  { path: '/verify-email', redirect: '/auth/verify-email' },
  { path: '/forgot-password', redirect: '/auth/forgot-password' },
  { path: '/reset-change-password', redirect: '/auth/reset-change-password' },
  // Web-only routes (only included in web builds to avoid bundling web-adapters in desktop)
  ...(isWebMode ? [
  {
    path: '/discover',
    name: 'discover',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
    beforeEnter: async (to, from, next) => {
      const entitlementStore = useEntitlementStore();
      if (!entitlementStore.lastFetched) {
        await entitlementStore.fetchEntitlements();
      }
      const projectStore = useProjectStore();
      if (projectStore.studios.length === 0) {
        await projectStore.loadStudios();
      }
      const stage = useStageStore();
      if (projectStore.canAccessDiscover) {
        stage.setStageVisibility('discover', true);
        next();
      } else if (projectStore.hasWebDashboardAccess) {
        stage.setStageVisibility('dashboard', true);
        next('/');
      } else {
        stage.setStageVisibility('account', true);
        next('/profile');
      }
    }
  },
  {
    path: '/user/:username',
    name: 'public-profile',
    component: () => import('@/instances/web/PublicUserProfile.vue'),
    meta: { requiresAuth: false, isPublic: true }
  },
  {
    path: '/share/:token',
    name: 'share-download',
    component: () => import('@/instances/web/ShareDownloadPage.vue'),
    meta: { requiresAuth: false, isPublic: true }
  },
  {
    path: '/auth/callback',
    name: 'auth-callback',
    component: () => import('@/instances/web/AuthCallbackPage.vue'),
    meta: { requiresAuth: false, isPublic: true }
  },
  {
    path: '/profile',
    name: 'profile',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
    beforeEnter: (to, from, next) => {
      useStageStore().setStageVisibility('account', true);
      next();
    }
  },
  {
    path: '/settings',
    name: 'settings',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/studio/:studioId/projects',
    name: 'studio-projects',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/studio/:studioId/settings',
    name: 'studio-settings',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/studio/:studioId/project/:projectId',
    name: 'project-browser',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/studio/:studioId/project/:projectId/trash',
    name: 'project-trash',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  {
    path: '/studio/:studioId/project/:projectId/settings',
    name: 'project-settings',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
  },
  ] : []),
  // Protected routes (main app)
  {
    path: '/',
    name: 'home',
    component: () => import('@/instances/desktop/ClusttaDesktop.vue'),
    meta: { requiresAuth: true },
    beforeEnter: async (to, from, next) => {
      if (!isWebMode) {
        next();
        return;
      }

      const entitlementStore = useEntitlementStore();
      if (!entitlementStore.lastFetched) {
        await entitlementStore.fetchEntitlements();
      }
      const projectStore = useProjectStore();
      if (projectStore.studios.length === 0) {
        await projectStore.loadStudios();
      }
      if (!projectStore.hasWebDashboardAccess) {
        useStageStore().setStageVisibility('account', true);
        next('/profile');
        return;
      }
      if (projectStore.hasWebAccessibleStudios) {
        const accessible = projectStore.webAccessibleStudios;
        const selectedValid = accessible.some((s) => s.id === projectStore.selectedStudio?.id);
        if (!selectedValid) {
          await projectStore.selectStudio(accessible[0]);
        }
      }
      next();
    }
  },
  // Catch-all redirect
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    redirect: () => '/'
  }
];

const router = createRouter({
  history: isWebMode ? createWebHistory() : createMemoryHistory(),
  routes,
});

// Updates the loading status text in the initial app loader (index.html).
const setLoaderStatus = (message) => {
  const statusEl = document.getElementById('loader-status');
  if (statusEl) {
    statusEl.textContent = message;
  }
};

// Reconciles auth, entitlements, studios, projects, and collaborators after local desktop boot.
const runDesktopBackgroundSync = ({ projectDirectoryExists, hasCachedStudios }) => {
  const userStore = useUserStore();
  const entitlementStore = useEntitlementStore();
  const projectStore = useProjectStore();
  const trayStates = useTrayStates();
  const previousStudioId = projectStore.selectedStudio?.id || '';
  const previousStudioName = projectStore.selectedStudio?.name || '';

  const verifyAuth = async () => {
    try {
      const [authenticated, freshUser] = await AuthService.IsAuthenticated();
      if (authenticated) {
        if (freshUser) userStore.user = freshUser;
        userStore.isUserAuthenticated = true;
      } else {
        // Explicit server rejection: keep local access, surface TitleBar indicator and login prompt on sync.
        userStore.isUserAuthenticated = false;
      }
    } catch {
      // Network/server unreachable: preserve optimistic auth so offline users are not alarmed.
    }
  };

  const refreshStudiosAndProjects = async () => {
    await projectStore.loadStudios({ awaitUsers: false });
    const nextStudio = projectStore.selectedStudio;
    const studioChanged = (nextStudio?.id || '') !== previousStudioId
      || (nextStudio?.name || '') !== previousStudioName;
    if (projectDirectoryExists && nextStudio && (!hasCachedStudios || studioChanged)) {
      await projectStore.loadProjects(projectStore.switchSeq, { awaitRefresh: false });
      trayStates.refreshData();
    }
  };

  const refreshSelectedStudioUsers = async () => {
    if (projectStore.selectedStudio?.name && projectStore.selectedStudio.name !== 'Personal') {
      const { useStudioStore } = await import('@/stores/studio');
      await useStudioStore().getStudioUsers();
    }
  };

  Promise.allSettled([
    verifyAuth(),
    entitlementStore.fetchEntitlements(),
    refreshStudiosAndProjects(),
    refreshSelectedStudioUsers(),
  ]).finally(() => {
    markStartup('background-sync-done');
  });
};

// Navigation guard for auth
router.beforeEach(async (to, from, next) => {
  if (!storesInitialized) markStartup('router-enter');

  // Public routes - check auth but don't require it
  if (to.meta.isPublic && !to.meta.isAuthPage) {
    const themeStore = useThemeStore();
    await themeStore.initializeTheme();
    
    // Try to authenticate user if possible (but don't require it)
    try {
      const result = await AuthService.IsAuthenticated();
      const isAuthenticated = result[0] === true;
      const userData = result[1];
      
      if (isAuthenticated && !storesInitialized) {
        const userStore = useUserStore();
        const accountStore = useAccountStore();
        
        userStore.user = userData;
        userStore.isUserAuthenticated = true;
        await accountStore.initialize();
        storesInitialized = true;
      }
    } catch (error) {
      // Server unreachable - fall back to cached credentials from the keyring
      try {
        const userData = await AuthService.AuthUser();
        if (!storesInitialized) {
          const userStore = useUserStore();
          const accountStore = useAccountStore();

          userStore.user = userData;
          userStore.isUserAuthenticated = true;
          await accountStore.initialize();
          storesInitialized = true;
        }
      } catch {
        // No cached credentials either - continue without auth
      }
    }
    
    next();
    return;
  }

  // Check authentication status
  let isAuthenticated = false;
  let hasCachedDesktopAccount = false;
  let userData = null;

  if (!isWebMode) {
    try {
      userData = await AuthService.AuthUser();
      hasCachedDesktopAccount = Boolean(userData);
      isAuthenticated = hasCachedDesktopAccount;
    } catch {
      hasCachedDesktopAccount = false;
      isAuthenticated = false;
    }
  } else {
    setLoaderStatus('Checking authentication...');
    try {
      const result = await AuthService.IsAuthenticated();
      isAuthenticated = result[0] === true;
      userData = result[1]; // User data from auth check
    } catch (error) {
      // Server unreachable - fall back to cached credentials from the keyring
      try {
        userData = await AuthService.AuthUser();
        isAuthenticated = true;
      } catch {
        isAuthenticated = false;
      }
    }
  }

  const canAccessProtectedRoute = isAuthenticated || hasCachedDesktopAccount;

  // Auth pages: redirect to home if already logged in (except pages that allow authenticated users)
  if (to.meta.isAuthPage && isAuthenticated && !to.meta.allowAuthenticated && to.name !== 'forgot-password') {
    return next('/');
  }

  // Protected routes: redirect to login on web or welcome on desktop if not authenticated
  if (to.meta.requiresAuth && !canAccessProtectedRoute) {
    return next(isWebMode ? '/auth/login' : '/auth/welcome');
  }

  // Initialize stores if the user can access the protected route
  if (canAccessProtectedRoute && !storesInitialized && to.meta.requiresAuth) {
    try {
      const userStore = useUserStore();
      const accountStore = useAccountStore();
      const themeStore = useThemeStore();
      const projectStore = useProjectStore();
      const trayStates = useTrayStates();
      const modals = useDesktopModalStore();
      
      // Set user data
      userStore.user = userData;
      userStore.isUserAuthenticated = isAuthenticated;
      
      // Initialize local stores
      setLoaderStatus('Loading account...');
      await accountStore.initialize();

      let projectDirectoryExists = '';
      if (!isWebMode) {
        const settingsStore = useSettingsStore();
        const commonStore = useCommonStore();
        const iconStore = useIconStore();
        try {
          const prefs = await SettingsService.GetStartupPreferences();
          themeStore.applyStartupPreferences(prefs);
          settingsStore.applyStartupPreferences(prefs);
          commonStore.applyStartupPreferences(prefs);
          iconStore.applyStartupPreferences(prefs);
          projectStore.applyStartupPreferences(prefs);
          projectDirectoryExists = prefs?.project_directory || '';
        } catch (error) {
          console.warn('Failed to load startup preferences, falling back:', error);
          await themeStore.initializeTheme();
          await commonStore.initializePreferences();
          projectDirectoryExists = await SettingsService.GetProjectDirectory();
        }
      } else {
        const entitlementStore = useEntitlementStore();
        await entitlementStore.fetchEntitlements();
        setLoaderStatus('Applying theme...');
        await themeStore.initializeTheme();
        await useCommonStore().initializePreferences();
      }

      let hasCachedStudios = false;
      if (!isWebMode) {
        hasCachedStudios = await projectStore.loadCachedStudios();
      } else {
        setLoaderStatus('Loading studios...');
        await projectStore.loadStudios();
        projectDirectoryExists = await SettingsService.GetProjectDirectory();
      }
      
      // Load projects if directory exists
      if (projectDirectoryExists && (!isWebMode ? hasCachedStudios : true)) {
        setLoaderStatus('Loading projects...');
        await projectStore.loadProjects(projectStore.switchSeq, { awaitRefresh: isWebMode });
        trayStates.refreshData();
      } else if (!projectDirectoryExists && !isWebMode) {
        modals.setModalVisibility('dirOnboardModal', true);
      }
      
      storesInitialized = true;

      // Check for an associated file that was opened before the frontend was ready.
      if (!isWebMode) {
        try {
          const pendingFile = await AppService.GetPendingOpenFile();
          if (pendingFile && pendingFile.toLowerCase().endsWith('.clx')) {
            const settingsStore = useSettingsStore();
            settingsStore.pendingExtensionPackagePath = pendingFile;
            settingsStore.pendingTab = 'extensions';
            useStageStore().setStageVisibility('settings', true);
          } else if (pendingFile) {
            const fileInfo = await ProjectService.InspectClusttaFile(pendingFile);
            if (fileInfo && fileInfo.valid) {
              await projectStore.openClusttaFile(fileInfo);
            }
          }
        } catch (error) {
          console.error('Failed to open pending associated file:', error);
        }

        // Check for a deep link URL that was received before the frontend was ready
        try {
          const pendingDeepLink = await AppService.GetPendingDeepLink();
          if (pendingDeepLink) {
            emitter.emit('handle-deep-link', pendingDeepLink);
          }
        } catch (error) {
          console.error('Failed to process pending deep link:', error);
        }

        runDesktopBackgroundSync({ projectDirectoryExists, hasCachedStudios });
      }
    } catch (error) {
      console.error('Failed to initialize stores:', error);
    }
    markStartup('router-ready');
  }

  next();
});

// Mark stores as initialized (call after manual login/signup)
export const markStoresInitialized = () => {
  storesInitialized = true;
};

// Reset initialization flag on logout
export const resetStoreInitialization = () => {
  storesInitialized = false;
};

export default router;
