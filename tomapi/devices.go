package tomapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// SendDeviceCommand sends a command to a device and returns the result
func (c *Client) SendDeviceCommand(deviceName, command string, wait bool, rawOutput bool, timeout int, useCache bool, cacheTTL *int, cacheRefresh bool) (string, error) {
	apiURL := fmt.Sprintf("%s/api/device/%s/send_command", c.BaseURL, url.PathEscape(deviceName))

	reqBody := SendCommandRequest{
		Command:      command,
		Wait:         wait,
		Timeout:      timeout,
		UseCache:     useCache,
		CacheTTL:     cacheTTL,
		CacheRefresh: cacheRefresh,
	}

	resp, err := c.makeJSONRequest("POST", apiURL, reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", newAPIError(resp.StatusCode, body)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	// If rawOutput is enabled and wait is true, extract the command output from the response
	if rawOutput && wait {
		return extractCommandOutput(body, command)
	}

	return string(body), nil
}

// extractCommandOutput extracts raw command output from a JobResponse
func extractCommandOutput(body []byte, command string) (string, error) {
	// First try to parse as a simple string (direct raw output)
	var result string
	if err := json.Unmarshal(body, &result); err == nil {
		return result, nil
	}

	var job JobResponse
	if err := json.Unmarshal(body, &job); err != nil {
		return "", fmt.Errorf("failed to parse response: %w", err)
	}
	if !job.Finished() {
		return "", fmt.Errorf("no result in time, job %s is %s", job.JobID, job.Status)
	}
	if job.Status != "COMPLETE" {
		return "", fmt.Errorf("%s", job.FailureReason())
	}

	outputs, err := job.Outputs([]string{command})
	if err != nil {
		return "", err
	}
	return outputs[0], nil
}

// SendDeviceCommandWithAuth sends a command to a device with credential override
func (c *Client) SendDeviceCommandWithAuth(deviceName, command, username, password string, wait bool, rawOutput bool, timeout int, useCache bool, cacheTTL *int, cacheRefresh bool) (string, error) {
	apiURL := fmt.Sprintf("%s/api/device/%s/send_command", c.BaseURL, url.PathEscape(deviceName))

	reqBody := SendCommandRequest{
		Command:      command,
		Wait:         wait,
		Timeout:      timeout,
		UseCache:     useCache,
		CacheTTL:     cacheTTL,
		CacheRefresh: cacheRefresh,
	}

	if username != "" {
		reqBody.Username = &username
	}
	if password != "" {
		reqBody.Password = &password
	}

	resp, err := c.makeJSONRequest("POST", apiURL, reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", newAPIError(resp.StatusCode, body)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	if rawOutput && wait {
		return extractCommandOutput(body, command)
	}

	return string(body), nil
}

// RecordJWT() sends a request to the /dev/record-jwt endpoint to record JWT token for a device
func (c *Client) RecordJWT() error {
	apiURL := fmt.Sprintf("%s/api/dev/record-jwt", c.BaseURL)
	resp, err := c.makeRequest("POST", apiURL)
	if err != nil {
		return fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	return nil
}
