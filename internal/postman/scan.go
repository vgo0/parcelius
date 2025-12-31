package postman

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// flexibleParams handles JSON fields that can be either []requestParam or []string
// Some Postman API responses return data as [""] instead of [{"key":..., "value":...}]
type flexibleParams []requestParam

func (fp *flexibleParams) UnmarshalJSON(data []byte) error {
	// Try to unmarshal as array of requestParam objects first
	var params []requestParam
	if err := json.Unmarshal(data, &params); err == nil {
		*fp = params
		return nil
	}

	// Try as array of strings (empty or invalid params like [""])
	var strings []string
	if err := json.Unmarshal(data, &strings); err == nil {
		// Discard string values as they contain no useful key-value data
		*fp = nil
		return nil
	}

	// Handle null
	if string(data) == "null" {
		*fp = nil
		return nil
	}

	return fmt.Errorf("unable to unmarshal to flexibleParams: %s", string(data))
}

// flexibleNestedParams handles JSON fields that can be either []nestedParam or []string
type flexibleNestedParams []nestedParam

func (fp *flexibleNestedParams) UnmarshalJSON(data []byte) error {
	// Try to unmarshal as array of nestedParam objects first
	var params []nestedParam
	if err := json.Unmarshal(data, &params); err == nil {
		*fp = params
		return nil
	}

	// Try as array of strings (empty or invalid params like [""])
	var strings []string
	if err := json.Unmarshal(data, &strings); err == nil {
		// Discard string values as they contain no useful key-value data
		*fp = nil
		return nil
	}

	// Handle null
	if string(data) == "null" {
		*fp = nil
		return nil
	}

	return fmt.Errorf("unable to unmarshal to flexibleNestedParams: %s", string(data))
}

type collectionResponse struct {
	Data struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		Owner        string   `json:"owner"`
		Order        []string `json:"order"`
		FoldersOrder []string `json:"folders_order"`
	} `json:"data"`
}

type folderResponse struct {
	Data struct {
		Order        []string `json:"order"`
		FoldersOrder []string `json:"folders_order"`
	} `json:"data"`
}

type requestResponse struct {
	Data requestData `json:"data"`
}

type requestData struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Method      string          `json:"method"`
	DataMode    string          `json:"dataMode"`
	RawMode     string          `json:"rawModeData"`
	Data        flexibleParams  `json:"data"`
	QueryParams flexibleParams  `json:"queryParams"`
	HeaderData  []requestHeader `json:"headerData"`
	Auth        map[string]any  `json:"auth"`
	URL         string          `json:"url"`
	Description string          `json:"description"`
}

type requestParam struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type requestHeader struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type responseArrayItem struct {
	Data responseData `json:"data"`
}

type responseData struct {
	RequestObject string `json:"requestObject"`
	Name          string `json:"name"`
}

type requestObjectData struct {
	ID          string          `json:"id"`
	Method      string          `json:"method"`
	DataMode    string          `json:"dataMode"`
	RawModeData string          `json:"rawModeData"`
	HeaderData  []requestHeader `json:"headerData"`
	Headers     string          `json:"headers"`
	URL         string          `json:"url"`
}

// nestedRequestResponse represents the JSON response format with embedded request data
type nestedRequestResponse struct {
	ModelID string `json:"model_id"`
	Meta    struct {
		Model  string `json:"model"`
		Action string `json:"action"`
	} `json:"meta"`
	Data nestedRequestData `json:"data"`
}

type nestedRequestData struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Method      string               `json:"method"`
	URL         string               `json:"url"`
	DataMode    string               `json:"dataMode"`
	RawModeData string               `json:"rawModeData"`
	Data        flexibleNestedParams `json:"data"`
	QueryParams flexibleNestedParams `json:"queryParams"`
	HeaderData  []requestHeader      `json:"headerData"`
	Headers     string               `json:"headers"`
	Variables   []nestedVariable     `json:"variables"`
	Auth        map[string]any       `json:"auth"`
	Folder      *nestedFolder        `json:"folder"`
	Collection  *nestedCollection    `json:"collection"`
}

