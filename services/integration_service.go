package services

import (
	"clustta/internal/auth_service"
	"clustta/internal/constants"
	error_service "clustta/internal/error_service"
	"clustta/internal/extensions"
	"clustta/internal/integrations"
	"clustta/internal/repository"
	"clustta/internal/repository/models"
	"clustta/internal/settings"
	"clustta/internal/utils"
	"clustta/output"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	assetDirectoryPlaceholder = "<Asset>"
	allEntityType             = "all"
	assetEntityType           = "asset"
	defaultMappingStyle       = "lowercase"
	categoryMetadataKey       = "category"
)

var nonHierarchyPlaceholders = map[string]struct{}{
	"<OutputName>":        {},
	"<AssetType>":         {},
	"<TemplateExtension>": {},
	"<CollectionType>":    {},
	"<Category>":          {},
}

var legacyHierarchyEntityTypes = map[string]struct{}{
	"edit":     {},
	"episode":  {},
	"folder":   {},
	"scene":    {},
	"sequence": {},
	"shot":     {},
}

// IntegrationService handles provider-neutral external integration operations.
// Exposed to frontend via Wails bindings.
type IntegrationService struct {
}

type externalEntityURLResolver interface {
	GetExternalEntityURL(token, apiURL, projectID, entityID, parentID, parentType string) (string, error)
}

// AssetIntegrationDetails describes the integration link for an asset's current type.
type AssetIntegrationDetails struct {
	Enabled         bool   `json:"enabled"`
	Mapped          bool   `json:"mapped"`
	IntegrationID   string `json:"integration_id"`
	IntegrationName string `json:"integration_name"`
	IntegrationIcon string `json:"integration_icon,omitempty"`
	ExternalURL     string `json:"external_url"`
}

// GetAvailableIntegrations returns all registered integrations.
// Each integration contains id, name, description, and auth requirements.
func (s *IntegrationService) GetAvailableIntegrations() []integrations.IntegrationInfo {
	return integrations.GetAllInfo()
}

// Authenticate authenticates with an external integration.
// Returns auth result with user info and token on success.
func (s *IntegrationService) Authenticate(integrationId string, credentials map[string]string) (integrations.AuthResult, error) {
	integration, err := integrations.Get(integrationId)
	if err != nil {
		return integrations.AuthResult{}, err
	}
	return integration.Authenticate(credentials)
}

// GetLinkedIntegration returns the integration linked to a project.
// Returns empty struct if no integration is linked.
func (s *IntegrationService) GetLinkedIntegration(projectPath string) (models.IntegrationProject, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.IntegrationProject{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return models.IntegrationProject{}, err
	}
	defer tx.Rollback()

	return repository.GetIntegrationProject(tx)
}

// GetAssetIntegrationDetails returns the mapping matching the asset's current type.
func (s *IntegrationService) GetAssetIntegrationDetails(projectPath, assetID string) (AssetIntegrationDetails, error) {
	details := AssetIntegrationDetails{}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return details, err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return details, err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return details, nil
	}
	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return details, err
	}

	info := integration.GetInfo()
	details.Enabled = integrationProject.Enabled
	details.IntegrationID = integrationProject.IntegrationId
	details.IntegrationName = integration.Name()
	details.IntegrationIcon = info.Icon

	mapping, err := s.selectAssetMappingForCurrentType(tx, assetID)
	if err != nil {
		return details, nil
	}

	parentType := ""
	parentMapping, parentErr := repository.GetCollectionMappingByExternalId(
		tx,
		integrationProject.IntegrationId,
		mapping.ExternalParentId,
	)
	if parentErr == nil {
		parentType = parentMapping.ExternalType
	}

	details.Mapped = true
	if resolver, supported := integration.(externalEntityURLResolver); supported {
		token := ""
		if credential, credentialErr := settings.GetIntegrationCredential(integrationProject.IntegrationId); credentialErr != nil {
			log.Printf("integration details: credentials unavailable for %s: %v", integrationProject.IntegrationId, credentialErr)
		} else {
			token = credential.AccessToken
		}
		rawURL, urlErr := resolver.GetExternalEntityURL(
			token,
			integrationProject.ApiUrl,
			integrationProject.ExternalProjectId,
			mapping.ExternalId,
			mapping.ExternalParentId,
			parentType,
		)
		if urlErr != nil {
			log.Printf("integration details: external URL unavailable for %s: %v", integrationProject.IntegrationId, urlErr)
		} else {
			details.ExternalURL = sanitizeExternalURL(rawURL)
		}
	}
	return details, nil
}

// UnlinkAsset removes all integration mappings for an asset.
func (s *IntegrationService) UnlinkAsset(projectPath, assetID string) error {
	return s.UnlinkAssets(projectPath, []string{assetID})
}

// UnlinkAssets removes all integration mappings for the selected assets.
func (s *IntegrationService) UnlinkAssets(projectPath string, assetIDs []string) error {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()

	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	seen := make(map[string]struct{})
	for _, assetID := range assetIDs {
		assetID = strings.TrimSpace(assetID)
		if _, exists := seen[assetID]; assetID == "" || exists {
			continue
		}
		seen[assetID] = struct{}{}
		if err := repository.DeleteAssetMappingsByAssetID(tx, assetID); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func sanitizeExternalURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ""
	}
	return parsed.String()
}

func supportsStatusMapping(info integrations.IntegrationInfo) bool {
	return info.Mapping == nil || info.Mapping.Capabilities.StatusMapping
}

// GetExternalProjects fetches available projects from an external integration.
// Requires valid token for the integration.
func (s *IntegrationService) GetExternalProjects(integrationId, token, apiUrl string) ([]integrations.ExternalProject, error) {
	integration, err := integrations.Get(integrationId)
	if err != nil {
		return nil, err
	}
	return integration.GetProjects(token, apiUrl)
}

// LinkProject links a Clustta project to an external project.
// Returns error if project already has an integration.
func (s *IntegrationService) LinkProject(projectPath, integrationId, externalProjectId, externalProjectName, apiUrl, syncOptions, userId string) (models.IntegrationProject, error) {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return models.IntegrationProject{}, err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return models.IntegrationProject{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return models.IntegrationProject{}, err
	}
	defer tx.Rollback()

	linkedAt := time.Now().UTC().Format(time.RFC3339)
	integration, err := repository.CreateIntegrationProject(
		tx,
		"",
		integrationId,
		externalProjectId,
		externalProjectName,
		apiUrl,
		syncOptions,
		userId,
		linkedAt,
	)
	if err != nil {
		return models.IntegrationProject{}, err
	}

	err = tx.Commit()
	if err != nil {
		return models.IntegrationProject{}, err
	}
	return integration, nil
}

// UnlinkProject removes the integration link and its project mappings.
// User-scoped credentials remain available to other linked projects.
func (s *IntegrationService) UnlinkProject(projectPath string) error {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	integration, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return err
	}

	err = repository.DeleteIntegrationProject(tx, integration.Id)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetSyncPreview fetches the external hierarchy and reconciles project mappings.
