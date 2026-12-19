package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/vanadiry/serein/core/httpx"

	"github.com/vanadiry/serein/locales"
)

type openvsxResp struct {
	Version string `json:"version"`
	Files   struct {
		Download string `json:"download"`
	} `json:"files"`
}

func CheckOpenVSX(ctx context.Context, extID string, client *http.Client) (PlatformResult, error) {
	parts := strings.SplitN(extID, ".", 2)
	if len(parts) != 2 {
		return PlatformResult{}, fmt.Errorf("%s", locales.Get("checker.openvsxInvalidId", map[string]any{"id": extID}))
	}

	apiURL := fmt.Sprintf("https://open-vsx.org/api/%s/%s/latest", parts[0], parts[1])
	data, err := httpx.Request(ctx, client, apiURL, "", nil)
	if err != nil {
		return PlatformResult{}, fmt.Errorf("openvsx: %w", err)
	}

	var resp openvsxResp
	if err := json.Unmarshal(data, &resp); err != nil {
		return PlatformResult{}, fmt.Errorf("openvsx: %w", err)
	}
	if resp.Version == "" {
		return PlatformResult{}, fmt.Errorf("%s", locales.Get("checker.openvsxNotFound", map[string]any{"id": extID}))
	}

	ver := stripVersionAffixes(resp.Version)

	return PlatformResult{
		LatestVersion: ver,
		URL:           resp.Files.Download,
	}, nil
}