type nestedParam struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  string `json:"type"`
}

type nestedVariable struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Value    string `json:"value"`
	Type     string `json:"type"`
	Disabled bool   `json:"disabled"`
}

type nestedFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type nestedCollection struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Auth      *nestedAuth      `json:"auth"`
	Variables []nestedVariable `json:"variables"`
}

type nestedAuth struct {
	Type string           `json:"type"`
	JWT  []nestedAuthItem `json:"jwt"`
}

type nestedAuthItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  string `json:"type"`
}

var (
	placeholderPattern = regexp.MustCompile(`^\{\{.*\}\}$`)
	ignoredHeaders     = map[string]struct{}{
		"Content-Type":       {},
		"Accept":             {},
		"x-api-error-detail": {},
		"x-api-appid":        {},
	}
)

// ScanCollections traverses all requests and extracts interesting findings.
func (s *Service) ScanCollections(ctx context.Context, collections []CollectionRef, reporter StatusReporter) (ScanResult, error) {
	deduper := newFindingDeduper()
	findings := make([]Finding, 0)
	totalRequests := 0
	skippedRequests := 0

	for idx, col := range collections {
		reportf(reporter, "[%d/%d] collection %s", idx+1, len(collections), col.ID)
		referer := col.WorkspaceURL
		if referer == "" {
			referer = OriginURL + "/"
		}
		var cResp collectionResponse
		if err := s.getJSON(ctx, CollectionEndpoint+col.ID, referer, &cResp, reporter); err != nil {
			warnf(reporter, "skipping collection %s: %v", col.ID, err)
			continue
		}
		owner := cResp.Data.Owner
		if owner == "" {
			continue
		}
		requestIDs := append([]string{}, cResp.Data.Order...)
		extra, err := s.expandFolders(ctx, owner, cResp.Data.FoldersOrder, referer, reporter)
		if err != nil {
			warnf(reporter, "skipping folders in collection %s: %v", col.ID, err)
			// Continue with the requests we already have
		} else {
			requestIDs = append(requestIDs, extra...)
		}
		totalRequests += len(requestIDs)

		for _, rid := range requestIDs {
			// Skip requests already scanned via direct request search
			reqKey := owner + "-" + rid
			if _, seen := s.seenRequests[reqKey]; seen {
				skippedRequests++
				continue
			}
			var reqResp requestResponse
			if err := s.getJSON(ctx, RequestEndpoint+owner+"-"+rid, referer, &reqResp, reporter); err != nil {
				warnf(reporter, "skipping request %s: %v", rid, err)
				continue
			}
			req := reqResp.Data
			reqName := req.Name
			if reqName == "" {
				reqName = rid
			}

			if len(req.Auth) > 0 {
				payload, err := json.Marshal(req.Auth)
				if err == nil {
					finding := Finding{
						Collection: cResp.Data.Name,
						Request:    reqName,
						URL:        req.URL,
						Location:   "auth",
						Parameter:  "auth",
						Value:      string(payload),
						Reason:     "authentication block",
					}
					if !s.passesFilters(finding) {
						continue
					}
					if deduper.Add(finding) {
						findings = append(findings, finding)
					}
				}
			}

			for _, header := range req.HeaderData {
				if _, skip := ignoredHeaders[header.Key]; skip {
					continue
				}
				if header.Value == "" || placeholderPattern.MatchString(header.Value) {
					continue
				}
				finding := Finding{
					Collection: cResp.Data.Name,
					Request:    reqName,
					URL:        req.URL,
					Location:   "header",
					Parameter:  header.Key,
					Value:      header.Value,
					Reason:     "header",
				}
				if !s.passesFilters(finding) {
					continue
				}
				if deduper.Add(finding) {
					findings = append(findings, finding)
				}
			}

			switch strings.ToLower(req.DataMode) {
			case "raw":
				if strings.TrimSpace(req.RawMode) == "" {
					break
				}
				var raw any
				if err := json.Unmarshal([]byte(req.RawMode), &raw); err == nil {
					s.collectSensitiveValues(raw, func(key string, val string) {
						finding := Finding{
							Collection: cResp.Data.Name,
							Request:    reqName,
							URL:        req.URL,
							Location:   "body",
							Parameter:  key,
							Value:      val,
							Reason:     "body",
						}
						if !s.passesFilters(finding) {
							return
						}
						if deduper.Add(finding) {
							findings = append(findings, finding)
						}
					})
				}
			case "params", "urlencoded":
				for _, param := range req.Data {
					if param.Value == "" || placeholderPattern.MatchString(param.Value) {
						continue
					}

					finding := Finding{
						Collection: cResp.Data.Name,
						Request:    reqName,
						URL:        req.URL,
						Location:   "body",
						Parameter:  param.Key,
						Value:      param.Value,
						Reason:     "form-data",
					}
					if !s.passesFilters(finding) {
						continue
					}
					if deduper.Add(finding) {
						findings = append(findings, finding)
					}
				}
			}

			// Extract from query params
			for _, param := range req.QueryParams {
				if param.Value == "" || placeholderPattern.MatchString(param.Value) {
					continue
				}
				if placeholderPattern.MatchString(param.Key) {
					continue
				}

				finding := Finding{
					Collection: cResp.Data.Name,
					Request:    reqName,
					URL:        req.URL,
					Location:   "query",
					Parameter:  param.Key,
					Value:      param.Value,
					Reason:     "query-param",
				}
				if !s.passesFilters(finding) {
					continue
				}
				if deduper.Add(finding) {
					findings = append(findings, finding)
				}
			}
		}
	}

	return ScanResult{Requests: totalRequests, Findings: findings}, nil
}