// Items are classified for creation, linking, repair, update, or no action.
func (s *IntegrationService) GetSyncPreview(projectPath, token string) (integrations.SyncPreview, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return integrations.SyncPreview{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return integrations.SyncPreview{}, err
	}
	defer tx.Rollback()

	// Get linked integration
	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return integrations.SyncPreview{}, errors.New("no integration linked to this project")
	}

	// Get integration client
	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return integrations.SyncPreview{}, err
	}

	// Load type mappings from sync_options
	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}
	if syncOptions.CollectionTypeMappings == nil {
		syncOptions.CollectionTypeMappings = make(map[string]integrations.TypeMapping)
	}
	if syncOptions.AssetTypeMappings == nil {
		syncOptions.AssetTypeMappings = make(map[string]integrations.TypeMapping)
	}

	syncOptions.DirectoryStructure = withDefaultDirectoryPaths(syncOptions.DirectoryStructure, integration.GetInfo().Mapping)

	// Fetch external hierarchy
	externalCollections, err := integration.GetProjectCollections(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return integrations.SyncPreview{}, err
	}

	externalAssets, err := integration.GetProjectAssets(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return integrations.SyncPreview{}, err
	}

	// Get existing mappings
	existingCollections, err := repository.GetCollectionMappings(tx, integrationProject.IntegrationId)
	if err != nil {
		return integrations.SyncPreview{}, err
	}
	existingAssets, err := repository.GetAssetMappings(tx, integrationProject.IntegrationId)
	if err != nil {
		return integrations.SyncPreview{}, err
	}

	// Load templates for extension lookup
	templates, err := repository.GetTemplates(tx, false)
	if err != nil {
		return integrations.SyncPreview{}, err
	}
	templateByID := make(map[string]models.Template)
	for _, t := range templates {
		templateByID[t.Id] = t
	}

	// Build collection ID → collection map for path building
	collectionByID := make(map[string]integrations.ExternalCollection)
	for _, e := range externalCollections {
		collectionByID[e.ID] = e
	}

	// Build full paths for all external collections using DirectoryStructure templates
	collectionPaths := make(map[string]string) // external ID → full path
	for _, collection := range externalCollections {
		path := resolveCollectionPath(collection, collectionByID, syncOptions.DirectoryStructure)
		collectionPaths[collection.ID] = path
	}
	externalCollections, excludedCollections := filterExternalCollections(
		externalCollections,
		collectionByID,
		syncOptions.DirectoryStructure,
	)
	includedCollectionIDs := make(map[string]struct{}, len(externalCollections))
	for _, collection := range externalCollections {
		includedCollectionIDs[collection.ID] = struct{}{}
	}
	includedAssets := make([]integrations.ExternalAsset, 0, len(externalAssets))
	excludedAssets := make([]integrations.ExternalAsset, 0)
	for _, asset := range externalAssets {
		parentCollection, hasParent := collectionByID[asset.ParentID]
		parentIsMapped := hasParent && findMatchingPathConfig(
			collectionEntityType(parentCollection),
			syncOptions.DirectoryStructure,
		) != nil
		if _, included := includedCollectionIDs[asset.ParentID]; included && (parentIsMapped || syncOptions.DirectoryStructure.IncludeUnmappedEntities) {
			includedAssets = append(includedAssets, asset)
			continue
		}
		excludedAssets = append(excludedAssets, asset)
	}
	externalAssets = includedAssets
	reconciliation := reconcileMappings(
		externalCollections,
		collectionPaths,
		externalAssets,
		existingCollections,
		existingAssets,
	)

	// Build the full sync preview.
	preview := integrations.SyncPreview{
		IntegrationID: integrationProject.IntegrationId,
		Collections:   []integrations.SyncCollection{},
		Assets:        []integrations.SyncAsset{},
		MissingTypes:  []integrations.MissingType{},
	}

	// Track missing types
	missingCollectionTypes := make(map[string]bool)
	missingAssetTypes := make(map[string]bool)

	// Process every collection so the preview can distinguish create, link, and no-op rows.
	for _, collection := range externalCollections {
		// Skip virtual folder collections (asset type containers) - they're only for path building
		if strings.HasPrefix(collection.ID, "asset-type-") {
			continue
		}

		fullPath := collectionPaths[collection.ID]
		action := "create"
		collectionID := ""
		mappingID := ""
		mappingStatus := ""
		if mapping, exists := reconciliation.collectionMappings[collection.ID]; exists {
			mappingStatus = reconciliation.collectionStatuses[collection.ID]
			action = mappingAction(mappingStatus)
			collectionID = mapping.CollectionId
			mappingID = mapping.Id
		} else if existingCollection, lookupErr := repository.GetCollectionByPath(tx, fullPath); lookupErr == nil && existingCollection.Id != "" {
			action = "link"
			collectionID = existingCollection.Id
			issue, found := reconciliation.consumeUniqueIssue(
				"collection",
				collectionID,
				collection.Type,
			)
			if found {
				action = "relink"
				mappingID = issue.mappingID
				mappingStatus = mappingStatusRepairable
				reconciliation.collectionStatuses[collection.ID] = mappingStatusRepairable
			}
		}

		// Get type mapping
		typeMapping, hasMaping := syncOptions.CollectionTypeMappings[collection.Type]
		collectionTypeName := ""
		collectionTypeIcon := ""
		if hasMaping {
			collectionTypeName = typeMapping.ClustttaName
			collectionTypeIcon = typeMapping.ClustttaIcon
		} else if action == "create" {
			collectionTypeName = collection.Type
			collectionTypeIcon = "folder"
			// Track missing type
			missingCollectionTypes[collection.Type] = true
		}

		preview.Collections = append(preview.Collections, integrations.SyncCollection{
			TempID:             collection.ID,
			ExternalID:         collection.ID,
			ExternalType:       collection.Type,
			ExternalName:       collection.Name,
			ExternalParentID:   collection.ParentID,
			ExternalPath:       fullPath,
			CollectionPath:     fullPath,
			Action:             action,
			MappingID:          mappingID,
			ObsoleteMappingIDs: reconciliation.obsoleteCollectionMappingIDs[collection.ID],
			MappingStatus:      mappingStatus,
			CollectionID:       collectionID,
			CollectionTypeName: collectionTypeName,
			CollectionTypeIcon: collectionTypeIcon,
			Selected:           action != "skip",
		})
	}

	// Process enabled task outputs and retain all resulting action states in the preview.
	for _, asset := range externalAssets {
		parentCollection, hasParentCollection := collectionByID[asset.ParentID]
		if hasParentCollection && !isTaskOutputEnabled(parentCollection, asset, syncOptions.DirectoryStructure) {
			continue
		}

		// Get parent collection path
		parentPath := ""
		if hasParentCollection {
			parentPath = collectionPaths[parentCollection.ID]
		}

		// Get template mapping
		templateID := ""
		templateExtension := ""
		if syncOptions.AssetTypeTemplates != nil {
			if tmplID, ok := syncOptions.AssetTypeTemplates[asset.AssetTypeID]; ok {
				templateID = tmplID
				if tmpl, exists := templateByID[tmplID]; exists {
					templateExtension = tmpl.Extension
				}
			}
		}
		if hasParentCollection {
			parentPath = resolveAssetParentPathFromTemplate(parentPath, parentCollection, asset, collectionByID, syncOptions.DirectoryStructure, templateExtension)
		}

		assetName := asset.Name
		if hasParentCollection {
			assetName = resolveAssetNameFromTemplate(assetName, parentCollection, asset, collectionByID, syncOptions.DirectoryStructure, templateExtension)
		}

		action := "create"
		assetID := ""
		mappingID := ""
		mappingStatus := ""
		if mapping, exists := reconciliation.assetMappings[asset.ID]; exists {
			mappingStatus = reconciliation.assetStatuses[asset.ID]
			if mappingStatus == mappingStatusLinked && mapping.ExternalName != assetName {
				mappingStatus = mappingStatusChanged
				reconciliation.assetStatuses[asset.ID] = mappingStatusChanged
			}
			action = mappingAction(mappingStatus)
			assetID = mapping.AssetId
			mappingID = mapping.Id
		} else if parentPath != "" {
			parentCollection, err := repository.GetCollectionByPath(tx, parentPath)
			if err == nil && parentCollection.Id != "" {
				existingAsset, err := repository.GetAssetByName(tx, assetName, parentCollection.Id, templateExtension)
				if err == nil && existingAsset.Id != "" {
					action = "link"
					assetID = existingAsset.Id
					issue, found := reconciliation.consumeUniqueIssue(
						"asset",
						assetID,
						asset.AssetType,
					)
					if found {
						action = "relink"
						mappingID = issue.mappingID
						mappingStatus = mappingStatusRepairable
						reconciliation.assetStatuses[asset.ID] = mappingStatusRepairable
					}
				}
			}
		}

		// Get type mapping
		typeMapping, hasMapping := syncOptions.AssetTypeMappings[asset.AssetType]
		assetTypeName := ""
		assetTypeIcon := ""
		if hasMapping {
			assetTypeName = typeMapping.ClustttaName
			assetTypeIcon = typeMapping.ClustttaIcon
		} else if asset.AssetType != "" && action == "create" {
			assetTypeName = asset.AssetType
			assetTypeIcon = "generic"
			// Track missing type
			missingAssetTypes[asset.AssetType] = true
		}

		preview.Assets = append(preview.Assets, integrations.SyncAsset{
			TempID:             asset.ID,
			ExternalID:         asset.ID,
			ExternalName:       assetName,
			ExternalParentID:   asset.ParentID,
			ExternalType:       asset.AssetType,
			ExternalTypeID:     asset.AssetTypeID,
			ExternalStatus:     asset.Status,
			ExternalAssignees:  asset.Assignees,
			ExternalMetadata:   asset.Metadata,
			CollectionPath:     parentPath,
			Action:             action,
			MappingID:          mappingID,
			ObsoleteMappingIDs: reconciliation.obsoleteAssetMappingIDs[asset.ID],
			MappingStatus:      mappingStatus,
			AssetID:            assetID,
			AssetTypeName:      assetTypeName,
			AssetTypeIcon:      assetTypeIcon,
			Selected:           action != "skip",
			TemplateID:         templateID,
			TemplateExtension:  templateExtension,
		})
	}
	applyMappingIssueStatuses(&preview, reconciliation.issues)

	// Build missing types list
	collectionIcons := constants.CollectionTypeIcons
	assetIcons := constants.AssetTypeIcons

	i := 0
	for typeName := range missingCollectionTypes {
		preview.MissingTypes = append(preview.MissingTypes, integrations.MissingType{
			ExternalName:  typeName,
			ExternalID:    typeName,
			TypeCategory:  "collection",
			SuggestedName: strings.ToLower(strings.TrimSpace(typeName)),
			SuggestedIcon: collectionIcons[i%len(collectionIcons)],
		})
		i++
	}

	j := 0
	for typeName := range missingAssetTypes {
		preview.MissingTypes = append(preview.MissingTypes, integrations.MissingType{
			ExternalName:  typeName,
			ExternalID:    typeName,
			TypeCategory:  "asset",
			SuggestedName: strings.ToLower(strings.TrimSpace(typeName)),
			SuggestedIcon: assetIcons[j%len(assetIcons)],
		})
		j++
	}

	// Build summary
	preview.Summary = integrations.SyncPreviewSummary{
		TotalCollections:    len(preview.Collections),
		TotalAssets:         len(preview.Assets),
		CollectionsToCreate: countCollectionActions(preview.Collections, "create"),
		CollectionsToLink:   countCollectionActions(preview.Collections, "link"),
		AssetsToCreate:      countAssetActions(preview.Assets, "create"),
		AssetsToLink:        countAssetActions(preview.Assets, "link"),
		LinkedMappings:      countMappingStatuses(reconciliation, mappingStatusLinked),
		ChangedMappings:     countMappingStatuses(reconciliation, mappingStatusChanged),
		RepairableMappings:  countMappingStatuses(reconciliation, mappingStatusRepairable),
		MissingMappings:     countMappingIssues(reconciliation.issues, mappingStatusMissing),
		AmbiguousMappings:   countMappingIssues(reconciliation.issues, mappingStatusAmbiguous),
		ExcludedCollections: countImportableCollections(excludedCollections),
		ExcludedAssets:      len(excludedAssets),
	}

	// Generate unified PreviewItems from collections and assets
	preview.PreviewItems = buildPreviewItems(preview.Collections, preview.Assets)

	return preview, nil
}

func filterExternalCollections(collections []integrations.ExternalCollection, collectionByID map[string]integrations.ExternalCollection, directoryStructure integrations.DirectoryStructure) ([]integrations.ExternalCollection, []integrations.ExternalCollection) {
	includedIDs := make(map[string]struct{})
	for _, collection := range collections {
		matched := findMatchingPathConfig(collectionEntityType(collection), directoryStructure) != nil
		if matched || directoryStructure.IncludeUnmappedEntities {
			includedIDs[collection.ID] = struct{}{}
		}
	}

	for collectionID := range includedIDs {
		current, exists := collectionByID[collectionID]
		for exists && current.ParentID != "" {
			parent, hasParent := collectionByID[current.ParentID]
			if !hasParent {
				break
			}
			includedIDs[parent.ID] = struct{}{}
			current = parent
			exists = true
		}
	}

	included := make([]integrations.ExternalCollection, 0, len(includedIDs))
	excluded := make([]integrations.ExternalCollection, 0)
	for _, collection := range collections {
		if _, ok := includedIDs[collection.ID]; ok {
			included = append(included, collection)
			continue
		}
		excluded = append(excluded, collection)
	}
	return included, excluded
}

func countImportableCollections(collections []integrations.ExternalCollection) int {
	count := 0
	for _, collection := range collections {
		if !strings.HasPrefix(collection.ID, "asset-type-") {
			count++
		}
	}
	return count
}

func withDefaultDirectoryPaths(directoryStructure integrations.DirectoryStructure, mapping *extensions.MappingSpec) integrations.DirectoryStructure {
	if directoryStructure.Paths != nil || mapping == nil || len(mapping.Presets) == 0 {
		return directoryStructure
	}

	preset := mapping.Presets[0]
	for _, candidate := range mapping.Presets {
		if candidate.ID == mapping.DefaultPreset {
			preset = candidate
			break
		}
	}

	style := mapping.DefaultStyle
	if style == "" {
		style = defaultMappingStyle
	}

	paths := make(map[string]interface{}, len(preset.Templates))
	for _, tmpl := range preset.Templates {
		icon := tmpl.Icon
		if icon == "" {
			icon = "folder"
		}
		paths[tmpl.ID] = map[string]interface{}{
			"name":        tmpl.Name,
			"icon":        icon,
			"entity_type": tmpl.EntityType,
			"template":    tmpl.Template,
		}
	}

	return integrations.DirectoryStructure{
		Preset: preset.ID,
		Style:  style,
		Paths:  paths,
	}
}

// resolveCollectionPath resolves the path for an collection using DirectoryStructure templates.
// Falls back to raw hierarchy path if no matching template is found.
func resolveCollectionPath(collection integrations.ExternalCollection, collectionByID map[string]integrations.ExternalCollection, dirStructure integrations.DirectoryStructure) string {
	// Find matching template based on collection type
	template := findMatchingTemplate(collectionEntityType(collection), dirStructure)
	if template == "" {
		// No matching template - use raw hierarchy
		fallback := buildExternalCollectionPath(collection, collectionByID)
		return normalizeCollectionPath(fallback)
	}

	// Resolve template variables
	resolved := resolveTemplateVariables(template, collection, collectionByID, dirStructure.Style)
	return normalizeCollectionPath(resolved)
}

