package sonos

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Room describes an addressable Sonos zone, not the individual bonded units.
type Room struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	IP              string `json:"ip"`
	Coordinator     string `json:"coordinator"`
	Volume          int    `json:"volume"`
	Mute            bool   `json:"mute"`
	Online          bool   `json:"online"`
	HTChannelMapSet string `json:"-"`
	ChannelMapSet   string `json:"-"`
}

var validRoom = regexp.MustCompile(`^RINCON_[A-Za-z0-9]{1,48}$`)

func parseRooms(data string) ([]Room, error) {
	type zone struct {
		Coordinator string `xml:"Coordinator,attr"`
		Members     []struct {
			UUID      string `xml:"UUID,attr"`
			ZoneName  string `xml:"ZoneName,attr"`
			Location  string `xml:"Location,attr"`
			Invisible string `xml:"Invisible,attr"`
			Bridge    string `xml:"IsZoneBridge,attr"`
			Satellite string `xml:"IsSatellite,attr"`
			HT        string `xml:"HTSatChanMapSet,attr"`
			Channels  string `xml:"ChannelMapSet,attr"`
		} `xml:"ZoneGroupMember"`
	}
	// S1 and S2 differ in the wrapping of ZoneGroups.
	d := xml.NewDecoder(strings.NewReader(data))
	found := map[string]bool{}
	rooms := []Room{}
	for {
		token, err := d.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "ZoneGroup" {
			continue
		}
		var z zone
		if err := d.DecodeElement(&z, &start); err != nil {
			return nil, err
		}
		if !validRoom.MatchString(z.Coordinator) {
			continue
		}
		for _, m := range z.Members {
			if !validRoom.MatchString(m.UUID) || found[m.UUID] || truth(m.Invisible) || truth(m.Satellite) || truth(m.Bridge) {
				continue
			}
			u, err := url.Parse(m.Location)
			if err != nil || u.User != nil || u.Scheme != "http" || u.Port() != "1400" || !privateIP(u.Hostname()) {
				continue
			}
			found[m.UUID] = true
			rooms = append(rooms, Room{ID: m.UUID, IP: u.Hostname(), Name: first(m.ZoneName, u.Hostname()), Coordinator: z.Coordinator,
				Volume: -1, HTChannelMapSet: m.HT, ChannelMapSet: m.Channels})
			if len(rooms) > 64 {
				return nil, errors.New("unexpectedly large Sonos household")
			}
		}
	}
	if len(rooms) == 0 {
		return nil, errors.New("no visible Sonos rooms reported by this speaker")
	}
	sort.Slice(rooms, func(i, j int) bool {
		a, b := strings.ToLower(rooms[i].Name), strings.ToLower(rooms[j].Name)
		if a == b {
			return rooms[i].ID < rooms[j].ID
		}
		return a < b
	})
	return rooms, nil
}

const device = "urn:schemas-upnp-org:device:ZonePlayer:1"

func speakerReply(data string) bool {
	text := strings.ToLower(data)
	return (strings.HasPrefix(text, "http/1.1 200 ") || strings.HasPrefix(text, "http/1.0 200 ")) && strings.Contains(text, "uuid:rincon_") && strings.Contains(text, strings.ToLower(device))
}

// Listen on each private IPv4 interface. Only the SSDP packet's source IP
// becomes a candidate. LOCATION and any DNS names it contains are ignored.
func ssdp() []string {
	addresses, _ := net.InterfaceAddrs()
	var mu sync.Mutex
	var wg sync.WaitGroup
	ips := []string{}
	seen := map[string]bool{}
	for _, addr := range addresses {
		ip, _, err := net.ParseCIDR(addr.String())
		if err != nil || !privateIP(ip.String()) {
			continue
		}
		wg.Go(func() {
			socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
			if err != nil {
				return
			}
			defer socket.Close()
			multicastAdapter(socket, ip)
			dest := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
			request := []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + device + "\r\n\r\n")
			var buf [4096]byte
			for range 2 {
				socket.SetDeadline(time.Now().Add(1100 * time.Millisecond))
				if _, err := socket.WriteToUDP(request, dest); err != nil {
					return
				}
				for {
					n, sender, err := socket.ReadFromUDP(buf[:])
					if err != nil {
						break
					}
					s := sender.IP.String()
					if privateIP(s) && !sender.IP.Equal(ip) && speakerReply(string(buf[:n])) {
						mu.Lock()
						if !seen[s] && len(ips) < 64 {
							ips = append(ips, s)
							seen[s] = true
						}
						mu.Unlock()
					}
				}
				mu.Lock()
				anyFound := len(ips) > 0
				mu.Unlock()
				if anyFound {
					return
				}
			}
		})
	}
	wg.Wait()
	return ips
}

