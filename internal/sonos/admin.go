package sonos

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	properties = "DeviceProperties"
	alarmClock = "AlarmClock"
)

// Bounds apply to numeric controls. All other controls are strictly boolean.
// User input is never substituted for an action, argument or EQ type.
var adminBounds = map[string][2]int{
	"bass": {-10, 10}, "treble": {-10, 10}, "delay": {0, 5},
	"subGain": {-15, 15}, "tvLevel": {-15, 15}, "musicLevel": {-15, 15},
	"sleep": {0, 86399}, "balance": {-100, 100},
}

var eqType = map[string]string{
	"night": "NightMode", "speech": "SpeechEnhanceEnabled", "delay": "AudioDelay",
	"sub": "SubEnable", "subGain": "SubGain", "surround": "SurroundEnable",
	"musicFull": "SurroundMode", "tvLevel": "SurroundLevel", "musicLevel": "MusicSurroundLevel",
}

type adminDevice struct {
	Model    string        `xml:"modelName"`
	Software string        `xml:"softwareVersion"`
	Serial   string        `xml:"serialNum"`
	Hardware string        `xml:"hardwareVersion"`
	Services []string      `xml:"serviceList>service>serviceType"`
	Devices  []adminDevice `xml:"deviceList>device"`
}

func (d adminDevice) hasService(service string) bool {
	for _, s := range d.Services {
		if strings.Contains(s, ":service:"+service+":") {
			return true
		}
	}
	for _, sub := range d.Devices {
		if sub.hasService(service) {
			return true
		}
	}
	return false
}

func (d adminDevice) tv() bool {
	model := strings.TrimPrefix(strings.ToLower(d.Model), "sonos ")
	return d.hasService("HTControl") || model == "amp" || model == "ray" ||
		strings.HasPrefix(model, "beam") || strings.HasPrefix(model, "arc") ||
		model == "playbar" || model == "playbase"
}

func (c *Controller) adminDescription(ip string) (adminDevice, error) {
	data, err := c.description(ip)
	if err != nil {
		return adminDevice{}, err
	}
	var root struct {
		Device adminDevice `xml:"device"`
	}
	err = xml.Unmarshal(data, &root)
	return root.Device, err
}

func (c *Controller) deviceDetails(room Room) (any, error) {
	desc, err := c.adminDescription(room.IP)
	zone, zoneErr := c.soap(room.IP, properties, "GetZoneInfo")
	if err != nil && zoneErr != nil {
		return nil, zoneErr
	}
	home, _ := c.soap(room.IP, properties, "GetHouseholdID")
	data := map[string]any{
		"name": room.Name, "roomID": room.ID, "ip": room.IP, "model": desc.Model,
		"serial":    first(zone["SerialNumber"], desc.Serial),
		"software":  first(zone["DisplaySoftwareVersion"], zone["SoftwareVersion"], desc.Software),
		"hardware":  first(zone["HardwareVersion"], desc.Hardware),
		"household": home["CurrentHouseholdID"],
	}
	if err == nil {
		data["tv"] = desc.tv()
		data["lineIn"] = desc.hasService("AudioIn")
	}
	if schedule, e := c.scanTime(room.IP); e == nil {
		data["schedule"] = schedule
	}
	if index, e := c.soap(room.IP, directory, "GetShareIndexInProgress"); e == nil {
		if v, ok := index["IsIndexing"]; ok {
			data["indexing"] = truth(v)
		}
	}
	return data, nil
}

// This is a household setting owned by Sonos, independent of our PC catalogue.
func (c *Controller) scanTime(ip string) (string, error) {
	data, err := c.soap(ip, alarmClock, "GetDailyIndexRefreshTime")
	if err != nil {
		return "", err
	}
	value, ok := data["CurrentDailyIndexRefreshTime"]
	if !ok {
		return "", errors.New("no daily index time reported")
	}
	if value == "" {
		return "", nil
	}
	parsed, err := alarmTime(value)
	if err != nil {
		return "", err
	}
	return parsed[:5], nil
}

