package signal

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/openpak/minecraft-dungeons/internal/turn"
	"github.com/openpak/minecraft-dungeons/internal/ws"
)

const xmppDomain = "signaling.minecraftservices.com"

var (
	xmlAuthRe     = regexp.MustCompile(`(?is)(<auth\b[^>]*>)([^<]*)(</auth>)`)
	xmlPasswordRe = regexp.MustCompile(`(?i)(password\s*=\s*['"])([^'"]*)(['"])`)
)

// scrubXMPP removes SASL auth payloads and TURN relay passwords from XML logs.
func scrubXMPP(s string) string {
	s = xmlAuthRe.ReplaceAllString(s, "${1}<redacted>${3}")
	s = xmlPasswordRe.ReplaceAllString(s, "${1}<redacted>${3}")
	return s
}

func isXMLFrame(msg []byte) bool {
	return len(bytes.TrimSpace(msg)) > 0 && bytes.TrimSpace(msg)[0] == '<'
}

func (r *Relay) handleXMPP(s *sock, msg []byte) {
	trimmed := bytes.TrimSpace(msg)
	dec := xml.NewDecoder(bytes.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		r.log().Info("signal xmpp invalid", "id", s.id, "err", err)
		return
	}
	se, ok := tok.(xml.StartElement)
	if !ok {
		return
	}

	attr := func(name string) string {
		for _, a := range se.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}

	switch se.Name.Local {
	case "open":
		domain := attr("to")
		if domain == "" {
			domain = xmppDomain
		}
		s.xmppDomain = domain
		openReply := fmt.Sprintf(`<open xmlns='urn:ietf:params:xml:ns:xmpp-framing' from='%s' id='%s' version='1.0'/>`,
			html.EscapeString(domain), html.EscapeString("st-"+s.id))
		var feat string
		if !s.xmppAuthed {
			feat = `<stream:features xmlns:stream='http://etherx.jabber.org/streams'><mechanisms xmlns='urn:ietf:params:xml:ns:xmpp-sasl'><mechanism>PLAIN</mechanism><mechanism>ANONYMOUS</mechanism></mechanisms></stream:features>`
		} else {
			feat = `<stream:features xmlns:stream='http://etherx.jabber.org/streams'><bind xmlns='urn:ietf:params:xml:ns:xmpp-bind'/><session xmlns='urn:ietf:params:xml:ns:xmpp-session'/></stream:features>`
		}
		_ = s.c.WriteText([]byte(openReply))
		_ = s.c.WriteText([]byte(feat))
		r.log().Info("signal xmpp open", "id", s.id, "authed", s.xmppAuthed, "domain", domain)

	case "auth":
		var payload string
		_ = dec.DecodeElement(&payload, &se)
		mech := strings.ToUpper(strings.TrimSpace(attr("mechanism")))
		user := parseSASLUser(mech, strings.TrimSpace(payload))
		if user == "" {
			user = s.id
		}
		s.xmppUser = user
		s.xmppAuthed = true
		r.registerAlias(s, user)
		_ = s.c.WriteText([]byte(`<success xmlns='urn:ietf:params:xml:ns:xmpp-sasl'/>`))
		r.log().Info("signal xmpp auth", "id", s.id, "mechanism", mech, "user", user)

	case "iq":
		iqID := attr("id")
		iqType := attr("type")
		inner, childName, childNS := readInnerXML(trimmed)
		domain := s.xmppDomain
		if domain == "" {
			domain = xmppDomain
		}
		switch {
		case childName == "bind" || childNS == "urn:ietf:params:xml:ns:xmpp-bind":
			res := extractTagText(inner, "resource")
			if res == "" {
				res = s.id
			}
			user := s.xmppUser
			if user == "" {
				user = s.id
			}
			bare := user + "@" + domain
			full := bare + "/" + res
			s.xmppJID = full
			r.registerAlias(s, user)
			r.registerAlias(s, bare)
			r.registerAlias(s, full)
			reply := fmt.Sprintf(`<iq type='result' id='%s'><bind xmlns='urn:ietf:params:xml:ns:xmpp-bind'><jid>%s</jid></bind></iq>`,
				html.EscapeString(iqID), html.EscapeString(full))
			_ = s.c.WriteText([]byte(reply))
			r.log().Info("signal xmpp bind", "id", s.id, "jid", full)

		case childName == "session" || childNS == "urn:ietf:params:xml:ns:xmpp-session":
			reply := fmt.Sprintf(`<iq type='result' id='%s'/>`, html.EscapeString(iqID))
			_ = s.c.WriteText([]byte(reply))

		case childNS == "jabber:iq:genrelaytoken" || strings.Contains(string(trimmed), "jabber:iq:genrelaytoken"):
			ttl := r.TURNTTL
			if ttl == 0 {
				ttl = 12 * time.Hour
			}
			user := s.xmppUser
			if user == "" {
				user = s.id
			}
			cred := turn.Mint(r.TURNSecret, "dungeons-"+user, ttl, r.TURNURLs, time.Now())
			toAttr := ""
			if s.xmppJID != "" {
				toAttr = fmt.Sprintf(` to='%s'`, html.EscapeString(s.xmppJID))
			}
			reply := fmt.Sprintf(
				`<iq type='result' id='%s' from='%s'%s><genrelaytokenresponse xmlns='jabber:iq:genrelaytoken' username='%s' password='%s' ttl='%s'/></iq>`,
				html.EscapeString(iqID),
				html.EscapeString(domain),
				toAttr,
				html.EscapeString(cred.Username),
				html.EscapeString(cred.Password),
				strconv.Itoa(int(ttl.Seconds())),
			)
			_ = s.c.WriteText([]byte(reply))
			r.log().Info("signal xmpp genrelaytoken", "id", s.id, "user", user, "ttl", int(ttl.Seconds()))

		case childName == "ping" || childNS == "urn:xmpp:ping":
			toAttr := ""
			if s.xmppJID != "" {
				toAttr = fmt.Sprintf(` to='%s'`, html.EscapeString(s.xmppJID))
			}
			reply := fmt.Sprintf(`<iq type='result' id='%s' from='%s'%s/>`,
				html.EscapeString(iqID), html.EscapeString(domain), toAttr)
			_ = s.c.WriteText([]byte(reply))

		default:
			if iqType == "get" || iqType == "set" {
				reply := fmt.Sprintf(`<iq type='result' id='%s'/>`, html.EscapeString(iqID))
				_ = s.c.WriteText([]byte(reply))
			}
			r.log().Info("signal xmpp iq", "id", s.id, "iq_type", iqType, "child", childName, "ns", childNS)
		}

	case "presence":
		r.log().Info("signal xmpp presence", "id", s.id, "jid", s.xmppJID)

	case "message":
		to := strings.TrimSpace(attr("to"))
		msgType := attr("type")
		msgID := attr("id")
		inner, _, _ := readInnerXML(trimmed)
		fromJID := s.xmppJID
		if fromJID == "" {
			user := s.xmppUser
			if user == "" {
				user = s.id
			}
			domain := s.xmppDomain
			if domain == "" {
				domain = xmppDomain
			}
			fromJID = user + "@" + domain + "/" + s.id
		}
		dstConn := r.lookupXMPP(s, to)
		forwarded := false
		if dstConn != nil {
			var b strings.Builder
			b.WriteString(`<message from='`)
			b.WriteString(html.EscapeString(fromJID))
			b.WriteString(`' to='`)
			b.WriteString(html.EscapeString(to))
			b.WriteString(`'`)
			if msgType != "" {
				b.WriteString(` type='`)
				b.WriteString(html.EscapeString(msgType))
				b.WriteString(`'`)
			}
			if msgID != "" {
				b.WriteString(` id='`)
				b.WriteString(html.EscapeString(msgID))
				b.WriteString(`'`)
			}
			b.WriteString(`>`)
			b.WriteString(inner)
			b.WriteString(`</message>`)
			forwarded = dstConn.WriteText([]byte(b.String())) == nil
		}
		if forwarded && r.OnCoopConnect != nil && strings.Contains(inner, "CONNECTRESPONSE") {
			r.OnCoopConnect(s.xmppUser, to)
		}
		r.log().Info("signal xmpp message", "from", fromJID, "to", to, "forwarded", forwarded, "frame", Scrub(trimmed))

	case "close":
		_ = s.c.WriteText([]byte(`<close xmlns='urn:ietf:params:xml:ns:xmpp-framing'/>`))
		r.log().Info("signal xmpp close", "id", s.id)

	default:
		r.log().Info("signal xmpp frame", "id", s.id, "tag", se.Name.Local, "frame", Scrub(trimmed))
	}
}

