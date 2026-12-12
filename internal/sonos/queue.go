package sonos

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"soyes/internal/model"
)

type Page struct {
	Items  []model.Item `json:"items"`
	Total  int          `json:"total"`
	Update uint32       `json:"update"`
}

var changed = errors.New("the list changed · refresh before editing")

func (c *Controller) browse(ip, object string, offset, count int) (Page, error) {
	page := Page{Items: []model.Item{}}
	if count == 0 {
		count = 100
	}
	if offset < 0 || offset > 100000000 || count < 1 || count > 500 || object == "" || len(object) > 4096 {
		return page, errors.New("invalid Sonos list request")
	}
	for len(page.Items) < count {
		start := offset + len(page.Items)
		n := min(64, count-len(page.Items))
		fields, err := c.soap(ip, directory, "Browse", "ObjectID", object, "BrowseFlag", "BrowseDirectChildren", "Filter", "*", "StartingIndex", strconv.Itoa(start), "RequestedCount", strconv.Itoa(n), "SortCriteria", "")
		if err != nil {
			return page, err
		}
		update := uint32(number(fields["UpdateID"]))
		total, returned := number(fields["TotalMatches"]), number(fields["NumberReturned"])
		if fields["TotalMatches"] == "" || fields["NumberReturned"] == "" {
			return page, errors.New("speaker omitted list size")
		}
		if len(page.Items) > 0 && (update != page.Update || total != page.Total) {
			return page, changed
		}
		page.Update, page.Total = update, total
		if returned == 0 && start >= total {
			break
		}
		if returned == 0 || returned > n || returned > total-start {
			return page, errors.New("speaker returned an incomplete list")
		}
		rows, err := parseDIDL(fields["Result"])
		if err != nil {
			return page, err
		}
		if len(rows) != returned {
			return page, errors.New("speaker returned incomplete metadata")
		}
		for _, entry := range rows {
			page.Items = append(page.Items, entry.item(ip, object))
		}
		if start+returned >= total {
			break
		}
	}
	return page, nil
}

func (c *Controller) jump(room Room, index int) error {
	if index < 1 {
		return errors.New("choose a valid queue position")
	}
	if err := c.transport(room.IP, "SetAVTransportURI", "CurrentURI", "x-rincon-queue:"+room.ID+"#0", "CurrentURIMetaData", ""); err != nil {
		return err
	}
	if err := c.transport(room.IP, "Seek", "Unit", "TRACK_NR", "Target", strconv.Itoa(index)); err != nil {
		return err
	}
	return c.transport(room.IP, "Play", "Speed", "1")
}

func (c *Controller) edit(room Room, req request, action string) error {
	ip := room.IP
	page, err := c.browse(ip, "Q:0", 0, 1)
	if err != nil {
		return err
	}
	if req.Update != nil && *req.Update != page.Update {
		return changed
	}
	version := strconv.FormatUint(uint64(page.Update), 10)
	switch action {
	case "queueClear":
		if page.Total == 0 {
			return nil
		}
		// A range operation accepts the version the speaker just reported.
		// If another controller changed the queue, don't clear its new tracks.
		return c.transport(ip, "RemoveTrackRangeFromQueue", "UpdateID", version, "StartingIndex", "1", "NumberOfTracks", strconv.Itoa(page.Total))
	case "queueSave":
		title := strings.TrimSpace(req.Title)
		if title == "" || len(title) > 256 {
			return errors.New("choose a shorter playlist name")
		}
		return c.transport(ip, "SaveQueue", "Title", title, "ObjectID", "")
	}
	if req.Index < 1 || req.Index > page.Total {
		return errors.New("that queue position is unavailable")
	}
	switch action {
	case "queueJump":
		return c.jump(room, req.Index)
	case "queueMove":
		if req.To < 1 || req.To > page.Total {
			return errors.New("invalid queue destination")
		}
		if req.To == req.Index {
			return nil
		}
		before := req.To
		if req.To > req.Index {
			before++
		} // InsertBefore refers to the original list.
		return c.transport(ip, "ReorderTracksInQueue", "StartingIndex", strconv.Itoa(req.Index), "NumberOfTracks", "1", "InsertBefore", strconv.Itoa(before), "UpdateID", version)
	case "queueRemove":
		return c.transport(ip, "RemoveTrackRangeFromQueue", "UpdateID", version, "StartingIndex", strconv.Itoa(req.Index), "NumberOfTracks", "1")
	}
	return errors.New("unknown queue action")
}

func direct(item model.Item) bool {
	if item.Kind == "radio" || item.Kind == "episode" || radio(item.URI) {
		return true
	}
	if item.Kind != "favorite" {
		return false
	}
	if strings.HasPrefix(item.URI, "x-rincon-cpcontainer:") || strings.HasPrefix(item.URI, "x-rincon-playlist:") || strings.HasPrefix(item.URI, "file:///jffs/settings/savedqueues.rsq#") {
		return false
	}
	class := firstEntry(item.Meta).Class
	return !strings.HasPrefix(class, "object.container") && !strings.HasPrefix(class, "object.item.playlistItem")
}

func (c *Controller) playDirect(ip string, item model.Item) error {
	uri := item.URI
	if item.Kind == "radio" && strings.HasPrefix(uri, "http://") {
		uri = "x-rincon-mp3radio:" + strings.TrimPrefix(uri, "http:")
	}
	if err := c.transport(ip, "SetAVTransportURI", "CurrentURI", uri, "CurrentURIMetaData", makeMeta(item)); err != nil {
		return err
	}
	return c.transport(ip, "Play", "Speed", "1")
}