func (c *Controller) room(id string) (Room, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r, ok := c.rooms[id]
	if !ok {
		return Room{}, errors.New("room unavailable · refresh speakers and choose a room")
	}
	return r, nil
}

func (c *Controller) coordinator(id string) (Room, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r, ok := c.rooms[id]
	if !ok {
		return Room{}, errors.New("choose an available room")
	}
	lead, ok := c.rooms[r.Coordinator]
	if !ok || lead.Coordinator != lead.ID {
		return Room{}, errors.New("group changed · refresh speakers")
	}
	return lead, nil
}

func (c *Controller) IP(id string) (string, error) {
	lead, err := c.coordinator(id)
	return lead.IP, err
}

func (c *Controller) loadTopology(ip string) ([]Room, error) {
	res, err := c.soap(ip, topology, "GetZoneGroupState")
	if err != nil {
		return nil, err
	}
	return parseRooms(res["ZoneGroupState"])
}

func (c *Controller) commitRooms(rooms []Room, seed string, levels bool) []Room {
	if levels {
		var wg sync.WaitGroup
		for i := range rooms {
			wg.Go(func() {
				room := &rooms[i]
				v, err := c.soap(room.IP, render, "GetVolume", "InstanceID", "0", "Channel", "Master")
				if err == nil {
					room.Online = true
					if s := v["CurrentVolume"]; s != "" && number(s) <= 100 {
						room.Volume = number(s)
					}
				} else {
					var f *Fault
					if !errors.As(err, &f) {
						return
					}
					room.Online = true
				}
				m, err := c.soap(room.IP, render, "GetMute", "InstanceID", "0", "Channel", "Master")
				if err == nil {
					room.Mute = truth(m["CurrentMute"])
				}
			})
		}
		wg.Wait()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := map[string]Room{}
	for i, r := range rooms {
		if old, ok := c.rooms[r.ID]; ok && !levels {
			rooms[i].Volume, rooms[i].Mute, rooms[i].Online = old.Volume, old.Mute, old.Online
		}
		next[r.ID] = rooms[i]
	}
	c.rooms = next
	c.seed = seed
	return rooms
}

func (c *Controller) refresh(ip string, scan, levels bool) ([]Room, error) {
	if ip != "" {
		if !privateIP(ip) {
			return nil, errors.New("enter the private IPv4 address of a Sonos speaker")
		}
		rooms, err := c.loadTopology(ip)
		if err != nil {
			return nil, err
		}
		return c.commitRooms(rooms, ip, levels), nil
	}
	c.mu.RLock()
	seed := c.seed
	candidates := []string{}
	for _, r := range c.rooms {
		if r.IP != seed && r.Online {
			candidates = append(candidates, r.IP)
		}
	}
	c.mu.RUnlock()
	if !scan && seed != "" {
		if rooms, err := c.loadTopology(seed); err == nil {
			return c.commitRooms(rooms, seed, levels), nil
		}
	} else {
		candidates = ssdp()
		if seed != "" {
			candidates = append([]string{seed}, candidates...)
		}
	}
	// Don't let a single stale player prevent the others from responding.
	type result struct {
		ip    string
		rooms []Room
	}
	responses := make(chan result, len(candidates))
	for _, s := range candidates {
		go func() {
			rooms, _ := c.loadTopology(s)
			responses <- result{s, rooms}
		}()
	}
	for range candidates {
		r := <-responses
		if len(r.rooms) > 0 {
			return c.commitRooms(r.rooms, r.ip, levels), nil
		}
	}
	if !scan && seed != "" {
		return c.refresh("", true, levels)
	}
	return nil, errors.New("no Sonos system found · check the network or enter a speaker IP")
}

func (c *Controller) linked(r Room) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, other := range c.rooms {
		if other.ID != r.ID && other.Coordinator == r.ID {
			return true
		}
	}
	return false
}

