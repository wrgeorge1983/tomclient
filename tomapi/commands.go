package tomapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// APIError is a request that Tom answered with an error.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return e.Message
}

// newAPIError takes the reason out of an error response. Tom sends it as
// "detail"; anything else is used as it is.
func newAPIError(statusCode int, body []byte) *APIError {
	message := strings.TrimSpace(string(body))

	var problem struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(body, &problem) == nil && len(problem.Detail) > 0 {
		message = string(problem.Detail)
		var text string
		if json.Unmarshal(problem.Detail, &text) == nil {
			message = text
		}
	}
	if message == "" {
		message = http.StatusText(statusCode)
	}
	return &APIError{StatusCode: statusCode, Message: fmt.Sprintf("%s (HTTP %d)", message, statusCode)}
}

// SendCommands sends commands to a device, to run in order in one session. It
// returns the job, which is not finished yet unless the request waits for it.
func (c *Client) SendCommands(deviceName string, request SendCommandsRequest) (*JobResponse, error) {
	apiURL := fmt.Sprintf("%s/api/device/%s/send_commands", c.BaseURL, url.PathEscape(deviceName))

	resp, err := c.makeJSONRequest("POST", apiURL, request)
	if err != nil {
		return nil, err
	}
	return readJob(resp)
}

// GetJob gets the current state of a job, and its result once it has one.
func (c *Client) GetJob(jobID string) (*JobResponse, error) {
	resp, err := c.makeRequest("GET", fmt.Sprintf("%s/api/job/%s", c.BaseURL, url.PathEscape(jobID)))
	if err != nil {
		return nil, err
	}
	return readJob(resp)
}

func readJob(resp *http.Response) (*JobResponse, error) {
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newAPIError(resp.StatusCode, body)
	}

	var job *JobResponse
	if err := json.Unmarshal(body, &job); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if job == nil {
		return nil, fmt.Errorf("Tom does not have this job any more")
	}
	return job, nil
}

// Finished reports whether the job has ended, with a result or without.
func (j *JobResponse) Finished() bool {
	switch j.Status {
	case "COMPLETE", "FAILED", "ABORTED":
		return true
	}
	return false
}

// FailureReason is why the job failed, in one line.
func (j *JobResponse) FailureReason() string {
	if j.ErrorSummary != "" {
		return j.ErrorSummary
	}
	lines := strings.Split(strings.TrimSpace(j.Error), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return "job " + strings.ToLower(j.Status)
}

// Outputs is the output of each command, in the order given. The commands are
// the ones the job was sent with.
func (j *JobResponse) Outputs(commands []string) ([]string, error) {
	var result struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(j.Result, &result); err != nil {
		return nil, fmt.Errorf("failed to parse the result of job %s: %w", j.JobID, err)
	}

	outputs := make([]string, len(commands))
	for i, key := range resultKeys(commands) {
		output, ok := result.Data[key]
		if !ok {
			return nil, fmt.Errorf("job %s has no output for %q", j.JobID, commands[i])
		}
		outputs[i] = output
	}
	return outputs, nil
}

// resultKeys is what Tom keys each command's output by: the command, then
// "command_1", "command_2" and so on when it is repeated.
func resultKeys(commands []string) []string {
	keys := make([]string, len(commands))
	taken := make(map[string]bool)
	for i, command := range commands {
		key := command
		for repeat := 1; taken[key]; repeat++ {
			key = fmt.Sprintf("%s_%d", command, repeat)
		}
		taken[key] = true
		keys[i] = key
	}
	return keys
}
