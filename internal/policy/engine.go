package policy

import (
	"dbproxy/internal/observer"
	"dbproxy/internal/proxy/constants"
	"time"
)

type QueryEvent struct {
	Protocol        string
	Timestamp       time.Time
	ClientAddress   string
	DatabaseAddress string
	UserName        string
	DatabaseName    string
	QueryText       string
	QueryKind       string
	Prepared        bool
	StatementID     string
	Parameters      []string
	DurationMs      int64
	Success         bool
	ErrorMessage    string
	RowsAffected    int64
}

var eventQueue = make(chan QueryEvent, constants.DefaultEventQueueCapacity)

// Enqueue adds a query event to the in-memory queue
func Enqueue(event QueryEvent) {
	select {
	case eventQueue <- event:
	default:
		if observer.Log != nil {
			observer.Log.Warn("event queue full, dropping event")
		}
	}
}

// StartEngine starts the background queue processor
func StartEngine() {
	go func() {
		for ev := range eventQueue {
			if observer.Log != nil {
				observer.Log.Info("Captured QueryEvent",
					"protocol", ev.Protocol,
					"client", ev.ClientAddress,
					"kind", ev.QueryKind,
					"prepared", ev.Prepared,
					"stmt_id", ev.StatementID,
					"params", ev.Parameters,
					"query", ev.QueryText,
				)
			}
		}
	}()
}
