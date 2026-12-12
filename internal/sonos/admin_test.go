package sonos

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type adminTransport func(host, action, body string) string

func (f adminTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	_, action, _ := strings.Cut(strings.Trim(r.Header.Get("SOAPAction"), `"`), "#")
	payload := ""
	if r.Body != nil {
		data, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		payload = string(data)
	}
	result := f(r.URL.Hostname(), action, payload)
	code := 200
	if result == "unsupported" {
		code = 500
		result = `<s:Fault xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><detail><UPnPError><errorCode>402</errorCode></UPnPError></detail></s:Fault>`
	} else if action != "" {
		result = `<u:` + action + `Response xmlns:u="urn:example">` + result + `</u:` + action + `Response>`
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(result)), Header: http.Header{}}, nil
}

func fakeAdmin(handler adminTransport) *Controller {
	c := New()
	c.client = &http.Client{Transport: handler}
	c.rooms["RINCON_1"] = Room{ID: "RINCON_1", Coordinator: "RINCON_1", IP: "192.168.1.10", Name: "Office"}
	c.rooms["RINCON_2"] = Room{ID: "RINCON_2", Coordinator: "RINCON_1", IP: "192.168.1.11", Name: "Lounge", HTChannelMapSet: "RINCON_2:LF,RF;RINCON_3:SW;RINCON_4:LR;RINCON_5:RR"}
	return c
}

