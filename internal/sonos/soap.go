// Package sonos controls an existing local Sonos household through its LAN
// services. Only speaker addresses from validated topology can be targeted.
package sonos

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	av        = "AVTransport"
	render    = "RenderingControl"
	group     = "GroupRenderingControl"
	topology  = "ZoneGroupTopology"
	directory = "ContentDirectory"
)

func privateIP(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.IsPrivate() && ip.To4() != nil && !strings.Contains(s, ":")
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func truth(s string) bool { return s == "1" || strings.EqualFold(s, "true") }
func flag(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
func number(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
func first(options ...string) string {
	for _, s := range options {
		if s = strings.TrimSpace(s); s != "" && s != "NOT_IMPLEMENTED" {
			return s
		}
	}
	return ""
}
func seconds(value string) int {
	parts := strings.Split(strings.SplitN(value, ".", 2)[0], ":")
	if len(parts) != 3 {
		return 0
	}
	h, m, s := number(parts[0]), number(parts[1]), number(parts[2])
	if h > 99999 || m > 59 || s > 59 {
		return 0
	}
	return h*3600 + m*60 + s
}
func clock(n int) string { return fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60) }

func speakerClient() *http.Client {
	// Loopback proxies and redirects would break reachability and permit
	// an untrusted UPnP response to redirect the client to arbitrary hosts.
	return &http.Client{
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 1700 * time.Millisecond}).DialContext,
			MaxIdleConnsPerHost: 4, MaxConnsPerHost: 6, IdleConnTimeout: 30 * time.Second,
		},
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type Fault struct {
	Code   string
	Action string
	Status int
}

func (f *Fault) Error() string {
	detail := ""
	switch f.Code {
	case "701":
		detail = " · unavailable for this source or group"
	case "714":
		detail = " · unsupported audio format"
	case "716":
		detail = " · speaker could not find this resource"
	case "800":
		detail = " · check the group coordinator"
	case "":
		return fmt.Sprintf("Sonos %s failed (HTTP %d)", f.Action, f.Status)
	}
	return fmt.Sprintf("Sonos %s failed (UPnP %s%s)", f.Action, f.Code, detail)
}

func (c *Controller) description(ip string) ([]byte, error) {
	if !privateIP(ip) {
		return nil, errors.New("use the speaker’s private IPv4 address")
	}
	res, err := c.client.Get("http://" + ip + ":1400/xml/device_description.xml")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Sonos device description returned HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

func (c *Controller) soap(ip, service, action string, args ...string) (map[string]string, error) {
	if !privateIP(ip) {
		return nil, errors.New("use the speaker’s private IPv4 address")
	}
	path := "/"
	switch service {
	case av, render, group:
		path = "/MediaRenderer/"
	case directory:
		path = "/MediaServer/"
	case topology, "AlarmClock", "DeviceProperties": // rooted directly on the player
	default:
		return nil, errors.New("unknown Sonos service")
	}
	ns := "urn:schemas-upnp-org:service:" + service + ":1"
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:` + action + ` xmlns:u="` + ns + `">`)
	for i := 0; i < len(args); i += 2 {
		b.WriteString("<" + args[i] + ">")
		xml.EscapeText(&b, []byte(args[i+1]))
		b.WriteString("</" + args[i] + ">")
	}
	b.WriteString("</u:" + action + "></s:Body></s:Envelope>")
	req, err := http.NewRequest(http.MethodPost, "http://"+ip+":1400"+path+service+"/Control", strings.NewReader(b.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+ns+"#"+action+`"`)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Sonos at %s for %s: %w", ip, action, err)
	}
	defer res.Body.Close()
	// The player embeds escaped XML (queue, metadata, topology) in text fields.
	// Decode only the named response, never security-sensitive tag names from callers.
	d := xml.NewDecoder(io.LimitReader(res.Body, 4<<20))
	for {
		t, e := d.Token()
		if e != nil {
			if res.StatusCode != 200 {
				return nil, &Fault{Action: action, Status: res.StatusCode}
			}
			return nil, fmt.Errorf("invalid Sonos response to %s", action)
		}
		start, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local == "Fault" {
			var fault struct {
				Code string `xml:"detail>UPnPError>errorCode"`
			}
			_ = d.DecodeElement(&fault, &start)
			if len(fault.Code) > 8 {
				fault.Code = ""
			}
			return nil, &Fault{Action: action, Status: res.StatusCode, Code: fault.Code}
		}
		if res.StatusCode == 200 && start.Name.Local == action+"Response" {
			var data struct {
				Values []struct {
					XMLName xml.Name
					Value   string `xml:",chardata"`
				} `xml:",any"`
			}
			if err := d.DecodeElement(&data, &start); err != nil {
				return nil, err
			}
			result := make(map[string]string, len(data.Values))
			for _, v := range data.Values {
				result[v.XMLName.Local] = first(v.Value)
			}
			// Drain the closing Body and Envelope so connections can be reused.
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
			return result, nil
		}
	}
}

func (c *Controller) transport(ip, action string, args ...string) error {
	_, err := c.soap(ip, av, action, append([]string{"InstanceID", "0"}, args...)...)
	return err
}
