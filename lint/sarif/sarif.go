package sarif

type Invocation struct {
	ExecutionSuccessful        bool           `json:"executionSuccessful"`
	ToolExecutionNotifications []Notification `json:"toolExecutionNotifications,omitempty"`
}

type Notification struct {
	Level   string  `json:"level"`
	Message Message `json:"message"`
}

type Message struct {
	Text string `json:"text"`
}

func Successful() Invocation {
	return Invocation{ExecutionSuccessful: true}
}

func Failed(notes ...string) Invocation {
	return withNotifications(false, "error", notes)
}

func Degraded(notes ...string) Invocation {
	return withNotifications(true, "warning", notes)
}

func withNotifications(successful bool, level string, notes []string) Invocation {
	invocation := Invocation{ExecutionSuccessful: successful}
	for _, note := range notes {
		invocation.ToolExecutionNotifications = append(invocation.ToolExecutionNotifications, Notification{
			Level:   level,
			Message: Message{Text: WorkspacePath(note)},
		})
	}
	return invocation
}