// resolveAssetNameFromTemplate returns the filename stem implied by the asset directory template.
func resolveAssetNameFromTemplate(fallback string, parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, collectionByID map[string]integrations.ExternalCollection, dirStructure integrations.DirectoryStructure, templateExtension string) string {
	template := findMatchingTemplate(collectionEntityType(parentCollection), dirStructure)
	if template == "" {
		return fallback
	}

	resolved := resolveAssetTemplateVariables(template, parentCollection, asset, collectionByID, dirStructure, templateExtension)
	resolved = strings.Trim(strings.TrimSpace(resolved), "/")
	if resolved == "" {
		return fallback
	}

	segments := strings.Split(resolved, "/")
	fileName := strings.TrimSpace(segments[len(segments)-1])
	if fileName == "" || strings.Contains(fileName, "<") {
		return fallback
	}

	if templateExtension != "" && strings.HasSuffix(fileName, templateExtension) {
		fileName = strings.TrimSuffix(fileName, templateExtension)
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" {
		return fallback
	}

	return fileName
}

func resolveAssetParentPathFromTemplate(fallback string, parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, collectionByID map[string]integrations.ExternalCollection, dirStructure integrations.DirectoryStructure, templateExtension string) string {
	template := findMatchingTemplate(collectionEntityType(parentCollection), dirStructure)
	if template == "" || !hasFilenameSegment(template) {
		return fallback
	}

	resolved := resolveAssetTemplateVariables(template, parentCollection, asset, collectionByID, dirStructure, templateExtension)
	resolved = strings.Trim(removeUnresolvedPathSegments(resolved), "/")
	lastSeparator := strings.LastIndex(resolved, "/")
	if lastSeparator < 0 {
		return fallback
	}

	parentPath := strings.TrimSpace(resolved[:lastSeparator])
	if parentPath == "" {
		return fallback
	}
	return normalizeCollectionPath(parentPath)
}

func hasFilenameSegment(template string) bool {
	segments := strings.Split(strings.Trim(template, "/"), "/")
	if len(segments) == 0 {
		return false
	}
	filenameSegment := segments[len(segments)-1]
	filenameVariables := []string{"<OutputName>", "<AssetType>", "<TemplateExtension>"}
	for _, variable := range filenameVariables {
		if strings.Contains(filenameSegment, variable) {
			return true
		}
	}
	return false
}

// normalizeCollectionPath ensures the path has leading/trailing slashes.
// Example: "Episodes/EP01/Sequences" -> "/Episodes/EP01/Sequences/"
func normalizeCollectionPath(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	normalizedSegments := make([]string, 0, len(segments))
	for _, segment := range segments {
		segment = strings.TrimSpace(segment)
		if segment != "" {
			normalizedSegments = append(normalizedSegments, segment)
		}
	}
	if len(normalizedSegments) == 0 {
		return "/"
	}
	return "/" + strings.Join(normalizedSegments, "/") + "/"
}

// findMatchingTemplate finds a template that matches the given collection type.
// Templates match based on the variable names they contain.
// Uses frontend format: <Episode>, <Sequence>, <Shot>, <Asset>, <CollectionType>
func findMatchingTemplate(collectionType string, dirStructure integrations.DirectoryStructure) string {
	config := findMatchingPathConfig(collectionType, dirStructure)
	if config == nil {
		return ""
	}
	if tmpl, ok := config["template"].(string); ok {
		return tmpl
	}
	return ""
}

