import { defineStore } from "pinia";
import { UserService, AuthService } from "@/services";
import { useProjectStore } from "./projects";
import { PROJECT_PERMISSIONS } from "@/lib/apiCapabilities";

const projectManagementPermissions = new Set([
  "manage_collection_types",
  "manage_asset_types",
  "manage_dependency_types",
  "manage_statuses",
  "manage_tags",
  "manage_workflows",
  "manage_integrations",
  "manage_project_settings",
  "manage_roles",
]);

export const useUserStore = defineStore("users", {
  state: () => ({
    user: null,
    users: [],
    users_index: {},
    roles: [],
    isUserAuthenticated: false,
    selectedUser: null,
    selectedRole: null,
    pendingVerification: {
      email: '',
      password: ''
    },
  }),
  getters: {
    getProjectCollaborators: (state) => {
      return state.users;
    },
    getUserAuthentication: (state) => {
      return state.isUserAuthenticated;
    },
    getProjectRoles: (state) => {
      return state.roles;
    },
    getRolesNames: (state) => {
      return state.roles.map((obj) => obj.name);
    },
    getSelectedUser: (state) => {
      return state.selectedUser;
    },
    getUser: (state) => {
      return state.user;
    },
  },
  actions: {
    getUserData(userId) {
      let user = this.users.find((user) => user.id === userId);
      return user;
    },
     async fetchUserData(userId) {
      let user
        try {
          user = await UserService.FetchUserById(userId);
          if (user && user.photo) {
            user.photo = "data:image/png;base64," + user.photo;
          }
        } catch (error) {
          console.error("Failed to fetch user from global server:", error);
          return null;
        }
      return user;
    },
    selectUser(userId) {
      let user = this.users.find((user) => user.id === userId);
      this.selectedUser = user;
    },
    userProfileColor(uuid) {
      if (!uuid) return '#cccccc'; // Default gray color for undefined/null
      const parts = uuid.split("-");
      const hexCode = parts[0];
      const rgbHex = hexCode.length > 6 ? hexCode.substring(0, 6) : hexCode;
      const paddedHex = rgbHex.padEnd(6, '0');
      return '#' + paddedHex;

    },
    userProfilePhoto(userId) {
      let user = this.users.find((user) => user.id === userId);
      return user?.photo;
    },
    canDo(action) {
      if (!this.user) {
        return false;
      }
      if (
        projectManagementPermissions.has(action) &&
        !useProjectStore().supportsCapability(PROJECT_PERMISSIONS)
      ) {
        return false;
      }
      if (this.user.role) {
        return this.user.role[action];
      } else {
        return false;
      }
    },
    async reloadCurrentUser() {
      const projectStore = useProjectStore();
      if (!projectStore.activeProject?.uri || !this.user?.id) return;

      const user = await UserService.GetUser(projectStore.activeProject.uri, this.user.id);
      if (!user?.id) return;
      if (user.photo) {
        user.photo = "data:image/png;base64," + user.photo;
      }
      this.user = user;

      const userIndex = this.users.findIndex(projectUser => projectUser.id === user.id);
      if (userIndex !== -1) {
        this.users[userIndex] = user;
      }
    },
    async reloadUsers() {
      const projectStore = useProjectStore();
      if (!projectStore.activeProject?.uri) return;
      
      let user = this.user;
      this.users = await UserService.GetUsers(projectStore.activeProject?.uri);
      for (let i = 0; i < this.users.length; i++) {
        if (this.users[i].photo) {
          this.users[i].photo = "data:image/png;base64," + this.users[i].photo;
        }
      }
      if (user?.id) {
        const foundUser = this.getUserData(user.id);
        if (foundUser) {
          this.user = foundUser;
        }
      }
      let roles = await UserService.GetRoles(projectStore.activeProject.uri);
      this.roles = roles;
      this.rebuildUsersIndex();
    },
    async rebuildUsersIndex() {
      let userIndex = {};
      for (let i = 0; i < this.users.length; i++) {
        userIndex[this.users[i].id] = i;
      }
      this.users_index = userIndex;
    },
    // Set pending verification data
    setPendingVerification(email, password) {
      this.pendingVerification = { email, password };
    },
    // Clear pending verification data
    clearPendingVerification() {
      this.pendingVerification = { email: '', password: '' };
    },
    // Logout user
    async logout() {
      try {
        await AuthService.Logout();
      } catch (error) {
        console.error('Logout API call failed:', error);
      }
      // Clear user data regardless of API result
      this.user = null;
      this.isUserAuthenticated = false;
      this.users = [];
      this.users_index = {};
      this.roles = [];
      this.selectedUser = null;
      this.selectedRole = null;
    },
  },
});
