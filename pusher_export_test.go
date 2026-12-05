package dashboard

// PusherLoopExit returns a channel closed when the push loop of the pusher
// currently installed by Start has returned. It lives in a _test.go file so
// the external dashboard_test package can wait on this dashboard's own loop
// exit without widening the public API. No active pusher yields a channel
// that never closes, so a caller's deadline path still fires.
func (d *Dashboard) PusherLoopExit() <-chan struct{} {
	p := d.push.Load()
	if p == nil {
		return make(chan struct{})
	}

	return p.loopDone
}
