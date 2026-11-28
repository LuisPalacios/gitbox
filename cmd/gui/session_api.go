package main

// The per-session API (#353, #378): the bodies of the REMOTE and MIXED
// bindings, run on one session. The dispatcher (SessionCall) reaches them by
// name for any open session; the bindings of *App (session_bindings.go)
// forward to the default session's, so today's calls keep their behaviour.
//
// Everything a body resolves goes through its own session: be() is that
// session's backend, clientPrefs() this computer's preferences, alias() the
// key of that session's own preferences. What belongs to the window process
// (this computer's file manager, browser, terminal profiles) is spelled
// a.shell, so a body never reaches the active session by accident.

// sessionAPI runs the REMOTE and MIXED bindings on session s of the window
// process shell.
type sessionAPI struct {
	shell *App
	s     *managedSession
}

// api is the per-session API of session s.
func (a *App) api(s *managedSession) *sessionAPI { return &sessionAPI{shell: a, s: s} }

// defaultAPI is the per-session API of the default session: the one the
// process was launched for, which today's bindings address.
func (a *App) defaultAPI() *sessionAPI { return a.api(a.sessions().defaultSession()) }

// be is the backend of the API's session.
func (a *sessionAPI) be() Backend { return a.s.be() }

// clientPrefs are the preferences of the computer that shows the window.
func (a *sessionAPI) clientPrefs() prefsStore { return a.shell.clientPrefs() }

// capabilities is what the API's session offers.
func (a *sessionAPI) capabilities() SessionCapabilities { return a.s.capabilities() }

// alias names the API's session in the per-session preferences: empty for
// the local session.
func (a *sessionAPI) alias() string { return a.s.alias }
