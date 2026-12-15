package tomapi

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOutputsFollowTheCommands(t *testing.T) {
	job := JobResponse{JobID: "1", Result: json.RawMessage(
		`{"data": {"show version": "v1", "show clock": "12:00", "show clock_1": "12:05"}, "meta": {}}`,
	)}

	outputs, err := job.Outputs([]string{"show clock", "show version", "show clock"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"12:00", "v1", "12:05"}; !reflect.DeepEqual(outputs, want) {
		t.Errorf("got %q, want %q", outputs, want)
	}

	if _, err := job.Outputs([]string{"show users"}); err == nil {
		t.Error("expected an error for a command without output")
	}
}

func TestFailureReason(t *testing.T) {
	cases := []struct {
		job  JobResponse
		want string
	}{
		{JobResponse{Status: "FAILED", Error: "Traceback\nX: y\n", ErrorSummary: "y"}, "y"},
		{JobResponse{Status: "FAILED", Error: "Traceback\nX: y\n"}, "X: y"},
		{JobResponse{Status: "ABORTED"}, "job aborted"},
	}
	for _, c := range cases {
		if got := c.job.FailureReason(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestAPIErrorMessage(t *testing.T) {
	cases := []struct {
		body, want string
	}{
		{`{"error": "Not Found", "detail": "Device 'r1' not found"}`, "Device 'r1' not found (HTTP 404)"},
		{`{"detail": [{"msg": "bad"}]}`, `[{"msg": "bad"}] (HTTP 404)`},
		{"plain text\n", "plain text (HTTP 404)"},
		{"", "Not Found (HTTP 404)"},
	}
	for _, c := range cases {
		if got := newAPIError(404, []byte(c.body)).Error(); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}

func TestCommandOutputOfAnUnfinishedOrFailedJobIsAnError(t *testing.T) {
	for _, body := range []string{
		`{"job_id": "1", "status": "ACTIVE", "result": null, "error": null}`,
		`{"job_id": "1", "status": "FAILED", "result": null, "error": "no route"}`,
	} {
		if output, err := extractCommandOutput([]byte(body), "show clock"); err == nil {
			t.Errorf("got output %q for %s", output, body)
		}
	}
}
