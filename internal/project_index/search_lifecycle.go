package projectindex

import (
	"clustta/internal/settings"
	"path/filepath"
	"sync"
)

var searchMutations struct {
	sync.Mutex
	paths map[string]int
}

var searchInvalidation struct {
	sync.Mutex
	handler func()
}

func SetPowerSearchInvalidationHandler(handler func()) {
	searchInvalidation.Lock()
	defer searchInvalidation.Unlock()
	searchInvalidation.handler = handler
}

func NotifyPowerSearchChanged() {
	searchInvalidation.Lock()
	handler := searchInvalidation.handler
	searchInvalidation.Unlock()
	if handler != nil {
		handler()
	}
}

// BeginSearchSourceMutation closes readers and excludes the source until the mutation finishes.
func BeginSearchSourceMutation(paths ...string) func() {
	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		canonical, err := canonicalPath(path)
		if err != nil {
			canonical = path
		}
		keys = append(keys, pathKey(canonical))
	}
	searchMutations.Lock()
	if searchMutations.paths == nil {
		searchMutations.paths = make(map[string]int)
	}
	for _, key := range keys {
		searchMutations.paths[key]++
	}
	searchMutations.Unlock()
	closeMutatingSearchConnections()
	return func() {
		searchMutations.Lock()
		for _, key := range keys {
			searchMutations.paths[key]--
			if searchMutations.paths[key] == 0 {
				delete(searchMutations.paths, key)
			}
		}
		searchMutations.Unlock()
		discoveryState.Lock()
		discoveryState.complete = false
		discoveryState.Unlock()
		NotifyPowerSearchChanged()
	}
}

// BeginSearchDirectoryMutation protects directories that contain project databases.
func BeginSearchDirectoryMutation(paths ...string) func() {
	personal, personalErr := settings.GetProjectDirectory()
	shared, sharedErr := settings.GetSharedProjectDirectory()
	if personalErr != nil || sharedErr != nil {
		return BeginSearchSourceMutation(paths...)
	}
	for _, path := range paths {
		canonical, err := canonicalPath(path)
		if err != nil {
			continue
		}
		for _, root := range []string{personal, shared} {
			if root == "" {
				continue
			}
			resolved, err := canonicalPath(root)
			if err == nil && (withinRoots(pathKey(canonical), []string{pathKey(resolved)}) ||
				withinRoots(pathKey(resolved), []string{pathKey(canonical)})) {
				return BeginSearchSourceMutation(paths...)
			}
		}
	}
	return func() {}
}

func closeMutatingSearchConnections() {
	searchState.Lock()
	defer searchState.Unlock()
	session := searchState.session
	if session == nil {
		return
	}
	session.work.Lock()
	defer session.work.Unlock()
	for key := range session.connections {
		if isSearchSourceMutating(key) {
			session.closeConnection(key)
		}
	}
}

func isSearchSourceMutating(path string) bool {
	searchMutations.Lock()
	defer searchMutations.Unlock()
	key := pathKey(filepath.Clean(path))
	for root := range searchMutations.paths {
		if withinRoots(key, []string{root}) {
			return true
		}
	}
	return false
}