func (c *Controller) scheduleScan(ip string, at *string) error {
	if at == nil {
		return errors.New("choose a daily scan time or turn it off")
	}
	when := ""
	if *at != "" {
		parsed, err := time.Parse("15:04", *at)
		if err != nil || len(*at) != 5 {
			return errors.New("choose a valid daily scan time")
		}
		when = parsed.Format("15:04:05")
	}
	_, err := c.soap(ip, alarmClock, "SetDailyIndexRefreshTime", "DesiredDailyIndexRefreshTime", when)
	if err != nil {
		return err
	}
	confirmed, err := c.scanTime(ip)
	if err != nil || confirmed != *at {
		return errors.New("Sonos did not confirm the schedule change · refresh to check")
	}
	return nil
}

// Newer soundbars separate speech intensity from the speech toggle. Only
// retry the legacy spelling when the device explicitly rejects the new one.
func (c *Controller) adminEQ(ip, key, value string) (map[string]string, error) {
	action := "GetEQ"
	args := []string{"InstanceID", "0", "EQType", eqType[key]}
	if value != "" {
		action = "SetEQ"
		args = append(args, "DesiredValue", value)
	}
	data, err := c.soap(ip, render, action, args...)
	var fault *Fault
	if key == "speech" && errors.As(err, &fault) && fault.Code != "" {
		args[3] = "DialogLevel"
		return c.soap(ip, render, action, args...)
	}
	return data, err
}

func (c *Controller) adminTarget(room Room, key string) (string, error) {
	if (key == "sleep" || key == "crossfade") && room.Coordinator != "" && room.Coordinator != room.ID {
		primary, err := c.room(room.Coordinator)
		return primary.IP, err
	}
	return room.IP, nil
}

func (c *Controller) readSetting(room Room, key string) (any, error) {
	ip, err := c.adminTarget(room, key)
	if err != nil {
		return nil, err
	}
	var result map[string]string
	field := ""
	switch key {
	case "led", "buttons":
		name := "LEDState"
		if key == "buttons" {
			name = "ButtonLockState"
		}
		result, err = c.soap(ip, properties, "Get"+name)
		field = "Current" + name
	case "bass", "treble":
		name := map[string]string{"bass": "Bass", "treble": "Treble"}[key]
		result, err = c.soap(ip, render, "Get"+name, "InstanceID", "0")
		field = "Current" + name
	case "loudness":
		result, err = c.soap(ip, render, "GetLoudness", "InstanceID", "0", "Channel", "Master")
		field = "CurrentLoudness"
	case "balance":
		levels := [2]int{}
		for i, ch := range []string{"LF", "RF"} {
			v, e := c.soap(ip, render, "GetVolume", "InstanceID", "0", "Channel", ch)
			if e != nil {
				return nil, e
			}
			n, e := strconv.Atoi(v["CurrentVolume"])
			if e != nil || n < 0 || n > 100 {
				return nil, errors.New("invalid channel level")
			}
			levels[i] = n
		}
		// Standard Sonos balance attenuates one channel. Do not suggest a
		// control if either channel could become louder on a balance edit.
		if max(levels[0], levels[1]) != 100 {
			return nil, errors.New("unsupported channel levels")
		}
		return levels[1] - levels[0], nil
	case "trueplay":
		result, err = c.soap(ip, render, "GetRoomCalibrationStatus", "InstanceID", "0")
		if err == nil && !truth(result["RoomCalibrationAvailable"]) {
			return nil, errors.New("room has no calibration")
		}
		field = "RoomCalibrationEnabled"
	case "crossfade":
		result, err = c.soap(ip, av, "GetCrossfadeMode", "InstanceID", "0")
		field = "CrossfadeMode"
	case "sleep":
		result, err = c.soap(ip, av, "GetRemainingSleepTimerDuration", "InstanceID", "0")
		field = "RemainingSleepTimerDuration"
	default:
		if eqType[key] == "" {
			return nil, errors.New("unknown setting")
		}
		result, err = c.adminEQ(ip, key, "")
		field = "CurrentValue"
	}
	if err != nil {
		return nil, err
	}
	raw, ok := result[field]
	if !ok {
		return nil, errors.New("speaker omitted " + field)
	}
	if key == "sleep" {
		return seconds(raw), nil
	}
	if bounds, numeric := adminBounds[key]; numeric {
		n, e := strconv.Atoi(raw)
		if e != nil || n < bounds[0] || n > bounds[1] {
			return nil, errors.New("invalid " + field)
		}
		return n, nil
	}
	switch strings.ToLower(raw) {
	case "1", "true", "on":
		return key != "buttons", nil // On means the buttons are locked.
	case "0", "false", "off":
		return key == "buttons", nil
	default:
		if key == "speech" && number(raw) > 1 {
			return true, nil
		}
		return nil, errors.New("invalid " + field)
	}
}

