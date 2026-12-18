package naisapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type ApplyResponse struct {
	Results []ResourceResult `json:"results"`
}

type ResourceResult struct {
	Resource        string `json:"resource"`
	EnvironmentName string `json:"environmentName"`
	Status          string `json:"status"`
	Error           string `json:"error,omitempty"`
}

func ApplyManifests(ctx context.Context, teamSlug, environmentName string, manifests []unstructured.Unstructured) (*ApplyResponse, error) {
	const url = "%v/api/v1/teams/%v/environments/%v/apply"

	user, err := GetAuthenticatedUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get authenticated user: %w", err)
	}

	bodyData := struct {
		Resources []unstructured.Unstructured `json:"resources"`
	}{
		Resources: manifests,
	}

	body := &bytes.Buffer{}
	if err := json.NewEncoder(body).Encode(bodyData); err != nil {
		return nil, fmt.Errorf("failed to encode manifests: %w", err)
	}

	uri := fmt.Sprintf(url, strings.TrimSuffix(user.APIURL(), "/graphql"), teamSlug, environmentName)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uri, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	resp, err := user.HTTPClient(ctx).Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send HTTP request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, applyHTTPError(resp.StatusCode, resp.Body)
	}

	var applyResp ApplyResponse
	if err := json.NewDecoder(resp.Body).Decode(&applyResp); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &applyResp, nil
}

func applyHTTPError(statusCode int, body io.Reader) error {
	status := strings.TrimSpace(fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)))
	if summary := applyErrorSummary(body); summary != "" {
		return fmt.Errorf("apply failed with HTTP %s: %s", status, summary)
	}
	return fmt.Errorf("apply failed with HTTP %s", status)
}

func applyErrorSummary(body io.Reader) string {
	const maxBody = 4 << 10
	data, err := io.ReadAll(io.LimitReader(body, maxBody+1))
	if err != nil || len(data) > maxBody {
		return ""
	}
	var response struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &response) != nil {
		return ""
	}
	summary, _, found := strings.Cut(response.Error, ":")
	if !found {
		return ""
	}
	summary = strings.TrimSpace(summary)
	if strings.ContainsFunc(summary, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return ""
	}
	return summary
}