func (s *Service) expandFolders(ctx context.Context, owner string, folderIDs []string, referer string, reporter StatusReporter) ([]string, error) {
	order := make([]string, 0)
	queue := append([]string{}, folderIDs...)
	for len(queue) > 0 {
		fid := queue[0]
		queue = queue[1:]
		if fid == "" {
			continue
		}
		var resp folderResponse
		if err := s.getJSON(ctx, FolderEndpoint+owner+"-"+fid, referer, &resp, reporter); err != nil {
			warnf(reporter, "skipping folder %s: %v", fid, err)
			continue
		}
		order = append(order, resp.Data.Order...)
		queue = append(queue, resp.Data.FoldersOrder...)
	}
	return order, nil
}

func (s *Service) collectSensitiveValues(val any, fn func(key, value string)) {
	switch typed := val.(type) {
	case map[string]any:
		for key, nested := range typed {
			fn(key, stringifyValue(nested))
		}
	case []any:
		for _, item := range typed {
			s.collectSensitiveValues(item, fn)
		}
	}
}

func stringifyValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	default:
		data, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		return string(data)
	}
}

type findingDeduper struct {
	seen map[string]struct{}
}

func newFindingDeduper() *findingDeduper {
	return &findingDeduper{seen: make(map[string]struct{})}
}

func (d *findingDeduper) Add(f Finding) bool {
	key := strings.Join([]string{f.Collection, f.Request, f.Location, f.Parameter, f.Value, f.Reason}, "|")
	if d.seen == nil {
		d.seen = make(map[string]struct{})
	}
	if _, exists := d.seen[key]; exists {
		return false
	}
	d.seen[key] = struct{}{}
	return true
}

