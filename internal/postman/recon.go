package postman

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// flexibleString handles JSON fields that can be either string or number
type flexibleString string

func (fs *flexibleString) UnmarshalJSON(data []byte) error {
	// Try to unmarshal as string first
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*fs = flexibleString(s)
		return nil
	}
	// Try as number
	var n float64
	if err := json.Unmarshal(data, &n); err == nil {
		*fs = flexibleString(strconv.FormatFloat(n, 'f', -1, 64))
		return nil
	}
	// Try as integer
	var i int64
	if err := json.Unmarshal(data, &i); err == nil {
		*fs = flexibleString(strconv.FormatInt(i, 10))
		return nil
	}
	return fmt.Errorf("unable to unmarshal to flexibleString: %s", string(data))
}

func (fs flexibleString) String() string {
	return string(fs)
}

type searchPayload struct {
	Service string     `json:"service"`
	Method  string     `json:"method"`
	Path    string     `json:"path"`
	Body    searchBody `json:"body"`
}

type searchBody struct {
	QueryIndices      []string     `json:"queryIndices"`
	QueryText         string       `json:"queryText"`
	Size              int          `json:"size"`
	From              int          `json:"from"`
	RequestOrigin     string       `json:"requestOrigin"`
	MergeEntities     bool         `json:"mergeEntities"`
	NonNestedRequests bool         `json:"nonNestedRequests"`
	Sort              []searchSort `json:"sort,omitempty"`
}

type searchSort struct {
	Field string `json:"field"`
	Order string `json:"order"`
}

// sortOptions defines the sort configurations to try for exposing more results.
// nil represents no sort (original behavior), which is always tried first.
var sortOptions = [][]searchSort{
	nil, // original behavior - no sort
	{{Field: "views", Order: "desc"}},
	{{Field: "views", Order: "asc"}},
	{{Field: "updatedAt", Order: "desc"}},
	{{Field: "updatedAt", Order: "asc"}},
}

type searchResponse struct {
	Data []searchItem   `json:"data"`
	Meta searchMetadata `json:"meta"`
}

type searchMetadata struct {
	QueryText string         `json:"queryText"`
	Total     map[string]int `json:"total"`
}

type searchItem struct {
	Document searchDocument `json:"document"`
}

type searchDocument struct {
	DocumentType    string               `json:"documentType"`
	EntityType      string               `json:"entityType"`
	PublisherHandle string               `json:"publisherHandle"`
	Workspaces      []searchWorkspaceRef `json:"workspaces"`
	Slug            string               `json:"slug"`
	PublicHandle    string               `json:"publicHandle"`
	ID              flexibleString       `json:"id"`
	CreatorID       flexibleString       `json:"creatorId"`
	Name            string               `json:"name"`
	Method          string               `json:"method"`
	URL             string               `json:"url"`
	Collection      searchCollection     `json:"collection"`
	WorkspaceName   string               `json:"workspaceName"`
}

type searchCollection struct {
	ID   flexibleString `json:"id"`
	Name string         `json:"name"`
}

type searchWorkspaceRef struct {
	Slug string `json:"slug"`
}

type workspaceLookupResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

type workspaceElementsResponse struct {
	Data struct {
		Elements struct {
			Environments []string `json:"environments"`
			Collections  []string `json:"collections"`
		} `json:"elements"`
	} `json:"data"`
}