func (c *Controller) resumeAt(ip string, n int) error {
	if n == 0 {
		return nil
	}
	// Some players accept seek only after they have opened a new HTTP stream.
	var err error
	for i := 0; i < 4; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i) * 250 * time.Millisecond)
		}
		err = c.seek(ip, n)
		var fault *Fault
		if err == nil {
			return nil
		}
		if !errors.As(err, &fault) || fault.Code != "701" {
			break
		}
	}
	return fmt.Errorf("playing from the beginning · resume failed: %w", err)
}

type enqueued struct {
	first, count, total int
	update              string
}

func (c *Controller) add(ip string, items []model.Item, next bool, position int, version string) (enqueued, error) {
	args := []string{"InstanceID", "0"}
	action := "AddURIToQueue"
	if len(items) == 1 {
		args = append(args, "EnqueuedURI", items[0].URI, "EnqueuedURIMetaData", makeMeta(items[0]))
	} else {
		action = "AddMultipleURIsToQueue"
		var uris, metadata []string
		for _, item := range items {
			uris = append(uris, item.URI)
			metadata = append(metadata, makeMeta(item))
		}
		args = append(args, "UpdateID", version, "NumberOfURIs", strconv.Itoa(len(items)), "EnqueuedURIs", strings.Join(uris, " "), "EnqueuedURIsMetaData", strings.Join(metadata, " "), "ContainerURI", "", "ContainerMetaData", "")
	}
	args = append(args, "DesiredFirstTrackNumberEnqueued", strconv.Itoa(position), "EnqueueAsNext", flag(next))
	response, err := c.soap(ip, av, action, args...)
	if err != nil {
		return enqueued{}, err
	}
	firstAdded, added := number(response["FirstTrackNumberEnqueued"]), number(response["NumTracksAdded"])
	if firstAdded == 0 || added == 0 {
		return enqueued{}, errors.New("the speaker could not add the track")
	}
	return enqueued{firstAdded, added, number(response["NewQueueLength"]), strconv.Itoa(number(response["NewUpdateID"]))}, nil
}

func (c *Controller) enqueue(room Room, req request, start bool) (any, error) {
	if start {
		req.Next = false
	}
	if len(req.Items) == 0 {
		return nil, errors.New("choose something to play")
	}
	if req.Seconds < 0 || req.Seconds > 999*3600 {
		return nil, errors.New("invalid resume position")
	}
	for _, item := range req.Items {
		if err := validateItem(item); err != nil {
			return nil, err
		}
	}
	ip := room.IP
	if start && len(req.Items) == 1 && direct(req.Items[0]) {
		if err := c.playDirect(ip, req.Items[0]); err != nil {
			return nil, err
		}
		return map[string]int{"added": 1}, c.resumeAt(ip, req.Seconds)
	}

	added, pos, tail := 0, 0, 0
	version := "0"
	batch := true
	var resumeErr error
	for i := 0; i < len(req.Items); {
		take := 1
		// Let playback begin after one accepted item. Later batches avoid a
		// network round trip per song. Space-delimited URI lists need escaped paths.
		if batch && i != 0 && !req.Next {
			take = min(12, len(req.Items)-i)
			bytes := 0
			for j, it := range req.Items[i : i+take] {
				bytes += len(escape(it.URI)) + len(escape(makeMeta(it)))
				if bytes > 48*1024 || strings.ContainsAny(it.URI, " \t") || it.Kind == "playlist" || it.Kind == "favorite" || it.Container {
					take = max(1, j)
					break
				}
			}
		}
		result, err := c.add(ip, req.Items[i:i+take], !start && req.Next && i == 0, pos, version)
		if err != nil {
			var fault *Fault
			if take > 1 && errors.As(err, &fault) && (fault.Code == "401" || fault.Code == "402") {
				// Fallback only for definitive rejection, never retry a timed-out write.
				batch = false
				continue
			}
			if added > 0 {
				return nil, fmt.Errorf("added %d tracks before the queue stopped: %w", added, err)
			}
			return nil, err
		}
		firstAdded, n := result.first, result.count
		version = result.update
		if !req.Next {
			end := firstAdded + n - 1
			if (tail != 0 && firstAdded != tail+1) || (result.total > 0 && end != result.total) {
				return nil, fmt.Errorf("another controller changed the queue · check the %d tracks added", added+n)
			}
			tail = end
		}
		added += n
		if take > 1 && n != take {
			return nil, fmt.Errorf("speaker accepted %d of %d tracks in this batch", n, take)
		}
		if start && i == 0 {
			// Don't empty the existing queue before the speaker accepts the new
			// source. Append, switch, then discard only the preceding tracks.
			if err := c.jump(room, firstAdded); err != nil {
				return nil, err
			}
			if firstAdded > 1 {
				check, err := c.browse(ip, "Q:0", firstAdded-1, 1)
				if err != nil {
					return nil, fmt.Errorf("playing · unable to check the previous queue: %w", err)
				}
				if check.Total != tail || len(check.Items) != 1 {
					return nil, changed
				}
				if err := c.transport(ip, "RemoveTrackRangeFromQueue", "UpdateID", strconv.FormatUint(uint64(check.Update), 10), "StartingIndex", "1", "NumberOfTracks", strconv.Itoa(firstAdded-1)); err != nil {
					return nil, fmt.Errorf("started playback, but the old queue could not be removed: %w", err)
				}
				tail = n
				version = "0"
			}
			resumeErr = c.resumeAt(ip, req.Seconds)
		}
		if !start && req.Next {
			pos = firstAdded + n
		}
		i += take
	}
	return map[string]int{"added": added}, resumeErr
}