func TestAdminReadCapabilities(t *testing.T) {
	c := fakeAdmin(func(host, action, body string) string {
		switch action {
		case "":
			return `<root><device><modelName>Sonos Beam</modelName><deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:AudioIn:1</serviceType></service></serviceList></device></deviceList></device></root>`
		case "GetZoneInfo":
			return "<SerialNumber>test-serial</SerialNumber>"
		case "GetBass":
			return "<CurrentBass>-8</CurrentBass>"
		case "GetTreble":
			return "<CurrentTreble>0</CurrentTreble>"
		case "GetButtonLockState":
			return "<CurrentButtonLockState>On</CurrentButtonLockState>"
		case "GetLEDState":
			return "<CurrentLEDState>On</CurrentLEDState>"
		case "GetRoomCalibrationStatus":
			return "<RoomCalibrationAvailable>0</RoomCalibrationAvailable><RoomCalibrationEnabled>1</RoomCalibrationEnabled>"
		case "GetRemainingSleepTimerDuration":
			if host != "192.168.1.10" {
				t.Errorf("misrouted timer to %s", host)
			}
			return "<RemainingSleepTimerDuration>00:14:59</RemainingSleepTimerDuration>"
		case "GetVolume":
			if strings.Contains(body, "<Channel>RF</Channel>") {
				return "<CurrentVolume>87</CurrentVolume>"
			}
			return "<CurrentVolume>100</CurrentVolume>"
		case "GetEQ":
			if strings.Contains(body, "<EQType>DialogLevel</EQType>") {
				return "<CurrentValue>1</CurrentValue>"
			}
			if strings.Contains(body, "<EQType>SubGain</EQType>") {
				return "<CurrentValue>-5</CurrentValue>"
			}
		}
		return "unsupported"
	})
	data, err := c.Call("admin.device", json.RawMessage(`{"id":"RINCON_2"}`))
	if err != nil {
		t.Fatal(err)
	}
	d := data.(map[string]any)
	if d["tv"] != true || d["lineIn"] != true || d["serial"] != "test-serial" {
		t.Fatal(d)
	}
	settings, err := c.Call("admin.settings", json.RawMessage(`{"id":"RINCON_2"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"bass": -8, "treble": 0, "buttons": false, "led": true, "sleep": 899, "balance": -13, "speech": true, "subGain": -5}
	if !reflect.DeepEqual(settings, want) {
		t.Fatalf("got %#v, want %#v", settings, want)
	}
}

func TestAdminAlarmRoundTrip(t *testing.T) {
	xmlList := `<Alarms><Alarm ID="7" StartTime="07:20:00" Duration="" Recurrence="ON_156" Enabled="0" RoomUUID="RINCON_1" ProgramURI="x-sonosapi-stream:s1?a=1&amp;b=2" ProgramMetaData="&lt;title&gt;Day &amp;amp; Night&lt;/title&gt;" PlayMode="NORMAL" Volume="12" IncludeLinkedZones="1"/></Alarms>`
	commands := []string{}
	c := fakeAdmin(func(host, action, body string) string {
		commands = append(commands, action)
		switch action {
		case "ListAlarms":
			return "<CurrentAlarmList>" + escape(xmlList) + "</CurrentAlarmList>"
		case "UpdateAlarm":
			for _, want := range []string{"<ID>7</ID><StartLocalTime>07:20:00</StartLocalTime>", "<Enabled>1</Enabled>", "<IncludeLinkedZones>1</IncludeLinkedZones>", "<ProgramMetaData>&lt;title&gt;Day &amp;amp; Night&lt;/title&gt;</ProgramMetaData>", "<ProgramURI>x-sonosapi-stream:s1?a=1&amp;b=2</ProgramURI>"} {
				if !strings.Contains(body, want) {
					t.Fatalf("missing %s in %s", want, body)
				}
			}
		case "CreateAlarm":
			if !strings.Contains(body, "<StartLocalTime>09:45:00</StartLocalTime><Duration>01:00:00</Duration>") || !strings.Contains(body, "<ProgramURI>x-rincon-buzzer:0</ProgramURI>") || strings.Contains(body, "<ID>") {
				t.Fatal(body)
			}
		case "DestroyAlarm":
			if !strings.Contains(body, "<ID>7</ID>") {
				t.Fatal(body)
			}
		}
		return ""
	})
	data, err := c.Call("admin.alarms", json.RawMessage(`{"id":"RINCON_2"}`))
	if err != nil {
		t.Fatal(err)
	}
	alarms := data.(alarmList).Alarms
	if len(alarms) != 1 || alarms[0].Enabled || alarms[0].Repeat != "ON_156" {
		t.Fatal(data)
	}
	alarms[0].Enabled = true
	payload, _ := json.Marshal(map[string]any{"id": "RINCON_2", "alarm": alarms[0]})
	if _, err = c.Call("admin.alarm", payload); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Call("admin.alarm", json.RawMessage(`{"id":"RINCON_2","alarm":{"room":"RINCON_1","time":"09:45","enabled":true,"repeat":"DAILY","volume":12,"duration":"01:00"}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Call("admin.deleteAlarm", json.RawMessage(`{"id":"RINCON_2","alarmId":"7"}`)); err != nil {
		t.Fatal(err)
	}
	if strings.Join(commands, ",") != "ListAlarms,UpdateAlarm,CreateAlarm,DestroyAlarm" {
		t.Fatal(commands)
	}
}

func TestAdminCommands(t *testing.T) {
	tests := []struct{ action, params, host, op, fragment string }{
		{"set", `"key":"bass","value":-2`, "192.168.1.11", "SetBass", "<DesiredBass>-2</DesiredBass>"},
		{"set", `"key":"buttons","value":true`, "192.168.1.11", "SetButtonLockState", "<DesiredButtonLockState>Off</DesiredButtonLockState>"},
		{"set", `"key":"sleep","value":900`, "192.168.1.10", "ConfigureSleepTimer", "<NewSleepTimerDuration>00:15:00</NewSleepTimerDuration>"},
		{"set", `"key":"sleep","value":0`, "192.168.1.10", "ConfigureSleepTimer", "<NewSleepTimerDuration></NewSleepTimerDuration>"},
		{"set", `"key":"surround","value":true`, "192.168.1.11", "SetEQ", "<EQType>SurroundEnable</EQType><DesiredValue>1</DesiredValue>"},
		{"rename", `"name":"Movie & TV"`, "192.168.1.11", "SetZoneAttributes", "<DesiredZoneName>Movie &amp; TV</DesiredZoneName><DesiredIcon>icon</DesiredIcon>"},
		{"reindex", `"key":""`, "192.168.1.11", "RefreshShareIndex", "<AlbumArtistDisplayOption>ITUNES</AlbumArtistDisplayOption>"},
	}
	for _, tt := range tests {
		hits := 0
		c := fakeAdmin(func(host, action, body string) string {
			switch action {
			case "GetZoneAttributes":
				return "<CurrentIcon>icon</CurrentIcon>"
			case "GetAlbumArtistDisplayOption":
				return "<AlbumArtistDisplayOption>ITUNES</AlbumArtistDisplayOption>"
			}
			hits++
			if host != tt.host || action != tt.op || !strings.Contains(body, tt.fragment) {
				t.Errorf("%s %s %s", host, action, body)
			}
			return ""
		})
		_, err := c.Call("admin."+tt.action, json.RawMessage(`{"id":"RINCON_2",`+tt.params+`}`))
		if err != nil || hits != 1 {
			t.Errorf("%s : %d commands, %v", tt.action, hits, err)
		}
	}
}

func TestAdminRejectsInvalidWrites(t *testing.T) {
	var mu sync.Mutex
	commands := 0
	c := fakeAdmin(func(host, action, body string) string { mu.Lock(); commands++; mu.Unlock(); return "" })
	for _, tt := range []struct{ action, params string }{
		{"set", `"key":"bass","value":-11`},
		{"set", `"key":"led","value":1`},
		{"set", `"key":"unknown","value":true`},
		{"set", `"key":"sleep","value":86400`},
		{"set", `"key":"sleep","value":null`},
		{"rename", `"name":"  "`},
		{"deleteAlarm", `"alarmId":"x"`},
		{"alarm", `"alarm":{"room":"RINCON_1","time":"25:00","repeat":"ONCE","volume":10}`},
		{"alarm", `"alarm":{"room":"RINCON_1","time":"12:00","repeat":"ON_7","volume":10}`},
		{"alarm", `"alarm":{"room":"RINCON_1","time":"12:00","repeat":"DAILY","volume":101}`},
		{"lineIn", `"source":"RINCON_UNKNOWN"`},
	} {
		if _, err := c.Call("admin."+tt.action, json.RawMessage(`{"id":"RINCON_1",`+tt.params+`}`)); err == nil {
			t.Error("accepted invalid command", tt)
		}
	}
	if commands != 0 {
		t.Fatal("invalid command reached speaker")
	}
}

func TestAdminScheduleReadback(t *testing.T) {
	at := ""
	c := fakeAdmin(func(host, action, body string) string {
		switch action {
		case "GetDailyIndexRefreshTime":
			return "<CurrentDailyIndexRefreshTime>" + at + "</CurrentDailyIndexRefreshTime>"
		case "SetDailyIndexRefreshTime":
			switch {
			case strings.Contains(body, "<DesiredDailyIndexRefreshTime>03:15:00</DesiredDailyIndexRefreshTime>"):
				at = "03:15:00"
			case strings.Contains(body, "<DesiredDailyIndexRefreshTime></DesiredDailyIndexRefreshTime>"):
				at = ""
			case strings.Contains(body, "<DesiredDailyIndexRefreshTime>01:00:00</DesiredDailyIndexRefreshTime>"):
				// Simulate a player replying OK without changing its schedule.
			default:
				t.Fatal(body)
			}
		default:
			t.Fatal(action)
		}
		return ""
	})
	for _, when := range []string{"03:15", ""} {
		if _, err := c.Call("admin.schedule", json.RawMessage(`{"id":"RINCON_1","time":"`+when+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{`{}`, `{"time":null}`, `{"time":"99:11"}`, `{"time":"01:00"}`} {
		if _, err := c.admin("admin.schedule", c.rooms["RINCON_1"], json.RawMessage(bad)); err == nil {
			t.Errorf("unexpected success for %s", bad)
		}
	}
}

func TestAdminInputRouting(t *testing.T) {
	actions := []string{}
	c := fakeAdmin(func(host, action, body string) string {
		actions = append(actions, action)
		if host != "192.168.1.10" {
			t.Error(host)
		}
		if action == "SetAVTransportURI" && !strings.Contains(body, "<CurrentURI>x-rincon-stream:RINCON_2</CurrentURI>") {
			t.Error(body)
		}
		return ""
	})
	if _, err := c.Call("admin.lineIn", json.RawMessage(`{"id":"RINCON_1","source":"RINCON_2"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call("admin.tv", json.RawMessage(`{"id":"RINCON_2"}`)); err == nil {
		t.Fatal("non-coordinator should not switch input")
	}
	if strings.Join(actions, ",") != "SetAVTransportURI,Play" {
		t.Fatal(actions)
	}
}