// ReconData queries the search index for matching workspaces and teams.
// If total results >= 200, it will try multiple sort options to expose more unique requests.
func (s *Service) ReconData(ctx context.Context, query string, onlyRequests bool, aggressiveScanning bool, reporter StatusReporter) (ReconResult, error) {

	toSearch := []string{"collaboration.workspace", "runtime.collection", "runtime.request", "apinetwork.team"}

	if onlyRequests {
		toSearch = []string{"runtime.request"}
	}

	for _, searchType := range toSearch {
		infof(reporter, "reconciling type: %s", searchType)
		reportf(reporter, "searching with default sort...")

		// First pass with no sort to determine if we need multiple sort options
		initialTotal, err := s.searchData(ctx, query, searchType, nil, aggressiveScanning, reporter)
		if err != nil {
			warnf(reporter, "error searching for type %s: %s", searchType, err.Error())
			continue
		}

		// If we hit the 200 limit, try additional sort options to get more unique results
		if initialTotal >= 200 {
			infof(reporter, "API limit reached (%d results) - trying %d alternate sort methods to find more unique items", initialTotal, len(sortOptions)-1)

			for i, sortOpt := range sortOptions[1:] { // Skip first (nil) as we already did it
				infof(reporter, "trying alternate sort [%d/%d]: %s", i+1, len(sortOptions)-1, sortOptionName(sortOpt))
				beforeWorkspaces := len(s.workspaceMap)
				beforeTeams := len(s.teamMap)
				beforeRequests := len(s.requestMap)
				beforeCollections := len(s.collectionMap)

				_, err := s.searchData(ctx, query, searchType, sortOpt, aggressiveScanning, reporter)
				if err != nil {
					// Log as warning so it persists and continue with other sort options
					warnf(reporter, "sort '%s' failed: %v", sortOptionName(sortOpt), err)
					continue
				}

				newWorkspaces := len(s.workspaceMap) - beforeWorkspaces
				newTeams := len(s.teamMap) - beforeTeams
				newRequests := len(s.requestMap) - beforeRequests
				newCollections := len(s.collectionMap) - beforeCollections
				if newWorkspaces > 0 || newTeams > 0 || newRequests > 0 || newCollections > 0 {
					infof(reporter, "  └─ found +%d workspaces, +%d teams, +%d requests, +%d collections",
						newWorkspaces, newTeams, newRequests, newCollections)
				}
			}
		}
	}

	result := ReconResult{
		Workspaces:  make([]WorkspaceRef, 0, len(s.workspaceMap)),
		Teams:       make([]TeamRef, 0, len(s.teamMap)),
		Requests:    make([]RequestRef, 0, len(s.requestMap)),
		Collections: make([]CollectionRef, 0, len(s.collectionMap)),
	}

	for _, ws := range s.workspaceMap {
		trimmed := strings.TrimPrefix(ws.URL, "https://")
		if strings.Contains(trimmed, "//") {
			continue
		}
		result.Workspaces = append(result.Workspaces, ws)
	}
	for _, team := range s.teamMap {
		result.Teams = append(result.Teams, team)
	}
	for _, req := range s.requestMap {
		result.Requests = append(result.Requests, req)
	}

	for _, col := range s.collectionMap {
		result.Collections = append(result.Collections, col)
	}

	sort.Slice(result.Workspaces, func(i, j int) bool {
		return result.Workspaces[i].URL < result.Workspaces[j].URL
	})
	sort.Slice(result.Teams, func(i, j int) bool {
		return result.Teams[i].Handle < result.Teams[j].Handle
	})
	sort.Slice(result.Requests, func(i, j int) bool {
		return result.Requests[i].ID < result.Requests[j].ID
	})

	reportf(reporter, "discovered %d unique workspaces / %d unique teams / %d unique requests / %d unique collections total", len(result.Workspaces), len(result.Teams), len(result.Requests), len(result.Collections))
	return result, nil
}

