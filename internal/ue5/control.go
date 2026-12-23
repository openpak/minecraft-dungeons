package ue5

import (
	"fmt"
	"strconv"
	"strings"
)

// ControlMessageType matches UE 5.6 NMT_* control channel message IDs.
type ControlMessageType uint8

const (
	NMTHello               ControlMessageType = 0
	NMTWelcome             ControlMessageType = 1
	NMTUpgrade             ControlMessageType = 2
	NMTChallenge           ControlMessageType = 3
	NMTNetspeed            ControlMessageType = 4
	NMTLogin               ControlMessageType = 5
	NMTFailure             ControlMessageType = 6
	NMTJoin                ControlMessageType = 9
	NMTJoinSplit           ControlMessageType = 10
	NMTSkip                ControlMessageType = 11
	NMTAbort               ControlMessageType = 12
	NMTPCSwap              ControlMessageType = 13
	NMTActorChannelFailure ControlMessageType = 14
	NMTDebugText           ControlMessageType = 15
	NMTNetGUIDAssign       ControlMessageType = 16
	NMTBeaconIntro         ControlMessageType = 22
	NMTCloseReason         ControlMessageType = 23
	NMTBeaconAssignGUID    ControlMessageType = 24
	NMTBeaconNetGUIDAck    ControlMessageType = 25
)

func (t ControlMessageType) String() string {
	switch t {
	case NMTHello:
		return "NMT_Hello"
	case NMTWelcome:
		return "NMT_Welcome"
	case NMTUpgrade:
		return "NMT_Upgrade"
	case NMTChallenge:
		return "NMT_Challenge"
	case NMTNetspeed:
		return "NMT_Netspeed"
	case NMTLogin:
		return "NMT_Login"
	case NMTFailure:
		return "NMT_Failure"
	case NMTJoin:
		return "NMT_Join"
	case NMTJoinSplit:
		return "NMT_JoinSplit"
	case NMTNetGUIDAssign:
		return "NMT_NetGUIDAssign"
	case NMTCloseReason:
		return "NMT_CloseReason"
	default:
		return fmt.Sprintf("NMT_%d", uint8(t))
	}
}

// HelloMsg is NMT_Hello (verified against 0x2f743a0 & 0x2f7b3ec in MCD2 v1.2.2.0).
type HelloMsg struct {
	IsLittleEndian        uint8
	RemoteNetworkVersion  uint32
	EncryptionToken       string
	RemoteNetworkFeatures uint16
}

// WelcomeMsg is NMT_Welcome sent by the server after Login succeeds.
type WelcomeMsg struct {
	MapName     string
	GameName    string
	RedirectURL string
}

// ChallengeMsg is NMT_Challenge sent by the server after NMT_Hello.
type ChallengeMsg struct {
	Challenge string
}

// NetspeedMsg is NMT_Netspeed.
type NetspeedMsg struct {
	NewNetSpeed int32
}

// LoginMsg is NMT_Login sent by the client in response to NMT_Challenge.
type LoginMsg struct {
	ClientResponse     string
	RequestURL         string
	UniqueIDBytes      []byte
	OnlinePlatformName string
}

// FailureMsg is NMT_Failure sent by the server to reject a client cleanly.
type FailureMsg struct {
	ErrorMsg string
}

// SpicewoodLoginOptions holds the 7 verified Spicewood URL options constructed
// at 0x54b4000..0x54b42d4 and validated in ADungeonsGameMode::PreLogin (0x5498d80).
type SpicewoodLoginOptions struct {
	Map                 string
	PrimaryUserID       string
	PartyUserID         string
	ActiveCharacter     string
	Platform            string
	NumGameplayTagNodes int
	ODTCheck            string
	FeatureCheck        uint32
	SplitscreenCount    int
	RawOptions          map[string]string
}