func (c *Controller) settings(room Room) (any, error) {
	keys := []string{"bass", "treble", "loudness", "balance", "led", "buttons", "trueplay", "sleep", "crossfade"}
	device, err := c.adminDescription(room.IP)
	channels := room.HTChannelMapSet + ";" + room.ChannelMapSet
	if err != nil || device.tv() {
		keys = append(keys, "night", "speech", "delay")
	}
	if strings.Contains(channels, ":SW") || strings.EqualFold(device.Model, "Sonos Amp") {
		keys = append(keys, "sub", "subGain")
	}
	if strings.Contains(channels, ":LR") || strings.Contains(channels, ":RR") {
		keys = append(keys, "surround", "musicFull", "tvLevel", "musicLevel")
	}
	type reading struct {
		key   string
		value any
		err   error
	}
	results := make(chan reading, len(keys))
	// Bound concurrent requests on slower players. A rejected optional
	// control must not hide the other settings on that speaker.
	work := make(chan string, len(keys))
	for _, key := range keys {
		work <- key
	}
	close(work)
	for range 3 {
		go func() {
			for key := range work {
				value, e := c.readSetting(room, key)
				results <- reading{key, value, e}
			}
		}()
	}
	out := map[string]any{}
	for range keys {
		r := <-results
		if r.err == nil {
			out[r.key] = r.value
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no settings available · check the room is online")
	}
	return out, nil
}

func settingValue(key string, raw json.RawMessage) (int, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, errors.New("a setting value is required")
	}
	if bounds, numeric := adminBounds[key]; numeric {
		var n int
		if err := json.Unmarshal(raw, &n); err != nil || n < bounds[0] || n > bounds[1] {
			return 0, fmt.Errorf("choose %s between %d and %d", key, bounds[0], bounds[1])
		}
		return n, nil
	}
	var on bool
	if err := json.Unmarshal(raw, &on); err != nil {
		return 0, errors.New("choose on or off")
	}
	if on {
		return 1, nil
	}
	return 0, nil
}

func (c *Controller) setSetting(room Room, key string, raw json.RawMessage) error {
	ip, err := c.adminTarget(room, key)
	if err != nil {
		return err
	}
	n, err := settingValue(key, raw)
	if err != nil {
		return err
	}
	v := strconv.Itoa(n)
	switch key {
	case "led", "buttons":
		name, on := "LEDState", n == 1
		if key == "buttons" {
			name, on = "ButtonLockState", n == 0
		}
		state := "Off"
		if on {
			state = "On"
		}
		_, err = c.soap(ip, properties, "Set"+name, "Desired"+name, state)
	case "bass", "treble":
		name := map[string]string{"bass": "Bass", "treble": "Treble"}[key]
		_, err = c.soap(ip, render, "Set"+name, "InstanceID", "0", "Desired"+name, v)
	case "loudness":
		_, err = c.soap(ip, render, "SetLoudness", "InstanceID", "0", "Channel", "Master", "DesiredLoudness", v)
	case "balance":
		// Lower the requested side before restoring the other to full.
		firstSide, secondSide := "LF", "RF"
		if n < 0 {
			firstSide, secondSide, n = "RF", "LF", -n
		}
		_, err = c.soap(ip, render, "SetVolume", "InstanceID", "0", "Channel", firstSide, "DesiredVolume", strconv.Itoa(100-n))
		if err == nil {
			_, err = c.soap(ip, render, "SetVolume", "InstanceID", "0", "Channel", secondSide, "DesiredVolume", "100")
		}
	case "trueplay":
		if _, e := c.readSetting(room, key); e != nil {
			return e
		}
		_, err = c.soap(ip, render, "SetRoomCalibrationStatus", "InstanceID", "0", "RoomCalibrationEnabled", v)
	case "sleep":
		duration := ""
		if n > 0 {
			duration = clock(n)
		}
		err = c.transport(ip, "ConfigureSleepTimer", "NewSleepTimerDuration", duration)
	case "crossfade":
		err = c.transport(ip, "SetCrossfadeMode", "CrossfadeMode", v)
	default:
		if eqType[key] == "" {
			return errors.New("unknown setting")
		}
		_, err = c.adminEQ(ip, key, v)
	}
	return err
}

