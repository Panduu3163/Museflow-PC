// Added for MuseFlow: choosing the output on PulseAudio and PipeWire. Not part
// of the upstream project.

//go:build !android && !darwin && !js && !windows && !nintendosdk && !playstation5

package oto

import (
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"
)

// Device is a place sound can be sent to.
type Device struct {
	ID, Name string
	// Default is the one the system uses.
	Default bool
}

var choice struct {
	sync.Mutex
	// wanted is the chosen sink's name, "" for the system's default; current
	// is the one being played to. asked is set by each choice until the stream
	// has been told about it.
	wanted, current string
	asked           bool
}

// SetDevice sends the sound to the sink with this name from now on, or to the
// system's default when it is empty or missing. Playing moves over within half
// a second.
func SetDevice(id string) {
	choice.Lock()
	defer choice.Unlock()
	choice.wanted, choice.asked = id, true
}

// CurrentDevice is the name of the sink being played to, or "" before anything
// has played.
func CurrentDevice() string {
	choice.Lock()
	defer choice.Unlock()
	return choice.current
}

// Devices lists the sinks there are now. It fails where no PulseAudio server
// answers, as when playing goes straight to ALSA.
func Devices() ([]Device, error) {
	client, err := pulse.NewClient()
	if err != nil {
		return nil, err
	}
	defer client.Close()
	sinks, err := client.ListSinks()
	if err != nil {
		return nil, err
	}
	standard := defaultSink(client)
	out := make([]Device, 0, len(sinks))
	for _, s := range sinks {
		out = append(out, Device{ID: s.ID(), Name: s.Name(), Default: s.ID() == standard})
	}
	return out, nil
}

func defaultSink(client *pulse.Client) string {
	var info proto.GetServerInfoReply
	if err := client.RawRequest(&proto.GetServerInfo{}, &info); err != nil {
		return ""
	}
	return info.DefaultSinkName
}

// sinkToMoveTo decides whether the stream has to be moved, and where. last is
// the sink it was last sent to, "" while the system still places it; a stream
// someone moved with the system's own mixer is left where they put it until
// the choice or the sinks change.
func sinkToMoveTo(wanted, current, standard string, asked, present bool, last *string) string {
	if wanted == "" && *last == "" {
		return ""
	}
	target := standard
	if wanted != "" && present {
		target = wanted
	}
	if target == "" || (target == *last && !asked) {
		return ""
	}
	*last = target
	if target == current {
		return ""
	}
	return target
}

// follow keeps the stream on the chosen sink, through it being unplugged and
// plugged in again.
func (c *pulseContext) follow(last string) {
	for range time.Tick(500 * time.Millisecond) {
		if c.stream.Closed() {
			return
		}
		sinks, err := c.client.ListSinks()
		if err != nil {
			continue
		}
		var input proto.GetSinkInputInfoReply
		if err := c.client.RawRequest(&proto.GetSinkInputInfo{SinkInputIndex: c.stream.StreamInputIndex()}, &input); err != nil {
			continue
		}

		choice.Lock()
		wanted, asked := choice.wanted, choice.asked
		choice.asked = false
		choice.Unlock()

		current, present := "", false
		for _, s := range sinks {
			if s.SinkIndex() == input.SinkIndex {
				current = s.ID()
			}
			present = present || s.ID() == wanted
		}
		if target := sinkToMoveTo(wanted, current, defaultSink(c.client), asked, present, &last); target != "" {
			err := c.client.RawRequest(&proto.MoveSinkInput{
				SinkInputIndex: c.stream.StreamInputIndex(),
				DeviceIndex:    proto.Undefined,
				DeviceName:     target,
			}, nil)
			if err == nil {
				current = target
			}
		}

		choice.Lock()
		choice.current = current
		choice.Unlock()
	}
}

// startSink is the chosen sink when it is there as the stream is made, so that
// nothing is heard from the default first.
func startSink(client *pulse.Client) *pulse.Sink {
	choice.Lock()
	wanted := choice.wanted
	choice.asked = false
	choice.Unlock()
	if wanted == "" {
		return nil
	}
	sink, err := client.SinkByID(wanted)
	if err != nil {
		return nil
	}
	return sink
}