// ParseSpicewoodLoginURL parses a UE travel URL such as
// "/Game/Spicewood/Maps/Overworld/Overworld?PrimaryUserId=abc?PartyUserId=def?ActiveCharacter=uuid?Platform=SWITCH?NumGameplayTagNodes=123?ODTCheck=xyz?FeatureCheck=42".
func ParseSpicewoodLoginURL(raw string) SpicewoodLoginOptions {
	out := SpicewoodLoginOptions{
		SplitscreenCount: 1,
		RawOptions:       map[string]string{},
	}
	parts := strings.Split(raw, "?")
	if len(parts) > 0 {
		out.Map = parts[0]
	}
	for _, opt := range parts[1:] {
		if opt == "" {
			continue
		}
		k, v, hasEq := strings.Cut(opt, "=")
		if !hasEq {
			out.RawOptions[k] = ""
			continue
		}
		out.RawOptions[k] = v
		switch strings.ToLower(k) {
		case "primaryuserid":
			out.PrimaryUserID = v
		case "partyuserid":
			out.PartyUserID = v
		case "activecharacter":
			out.ActiveCharacter = v
		case "platform":
			out.Platform = v
		case "numgameplaytagnodes":
			if n, err := strconv.Atoi(v); err == nil {
				out.NumGameplayTagNodes = n
			}
		case "odtcheck":
			out.ODTCheck = v
		case "featurecheck":
			if u, err := strconv.ParseUint(v, 10, 32); err == nil {
				out.FeatureCheck = uint32(u)
			}
		case "splitscreencount":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.SplitscreenCount = n
			}
		}
	}
	return out
}

// EncodeHello serializes NMT_Hello.
func EncodeHello(m HelloMsg) ([]byte, int) {
	w := NewBitWriter(128)
	w.WriteUint8(uint8(NMTHello))
	w.WriteUint8(m.IsLittleEndian)
	w.WriteUint32(m.RemoteNetworkVersion)
	w.WriteFString(m.EncryptionToken)
	w.WriteUint16(m.RemoteNetworkFeatures)
	return w.Bytes(), w.NumBits()
}

// EncodeChallenge serializes NMT_Challenge.
func EncodeChallenge(m ChallengeMsg) ([]byte, int) {
	w := NewBitWriter(128)
	w.WriteUint8(uint8(NMTChallenge))
	w.WriteFString(m.Challenge)
	return w.Bytes(), w.NumBits()
}

// EncodeLogin serializes NMT_Login (matching FUniqueNetIdRepl byte-size + encoding).
func EncodeLogin(m LoginMsg) ([]byte, int) {
	w := NewBitWriter(512)
	w.WriteUint8(uint8(NMTLogin))
	w.WriteFString(m.ClientResponse)
	w.WriteFString(m.RequestURL)
	// FUniqueNetIdRepl: uint8 EncodingFlags (0 = empty, or len-prefixed bytes).
	if len(m.UniqueIDBytes) == 0 {
		w.WriteUint8(0)
	} else {
		w.WriteUint8(uint8(len(m.UniqueIDBytes)))
		w.WriteBytes(m.UniqueIDBytes)
	}
	w.WriteFString(m.OnlinePlatformName)
	return w.Bytes(), w.NumBits()
}

// EncodeWelcome serializes NMT_Welcome.
func EncodeWelcome(m WelcomeMsg) ([]byte, int) {
	w := NewBitWriter(256)
	w.WriteUint8(uint8(NMTWelcome))
	w.WriteFString(m.MapName)
	w.WriteFString(m.GameName)
	w.WriteFString(m.RedirectURL)
	return w.Bytes(), w.NumBits()
}

// EncodeNetspeed serializes NMT_Netspeed.
func EncodeNetspeed(m NetspeedMsg) ([]byte, int) {
	w := NewBitWriter(64)
	w.WriteUint8(uint8(NMTNetspeed))
	w.WriteInt32(m.NewNetSpeed)
	return w.Bytes(), w.NumBits()
}

// EncodeFailure serializes NMT_Failure.
func EncodeFailure(m FailureMsg) ([]byte, int) {
	w := NewBitWriter(128)
	w.WriteUint8(uint8(NMTFailure))
	w.WriteFString(m.ErrorMsg)
	return w.Bytes(), w.NumBits()
}

