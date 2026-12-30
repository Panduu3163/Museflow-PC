package remote

import (
	"errors"
	"net"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// The phone app finds players by multicast DNS service discovery (RFC 6762,
// 6763). This answers for one service and nothing else.

const (
	serviceType = "_museflow-connect._tcp.local."
	allServices = "_services._dns-sd._udp.local."
)

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

type service struct {
	instance, host string // full names, ending in a dot
	port           int
}

func newService(computer string, port int) service {
	clean := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, computer)
	clean = strings.Trim(clean[:min(len(clean), 40)], "-")
	if clean == "" {
		clean = "PC"
	}
	return service{instance: "MuseFlow-" + clean + "." + serviceType, host: "museflow-" + strings.ToLower(clean) + ".local.", port: port}
}

const (
	longLife  = 4500
	shortLife = 120
	// unique marks records that replace what was cached.
	unique = dnsmessage.Class(0x8000)
)

// records are everything about the service, as reached at ip. life scales the
// time to live; 0 takes the records back.
func (s service) records(ip net.IP, flush dnsmessage.Class, life uint32) (ptr, srv, txt, a dnsmessage.Resource) {
	header := func(name string, t dnsmessage.Type, class dnsmessage.Class, ttl uint32) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(name), Type: t, Class: class, TTL: ttl * life}
	}
	var four [4]byte
	copy(four[:], ip.To4())
	ptr = dnsmessage.Resource{Header: header(serviceType, dnsmessage.TypePTR, dnsmessage.ClassINET, longLife),
		Body: &dnsmessage.PTRResource{PTR: dnsmessage.MustNewName(s.instance)}}
	srv = dnsmessage.Resource{Header: header(s.instance, dnsmessage.TypeSRV, dnsmessage.ClassINET|flush, shortLife),
		Body: &dnsmessage.SRVResource{Port: uint16(s.port), Target: dnsmessage.MustNewName(s.host)}}
	txt = dnsmessage.Resource{Header: header(s.instance, dnsmessage.TypeTXT, dnsmessage.ClassINET|flush, longLife),
		Body: &dnsmessage.TXTResource{TXT: []string{""}}}
	a = dnsmessage.Resource{Header: header(s.host, dnsmessage.TypeA, dnsmessage.ClassINET|flush, shortLife),
		Body: &dnsmessage.AResource{A: four}}
	return ptr, srv, txt, a
}

// answer replies to a query packet, or returns nil when it asks about
// something else. legacy is a plain DNS client, which wants its question and
// id back.
func (s service) answer(query []byte, ip net.IP, legacy bool) []byte {
	var m dnsmessage.Message
	if m.Unpack(query) != nil || m.Header.Response {
		return nil
	}
	flush := unique
	if legacy {
		flush = 0
	}
	ptr, srv, txt, a := s.records(ip, flush, 1)
	out := dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true}}
	for _, q := range m.Questions {
		is := func(name string, t dnsmessage.Type) bool {
			return strings.EqualFold(q.Name.String(), name) && (q.Type == t || q.Type == dnsmessage.TypeALL)
		}
		switch {
		case is(serviceType, dnsmessage.TypePTR):
			out.Answers = append(out.Answers, ptr)
			out.Additionals = append(out.Additionals, srv, txt, a)
		case is(allServices, dnsmessage.TypePTR):
			out.Answers = append(out.Answers, dnsmessage.Resource{
				Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(allServices), Type: dnsmessage.TypePTR, Class: dnsmessage.ClassINET, TTL: longLife},
				Body:   &dnsmessage.PTRResource{PTR: dnsmessage.MustNewName(serviceType)}})
		case is(s.instance, dnsmessage.TypeSRV):
			out.Answers = append(out.Answers, srv)
			out.Additionals = append(out.Additionals, a)
			if q.Type == dnsmessage.TypeALL {
				out.Answers = append(out.Answers, txt)
			}
		case is(s.instance, dnsmessage.TypeTXT):
			out.Answers = append(out.Answers, txt)
		case is(s.host, dnsmessage.TypeA):
			out.Answers = append(out.Answers, a)
		}
	}
	if len(out.Answers) == 0 {
		return nil
	}
	if legacy {
		out.Header.ID, out.Questions = m.Header.ID, m.Questions
	}
	packet, err := out.Pack()
	if err != nil {
		return nil
	}
	return packet
}

// notice tells the network the service is there, or gone.
func (s service) notice(ip net.IP, here bool) []byte {
	life := uint32(0)
	if here {
		life = 1
	}
	ptr, srv, txt, a := s.records(ip, unique, life)
	out := dnsmessage.Message{Header: dnsmessage.Header{Response: true, Authoritative: true},
		Answers: []dnsmessage.Resource{ptr, srv, txt, a}}
	packet, _ := out.Pack()
	return packet
}

type responder struct {
	service service
	conns   []*net.UDPConn
	nets    []network
}

// announce answers on every local network.
func announce(computer string, port int) (*responder, error) {
	r := &responder{service: newService(computer, port)}
	for _, n := range networks() {
		conn, err := net.ListenMulticastUDP("udp4", &n.ifi, group)
		if err != nil {
			continue
		}
		// So that discovery also works from this PC.
		ipv4.NewPacketConn(conn).SetMulticastLoopback(true)
		r.conns, r.nets = append(r.conns, conn), append(r.nets, n)
		go r.serve(conn, n)
	}
	if len(r.conns) == 0 {
		return nil, errors.New("this PC is not on a local network phones could reach")
	}
	return r, nil
}

func (r *responder) serve(conn *net.UDPConn, n network) {
	go func() {
		for range 2 {
			if _, err := conn.WriteToUDP(r.service.notice(n.ip, true), group); err != nil {
				return
			}
			time.Sleep(time.Second)
		}
	}()
	buffer := make([]byte, 9000)
	for {
		length, from, err := conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		// Every socket may hear every query; the one on the asker's network
		// answers, with its own address.
		if !n.mask.Contains(from.IP) {
			continue
		}
		legacy := from.Port != group.Port
		to := group
		if legacy {
			to = from
		}
		if packet := r.service.answer(buffer[:length], n.ip, legacy); packet != nil {
			conn.WriteToUDP(packet, to)
		}
	}
}

func (r *responder) close() {
	for i, conn := range r.conns {
		conn.WriteToUDP(r.service.notice(r.nets[i].ip, false), group)
		conn.Close()
	}
}
