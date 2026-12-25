package agent

// The events of docs/api.md. Each marshals to one `data:` line of the stream.

// Text is a "reasoning" or "delta" event.
type Text struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

// ToolStatus reports the progress of a tool call.
type ToolStatus struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"` // running, done or error
	Message string `json:"message,omitempty"`
}

// Failure is an "error" event: the reply could not be completed.
type Failure struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Done is the last event of a stream.
type Done struct {
	Type string `json:"type"`
}

func toolStatus(id, name, status, message string) ToolStatus {
	return ToolStatus{Type: "tool_status", ID: id, Name: name, Status: status, Message: message}
}

// NewFailure returns an "error" event.
func NewFailure(code, message string) Failure {
	return Failure{Type: "error", Code: code, Message: message}
}

// NewDone returns the "done" event.
func NewDone() Done { return Done{Type: "done"} }
