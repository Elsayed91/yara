package telemetry

// getSession extracts Session from either Session or SessionFull
func getSession(session any) Session {
	switch s := session.(type) {
	case Session:
		return s
	case SessionFull:
		return s.Session
	case *Session:
		return *s
	case *SessionFull:
		return s.Session
	default:
		return Session{}
	}
}

// isFullSession checks if a session is a full session
func isFullSession(session any) (*SessionFull, bool) {
	switch s := session.(type) {
	case SessionFull:
		return &s, s.Prompt != "" || s.Response != "" || len(s.FilePaths) > 0
	case *SessionFull:
		return s, s.Prompt != "" || s.Response != "" || len(s.FilePaths) > 0
	default:
		return nil, false
	}
}