func sortedPathKeys(paths map[string]interface{}) []string {
	keys := make([]string, 0, len(paths))
	for key := range paths {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func pathConfigEntityType(data map[string]interface{}) string {
	entityType, ok := data["entity_type"].(string)
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(entityType))
}

func collectionEntityType(collection integrations.ExternalCollection) string {
	entityType := strings.TrimSpace(collection.EntityType)
	if entityType != "" {
		return strings.ToLower(entityType)
	}
	return strings.ToLower(strings.TrimSpace(collection.Type))
}

func placeholderForEntityType(entityType string) string {
	trimmed := strings.TrimSpace(entityType)
	if trimmed == "" {
		return ""
	}
	return "<" + strings.ToUpper(trimmed[:1]) + strings.ToLower(trimmed[1:]) + ">"
}

func countTrailingHierarchyPlaceholders(tmpl, matchedVar string) int {
	idx := strings.Index(tmpl, matchedVar)
	if idx == -1 {
		return 0
	}
	rest := tmpl[idx+len(matchedVar):]
	seen := make(map[string]struct{})
	for i := 0; i < len(rest); {
		start := strings.IndexByte(rest[i:], '<')
		if start == -1 {
			break
		}
		end := strings.IndexByte(rest[i+start:], '>')
		if end == -1 {
			break
		}
		token := rest[i+start : i+start+end+1]
		i += start + end + 1
		if token == matchedVar {
			continue
		}
		if _, nonHierarchy := nonHierarchyPlaceholders[token]; nonHierarchy {
			continue
		}
		seen[token] = struct{}{}
	}
	return len(seen)
}

func findBestTemplateByPlaceholder(keys []string, paths map[string]interface{}, varName string) map[string]interface{} {
	if varName == "" {
		return nil
	}
	var bestData map[string]interface{}
	bestScore := 0
	for _, key := range keys {
		data, ok := paths[key].(map[string]interface{})
		if !ok {
			continue
		}
		tmpl, ok := data["template"].(string)
		if !ok || !strings.Contains(tmpl, varName) {
			continue
		}
		score := countTrailingHierarchyPlaceholders(tmpl, varName)
		if bestData == nil || score < bestScore {
			bestData = data
			bestScore = score
		}
	}
	return bestData
}

// findMatchingPathConfig finds the configured path entry that applies to the collection type.
func findMatchingPathConfig(collectionType string, dirStructure integrations.DirectoryStructure) map[string]interface{} {
	if len(dirStructure.Paths) == 0 {
		return nil
	}

	collectionTypeLower := strings.ToLower(strings.TrimSpace(collectionType))
	keys := sortedPathKeys(dirStructure.Paths)

	// Step A: explicit entity_type match or direct key lookup (deterministic order).
	if collectionTypeLower != "" && collectionTypeLower != allEntityType {
		for _, key := range keys {
			if data, ok := dirStructure.Paths[key].(map[string]interface{}); ok {
				if pathConfigEntityType(data) == collectionTypeLower {
					return data
				}
			}
		}

		if pathData, exists := dirStructure.Paths[collectionTypeLower]; exists {
			if data, ok := pathData.(map[string]interface{}); ok {
				entityType := pathConfigEntityType(data)
				if entityType == "" || entityType == allEntityType || entityType == collectionTypeLower {
					return data
				}
			}
		}
	}
	for _, key := range keys {
		if data, ok := dirStructure.Paths[key].(map[string]interface{}); ok {
			if pathConfigEntityType(data) == allEntityType {
				return data
			}
		}
	}

	// Step B: specificity fallback matching the collection type's own placeholder (e.g. <Episode>, <Scene>).
	if match := findBestTemplateByPlaceholder(keys, dirStructure.Paths, placeholderForEntityType(collectionTypeLower)); match != nil {
		return match
	}

	if collectionTypeLower != assetEntityType {
		if _, hierarchyType := legacyHierarchyEntityTypes[collectionTypeLower]; hierarchyType {
			return nil
		}
	}

	// Step C: generic asset fallback for asset collections.
	for _, key := range keys {
		if data, ok := dirStructure.Paths[key].(map[string]interface{}); ok {
			if pathConfigEntityType(data) == assetEntityType {
				return data
			}
		}
	}
	return findBestTemplateByPlaceholder(keys, dirStructure.Paths, assetDirectoryPlaceholder)
}

// resolveTemplateVariables resolves variables in a template path.
// The template is truncated at the collection's level to avoid unresolved variables.
func resolveTemplateVariables(template string, collection integrations.ExternalCollection, collectionByID map[string]integrations.ExternalCollection, style string) string {
	ownPlaceholder := placeholderForEntityType(collectionEntityType(collection))
	hasOwnPlaceholder := ownPlaceholder != "" && strings.Contains(template, ownPlaceholder)

	if hasOwnPlaceholder {
		idx := strings.Index(template, ownPlaceholder)
		template = template[:idx+len(ownPlaceholder)]
	} else if idx := strings.Index(template, assetDirectoryPlaceholder); idx != -1 {
		template = template[:idx+len(assetDirectoryPlaceholder)]
	}

	result := template
	hierarchy := buildCollectionHierarchy(collection, collectionByID)
	for _, e := range hierarchy {
		if varName := placeholderForEntityType(collectionEntityType(e)); varName != "" {
			result = strings.ReplaceAll(result, varName, applyNamingStyle(e.Name, style))
		}
	}

	result = strings.ReplaceAll(result, assetDirectoryPlaceholder, applyNamingStyle(collection.Name, style))
	result = strings.ReplaceAll(result, "<CollectionType>", applyNamingStyle(collection.Type, style))
	result = replaceCategoryVariable(result, collection, style)

	return removeUnresolvedPathSegments(result)
}

// resolveAssetTemplateVariables resolves the full asset template, including filename placeholders.
func resolveAssetTemplateVariables(template string, parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, collectionByID map[string]integrations.ExternalCollection, dirStructure integrations.DirectoryStructure, templateExtension string) string {
	result := template
	style := dirStructure.Style

	hierarchy := buildCollectionHierarchy(parentCollection, collectionByID)
	for _, e := range hierarchy {
		if varName := placeholderForEntityType(collectionEntityType(e)); varName != "" {
			result = strings.ReplaceAll(result, varName, applyNamingStyle(e.Name, style))
		}
	}

	result = strings.ReplaceAll(result, assetDirectoryPlaceholder, applyNamingStyle(parentCollection.Name, style))
	result = strings.ReplaceAll(result, "<CollectionType>", applyNamingStyle(parentCollection.Type, style))
	result = replaceCategoryVariable(result, parentCollection, style)
	assetType := asset.AssetType
	if assetType == "" {
		assetType = asset.Name
	}
	result = strings.ReplaceAll(result, "<AssetType>", applyNamingStyle(assetType, style))
	outputName := resolveTaskOutputName(parentCollection, asset, collectionByID, dirStructure, templateExtension)
	if outputName == "" {
		outputName = assetType
	}
	result = strings.ReplaceAll(result, "<OutputName>", applyNamingStyle(outputName, style))
	result = strings.ReplaceAll(result, "<TemplateExtension>", templateExtension)

	return result
}

// resolveTaskOutputName resolves the per-task output filename segment from the matching directory mapping.
// If no explicit task output is configured, it falls back to the task/asset type.
func resolveTaskOutputName(parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, collectionByID map[string]integrations.ExternalCollection, dirStructure integrations.DirectoryStructure, templateExtension string) string {
	config := findMatchingPathConfig(collectionEntityType(parentCollection), dirStructure)
	if config == nil {
		return fallbackAssetTaskType(asset)
	}

	outputTemplate := ""
	if rawOutputs, ok := config["task_outputs"]; ok {
		outputs := normalizeStringMap(rawOutputs)
		taskKeys := []string{asset.AssetType, asset.AssetTypeID, asset.Name}
		for _, key := range taskKeys {
			if key == "" {
				continue
			}
			if value, exists := outputs[key]; exists {
				outputTemplate = value
				break
			}
			if value, exists := outputs[strings.ToLower(key)]; exists {
				outputTemplate = value
				break
			}
		}
	}
	if strings.TrimSpace(outputTemplate) == "" {
		return fallbackAssetTaskType(asset)
	}

	resolved := resolveAssetTemplateVariablesWithoutOutput(outputTemplate, parentCollection, asset, collectionByID, dirStructure.Style, templateExtension)
	resolved = strings.TrimSpace(resolved)
	if resolved == "" {
		return fallbackAssetTaskType(asset)
	}
	return resolved
}

func fallbackAssetTaskType(asset integrations.ExternalAsset) string {
	if asset.AssetType != "" {
		return asset.AssetType
	}
	return asset.Name
}

func normalizeStringMap(raw interface{}) map[string]string {
	result := make(map[string]string)
	switch value := raw.(type) {
	case map[string]string:
		for k, v := range value {
			result[k] = v
			result[strings.ToLower(k)] = v
		}
	case map[string]interface{}:
		for k, v := range value {
			if s, ok := v.(string); ok {
				result[k] = s
				result[strings.ToLower(k)] = s
			}
		}
	}
	return result
}

func isTaskOutputEnabled(parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, dirStructure integrations.DirectoryStructure) bool {
	config := findMatchingPathConfig(collectionEntityType(parentCollection), dirStructure)
	if config == nil {
		return true
	}
	rawSelection, exists := config["task_output_enabled"]
	if !exists {
		return true
	}
	selection := normalizeBoolMap(rawSelection)
	for _, key := range []string{asset.AssetType, asset.AssetTypeID, asset.Name} {
		if enabled, found := selection[strings.ToLower(strings.TrimSpace(key))]; found {
			return enabled
		}
	}
	return true
}

func normalizeBoolMap(raw interface{}) map[string]bool {
	result := make(map[string]bool)
	switch value := raw.(type) {
	case map[string]bool:
		for key, enabled := range value {
			result[strings.ToLower(key)] = enabled
		}
	case map[string]interface{}:
		for key, rawEnabled := range value {
			if enabled, ok := rawEnabled.(bool); ok {
				result[strings.ToLower(key)] = enabled
			}
		}
	}
	return result
}

func countCollectionActions(collections []integrations.SyncCollection, action string) int {
	count := 0
	for _, collection := range collections {
		if collection.Action == action {
			count++
		}
	}
	return count
}

func countAssetActions(assets []integrations.SyncAsset, action string) int {
	count := 0
	for _, asset := range assets {
		if asset.Action == action {
			count++
		}
	}
	return count
}

func resolveAssetTemplateVariablesWithoutOutput(template string, parentCollection integrations.ExternalCollection, asset integrations.ExternalAsset, collectionByID map[string]integrations.ExternalCollection, style, templateExtension string) string {
	result := template

	hierarchy := buildCollectionHierarchy(parentCollection, collectionByID)
	for _, e := range hierarchy {
		if varName := placeholderForEntityType(e.Type); varName != "" {
			result = strings.ReplaceAll(result, varName, applyNamingStyle(e.Name, style))
		}
	}

	result = strings.ReplaceAll(result, assetDirectoryPlaceholder, applyNamingStyle(parentCollection.Name, style))
	result = strings.ReplaceAll(result, "<CollectionType>", applyNamingStyle(parentCollection.Type, style))
	result = replaceCategoryVariable(result, parentCollection, style)
	assetType := fallbackAssetTaskType(asset)
	result = strings.ReplaceAll(result, "<AssetType>", applyNamingStyle(assetType, style))
	result = strings.ReplaceAll(result, "<TemplateExtension>", templateExtension)

	return result
}

func replaceCategoryVariable(template string, collection integrations.ExternalCollection, style string) string {
	for key, rawValue := range collection.Metadata {
		if !strings.EqualFold(strings.TrimSpace(key), categoryMetadataKey) {
			continue
		}
		category := metadataText(rawValue)
		if category == "" {
			return template
		}
		return strings.ReplaceAll(template, "<Category>", applyNamingStyle(category, style))
	}
	return template
}

func metadataText(rawValue interface{}) string {
	switch value := rawValue.(type) {
	case string:
		return strings.TrimSpace(value)
	case []string:
		for _, item := range value {
			if text := strings.TrimSpace(item); text != "" {
				return text
			}
		}
	case []interface{}:
		for _, item := range value {
			if text := metadataText(item); text != "" {
				return text
			}
		}
	case map[string]interface{}:
		for _, key := range []string{"name", "label", "value"} {
			if text := metadataText(value[key]); text != "" {
				return text
			}
		}
	}
	return ""
}

func removeUnresolvedPathSegments(path string) string {
	segments := strings.Split(path, "/")
	cleanedSegments := make([]string, 0, len(segments))
	for _, segment := range segments {
		if !strings.Contains(segment, "<") {
			cleanedSegments = append(cleanedSegments, segment)
		}
	}
	return strings.Join(cleanedSegments, "/")
}

// buildCollectionHierarchy returns the collection and all its ancestors from leaf to root.
func buildCollectionHierarchy(collection integrations.ExternalCollection, collectionByID map[string]integrations.ExternalCollection) []integrations.ExternalCollection {
	var hierarchy []integrations.ExternalCollection
	current := collection

	for {
		hierarchy = append(hierarchy, current)
		if current.ParentID == "" {
			break
		}
		parent, exists := collectionByID[current.ParentID]
		if !exists {
			break
		}
		current = parent
	}

	return hierarchy
}

// applyNamingStyle applies the configured naming style to a string.
func applyNamingStyle(name, style string) string {
	name = strings.TrimSpace(name)
	switch style {
	case "lowercase":
		return strings.ToLower(name)
	case "uppercase":
		return strings.ToUpper(name)
	case "kebab-case":
		// Convert spaces and underscores to hyphens, lowercase
		result := strings.ReplaceAll(name, " ", "-")
		result = strings.ReplaceAll(result, "_", "-")
		return strings.ToLower(result)
	case "capitalize":
		// Capitalize first letter of each word
		return strings.Title(strings.ToLower(name))
	default:
		return name
	}
}

// buildExternalCollectionPath builds the full path for an external collection.
func buildExternalCollectionPath(collection integrations.ExternalCollection, collectionByID map[string]integrations.ExternalCollection) string {
	var parts []string
	current := collection

	for {
		parts = append([]string{current.Name}, parts...)
		if current.ParentID == "" {
			break
		}
		parent, exists := collectionByID[current.ParentID]
		if !exists {
			break
		}
		current = parent
	}

	return strings.Join(parts, "/")
}

// buildPreviewItems generates a unified list of PreviewItems from collections and assets.
// It also creates virtual folder items for any path segments that don't have real items.
func buildPreviewItems(collections []integrations.SyncCollection, assets []integrations.SyncAsset) []integrations.PreviewItem {
	items := make([]integrations.PreviewItem, 0)
	pathToItem := make(map[string]bool) // Track which paths have real items
	allPaths := make(map[string]bool)   // Track all paths including parent segments

	// First pass: convert collections to PreviewItems and track paths
	for _, c := range collections {
		parentPath := getParentPath(c.CollectionPath)
		displayName := getPathSegmentName(c.CollectionPath)
		if displayName == "" {
			displayName = c.ExternalName
		}
		items = append(items, integrations.PreviewItem{
			ID:             c.ExternalID,
			Name:           displayName,
			ItemType:       "collection",
			CollectionPath: c.CollectionPath,
			ParentPath:     parentPath,
			ExternalID:     c.ExternalID,
			ExternalType:   c.ExternalType,
			ExternalName:   c.ExternalName,
			TypeName:       c.CollectionTypeName,
			TypeIcon:       c.CollectionTypeIcon,
			Action:         c.Action,
			MappingStatus:  c.MappingStatus,
			Selected:       c.Selected,
			IsVirtual:      false,
			HasChildren:    false, // Will be updated below
		})
		pathToItem[c.CollectionPath] = true
		allPaths[c.CollectionPath] = true

		// Track all parent paths
		addParentPaths(c.CollectionPath, allPaths)
	}

	// Second pass: convert assets to PreviewItems
	for _, a := range assets {
		// Assets use their parent's collection_path as their parent
		// Their own "path" is parent + /asset-{id}/
		assetPath := a.CollectionPath + "asset-" + a.ExternalID + "/"
		items = append(items, integrations.PreviewItem{
			ID:                a.ExternalID,
			Name:              a.ExternalName,
			ItemType:          "asset",
			CollectionPath:    assetPath,
			ParentPath:        a.CollectionPath,
			ExternalID:        a.ExternalID,
			ExternalType:      a.ExternalType,
			ExternalTypeID:    a.ExternalTypeID,
			ExternalName:      a.ExternalName,
			TypeName:          a.AssetTypeName,
			TypeIcon:          a.AssetTypeIcon,
			Action:            a.Action,
			MappingStatus:     a.MappingStatus,
			Selected:          a.Selected,
			IsVirtual:         false,
			HasChildren:       false,
			TemplateID:        a.TemplateID,
			TemplateExtension: a.TemplateExtension,
		})
		pathToItem[assetPath] = true // Mark asset path as having a real item
		allPaths[assetPath] = true

		// Track parent paths of the asset's collection
		addParentPaths(a.CollectionPath, allPaths)
	}

	// Third pass: create virtual folder items for path segments without real items
	virtualFolders := make([]integrations.PreviewItem, 0)
	for path := range allPaths {
		if pathToItem[path] {
			continue // Real item exists at this path
		}
		// This is a path segment that needs a virtual folder
		name := getPathSegmentName(path)
		if name == "" {
			continue // Root path, skip
		}
		parentPath := getParentPath(path)
		virtualFolders = append(virtualFolders, integrations.PreviewItem{
			ID:             "virtual-" + path,
			Name:           name,
			ItemType:       "virtual",
			CollectionPath: path,
			ParentPath:     parentPath,
			ExternalID:     "",
			ExternalType:   "folder",
			ExternalName:   name,
			TypeName:       "Folder",
			TypeIcon:       "folder",
			Action:         "virtual",
			Selected:       false,
			IsVirtual:      true,
			HasChildren:    true,
		})
	}
	items = append(items, virtualFolders...)

	// Fourth pass: update HasChildren flag for all items
	childCount := make(map[string]int)
	for _, item := range items {
		if item.ParentPath != "" && item.ParentPath != "/" {
			childCount[item.ParentPath]++
		}
	}
	for i := range items {
		if childCount[items[i].CollectionPath] > 0 {
			items[i].HasChildren = true
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		leftName := strings.ToLower(items[i].Name)
		rightName := strings.ToLower(items[j].Name)
		if leftName == rightName {
			return items[i].CollectionPath < items[j].CollectionPath
		}
		return leftName < rightName
	})

	return items
}

// addParentPaths adds all parent path segments to the map.
func addParentPaths(path string, allPaths map[string]bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	currentPath := "/"
	for _, seg := range segments {
		if seg == "" {
			continue
		}
		currentPath = currentPath + seg + "/"
		allPaths[currentPath] = true
	}
}

// getParentPath returns the parent path of a collection_path.
// Example: "/episodes/ep01/seq01/" -> "/episodes/ep01/"
func getParentPath(path string) string {
	path = strings.TrimSuffix(path, "/")
	lastSlash := strings.LastIndex(path, "/")
	if lastSlash <= 0 {
		return "/"
	}
	return path[:lastSlash] + "/"
}

// getPathSegmentName returns the last segment name from a path.
// Example: "/episodes/ep01/" -> "ep01"
func getPathSegmentName(path string) string {
	path = strings.TrimSuffix(path, "/")
	lastSlash := strings.LastIndex(path, "/")
	if lastSlash == -1 {
		return path
	}
	return path[lastSlash+1:]
}

// ExecuteSync creates Clustta collections and assets from the provided sync preview data.
// Accepts collections and assets from frontend instead of re-fetching from integration.
// Creates all items - collections sorted by path depth (parents first), then assets with templates.
func (s *IntegrationService) ExecuteSync(projectPath string, collectionsJSON string, assetsJSON string) error {
	app := application.Get()

	// Get the currently signed-in user as the author for created assets
	user, err := auth_service.GetActiveUser()
	if err != nil {
		return errors.New("must be signed in to sync")
	}

	// Parse collections and assets from JSON
	var collections []integrations.SyncCollection
	var assets []integrations.SyncAsset

	if collectionsJSON != "" {
		if err := json.Unmarshal([]byte(collectionsJSON), &collections); err != nil {
			return errors.New("invalid collections data")
		}
	}
	if assetsJSON != "" {
		if err := json.Unmarshal([]byte(assetsJSON), &assets); err != nil {
			return errors.New("invalid assets data")
		}
	}

	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	projectUser, err := repository.GetUser(tx, user.Id)
	if err != nil {
		return err
	}
	role, err := repository.GetRole(tx, projectUser.RoleId)
	if err != nil {
		return err
	}
	if !role.ManageIntegrations {
		return errors.New("user does not have manage_integrations permission")
	}

	// Emit initial progress
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:   "Integration Sync",
		Message: "Preparing sync...",
	})

	// Get linked integration
	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return errors.New("no integration linked to this project")
	}

	// Count items to create for progress tracking
	collectionsToCreate := 0
	collectionsToLink := 0
	for _, c := range collections {
		if c.Action == "create" {
			if !role.CreateCollection {
				return errors.New("user does not have create_collection permission")
			}
			collectionsToCreate++
		} else if c.Action == "link" {
			collectionsToLink++
		} else if c.Action == "update" || c.Action == "relink" {
			collectionsToLink++
		}
	}
	assetsToCreate := 0
	assetsToLink := 0
	for _, a := range assets {
		if a.Action == "create" {
			if !role.CreateAsset {
				return errors.New("user does not have create_asset permission")
			}
			assetsToCreate++
		} else if a.Action == "link" {
			assetsToLink++
		} else if a.Action == "update" || a.Action == "relink" {
			assetsToLink++
		}
	}
	totalItems := collectionsToCreate + collectionsToLink + assetsToCreate + assetsToLink

	// Load current sync options
	syncOptions := integrations.SyncOptions{}
	if integrationProject.SyncOptions != "" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}

	// Build preview struct for ensureTypesExist
	preview := integrations.SyncPreview{
		Collections: collections,
		Assets:      assets,
	}

	// Phase 0: Validate/auto-create types
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:   "Integration Sync",
		Message: "Validating types...",
	})

	syncOptionsModified, err := s.ensureTypesExist(tx, preview, &syncOptions, role)
	if err != nil {
		return err
	}

	// Phase 1: Create collections (sorted by path depth - parents first)
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:   "Integration Sync",
		Message: "Creating collections...",
		Total:   totalItems,
	})

	collectionMap, err := s.createCollectionsWithProgress(tx, collections, &syncOptions, app, totalItems)
	if err != nil {
		return err
	}
	if err := ensureAssetParentCollections(tx, assets, role.CreateCollection); err != nil {
		return err
	}

	// Phase 2: Create assets with templates
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:   "Integration Sync",
		Message: "Creating assets...",
		Current: collectionsToCreate,
		Total:   totalItems,
	})

	inboundStatusMappings := buildInboundStatusMappings(syncOptions.StatusMappings)
	assetMap, err := s.createAssetsWithProgress(tx, assets, &syncOptions, inboundStatusMappings, app, collectionsToCreate, totalItems, user.Id)
	if err != nil {
		return err
	}

	syncedAt := time.Now().UTC().Format(time.RFC3339)

	// Phase 3: Create mappings for collections
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:      "Integration Sync",
		Message:    "Creating mappings...",
		Percentage: 90.0,
	})

	for _, coll := range collections {
		if coll.Action == "update" || coll.Action == "relink" {
			if coll.MappingID == "" {
				return errors.New("mapping ID is required to update a collection mapping")
			}
			existingMapping, mappingErr := repository.GetCollectionMapping(tx, coll.MappingID)
			if mappingErr != nil {
				return mappingErr
			}
			if existingMapping.IntegrationId != integrationProject.IntegrationId || existingMapping.CollectionId != coll.CollectionID {
				return errors.New("collection mapping does not match the linked integration")
			}
			if err := deleteObsoleteCollectionMappings(
				tx,
				coll.ObsoleteMappingIDs,
				integrationProject.IntegrationId,
				coll.CollectionID,
				coll.MappingID,
			); err != nil {
				return err
			}
			err = repository.UpdateCollectionMapping(tx, coll.MappingID, map[string]interface{}{
				"external_id":        coll.ExternalID,
				"external_type":      coll.ExternalType,
				"external_name":      coll.ExternalName,
				"external_parent_id": coll.ExternalParentID,
				"external_path":      coll.ExternalPath,
				"synced_at":          syncedAt,
			})
			if err != nil {
				return err
			}
			continue
		}
		if coll.Action != "create" && coll.Action != "link" {
			continue
		}
		collectionID := coll.CollectionID
		if coll.Action == "create" {
			collectionID = collectionMap[coll.ExternalID]
		}
		if collectionID == "" {
			continue
		}

		mappingID := uuid.New().String()
		_, err = repository.CreateCollectionMapping(
			tx,
			mappingID,
			integrationProject.IntegrationId,
			coll.ExternalID,
			coll.ExternalType,
			coll.ExternalName,
			coll.ExternalParentID,
			coll.CollectionPath,
			"{}",
			collectionID,
			syncedAt,
		)
		if err != nil {
			return err
		}
	}

	// Phase 3b: Create mappings for assets
	for _, asset := range assets {
		assigneesJSON, marshalErr := json.Marshal(asset.ExternalAssignees)
		if marshalErr != nil {
			return marshalErr
		}
		metadataJSON, marshalErr := json.Marshal(asset.ExternalMetadata)
		if marshalErr != nil {
			return marshalErr
		}
		if asset.Action == "update" || asset.Action == "relink" {
			if asset.MappingID == "" {
				return errors.New("mapping ID is required to update an asset mapping")
			}
			existingMapping, mappingErr := repository.GetAssetMapping(tx, asset.MappingID)
			if mappingErr != nil {
				return mappingErr
			}
			if existingMapping.IntegrationId != integrationProject.IntegrationId || existingMapping.AssetId != asset.AssetID {
				return errors.New("asset mapping does not match the linked integration")
			}
			if err := deleteObsoleteAssetMappings(
				tx,
				asset.ObsoleteMappingIDs,
				integrationProject.IntegrationId,
				asset.AssetID,
				asset.MappingID,
			); err != nil {
				return err
			}
			err = repository.UpdateAssetMapping(tx, asset.MappingID, map[string]interface{}{
				"external_id":        asset.ExternalID,
				"external_name":      asset.ExternalName,
				"external_parent_id": asset.ExternalParentID,
				"external_type":      asset.ExternalType,
				"external_status":    asset.ExternalStatus,
				"external_assignees": string(assigneesJSON),
				"external_metadata":  string(metadataJSON),
				"synced_at":          syncedAt,
			})
			if err != nil {
				return err
			}
			continue
		}
		if asset.Action != "create" && asset.Action != "link" {
			continue
		}
		assetID := asset.AssetID
		if asset.Action == "create" {
			assetID = assetMap[asset.ExternalID]
		}
		if assetID == "" {
			continue
		}

		mappingID := uuid.New().String()
		_, err = repository.CreateAssetMapping(
			tx,
			mappingID,
			integrationProject.IntegrationId,
			asset.ExternalID,
			asset.ExternalName,
			asset.ExternalParentID,
			asset.ExternalType,
			asset.ExternalStatus,
			string(assigneesJSON),
			string(metadataJSON),
			assetID,
			syncedAt,
		)
		if err != nil {
			return err
		}
	}

	// Phase 4: Save updated sync_options if types were auto-created
	if syncOptionsModified {
		syncOptionsJSON, err := json.Marshal(syncOptions)
		if err != nil {
			return err
		}
		err = repository.UpdateIntegrationProject(tx, integrationProject.Id, map[string]interface{}{
			"sync_options": string(syncOptionsJSON),
		})
		if err != nil {
			return err
		}
	}

	// Final progress
	app.Event.Emit("progress-update", output.ProgressReport{
		Title:      "Integration Sync",
		Message:    "Sync complete!",
		Percentage: 100.0,
		Current:    totalItems,
		Total:      totalItems,
	})

	return tx.Commit()
}