// Allow asynchronous topology propagation before the next operation. We never
// detach the original player until the destination has actually joined it.
func (c *Controller) await(ip string, match func(map[string]Room) bool, levels bool) ([]Room, error) {
	deadline := time.Now().Add(3500 * time.Millisecond)
	for time.Now().Before(deadline) {
		rooms, err := c.loadTopology(ip)
		if err != nil {
			return nil, fmt.Errorf("group change sent · refresh to check membership: %w", err)
		}
		index := map[string]Room{}
		for _, r := range rooms {
			index[r.ID] = r
		}
		if match(index) {
			return c.commitRooms(rooms, ip, levels), nil
		}
		time.Sleep(140 * time.Millisecond)
	}
	return nil, errors.New("the speaker did not confirm the group change · refresh to check membership")
}

func (c *Controller) changeGroup(action, id, target string) ([]Room, error) {
	if _, err := c.refresh("", false, false); err != nil {
		return nil, err
	}
	source, err := c.room(id)
	if err != nil {
		return nil, err
	}
	if action == "leave" {
		if source.Coordinator == source.ID && !c.linked(source) {
			return c.refresh(source.IP, false, true)
		}
		if err := c.transport(source.IP, "BecomeCoordinatorOfStandaloneGroup"); err != nil {
			return nil, err
		}
		return c.await(source.IP, func(rooms map[string]Room) bool {
			for _, r := range rooms {
				if r.ID != id && r.Coordinator == id {
					return false
				}
			}
			return rooms[id].Coordinator == id
		}, true)
	}
	dest, err := c.room(target)
	if err != nil {
		return nil, err
	}
	if source.ID == dest.ID {
		return nil, errors.New("choose two different rooms")
	}
	joining, host := source, dest
	if action == "move" {
		joining, host = dest, source
	}
	lead, err := c.coordinator(host.ID)
	if err != nil {
		return nil, err
	}
	if joining.Coordinator != lead.ID {
		if c.linked(joining) {
			return nil, fmt.Errorf("%s leads another group · separate its rooms first", joining.Name)
		}
		if err := c.transport(joining.IP, "SetAVTransportURI", "CurrentURI", "x-rincon:"+lead.ID, "CurrentURIMetaData", ""); err != nil {
			return nil, err
		}
		result, err := c.await(lead.IP, func(rooms map[string]Room) bool {
			return rooms[joining.ID].Coordinator == lead.ID && rooms[host.ID].Coordinator == lead.ID
		}, action == "join")
		if err != nil || action == "join" {
			return result, err
		}
	} else if action == "join" {
		return c.refresh(lead.IP, false, true)
	}

	// Native delegation carries queue, stream authentication and position. If
	// unsupported, keep both playing so the user can choose how to continue.
	if source.ID == lead.ID {
		err = c.transport(lead.IP, "DelegateGroupCoordinationTo", "NewCoordinator", dest.ID, "RejoinGroup", "0")
		var fault *Fault
		if errors.As(err, &fault) && (fault.Code == "401" || fault.Code == "402") {
			// Older firmware may implement only the standalone action. The
			// remaining members may elect any player to lead their group.
			err = c.transport(source.IP, "BecomeCoordinatorOfStandaloneGroup")
		}
	} else {
		err = c.transport(source.IP, "BecomeCoordinatorOfStandaloneGroup")
	}
	if err != nil {
		return nil, fmt.Errorf("%s joined, but could not detach %s · %w", dest.Name, source.Name, err)
	}
	return c.await(dest.IP, func(rooms map[string]Room) bool {
		final, ok := rooms[dest.ID]
		return ok && rooms[source.ID].Coordinator == source.ID && final.Coordinator != source.ID
	}, true)
}