func (r *Relay) registerAlias(s *sock, name string) {
	name = strings.TrimSpace(name)
	if name == "" || name == s.id || len(name) > maxAliasLen {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, exists := r.socks[name]; exists {
		if existing == s {
			return
		}
		// Allow the same authenticated XMPP user to take over its own aliases
		// after a console sleep/reconnect before the stale socket times out.
		if s.xmppUser == "" || !strings.EqualFold(existing.xmppUser, s.xmppUser) {
			return
		}
	}
	if len(s.names)-1 >= MaxAliasesPerSocket {
		return
	}
	r.socks[name] = s
	s.names = append(s.names, name)
}

func (r *Relay) lookupXMPP(sender *sock, to string) *ws.Conn {
	if to == "" {
		return nil
	}
	candidates := []string{to}
	if bare, _, ok := strings.Cut(to, "/"); ok && bare != "" {
		candidates = append(candidates, bare)
	}
	if local, _, ok := strings.Cut(to, "@"); ok && local != "" {
		candidates = append(candidates, local)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range candidates {
		if dst := r.socks[k]; dst != nil && dst != sender && dst.c != nil {
			return dst.c
		}
	}
	return nil
}

func parseSASLUser(mech, b64 string) string {
	if b64 == "" || b64 == "=" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	if mech == "PLAIN" {
		parts := bytes.Split(raw, []byte{0})
		if len(parts) >= 2 && len(parts[1]) > 0 {
			return strings.TrimSpace(string(parts[1]))
		}
		if len(parts) >= 1 && len(parts[0]) > 0 {
			return strings.TrimSpace(string(parts[0]))
		}
	}
	return ""
}

func readInnerXML(frame []byte) (inner, firstChildName, firstChildNS string) {
	// Extract the raw slice between the first '>' and the matching final '</...>'.
	gt := bytes.IndexByte(frame, '>')
	lt := bytes.LastIndex(frame, []byte("</"))
	if gt > 0 && lt > gt {
		inner = string(frame[gt+1 : lt])
	}
	dec := xml.NewDecoder(strings.NewReader(inner))
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			firstChildName = se.Name.Local
			firstChildNS = se.Name.Space
			for _, a := range se.Attr {
				if a.Name.Local == "xmlns" && firstChildNS == "" {
					firstChildNS = a.Value
				}
			}
			break
		}
	}
	return inner, firstChildName, firstChildNS
}

func extractTagText(xmlFrag, tag string) string {
	dec := xml.NewDecoder(strings.NewReader(xmlFrag))
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == tag {
			var txt string
			if dec.DecodeElement(&txt, &se) == nil {
				return strings.TrimSpace(txt)
			}
			return ""
		}
	}
}