func deleteObsoleteCollectionMappings(
	tx *sqlx.Tx,
	mappingIDs []string,
	integrationID string,
	collectionID string,
	activeMappingID string,
) error {
	seen := make(map[string]bool)
	for _, mappingID := range mappingIDs {
		if mappingID == "" || mappingID == activeMappingID || seen[mappingID] {
			continue
		}
		seen[mappingID] = true
		mapping, err := repository.GetCollectionMapping(tx, mappingID)
		if err != nil {
			return err
		}
		if mapping.IntegrationId != integrationID || mapping.CollectionId != collectionID {
			return errors.New("obsolete collection mapping does not match the linked integration")
		}
		if err := repository.DeleteCollectionMapping(tx, mappingID); err != nil {
			return err
		}
	}
	return nil
}

func deleteObsoleteAssetMappings(
	tx *sqlx.Tx,
	mappingIDs []string,
	integrationID string,
	assetID string,
	activeMappingID string,
) error {
	seen := make(map[string]bool)
	for _, mappingID := range mappingIDs {
		if mappingID == "" || mappingID == activeMappingID || seen[mappingID] {
			continue
		}
		seen[mappingID] = true
		mapping, err := repository.GetAssetMapping(tx, mappingID)
		if err != nil {
			return err
		}
		if mapping.IntegrationId != integrationID || mapping.AssetId != assetID {
			return errors.New("obsolete asset mapping does not match the linked integration")
		}
		if err := repository.DeleteAssetMapping(tx, mappingID); err != nil {
			return err
		}
	}
	return nil
}

// Available icons for collection types
var collectionTypeIcons = constants.CollectionTypeIcons

// Available icons for asset types
var assetTypeIcons = constants.AssetTypeIcons