// ScanRequests directly fetches and analyzes request details from request refs.
func (s *Service) ScanRequests(ctx context.Context, requests []RequestRef, reporter StatusReporter) (ScanResult, error) {
	deduper := newFindingDeduper()
	findings := make([]Finding, 0)

	for idx, reqRef := range requests {
		reportf(reporter, "[%d/%d] request %s", idx+1, len(requests), reqRef.ID)

		// Track this request ID so ScanCollections skips it
		s.seenRequests[reqRef.ID] = struct{}{}

		// Fetch from response endpoint which contains the requestObject
		requestURL := RequestEndpoint + reqRef.ID + "?populate=parent"
		referer := OriginURL + "/"

		// Try to fetch as raw JSON first to determine the format
		var rawJSON json.RawMessage
		if err := s.getJSON(ctx, requestURL, referer, &rawJSON, reporter); err != nil {
			// Skip failed requests instead of failing the whole scan
			continue
		}

		// Try nested format first (single object with model_id)
		var nestedResp nestedRequestResponse
		if err := json.Unmarshal(rawJSON, &nestedResp); err == nil && nestedResp.ModelID != "" {
			// Process nested format response
			reqFindings := s.processNestedRequest(nestedResp, reqRef, deduper)
			findings = append(findings, reqFindings...)
			continue
		}

		// Fall back to array format
		var respArray []responseArrayItem
		if err := json.Unmarshal(rawJSON, &respArray); err != nil {
			continue
		}

		if len(respArray) == 0 {
			continue
		}

		// Parse the requestObject JSON string
		var reqObj requestObjectData
		if err := json.Unmarshal([]byte(respArray[0].Data.RequestObject), &reqObj); err != nil {
			// Skip if we can't parse the request object
			continue
		}

		reqName := respArray[0].Data.Name
		if reqName == "" {
			reqName = reqRef.Name
		}
		if reqName == "" {
			reqName = reqRef.ID
		}

		collectionName := reqRef.CollectionName
		if collectionName == "" {
			collectionName = reqRef.CollectionID
		}

		// Extract headers
		for _, header := range reqObj.HeaderData {
			if _, skip := ignoredHeaders[header.Key]; skip {
				continue
			}
			if header.Value == "" || placeholderPattern.MatchString(header.Value) {
				continue
			}
			finding := Finding{
				Collection: collectionName,
				Request:    reqName,
				URL:        reqObj.URL,
				Location:   "header",
				Parameter:  header.Key,
				Value:      header.Value,
				Reason:     "header",
			}
			if !s.passesFilters(finding) {
				continue
			}
			if deduper.Add(finding) {
				findings = append(findings, finding)
			}
		}

		// Extract from JSON body
		if reqObj.DataMode == "raw" && reqObj.RawModeData != "" {
			var parsed any
			if err := json.Unmarshal([]byte(reqObj.RawModeData), &parsed); err == nil {
				s.collectSensitiveValues(parsed, func(key string, value string) {
					finding := Finding{
						Collection: collectionName,
						Request:    reqName,
						URL:        reqObj.URL,
						Location:   "body",
						Parameter:  key,
						Value:      value,
						Reason:     "JSON body",
					}
					if !s.passesFilters(finding) {
						return
					}
					if deduper.Add(finding) {
						findings = append(findings, finding)
					}
				})
			}
		}
	}

	reportf(reporter, "extracted %d findings", len(findings))
	return ScanResult{Requests: len(requests), Findings: findings}, nil
}