// searchData performs a paginated search with the given sort option,
// adding results to the provided maps. Returns total results count from API.
// "queryIndices":["collaboration.workspace","runtime.collection","runtime.request","flow.flow","adp.api","apinetwork.team","adp.specification"]
func (s *Service) searchData(ctx context.Context, query string, searchType string, sortOpt []searchSort, aggressiveScanning bool, reporter StatusReporter) (int, error) {
	payload := searchPayload{
		Service: "search",
		Method:  "POST",
		Path:    "/search-all",
		Body: searchBody{
			QueryIndices: []string{
				searchType,
			},
			QueryText:         query,
			Size:              25,
			From:              0,
			RequestOrigin:     "srp",
			MergeEntities:     true,
			NonNestedRequests: true,
			Sort:              sortOpt,
		},
	}

	var totalResults int
	for page := 0; ; page++ {
		payload.Body.From = page * payload.Body.Size
		reportf(reporter, "  page %d offset %d", page+1, payload.Body.From)

		resp, err := s.proxyRequest(ctx, payload, reporter)
		if err != nil {
			return totalResults, err
		}
		var sr searchResponse
		if err := decodeResponse(resp, &sr); err != nil {
			return totalResults, err
		}

		// On first page, calculate total results across all entity types
		if page == 0 {
			for _, count := range sr.Meta.Total {
				totalResults += count
			}
			reportf(reporter, "  API reports %d total results", totalResults)
		}

		for _, item := range sr.Data {
			doc := item.Document
			switch doc.DocumentType {
			case "request":
				// Extract as direct request if we have the ID
				if doc.ID != "" && doc.CreatorID != "" {
					key := doc.CreatorID.String() + "-" + doc.ID.String()
					s.requestMap[key] = RequestRef{
						ID:             doc.ID.String(),
						OwnerID:        doc.CreatorID.String(),
						Name:           doc.Name,
						Method:         doc.Method,
						URL:            doc.URL,
						CollectionID:   doc.Collection.ID.String(),
						CollectionName: doc.Collection.Name,
						WorkspaceName:  doc.WorkspaceName,
					}
				}
				// Also extract workspace reference for collection discovery
				if doc.PublisherHandle == "" || len(doc.Workspaces) == 0 {
					continue
				}
				slug := doc.Workspaces[0].Slug
				if slug == "" {
					continue
				}
				key := doc.PublisherHandle + ":" + slug
				if aggressiveScanning {
					s.workspaceMap[key] = WorkspaceRef{
						URL:       fmt.Sprintf("https://www.postman.com/%s/workspace/%s/", doc.PublisherHandle, slug),
						Publisher: doc.PublisherHandle,
						Slug:      slug,
					}
				}
			case "workspace":
				if doc.PublisherHandle == "" || doc.Slug == "" {
					continue
				}
				key := doc.PublisherHandle + ":" + doc.Slug
				s.workspaceMap[key] = WorkspaceRef{
					URL:       fmt.Sprintf("https://www.postman.com/%s/workspace/%s/", doc.PublisherHandle, doc.Slug),
					Publisher: doc.PublisherHandle,
					Slug:      doc.Slug,
				}
			case "team":
				handle := doc.PublicHandle
				if handle == "" {
					continue
				}
				s.teamMap[handle] = TeamRef{
					URL:    fmt.Sprintf("https://www.postman.com/%s", handle),
					Handle: handle,
				}
			case "collection":
				s.collectionMap[doc.ID.String()] = CollectionRef{
					ID:           doc.ID.String(),
					WorkspaceURL: "", // Collections found here are not tied to a specific workspace URL
				}
			}
		}

		// Stop when no more data or we've fetched all results
		// API limit: from value must be less than 200
		if len(sr.Data) == 0 || (page+1)*payload.Body.Size >= totalResults || (page+1)*payload.Body.Size >= 200 {
			break
		}
	}

	return totalResults, nil
}

// DiscoverCollections walks each workspace to collect collection/environment IDs.
func (s *Service) DiscoverCollections(ctx context.Context, workspaces []WorkspaceRef, reporter StatusReporter) (DiscoveryResult, error) {
	envTotal := 0

	for idx, ws := range workspaces {
		reportf(reporter, "[%d/%d] workspace %s", idx+1, len(workspaces), ws.URL)
		lookupPayload := map[string]any{
			"service": "workspaces",
			"method":  "GET",
			"path":    fmt.Sprintf("/workspaces?handle=%s&slug=%s", ws.Publisher, ws.Slug),
		}
		resp, err := s.proxyRequest(ctx, lookupPayload, reporter)
		if err != nil {
			return DiscoveryResult{}, err
		}
		var lookup workspaceLookupResponse
		if err := decodeResponse(resp, &lookup); err != nil {
			return DiscoveryResult{}, err
		}
		if len(lookup.Data) == 0 {
			continue
		}
		wid := lookup.Data[0].ID
		detailPayload := map[string]any{
			"service": "workspaces",
			"method":  "GET",
			"path":    fmt.Sprintf("/workspaces/%s?include=elements", wid),
		}
		resp, err = s.proxyRequest(ctx, detailPayload, reporter)
		if err != nil {
			return DiscoveryResult{}, err
		}
		var elements workspaceElementsResponse
		if err := decodeResponse(resp, &elements); err != nil {
			return DiscoveryResult{}, err
		}
		envIDs := elements.Data.Elements.Environments
		colIDs := elements.Data.Elements.Collections
		envTotal += len(envIDs)
		for _, cid := range colIDs {
			if cid == "" {
				continue
			}
			if _, exists := s.collectionMap[cid]; exists {
				continue
			}
			s.collectionMap[cid] = CollectionRef{
				ID:           cid,
				WorkspaceURL: strings.TrimRight(ws.URL, "/") + "/collection/" + cid,
			}
		}
	}

	collections := make([]CollectionRef, 0, len(s.collectionMap))
	for _, col := range s.collectionMap {
		collections = append(collections, col)
	}
	sort.Slice(collections, func(i, j int) bool {
		return collections[i].ID < collections[j].ID
	})

	reportf(reporter, "ready to scan %d collections", len(collections))
	return DiscoveryResult{Collections: collections, Environments: envTotal}, nil
}

// sortOptionName returns a human-readable name for a sort option.
func sortOptionName(sortOpt []searchSort) string {
	if sortOpt == nil {
		return "default (no sort)"
	}
	return fmt.Sprintf("%s %s", sortOpt[0].Field, sortOpt[0].Order)
}
