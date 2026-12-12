package sonos

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"soyes/internal/model"
)

// Controller keeps the last validated household in memory. Membership changes
// and queue edits are serialized. Polls, volume and transport remain responsive
// while a large playlist is being added.
type Controller struct {
	client       *http.Client
	mu           sync.RWMutex
	rooms        map[string]Room
	seed         string
	topologyLock sync.Mutex
	queueLock    sync.Mutex
}

func New() *Controller { return &Controller{client: speakerClient(), rooms: map[string]Room{}} }

type request struct {
	ID, IP, Target string
	Group          bool
	Value          json.RawMessage
	Mode           string
	Seconds        int
	Object, Title  string
	Offset, Count  int
	Index, To      int
	Update         *uint32
	Next           bool
	Items          []model.Item
	Item           model.Item
}

func (c *Controller) Call(action string, body json.RawMessage) (any, error) {
	var req request
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
	}
	switch action {
	case "discover", "rooms", "join", "leave", "move":
		c.topologyLock.Lock()
		defer c.topologyLock.Unlock()
		if action == "discover" {
			return c.refresh(strings.TrimSpace(req.IP), true, true)
		}
		if action == "rooms" {
			return c.refresh("", false, true)
		}
		c.queueLock.Lock()
		defer c.queueLock.Unlock()
		return c.changeGroup(action, req.ID, req.Target)
	}
	room, err := c.room(req.ID)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(action, "admin.") {
		return c.admin(action, room, body)
	}
	if (action == "volume" || action == "mute") && !req.Group {
		return struct{}{}, c.setLevel(room.IP, action, req.Value, false)
	}
	if strings.HasPrefix(action, "queue") && action != "queue" || action == "start" || action == "append" {
		c.queueLock.Lock()
		defer c.queueLock.Unlock()
	}
	leader, err := c.coordinator(req.ID)
	if err != nil {
		return nil, err
	}
	ip := leader.IP
	switch action {
	case "volume", "mute":
		err = c.setLevel(ip, action, req.Value, true)
	case "status":
		return c.status(leader)
	case "play":
		err = c.transport(ip, "Play", "Speed", "1")
	case "stop":
		err = c.transport(ip, "Stop")
	case "pause":
		err = c.transport(ip, "Pause")
		var fault *Fault
		if errors.As(err, &fault) && fault.Code == "701" {
			// Live streams are not pausable. Never stop after an ambiguous timeout.
			err = c.transport(ip, "Stop")
		}
	case "previous":
		err = c.transport(ip, "Previous")
	case "next":
		err = c.transport(ip, "Next")
	case "seek":
		err = c.seek(ip, req.Seconds)
	case "mode":
		switch req.Mode {
		case "NORMAL", "SHUFFLE", "SHUFFLE_NOREPEAT", "SHUFFLE_REPEAT_ONE", "REPEAT_ONE", "REPEAT_ALL":
			err = c.transport(ip, "SetPlayMode", "NewPlayMode", req.Mode)
		default:
			err = errors.New("invalid play mode")
		}
	case "crossfade":
		var v bool
		if string(req.Value) == "null" || json.Unmarshal(req.Value, &v) != nil {
			return nil, errors.New("choose crossfade on or off")
		}
		err = c.transport(ip, "SetCrossfadeMode", "CrossfadeMode", flag(v))
	case "browse", "queue":
		if action == "queue" {
			req.Object = "Q:0"
		}
		return c.browse(ip, req.Object, req.Offset, req.Count)
	case "start", "append":
		return c.enqueue(leader, req, action == "start")
	case "queueJump", "queueMove", "queueClear", "queueRemove", "queueSave":
		err = c.edit(leader, req, action)
	case "favoriteAdd":
		return c.saveFavorite(ip, req.Item)
	case "favoriteRemove":
		err = c.removeFavorite(ip, req.Object)
	default:
		err = errors.New("unknown speaker command")
	}
	return struct{}{}, err
}

func (c *Controller) seek(ip string, n int) error {
	if n < 0 || n > 999*3600 {
		return errors.New("invalid playback time")
	}
	return c.transport(ip, "Seek", "Unit", "REL_TIME", "Target", clock(n))
}

func (c *Controller) setLevel(ip, action string, value json.RawMessage, all bool) error {
	service, prefix := render, "Set"
	args := []string{"InstanceID", "0"}
	if all {
		service, prefix = group, "SetGroup"
	} else {
		args = append(args, "Channel", "Master")
	}
	if string(value) == "null" {
		return errors.New("volume or mute value required")
	}
	if action == "mute" {
		var muted bool
		if json.Unmarshal(value, &muted) != nil {
			return errors.New("a mute control requires true or false")
		}
		_, err := c.soap(ip, service, prefix+"Mute", append(args, "DesiredMute", flag(muted))...)
		return err
	}
	var v int
	if json.Unmarshal(value, &v) != nil || v < 0 || v > 100 {
		return errors.New("volume must be between 0 and 100")
	}
	if all {
		if _, err := c.soap(ip, group, "SnapshotGroupVolume", "InstanceID", "0"); err != nil {
			return err
		}
	}
	_, err := c.soap(ip, service, prefix+"Volume", append(args, "DesiredVolume", strconv.Itoa(v))...)
	return err
}