// Sonos calls this attribute StartTime when listing alarms and
// StartLocalTime when writing one. The speaker owns the local timezone.
type sonosAlarm struct {
	ID       string `xml:"ID,attr" json:"alarmId"`
	Room     string `xml:"RoomUUID,attr" json:"room"`
	Time     string `xml:"StartTime,attr" json:"time"`
	Duration string `xml:"Duration,attr" json:"duration"`
	Repeat   string `xml:"Recurrence,attr" json:"repeat"`
	Enabled  bool   `xml:"Enabled,attr" json:"enabled"`
	Volume   int    `xml:"Volume,attr" json:"volume"`
	Grouped  bool   `xml:"IncludeLinkedZones,attr" json:"grouped"`
	URI      string `xml:"ProgramURI,attr" json:"uri"`
	Meta     string `xml:"ProgramMetaData,attr" json:"meta"`
	Mode     string `xml:"PlayMode,attr" json:"mode"`
}

type alarmList struct {
	Alarms []sonosAlarm `xml:"Alarm" json:"alarms"`
}

var repeatDays = regexp.MustCompile(`^(ONCE|DAILY|WEEKDAYS|WEEKENDS|ON_[0-6]{1,7})$`)

func (c *Controller) listAlarms(ip string) (alarmList, error) {
	data, err := c.soap(ip, alarmClock, "ListAlarms")
	list := alarmList{Alarms: []sonosAlarm{}}
	if err != nil {
		return list, err
	}
	if err := xml.Unmarshal([]byte(data["CurrentAlarmList"]), &list); err != nil {
		return list, errors.New("could not read alarm list from Sonos")
	}
	return list, nil
}

func validAlarmID(id string) bool {
	_, err := strconv.ParseUint(id, 10, 32)
	return err == nil
}

func alarmTime(raw string) (string, error) {
	if len(raw) == 5 {
		raw += ":00"
	}
	t, err := time.Parse("15:04:05", raw)
	if err != nil || len(raw) != 8 {
		return "", errors.New("choose a valid alarm time and duration")
	}
	return t.Format("15:04:05"), nil
}

func (c *Controller) saveAlarm(ip string, a sonosAlarm) error {
	if !validRoom.MatchString(a.Room) {
		return errors.New("choose a room for the alarm")
	}
	if _, err := c.room(a.Room); err != nil {
		return err
	}
	start, err := alarmTime(a.Time)
	if err != nil {
		return err
	}
	if a.Duration != "" {
		a.Duration, err = alarmTime(a.Duration)
		if err != nil {
			return err
		}
	}
	if !repeatDays.MatchString(a.Repeat) {
		return errors.New("invalid alarm repeat schedule")
	}
	if a.Volume < 1 || a.Volume > 100 {
		return errors.New("choose an alarm volume between 1 and 100")
	}
	if a.URI == "" {
		a.URI = "x-rincon-buzzer:0"
		a.Meta = ""
	}
	if len(a.URI) > 16384 || len(a.Meta) > 131072 || strings.IndexFunc(a.URI, unicode.IsControl) >= 0 {
		return errors.New("invalid alarm source")
	}
	switch a.Mode {
	case "":
		a.Mode = "NORMAL"
	case "NORMAL", "SHUFFLE", "SHUFFLE_NOREPEAT", "REPEAT_ALL", "REPEAT_ONE", "SHUFFLE_REPEAT_ONE":
	default:
		return errors.New("invalid alarm play mode")
	}
	action := "CreateAlarm"
	args := []string{
		"StartLocalTime", start, "Duration", a.Duration, "Recurrence", a.Repeat,
		"Enabled", flag(a.Enabled), "RoomUUID", a.Room, "ProgramURI", a.URI,
		"ProgramMetaData", a.Meta, "PlayMode", a.Mode, "Volume", strconv.Itoa(a.Volume),
		"IncludeLinkedZones", flag(a.Grouped),
	}
	if a.ID != "" {
		if !validAlarmID(a.ID) {
			return errors.New("invalid alarm ID")
		}
		action = "UpdateAlarm"
		args = append([]string{"ID", a.ID}, args...)
	}
	_, err = c.soap(ip, alarmClock, action, args...)
	return err
}