// EncodeJoin serializes NMT_Join.
func EncodeJoin() ([]byte, int) {
	w := NewBitWriter(16)
	w.WriteUint8(uint8(NMTJoin))
	return w.Bytes(), w.NumBits()
}

// DecodedControlMessage holds one decoded ControlChannel message.
type DecodedControlMessage struct {
	Type        ControlMessageType
	Hello       *HelloMsg
	Welcome     *WelcomeMsg
	Challenge   *ChallengeMsg
	Netspeed    *NetspeedMsg
	Login       *LoginMsg
	Failure     *FailureMsg
	CloseReason string
	RawData     []byte
}

// DecodeControlMessage decodes a single NMT_* control message from a ControlChannel bunch.
func DecodeControlMessage(data []byte, dataBits int) (*DecodedControlMessage, error) {
	r := NewBitReader(data, dataBits)
	msgType, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	out := &DecodedControlMessage{Type: ControlMessageType(msgType), RawData: data}
	switch out.Type {
	case NMTHello:
		le, err := r.ReadUint8()
		if err != nil {
			return nil, err
		}
		ver, err := r.ReadUint32()
		if err != nil {
			return nil, err
		}
		tok, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		var feat uint16
		if r.BitsLeft() >= 16 {
			feat, err = r.ReadUint16()
			if err != nil {
				return nil, err
			}
		}
		out.Hello = &HelloMsg{
			IsLittleEndian:        le,
			RemoteNetworkVersion:  ver,
			EncryptionToken:       tok,
			RemoteNetworkFeatures: feat,
		}
	case NMTChallenge:
		ch, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		out.Challenge = &ChallengeMsg{Challenge: ch}
	case NMTWelcome:
		m, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		g, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		var redir string
		if r.BitsLeft() >= 32 {
			redir, _ = r.ReadFString()
		}
		out.Welcome = &WelcomeMsg{MapName: m, GameName: g, RedirectURL: redir}
	case NMTNetspeed:
		sp, err := r.ReadInt32()
		if err != nil {
			return nil, err
		}
		out.Netspeed = &NetspeedMsg{NewNetSpeed: sp}
	case NMTFailure:
		e, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		out.Failure = &FailureMsg{ErrorMsg: e}
	case NMTLogin:
		resp, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		reqURL, err := r.ReadFString()
		if err != nil {
			return nil, err
		}
		uid, err := readUniqueNetIDRepl(r)
		if err != nil {
			return nil, err
		}
		var plat string
		if r.BitsLeft() >= 32 {
			plat, _ = r.ReadFString()
		}
		out.Login = &LoginMsg{
			ClientResponse:     resp,
			RequestURL:         reqURL,
			UniqueIDBytes:      uid,
			OnlinePlatformName: plat,
		}
	case NMTCloseReason:
		if reason, err := r.ReadFString(); err == nil {
			out.CloseReason = reason
		}
	case NMTJoin, NMTJoinSplit, NMTSkip, NMTAbort:
		// No required payload for NMT_Join.
	}
	return out, nil
}

// readUniqueNetIDRepl decodes UE 5.6 FUniqueNetIdRepl::NetSerialize.
// Supports empty (0), encoded (bit 0 set -> type hash + FString/bytes), and raw
// length-prefixed forms used by OSS subsystems.
func readUniqueNetIDRepl(r *BitReader) ([]byte, error) {
	if r.BitsLeft() < 8 {
		return nil, nil
	}
	flags, err := r.ReadUint8()
	if err != nil {
		return nil, err
	}
	if flags == 0 {
		return nil, nil
	}
	// If UE5 EncodingFlags has bit 0 set (NonEmpty) and high bits indicate
	// encoded hash (0x1F = OnlineSubsystem string), read the encoded payload.
	// In simple raw mode, flags is the byte length.
	if int(flags)*8 <= r.BitsLeft() {
		return r.ReadBytes(int(flags))
	}
	// Fallback: consume FString if bit-encoded UniqueNetIdRepl.
	s, err := r.ReadFString()
	if err != nil {
		return nil, err
	}
	return []byte(s), nil
}