// ensureTypesExist validates that all required types exist, auto-creating if needed.
// Returns true if syncOptions was modified.
func (s *IntegrationService) ensureTypesExist(tx *sqlx.Tx, preview integrations.SyncPreview, syncOptions *integrations.SyncOptions, role models.Role) (bool, error) {
	modified := false

	// Ensure collection type mappings map exists
	if syncOptions.CollectionTypeMappings == nil {
		syncOptions.CollectionTypeMappings = make(map[string]integrations.TypeMapping)
	}

	// Ensure asset type mappings map exists
	if syncOptions.AssetTypeMappings == nil {
		syncOptions.AssetTypeMappings = make(map[string]integrations.TypeMapping)
	}

	// Build set of used icons from existing collection types
	existingCollectionTypes, err := repository.GetCollectionTypes(tx)
	if err != nil {
		return false, err
	}
	usedCollectionIcons := make(map[string]bool)
	for _, et := range existingCollectionTypes {
		if et.Icon != "" {
			usedCollectionIcons[et.Icon] = true
		}
	}

	// Build set of used icons from existing asset types
	existingAssetTypes, err := repository.GetAssetTypes(tx)
	if err != nil {
		return false, err
	}
	usedAssetIcons := make(map[string]bool)
	for _, tt := range existingAssetTypes {
		if tt.Icon != "" {
			usedAssetIcons[tt.Icon] = true
		}
	}

	// Helper to get next available icon
	getNextAvailableIcon := func(iconPool []string, usedIcons map[string]bool) string {
		for _, icon := range iconPool {
			if !usedIcons[icon] {
				return icon
			}
		}
		// All icons used, generate a unique fallback
		return "type-" + uuid.New().String()[:8]
	}

	// Check collection types
	for _, coll := range preview.Collections {
		if coll.Action != "create" {
			continue
		}

		mapping, exists := syncOptions.CollectionTypeMappings[coll.ExternalType]
		if !exists {
			if strings.TrimSpace(coll.ExternalType) == "" {
				continue
			}
			mapping = integrations.TypeMapping{
				ExternalName: coll.ExternalType,
				ExternalID:   coll.ExternalType,
				ClustttaName: coll.CollectionTypeName,
				ClustttaIcon: coll.CollectionTypeIcon,
			}
			if mapping.ClustttaName == "" {
				mapping.ClustttaName = coll.ExternalType
			}
			syncOptions.CollectionTypeMappings[coll.ExternalType] = mapping
			modified = true
		}
		if mapping.ClustttaName == "" {
			continue
		}

		// Has name but no ID - need to get or create the type
		if mapping.ClustttaTypeID == "" {
			// Try to find by name first (may already exist)
			existingType, err := repository.GetCollectionTypeByName(tx, mapping.ClustttaName)
			if err == nil {
				// Type exists, use its ID
				mapping.ClustttaTypeID = existingType.Id
				syncOptions.CollectionTypeMappings[coll.ExternalType] = mapping
				modified = true
				continue
			}

			// Need to create new type - get unique icon
			if !role.ManageCollectionTypes {
				return false, errors.New("user does not have manage_collection_types permission")
			}
			icon := getNextAvailableIcon(collectionTypeIcons, usedCollectionIcons)
			usedCollectionIcons[icon] = true

			collectionType, err := repository.CreateCollectionType(tx, "", mapping.ClustttaName, icon)
			if err != nil {
				return false, err
			}
			mapping.ClustttaTypeID = collectionType.Id
			syncOptions.CollectionTypeMappings[coll.ExternalType] = mapping
			modified = true
		}
	}

	// Check asset types
	for _, asset := range preview.Assets {
		if asset.Action != "create" {
			continue
		}

		mapping, exists := syncOptions.AssetTypeMappings[asset.ExternalType]
		if !exists {
			if strings.TrimSpace(asset.ExternalType) == "" {
				continue
			}
			mapping = integrations.TypeMapping{
				ExternalName: asset.ExternalType,
				ExternalID:   asset.ExternalTypeID,
				ClustttaName: asset.AssetTypeName,
				ClustttaIcon: asset.AssetTypeIcon,
			}
			if mapping.ClustttaName == "" {
				mapping.ClustttaName = asset.ExternalType
			}
			syncOptions.AssetTypeMappings[asset.ExternalType] = mapping
			modified = true
		}
		if mapping.ClustttaName == "" {
			continue
		}

		// Has name but no ID - need to get or create the type
		if mapping.ClustttaTypeID == "" {
			// Try to find by name first (may already exist)
			existingType, err := repository.GetAssetTypeByName(tx, mapping.ClustttaName)
			if err == nil {
				// Type exists, use its ID
				mapping.ClustttaTypeID = existingType.Id
				syncOptions.AssetTypeMappings[asset.ExternalType] = mapping
				modified = true
				continue
			}

			// Need to create new type - get unique icon
			if !role.ManageAssetTypes {
				return false, errors.New("user does not have manage_asset_types permission")
			}
			icon := getNextAvailableIcon(assetTypeIcons, usedAssetIcons)
			usedAssetIcons[icon] = true

			assetType, err := repository.CreateAssetType(tx, "", mapping.ClustttaName, icon)
			if err != nil {
				return false, err
			}
			mapping.ClustttaTypeID = assetType.Id
			syncOptions.AssetTypeMappings[asset.ExternalType] = mapping
			modified = true
		}
	}

	return modified, nil
}

// createCollectionsWithProgress creates collections and emits progress events grouped by type.
// Returns map of external_id -> created collection_id.
func (s *IntegrationService) createCollectionsWithProgress(tx *sqlx.Tx, collections []integrations.SyncCollection, syncOptions *integrations.SyncOptions, app *application.App, totalItems int) (map[string]string, error) {
	// Get generic type for intermediate folders
	genericType, err := repository.GetCollectionTypeByName(tx, "generic")
	if err != nil {
		return nil, errors.New("generic collection type not found")
	}

	// Phase 1: Create all missing intermediate path segments
	allPaths := make(map[string]bool)
	for _, coll := range collections {
		if coll.Action != "create" {
			continue
		}
		segments := strings.Split(strings.Trim(coll.CollectionPath, "/"), "/")
		currentPath := "/"
		for i := 0; i < len(segments)-1; i++ {
			currentPath = currentPath + segments[i] + "/"
			allPaths[currentPath] = true
		}
	}

	intermediatePaths := make([]string, 0, len(allPaths))
	for path := range allPaths {
		intermediatePaths = append(intermediatePaths, path)
	}
	sort.Slice(intermediatePaths, func(i, j int) bool {
		depthI := strings.Count(intermediatePaths[i], "/")
		depthJ := strings.Count(intermediatePaths[j], "/")
		return depthI < depthJ
	})

	for _, path := range intermediatePaths {
		existingCollection, err := repository.GetCollectionByPath(tx, path)
		if err == nil && existingCollection.Id != "" {
			continue
		}

		parentID := ""
		parentPath := getParentPath(path)
		if parentPath != "" && parentPath != "/" {
			parentCollection, err := repository.GetCollectionByPath(tx, parentPath)
			if err != nil || parentCollection.Id == "" {
				return nil, fmt.Errorf("cannot create collection %q: parent path %q was not resolved", path, parentPath)
			}
			parentID = parentCollection.Id
		}

		folderName := getPathSegmentName(path)
		newID := uuid.New().String()
		_, err = repository.CreateCollection(tx, newID, folderName, "", genericType.Id, parentID, "", false)
		if err != nil && err != error_service.ErrCollectionExists && err != error_service.ErrCollectionExistsInTrash {
			return nil, err
		}
	}

	// Phase 2: Group collections by type and sort by depth within each group
	typeGroups := make(map[string][]integrations.SyncCollection)
	for _, coll := range collections {
		if coll.Action != "create" {
			continue
		}
		typeGroups[coll.ExternalType] = append(typeGroups[coll.ExternalType], coll)
	}

	// Sort each group by path depth
	for typeName := range typeGroups {
		group := typeGroups[typeName]
		sort.Slice(group, func(i, j int) bool {
			depthI := strings.Count(group[i].CollectionPath, "/")
			depthJ := strings.Count(group[j].CollectionPath, "/")
			return depthI < depthJ
		})
		typeGroups[typeName] = group
	}

	result := make(map[string]string)
	currentItem := 0

	// Process each type group
	for typeName, group := range typeGroups {
		// Emit progress for this type group
		app.Event.Emit("progress-update", output.ProgressReport{
			Title:      "Integration Sync",
			Message:    "Creating " + typeName + "s...",
			Percentage: (float64(currentItem) / float64(totalItems)) * 50,
			Current:    currentItem,
			Total:      totalItems,
		})

		for _, coll := range group {
			currentItem++

			existingCollection, err := repository.GetCollectionByPath(tx, coll.CollectionPath)
			if err == nil && existingCollection.Id != "" {
				result[coll.ExternalID] = existingCollection.Id
				continue
			}

			parentID := ""
			parentPath := getParentPath(coll.CollectionPath)
			if parentPath != "" && parentPath != "/" {
				parentCollection, err := repository.GetCollectionByPath(tx, parentPath)
				if err != nil || parentCollection.Id == "" {
					return nil, fmt.Errorf("cannot create collection %q: parent path %q was not resolved", coll.CollectionPath, parentPath)
				}
				parentID = parentCollection.Id
			}

			collectionTypeID := ""
			if mapping, exists := syncOptions.CollectionTypeMappings[coll.ExternalType]; exists {
				collectionTypeID = mapping.ClustttaTypeID
			}
			if collectionTypeID == "" {
				collectionTypeID = genericType.Id
			}

			collectionName := getPathSegmentName(coll.CollectionPath)
			if collectionName == "" {
				collectionName = coll.ExternalName
			}

			newID := uuid.New().String()
			collection, err := repository.CreateCollection(tx, newID, collectionName, "", collectionTypeID, parentID, "", false)
			if err != nil {
				if err == error_service.ErrCollectionExists || err == error_service.ErrCollectionExistsInTrash {
					existingCollection, getErr := repository.GetCollectionByName(tx, collectionName, parentID)
					if getErr == nil {
						result[coll.ExternalID] = existingCollection.Id
						continue
					}
				}
				return nil, err
			}

			result[coll.ExternalID] = collection.Id
		}
	}

	return result, nil
}

func ensureAssetParentCollections(tx *sqlx.Tx, assets []integrations.SyncAsset, canCreateCollection bool) error {
	genericType, err := repository.GetCollectionTypeByName(tx, "generic")
	if err != nil {
		return errors.New("generic collection type not found")
	}

	paths := make(map[string]bool)
	for _, asset := range assets {
		if asset.Action != "create" {
			continue
		}
		segments := strings.Split(strings.Trim(asset.CollectionPath, "/"), "/")
		currentPath := "/"
		for _, segment := range segments {
			if segment == "" {
				continue
			}
			currentPath += segment + "/"
			paths[currentPath] = true
		}
	}

	sortedPaths := make([]string, 0, len(paths))
	for path := range paths {
		sortedPaths = append(sortedPaths, path)
	}
	sort.Slice(sortedPaths, func(i, j int) bool {
		leftDepth := strings.Count(sortedPaths[i], "/")
		rightDepth := strings.Count(sortedPaths[j], "/")
		if leftDepth == rightDepth {
			return sortedPaths[i] < sortedPaths[j]
		}
		return leftDepth < rightDepth
	})

	for _, path := range sortedPaths {
		if existingCollection, lookupErr := repository.GetCollectionByPath(tx, path); lookupErr == nil && existingCollection.Id != "" {
			continue
		}
		if !canCreateCollection {
			return errors.New("user does not have create_collection permission for missing asset parent collections")
		}

		parentID := ""
		parentPath := getParentPath(path)
		if parentPath != "" && parentPath != "/" {
			parentCollection, lookupErr := repository.GetCollectionByPath(tx, parentPath)
			if lookupErr != nil || parentCollection.Id == "" {
				return fmt.Errorf("cannot create asset parent %q: parent path %q was not resolved", path, parentPath)
			}
			parentID = parentCollection.Id
		}

		_, err = repository.CreateCollection(tx, uuid.New().String(), getPathSegmentName(path), "", genericType.Id, parentID, "", false)
		if err != nil && err != error_service.ErrCollectionExists && err != error_service.ErrCollectionExistsInTrash {
			return err
		}
	}
	return nil
}

// buildInboundStatusMappings reverses the configured outbound status mappings.
// Ambiguous external statuses are excluded so inbound sync does not pick an
// arbitrary local status when multiple local statuses map to the same external one.
func buildInboundStatusMappings(statusMappings map[string]string) map[string]string {
	inbound := make(map[string]string)
	ambiguous := make(map[string]bool)

	for localStatusID, externalStatusID := range statusMappings {
		localStatusID = strings.TrimSpace(localStatusID)
		externalStatusID = strings.TrimSpace(externalStatusID)
		if localStatusID == "" || externalStatusID == "" {
			continue
		}
		if existingLocalStatusID, exists := inbound[externalStatusID]; exists && existingLocalStatusID != localStatusID {
			delete(inbound, externalStatusID)
			ambiguous[externalStatusID] = true
			continue
		}
		if ambiguous[externalStatusID] {
			continue
		}
		inbound[externalStatusID] = localStatusID
	}

	return inbound
}