func (c *Controller) renameRoom(ip, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("choose a room name of 1 to 32 characters without line breaks")
	}
	attr, err := c.soap(ip, properties, "GetZoneAttributes")
	if err != nil {
		return err
	}
	args := []string{"DesiredZoneName", name, "DesiredIcon", attr["CurrentIcon"], "DesiredConfiguration", attr["CurrentConfiguration"]}
	_, err = c.soap(ip, properties, "SetZoneAttributes", append(args, "DesiredTargetRoomName", "")...)
	var fault *Fault
	if errors.As(err, &fault) && fault.Code == "402" {
		// Older players accept just three arguments.
		_, err = c.soap(ip, properties, "SetZoneAttributes", args...)
	}
	return err
}

func (c *Controller) admin(action string, room Room, body json.RawMessage) (any, error) {
	var req struct {
		Key     string          `json:"key"`
		Value   json.RawMessage `json:"value"`
		Alarm   sonosAlarm      `json:"alarm"`
		AlarmID string          `json:"alarmId"`
		Source  string          `json:"source"`
		Name    string          `json:"name"`
		Time    *string         `json:"time"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, errors.New("invalid room settings")
	}
	var err error
	switch action {
	case "admin.device":
		return c.deviceDetails(room)
	case "admin.settings":
		return c.settings(room)
	case "admin.set":
		err = c.setSetting(room, req.Key, req.Value)
	case "admin.rename":
		err = c.renameRoom(room.IP, req.Name)
	case "admin.tv", "admin.lineIn":
		if room.Coordinator != "" && room.Coordinator != room.ID {
			return nil, errors.New("choose the group coordinator or separate the room before switching inputs")
		}
		uri := "x-sonos-htastream:" + room.ID + ":spdif"
		if action == "admin.lineIn" {
			source, e := c.room(first(req.Source, room.ID))
			if e != nil {
				return nil, e
			}
			uri = "x-rincon-stream:" + source.ID
		}
		err = c.transport(room.IP, "SetAVTransportURI", "CurrentURI", uri, "CurrentURIMetaData", "")
		if err == nil && action == "admin.lineIn" {
			err = c.transport(room.IP, "Play", "Speed", "1")
		}
	case "admin.schedule":
		err = c.scheduleScan(room.IP, req.Time)
	case "admin.reindex":
		// Preserve the user's library grouping during a manual refresh.
		data, e := c.soap(room.IP, directory, "GetAlbumArtistDisplayOption")
		if e != nil {
			return nil, e
		}
		_, err = c.soap(room.IP, directory, "RefreshShareIndex", "AlbumArtistDisplayOption", data["AlbumArtistDisplayOption"])
	case "admin.alarms":
		return c.listAlarms(room.IP)
	case "admin.alarm":
		err = c.saveAlarm(room.IP, req.Alarm)
	case "admin.deleteAlarm":
		if !validAlarmID(req.AlarmID) {
			return nil, errors.New("invalid alarm ID")
		}
		_, err = c.soap(room.IP, alarmClock, "DestroyAlarm", "ID", req.AlarmID)
	default:
		return nil, errors.New("unknown Sonos administration action")
	}
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}