// processNestedRequest extracts findings from the nested JSON response format
func (s *Service) processNestedRequest(resp nestedRequestResponse, reqRef RequestRef, deduper *findingDeduper) []Finding {
	findings := make([]Finding, 0)
	data := resp.Data

	reqName := data.Name
	if reqName == "" {
		reqName = reqRef.Name
	}
	if reqName == "" {
		reqName = reqRef.ID
	}

	collectionName := reqRef.CollectionName
	if collectionName == "" && data.Collection != nil {
		collectionName = data.Collection.Name
	}
	if collectionName == "" {
		collectionName = reqRef.CollectionID
	}

	requestURL := data.URL

	// Extract from form data (data array - params/urlencoded)
	for _, param := range data.Data {
		if param.Value == "" || placeholderPattern.MatchString(param.Value) {
			continue
		}

		finding := Finding{
			Collection: collectionName,
			Request:    reqName,
			URL:        requestURL,
			Location:   "body",
			Parameter:  param.Key,
			Value:      param.Value,
			Reason:     "form-data",
		}
		if !s.passesFilters(finding) {
			continue
		}
		if deduper.Add(finding) {
			findings = append(findings, finding)
		}
	}

	// Extract from query params
	for _, param := range data.QueryParams {
		if param.Value == "" || placeholderPattern.MatchString(param.Value) {
			continue
		}
		if placeholderPattern.MatchString(param.Key) {
			continue
		}

		finding := Finding{
			Collection: collectionName,
			Request:    reqName,
			URL:        requestURL,
			Location:   "query",
			Parameter:  param.Key,
			Value:      param.Value,
			Reason:     "query-param",
		}
		if !s.passesFilters(finding) {
			continue
		}
		if deduper.Add(finding) {
			findings = append(findings, finding)
		}
	}

	// Extract from request-level variables
	for _, v := range data.Variables {
		if v.Value == "" || v.Disabled || placeholderPattern.MatchString(v.Value) {
			continue
		}

		finding := Finding{
			Collection: collectionName,
			Request:    reqName,
			URL:        requestURL,
			Location:   "variable",
			Parameter:  v.Key,
			Value:      v.Value,
			Reason:     "request-variable",
		}
		if !s.passesFilters(finding) {
			continue
		}
		if deduper.Add(finding) {
			findings = append(findings, finding)
		}
	}

	// Extract from headers
	for _, header := range data.HeaderData {
		if _, skip := ignoredHeaders[header.Key]; skip {
			continue
		}
		if header.Value == "" || placeholderPattern.MatchString(header.Value) {
			continue
		}
		finding := Finding{
			Collection: collectionName,
			Request:    reqName,
			URL:        requestURL,
			Location:   "header",
			Parameter:  header.Key,
			Value:      header.Value,
			Reason:     "header",
		}
		if !s.passesFilters(finding) {
			continue
		}
		if deduper.Add(finding) {
			findings = append(findings, finding)
		}
	}

	// Extract from raw body
	if (data.DataMode == "raw" || data.RawModeData != "") && strings.TrimSpace(data.RawModeData) != "" {
		var parsed any
		if err := json.Unmarshal([]byte(data.RawModeData), &parsed); err == nil {
			s.collectSensitiveValues(parsed, func(key string, value string) {
				finding := Finding{
					Collection: collectionName,
					Request:    reqName,
					URL:        requestURL,
					Location:   "body",
					Parameter:  key,
					Value:      value,
					Reason:     "JSON body",
				}
				if !s.passesFilters(finding) {
					return
				}
				if deduper.Add(finding) {
					findings = append(findings, finding)
				}
			})
		}
	}

	// Extract from request-level auth
	if len(data.Auth) > 0 {
		payload, err := json.Marshal(data.Auth)
		if err == nil {
			finding := Finding{
				Collection: collectionName,
				Request:    reqName,
				URL:        requestURL,
				Location:   "auth",
				Parameter:  "auth",
				Value:      string(payload),
				Reason:     "request-auth",
			}
			if s.passesFilters(finding) && deduper.Add(finding) {
				findings = append(findings, finding)
			}
		}
	}

	// Extract from collection-level data
	if data.Collection != nil {
		// Collection variables
		for _, v := range data.Collection.Variables {
			if v.Value == "" || v.Disabled || placeholderPattern.MatchString(v.Value) {
				continue
			}

			finding := Finding{
				Collection: collectionName,
				Request:    reqName,
				URL:        requestURL,
				Location:   "variable",
				Parameter:  v.Key,
				Value:      v.Value,
				Reason:     "collection-variable",
			}
			if !s.passesFilters(finding) {
				continue
			}
			if deduper.Add(finding) {
				findings = append(findings, finding)
			}
		}

		// Collection auth
		if data.Collection.Auth != nil {
			for _, item := range data.Collection.Auth.JWT {
				if item.Value == "" || placeholderPattern.MatchString(item.Value) {
					continue
				}

				finding := Finding{
					Collection: collectionName,
					Request:    reqName,
					URL:        requestURL,
					Location:   "auth",
					Parameter:  item.Key,
					Value:      item.Value,
					Reason:     "collection-auth-" + data.Collection.Auth.Type,
				}
				if !s.passesFilters(finding) {
					continue
				}
				if deduper.Add(finding) {
					findings = append(findings, finding)
				}
			}
		}
	}

	return findings
}
