package app

import "testing"

func TestABrokenBackgroundTaskDoesNotEndTheApp(t *testing.T) {
	a, _ := fixtureApp(t, "")
	a.run(func() { panic("broken") })
	a.work.Wait()
	ran := false
	a.run(func() { ran = true })
	a.work.Wait()
	if !ran {
		t.Fatal("nothing runs any more")
	}
}