// createAssetsWithProgress creates assets with templates and emits progress events grouped by type.
// Returns map of external_id -> created asset_id.
func (s *IntegrationService) createAssetsWithProgress(tx *sqlx.Tx, assets []integrations.SyncAsset, syncOptions *integrations.SyncOptions, inboundStatusMappings map[string]string, app *application.App, startIndex int, totalItems int, userId string) (map[string]string, error) {
	// Group assets by type
	typeGroups := make(map[string][]integrations.SyncAsset)
	for _, asset := range assets {
		if asset.Action != "create" {
			continue
		}
		typeGroups[asset.ExternalType] = append(typeGroups[asset.ExternalType], asset)
	}

	result := make(map[string]string)
	currentItem := startIndex

	// Process each type group
	for typeName, group := range typeGroups {
		// Emit progress for this type group
		app.Event.Emit("progress-update", output.ProgressReport{
			Title:      "Integration Sync",
			Message:    "Creating " + typeName + " assets...",
			Percentage: 50.0 + (float64(currentItem-startIndex)/float64(totalItems-startIndex))*40,
			Current:    currentItem,
			Total:      totalItems,
		})

		for _, asset := range group {
			currentItem++

			if asset.TemplateID == "" {
				continue
			}

			parentID := ""
			if asset.CollectionPath != "" {
				parentCollection, err := repository.GetCollectionByPath(tx, asset.CollectionPath)
				if err != nil || parentCollection.Id == "" {
					return nil, fmt.Errorf("cannot create asset %q: collection path %q was not resolved", asset.ExternalName, asset.CollectionPath)
				}
				parentID = parentCollection.Id
			}

			assetTypeID := ""
			if mapping, exists := syncOptions.AssetTypeMappings[asset.ExternalType]; exists {
				assetTypeID = mapping.ClustttaTypeID
			}
			if assetTypeID == "" {
				genericType, err := repository.GetAssetTypeByName(tx, "generic")
				if err != nil {
					return nil, errors.New("generic asset type not found")
				}
				assetTypeID = genericType.Id
			}

			newID := uuid.New().String()
			checkpointGroupID := uuid.New().String()

			createdAsset, err := repository.CreateAsset(
				tx,
				newID,
				asset.ExternalName,
				assetTypeID,
				parentID,
				false,
				asset.TemplateID,
				"",
				"",
				[]string{},
				"",
				false,
				"",
				userId,
				"Synced from external integration",
				checkpointGroupID,
				nil,
			)
			if err != nil {
				if err == error_service.ErrAssetExists || err == error_service.ErrAssetExistsInTrash {
					template, _ := repository.GetTemplate(tx, asset.TemplateID)
					existingAsset, getErr := repository.GetAssetByName(tx, asset.ExternalName, parentID, template.Extension)
					if getErr == nil {
						result[asset.ExternalID] = existingAsset.Id
						continue
					}
				}
				return nil, err
			}

			if localStatusID, ok := inboundStatusMappings[strings.TrimSpace(asset.ExternalStatus)]; ok {
				if err := applyAssetActivity(tx, "integration", "Integration", []string{createdAsset.Id}, func() error { return repository.UpdateStatusOnly(tx, createdAsset.Id, localStatusID) }); err != nil {
					return nil, err
				}
			}

			result[asset.ExternalID] = createdAsset.Id
		}
	}

	return result, nil
}

// GetTypeMappings retrieves the type mappings from sync_options for a project.
// Returns empty SyncOptions if no mappings configured yet.
func (s *IntegrationService) GetTypeMappings(projectPath string) (integrations.SyncOptions, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return integrations.SyncOptions{}, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return integrations.SyncOptions{}, err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return integrations.SyncOptions{}, errors.New("no integration linked to this project")
	}

	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		if err := json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions); err != nil {
			// Return empty options if parse fails
			return integrations.SyncOptions{
				CollectionTypeMappings: make(map[string]integrations.TypeMapping),
				AssetTypeMappings:      make(map[string]integrations.TypeMapping),
			}, nil
		}
	}

	// Initialize maps if nil
	if syncOptions.CollectionTypeMappings == nil {
		syncOptions.CollectionTypeMappings = make(map[string]integrations.TypeMapping)
	}
	if syncOptions.AssetTypeMappings == nil {
		syncOptions.AssetTypeMappings = make(map[string]integrations.TypeMapping)
	}
	if syncOptions.AssetTypeTemplates == nil {
		syncOptions.AssetTypeTemplates = make(map[string]string)
	}

	return syncOptions, nil
}

// SaveTypeMappings saves type mappings to sync_options for a project.
func (s *IntegrationService) SaveTypeMappings(projectPath string, syncOptions integrations.SyncOptions) error {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return errors.New("no integration linked to this project")
	}

	syncOptionsJSON, err := json.Marshal(syncOptions)
	if err != nil {
		return err
	}

	err = repository.UpdateIntegrationProject(tx, integrationProject.Id, map[string]interface{}{
		"sync_options": string(syncOptionsJSON),
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetExternalTypes fetches collection and asset types from the external integration.
// Requires valid token and linked integration.
func (s *IntegrationService) GetExternalTypes(projectPath, token string) ([]integrations.ExternalTypeInfo, []integrations.ExternalTypeInfo, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return nil, nil, errors.New("no integration linked to this project")
	}

	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return nil, nil, err
	}

	collectionTypes, err := integration.GetCollectionTypes(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return nil, nil, err
	}

	assetTypes, err := integration.GetAssetTypes(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return nil, nil, err
	}

	return collectionTypes, assetTypes, nil
}

// GetMissingTypes compares external types with local Clustta types.
// Returns types that don't have a mapping in sync_options and don't exist in Clustta.
func (s *IntegrationService) GetMissingTypes(projectPath, token string) ([]integrations.MissingType, error) {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return nil, err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return nil, errors.New("no integration linked to this project")
	}

	// Get integration client
	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return nil, err
	}

	// Get current type mappings
	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}
	if syncOptions.CollectionTypeMappings == nil {
		syncOptions.CollectionTypeMappings = make(map[string]integrations.TypeMapping)
	}
	if syncOptions.AssetTypeMappings == nil {
		syncOptions.AssetTypeMappings = make(map[string]integrations.TypeMapping)
	}

	// Get local types
	localCollectionTypes, err := repository.GetCollectionTypes(tx)
	if err != nil {
		return nil, err
	}
	localAssetTypes, err := repository.GetAssetTypes(tx)
	if err != nil {
		return nil, err
	}

	// Build lookup maps for local types (by lowercase name)
	localCollectionTypeMap := make(map[string]models.CollectionType)
	for _, et := range localCollectionTypes {
		localCollectionTypeMap[strings.ToLower(et.Name)] = et
	}
	localAssetTypeMap := make(map[string]models.AssetType)
	for _, tt := range localAssetTypes {
		localAssetTypeMap[strings.ToLower(tt.Name)] = tt
	}

	// Get external types
	externalCollectionTypes, err := integration.GetCollectionTypes(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return nil, err
	}
	externalAssetTypes, err := integration.GetAssetTypes(token, integrationProject.ApiUrl, integrationProject.ExternalProjectId)
	if err != nil {
		return nil, err
	}

	missingTypes := []integrations.MissingType{}

	// Available icons for selection
	collectionIcons := constants.CollectionTypeIcons
	assetIcons := constants.AssetTypeIcons

	// Check collection types
	for i, et := range externalCollectionTypes {
		// Skip if already mapped
		if _, exists := syncOptions.CollectionTypeMappings[et.Name]; exists {
			continue
		}

		// Check if matching local type exists (case-insensitive)
		suggestedName := strings.ToLower(strings.TrimSpace(et.Name))
		if localType, exists := localCollectionTypeMap[suggestedName]; exists {
			// Auto-map to existing type
			syncOptions.CollectionTypeMappings[et.Name] = integrations.TypeMapping{
				ExternalName:   et.Name,
				ExternalID:     et.ID,
				ClustttaTypeID: localType.Id,
				ClustttaName:   localType.Name,
				ClustttaIcon:   localType.Icon,
			}
			continue
		}

		// Type is missing - add to list
		missingTypes = append(missingTypes, integrations.MissingType{
			ExternalName:  et.Name,
			ExternalID:    et.ID,
			TypeCategory:  "collection",
			SuggestedName: suggestedName,
			SuggestedIcon: collectionIcons[i%len(collectionIcons)],
		})
	}

	// Check asset types
	for i, tt := range externalAssetTypes {
		// Skip if already mapped
		if _, exists := syncOptions.AssetTypeMappings[tt.Name]; exists {
			continue
		}

		// Check if matching local type exists (case-insensitive)
		suggestedName := strings.ToLower(strings.TrimSpace(tt.Name))
		if localType, exists := localAssetTypeMap[suggestedName]; exists {
			// Auto-map to existing type
			syncOptions.AssetTypeMappings[tt.Name] = integrations.TypeMapping{
				ExternalName:   tt.Name,
				ExternalID:     tt.ID,
				ClustttaTypeID: localType.Id,
				ClustttaName:   localType.Name,
				ClustttaIcon:   localType.Icon,
			}
			continue
		}

		// Type is missing - add to list
		missingTypes = append(missingTypes, integrations.MissingType{
			ExternalName:  tt.Name,
			ExternalID:    tt.ID,
			TypeCategory:  "asset",
			SuggestedName: suggestedName,
			SuggestedIcon: assetIcons[i%len(assetIcons)],
		})
	}

	// Save auto-mapped types if any
	if len(syncOptions.CollectionTypeMappings) > 0 || len(syncOptions.AssetTypeMappings) > 0 {
		syncOptionsJSON, _ := json.Marshal(syncOptions)
		repository.UpdateIntegrationProject(tx, integrationProject.Id, map[string]interface{}{
			"sync_options": string(syncOptionsJSON),
		})
		tx.Commit()
	}

	return missingTypes, nil
}

