package discovery

import (
	"bytes"
	"encoding/json"
	"net"
	"time"
)

const (
	AppName       = "lanschool-like"
	ProtoVersion  = 1
	DefaultUDPPrt = 45454 // discovery
	DefaultHTTP   = 45455 // agent HTTP/MJPEG
)

// Announce is both the discovery reply and the device entry.
type Announce struct {
	App     string `json:"app"`
	Version int    `json:"v"`
	Cmd     string `json:"cmd"`
	Name    string `json:"name"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	Sharing bool   `json:"sharing"`
}

func broadcastAddr(port int) *net.UDPAddr {
	return &net.UDPAddr{IP: net.IPv4bcast, Port: port}
}

// Respond runs the agent's UDP discovery loop until stop is closed.
func Respond(udpPort, httpPort int, name string, sharing func() bool, stop <-chan struct{}) {
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: udpPort}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return
	}
	defer conn.Close()
	buf := make([]byte, 4096)
	for {
		conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, sender, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stop:
				return
			default:
				continue
			}
		}
		var req Announce
		if json.Unmarshal(buf[:n], &req) != nil || req.App != AppName || req.Cmd != "discover" {
			continue
		}
		reply, err := json.Marshal(Announce{
			App: AppName, Version: ProtoVersion, Cmd: "announce",
			Name: name, Host: sender.IP.String(), Port: httpPort,
			Sharing: sharing(),
		})
		if err != nil {
			continue
		}
		conn.WriteToUDP(reply, sender)
	}
}

// Discover broadcasts a discovery request and collects replies.
func Discover(udpPort int, timeout time.Duration) []Announce {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil
	}
	defer conn.Close()
	req, _ := json.Marshal(Announce{App: AppName, Version: ProtoVersion, Cmd: "discover"})
	for _, dst := range []*net.UDPAddr{broadcastAddr(udpPort), {IP: net.ParseIP("255.255.255.255"), Port: udpPort}} {
		conn.WriteToUDP(req, dst)
	}
	seen := map[string]Announce{}
	buf := make([]byte, 4096)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn.SetReadDeadline(deadline)
		n, sender, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}
		var ann Announce
		if json.Unmarshal(buf[:n], &ann) != nil || ann.App != AppName || ann.Cmd != "announce" {
			continue
		}
		if ann.Host == "" {
			ann.Host = sender.IP.String()
		}
		if bytes.Equal(sender.IP, net.IPv4(127, 0, 0, 1)) || ann.Host == "" {
			ann.Host = sender.IP.String()
		}
		seen[ann.Host] = ann
	}
	out := make([]Announce, 0, len(seen))
	for _, a := range seen {
		out = append(out, a)
	}
	return out
}
