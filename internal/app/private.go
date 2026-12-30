package app

// setPrivate starts or ends a private session.
func (a *App) setPrivate(on bool) {
	s := a.lib.Settings()
	s.Private = on
	a.lib.SetSettings(s)
	a.save()
	if on {
		a.say("Private session: what you play is not remembered")
	} else {
		a.say("Private session ended")
	}
}