// CreateMissingTypes creates collection and asset types in Clustta for missing external types.
// Updates sync_options with the new mappings.
func (s *IntegrationService) CreateMissingTypes(projectPath string, missingTypes []integrations.MissingType) error {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, role, err := activeAssetRole(tx)
	if err != nil {
		return err
	}
	if !role.ManageIntegrations {
		return errors.New("user does not have manage_integrations permission")
	}
	for _, missingType := range missingTypes {
		if missingType.TypeCategory == "collection" && !role.ManageCollectionTypes {
			return errors.New("user does not have manage_collection_types permission")
		}
		if missingType.TypeCategory == "asset" && !role.ManageAssetTypes {
			return errors.New("user does not have manage_asset_types permission")
		}
	}

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return errors.New("no integration linked to this project")
	}

	// Get current sync options
	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}
	if syncOptions.CollectionTypeMappings == nil {
		syncOptions.CollectionTypeMappings = make(map[string]integrations.TypeMapping)
	}
	if syncOptions.AssetTypeMappings == nil {
		syncOptions.AssetTypeMappings = make(map[string]integrations.TypeMapping)
	}

	// Create each missing type
	for _, mt := range missingTypes {
		if mt.TypeCategory == "collection" {
			// Create collection type
			collectionType, err := repository.GetOrCreateCollectionType(tx, mt.SuggestedName, mt.SuggestedIcon)
			if err != nil {
				return err
			}

			// Add to mappings
			syncOptions.CollectionTypeMappings[mt.ExternalName] = integrations.TypeMapping{
				ExternalName:   mt.ExternalName,
				ExternalID:     mt.ExternalID,
				ClustttaTypeID: collectionType.Id,
				ClustttaName:   collectionType.Name,
				ClustttaIcon:   collectionType.Icon,
			}
		} else if mt.TypeCategory == "asset" {
			// Create asset type
			assetType, err := repository.GetOrCreateAssetType(tx, mt.SuggestedName, mt.SuggestedIcon)
			if err != nil {
				return err
			}

			// Add to mappings
			syncOptions.AssetTypeMappings[mt.ExternalName] = integrations.TypeMapping{
				ExternalName:   mt.ExternalName,
				ExternalID:     mt.ExternalID,
				ClustttaTypeID: assetType.Id,
				ClustttaName:   assetType.Name,
				ClustttaIcon:   assetType.Icon,
			}
		}
	}

	// Save updated sync options
	syncOptionsJSON, err := json.Marshal(syncOptions)
	if err != nil {
		return err
	}

	err = repository.UpdateIntegrationProject(tx, integrationProject.Id, map[string]interface{}{
		"sync_options": string(syncOptionsJSON),
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetLocalTypes returns all collection and asset types from the project.
// Used by frontend to populate mapping dropdowns.
func (s *IntegrationService) GetLocalTypes(projectPath string) ([]models.CollectionType, []models.AssetType, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()

	collectionTypes, err := repository.GetCollectionTypes(tx)
	if err != nil {
		return nil, nil, err
	}

	assetTypes, err := repository.GetAssetTypes(tx)
	if err != nil {
		return nil, nil, err
	}

	return collectionTypes, assetTypes, nil
}

// GetExternalStatuses fetches task statuses from the external integration.
// Returns the list of available statuses for mapping.
func (s *IntegrationService) GetExternalStatuses(projectPath, token string) ([]integrations.ExternalStatusInfo, error) {
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return nil, err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return nil, errors.New("no integration linked to this project")
	}

	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return nil, err
	}

	return integration.GetTaskStatuses(
		token,
		integrationProject.ApiUrl,
		integrationProject.ExternalProjectId,
	)
}

// SaveStatusMappings saves status mappings to sync_options (Clustta status ID → external status ID).
func (s *IntegrationService) SaveStatusMappings(projectPath string, statusMappings map[string]string) error {
	if err := requireProjectPermissionForPath(projectPath, permissionManageIntegrations); err != nil {
		return err
	}
	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return err
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil {
		return errors.New("no integration linked to this project")
	}

	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}

	syncOptions.StatusMappings = statusMappings

	syncOptionsJSON, err := json.Marshal(syncOptions)
	if err != nil {
		return err
	}

	err = repository.UpdateIntegrationProject(tx, integrationProject.Id, map[string]interface{}{
		"sync_options": string(syncOptionsJSON),
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}

// pushReportedError marks a PushToIntegration failure for which the
// integration-push-failed event has already been emitted, so callers must not
// emit it again.
type pushReportedError struct{ err error }

func (e *pushReportedError) Error() string { return e.err.Error() }
func (e *pushReportedError) Unwrap() error { return e.err }

// IsPushFailureReported reports whether err came from PushToIntegration after it
// already emitted the integration-push-failed event.
func IsPushFailureReported(err error) bool {
	var reported *pushReportedError
	return errors.As(err, &reported)
}

// PushToIntegration pushes a checkpoint's preview and status to the linked external integration.
// Returns an error if the push fails. A nil error means the push completed (or was skipped).
func (s *IntegrationService) PushToIntegration(projectPath string, assetIds []string, checkpointId, previewPath, message string) error {
	app := application.Get()

	dbConn, err := utils.OpenDb(projectPath)
	if err != nil {
		return fmt.Errorf("failed to open db: %w", err)
	}
	defer dbConn.Close()
	tx, err := dbConn.Beginx()
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback()

	// Check if project has a linked integration
	integrationProject, err := repository.GetIntegrationProject(tx)
	if err != nil || !integrationProject.Enabled {
		return nil // No integration linked — not an error
	}

	// Load integration client
	integration, err := integrations.Get(integrationProject.IntegrationId)
	if err != nil {
		return fmt.Errorf("unknown integration %s: %w", integrationProject.IntegrationId, err)
	}

	// Load stored credentials
	cred, err := settings.GetIntegrationCredential(integrationProject.IntegrationId)
	if err != nil || cred.AccessToken == "" {
		return nil // Not authenticated — not an error
	}

	// Validate token is still valid
	valid, err := integration.ValidateToken(cred.AccessToken, integrationProject.ApiUrl)
	if err != nil || !valid {
		return fmt.Errorf("token invalid for %s", integrationProject.IntegrationId)
	}

	// Load sync options for status mappings
	var syncOptions integrations.SyncOptions
	if integrationProject.SyncOptions != "" && integrationProject.SyncOptions != "{}" {
		json.Unmarshal([]byte(integrationProject.SyncOptions), &syncOptions)
	}

	pushedCount := 0
	failedCount := 0
	var firstFailure error
	totalAssets := len(assetIds)
	showProgress := previewPath != ""
	integrationName := integration.Name()
	statusMappingSupported := supportsStatusMapping(integration.GetInfo())

	for i, assetId := range assetIds {

		// Look up integration mapping for this asset
		mapping, err := s.selectAssetMappingForCurrentType(tx, assetId)
		if err != nil {
			continue // Asset not mapped to integration — skip
		}

		// Resolve asset name and external status ID
		assetName := ""
		externalStatusId := ""
		asset, err := repository.GetAsset(tx, assetId)
		if err == nil {
			assetName = asset.Name
			if statusMappingSupported && syncOptions.StatusMappings != nil && asset.StatusId != "" {
				if sid, ok := syncOptions.StatusMappings[asset.StatusId]; ok {
					externalStatusId = sid
				}
			}
		}

		// Emit initial progress for this asset
		if showProgress {
			app.Event.Emit("progress-update", output.ProgressReport{
				Title:      "Uploading to " + integrationName,
				Message:    "Updating preview for " + assetName,
				Percentage: float64(i) / float64(totalAssets) * 100,
				Current:    i + 1,
				Total:      totalAssets + 1,
			})
		}

		// Resolve the version number of the checkpoint being previewed for this asset.
		// A checkpoint belongs to exactly one asset, so it only applies to its own asset.
		var checkpointVersion int64
		if checkpointId != "" {
			var row struct {
				AssetId       string `db:"asset_id"`
				VersionNumber int64  `db:"version_number"`
			}
			if cpErr := tx.Get(&row, "SELECT asset_id, version_number FROM asset_checkpoint WHERE id = ?", checkpointId); cpErr == nil && row.AssetId == assetId {
				checkpointVersion = row.VersionNumber
			}
		}

		// Upload preview if provided — includes status change in the same comment when mapped
		statusPushedWithPreview := false
		if previewPath != "" {
			var onProgress integrations.UploadProgressFunc
			if showProgress {
				onProgress = func(bytesSent, totalBytes int64) {
					pct := (float64(i) + float64(bytesSent)/float64(totalBytes)) / float64(totalAssets) * 100
					app.Event.Emit("progress-update", output.ProgressReport{
						Title:        "Uploading to " + integrationName,
						Message:      "Updating preview for " + assetName,
						Percentage:   pct,
						Current:      i + 1,
						Total:        totalAssets + 1,
						ExtraMessage: formatBytes(bytesSent) + " / " + formatBytes(totalBytes),
					})
				}
			}
			err = integration.UploadPreview(
				cred.AccessToken,
				integrationProject.ApiUrl,
				integrationProject.ExternalProjectId,
				mapping.ExternalId,
				checkpointId,
				checkpointVersion,
				previewPath,
				message,
				externalStatusId,
				onProgress,
			)
			if err != nil {
				log.Printf("integration push: preview upload failed for asset %s: %v", assetId, err)
				failedCount++
				if firstFailure == nil {
					firstFailure = err
				}
				continue
			}
			if externalStatusId != "" {
				statusPushedWithPreview = true
			}
		}

		// Push status update only if not already included in the preview comment
		if externalStatusId != "" && !statusPushedWithPreview {
			err = integration.UpdateAssetStatus(
				cred.AccessToken,
				integrationProject.ApiUrl,
				integrationProject.ExternalProjectId,
				mapping.ExternalId,
				externalStatusId,
			)
			if err != nil {
				log.Printf("integration push: status update failed for asset %s: %v", assetId, err)
			}
		}

		// Update last_pushed_checkpoint_id on the mapping
		if checkpointId != "" {
			repository.UpdateAssetMapping(tx, mapping.Id, map[string]interface{}{
				"last_pushed_checkpoint_id": checkpointId,
				"synced_at":                 time.Now().UTC().Format(time.RFC3339),
			})
		}

		pushedCount++
	}

	// Dismiss progress bar
	if showProgress {
		app.Event.Emit("progress-update", output.ProgressReport{
			Title: "Uploading to " + integrationName, Message: "complete", Percentage: 100, Current: totalAssets + 1, Total: totalAssets + 1,
		})
	}

	tx.Commit()

	// Emit completion event for UI feedback
	if pushedCount > 0 {
		app.Event.Emit("integration-push-complete", map[string]interface{}{
			"pushed":      pushedCount,
			"failed":      failedCount,
			"integration": integrationProject.IntegrationId,
		})
	}

	if failedCount > 0 {
		// Surface the first failure so the user sees the external system's reason.
		detail := ""
		if firstFailure != nil {
			detail = ": " + firstFailure.Error()
		}
		app.Event.Emit("integration-push-failed", map[string]interface{}{
			"failed":      failedCount,
			"integration": integrationProject.IntegrationId,
			"error":       fmt.Sprintf("%d asset(s) failed to push%s", failedCount, detail),
		})
		return &pushReportedError{err: fmt.Errorf("%d asset(s) failed to push to %s%s", failedCount, integrationProject.IntegrationId, detail)}
	}

	return nil
}

func (s *IntegrationService) selectAssetMappingForCurrentType(tx *sqlx.Tx, assetId string) (models.IntegrationAssetMapping, error) {
	mappings, err := repository.GetAssetMappingsByAssetId(tx, assetId)
	if err != nil {
		return models.IntegrationAssetMapping{}, err
	}

	asset, err := repository.GetAsset(tx, assetId)
	if err != nil {
		return mappings[0], nil
	}
	assetType, err := repository.GetAssetType(tx, asset.AssetTypeId)
	if err != nil {
		return mappings[0], nil
	}

	currentType := strings.ToLower(strings.TrimSpace(assetType.Name))
	return selectAssetMappingForType(mappings, currentType)
}

func selectAssetMappingForType(mappings []models.IntegrationAssetMapping, currentType string) (models.IntegrationAssetMapping, error) {
	if len(mappings) == 0 {
		return models.IntegrationAssetMapping{}, errors.New("asset mapping not found")
	}
	if len(mappings) == 1 {
		return mappings[0], nil
	}

	currentType = strings.ToLower(strings.TrimSpace(currentType))
	for _, mapping := range mappings {
		if strings.ToLower(strings.TrimSpace(mapping.ExternalType)) == currentType {
			return mapping, nil
		}
	}

	return models.IntegrationAssetMapping{}, errors.New("asset mapping not found for current asset type")
}

// formatBytes returns a human-readable byte size string.
func formatBytes(b int64) string {
	const mb = 1024 * 1024
	const kb = 1024
	switch {
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.0f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
