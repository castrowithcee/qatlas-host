package vpnhub

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The moving package carries a hub to another host: its private key, network, port, DNS name and every member, so that
// all of them connect to the new hub without a change. It is encrypted with a password the admin chooses, and is
// the only place outside the configuration file where the private key of the hub ever lies.
//
// Format, one line of text: MovePrefix, then base64 of
//
//	version (1 byte) | PBKDF2 iterations (4 bytes, big endian) | salt (16) | nonce (12) | AES-256-GCM sealed JSON of Move
//
// The key is PBKDF2 with HMAC-SHA-256 of the password. The first 21 bytes (version, iterations, salt) are the additional
// data of the seal, so a changed iteration count or salt fails like a wrong password.
const (
	// MovePrefix starts every moving package.
	MovePrefix = "qhost-vpn-move-v1:"
	// MinMovePassword is the shortest password of a moving package: the package is a file that may lie around.
	MinMovePassword = 12
	// MoveFormat is the format number of the content.
	MoveFormat = 1

	moveVersion    = 1
	moveIterations = 600_000
	moveSaltLen    = 16
	moveHeaderLen  = 1 + 4 + moveSaltLen
	// maxMoveIterations bounds what a package may ask for, so a made-up package cannot keep the host busy.
	maxMoveIterations = 10_000_000
	// MaxMovePackage bounds a package that is read.
	MaxMovePackage = 1 << 20
)

// ErrWrongPassword is what a package that does not open says: a wrong password and a changed package look the same.
var ErrWrongPassword = errors.New("the package does not open: the password is wrong or the file is damaged")

// Move is the content of a moving package.
type Move struct {
	Format     int      `json:"format"`
	DNSName    string   `json:"dns_name"`
	Network    string   `json:"network"`
	Port       int      `json:"port"`
	PrivateKey string   `json:"private_key"`
	Members    []Member `json:"members,omitempty"`
}

// NewMove is the content for the hub of the state with its private key. Open invitations stay behind: they are
// single use and expire, so the new hub starts without them.
func NewMove(st State, privateKey string) (Move, error) {
	if st.Hub == nil {
		return Move{}, errors.New("this host is not the hub of a WireGuard network")
	}
	m := Move{Format: MoveFormat, DNSName: st.Hub.DNSName, Network: st.Hub.Network, Port: st.Hub.Port, PrivateKey: privateKey, Members: st.Members}
	return m, m.Check()
}

// Settings are the settings the hub of the package was set up with.
func (m Move) Settings() (Settings, error) {
	return ParseSettings(m.DNSName, m.Network, fmt.Sprint(m.Port))
}

// State is the state file of the new hub, with the members as they joined and the public key of the hub.
func (m Move) State() (State, error) {
	s, err := m.Settings()
	if err != nil {
		return State{}, err
	}
	pub, err := PublicKey(m.PrivateKey)
	if err != nil {
		return State{}, err
	}
	hub := NewHub(s)
	hub.PublicKey = pub
	return State{Format: Format, Hub: &hub, Members: m.Members}, nil
}

// Check refuses a package that holds anything the setup of a hub would refuse. It reads the state through the same
// parser as the state file, so members are held to the same rules.
func (m Move) Check() error {
	if m.Format != MoveFormat {
		return fmt.Errorf("the package has the format number %d; this qhost reads %d", m.Format, MoveFormat)
	}
	st, err := m.State()
	if err != nil {
		return err
	}
	data, err := st.Marshal()
	if err != nil {
		return err
	}
	if _, err := ParseState(data); err != nil {
		return err
	}
	return nil
}

// Counts are the hosts, the devices and, of the devices, those that send their internet traffic through the hub.
func (m Move) Counts() (hosts, devices, internet int) {
	for _, mem := range m.Members {
		switch {
		case !mem.Device:
			hosts++
		case mem.Internet:
			devices, internet = devices+1, internet+1
		default:
			devices++
		}
	}
	return hosts, devices, internet
}

// Config is the configuration file of the new hub: the key of the old one, then each member as a peer, and with nat the
// NAT lines when a device sends its internet traffic through the hub.
func (m Move) Config(nat bool) ([]byte, error) {
	s, err := m.Settings()
	if err != nil {
		return nil, err
	}
	conf := s.Config(m.PrivateKey)
	for _, mem := range m.Members {
		if conf, err = AddPeer(conf, mem); err != nil {
			return nil, err
		}
	}
	if _, _, internet := m.Counts(); nat && internet > 0 {
		conf = SetNAT(conf, s.Network, true)
	}
	return conf, nil
}

// SealMove encrypts the content with the password into the text of a moving package, one line.
func SealMove(m Move, password []byte) ([]byte, error) {
	if len(password) < MinMovePassword {
		return nil, fmt.Errorf("the password of a moving package has at least %d characters", MinMovePassword)
	}
	if err := m.Check(); err != nil {
		return nil, err
	}
	plain, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	defer clear(plain)
	header := make([]byte, moveHeaderLen, moveHeaderLen+12)
	header[0] = moveVersion
	binary.BigEndian.PutUint32(header[1:5], moveIterations)
	if _, err := rand.Read(header[5:]); err != nil {
		return nil, err
	}
	aead, err := moveCipher(password, header)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	raw := aead.Seal(append(header, nonce...), nonce, plain, header[:moveHeaderLen])
	return []byte(MovePrefix + base64.StdEncoding.EncodeToString(raw) + "\n"), nil
}

// OpenMove decrypts the text of a moving package with the password and checks its content.
func OpenMove(pkg, password []byte) (Move, error) {
	text := strings.TrimSpace(string(pkg))
	rest, ok := strings.CutPrefix(text, MovePrefix)
	if !ok {
		return Move{}, errors.New("this is not a moving package of qhost: it does not start with " + MovePrefix)
	}
	raw, err := base64.StdEncoding.DecodeString(rest)
	if err != nil || len(raw) < moveHeaderLen+12+16 || raw[0] != moveVersion {
		return Move{}, errors.New("this is not a moving package of qhost of a format this qhost reads")
	}
	iterations := binary.BigEndian.Uint32(raw[1:5])
	if iterations < 1 || iterations > maxMoveIterations {
		return Move{}, errors.New("the package asks for a number of iterations that is not usable")
	}
	aead, err := moveCipher(password, raw[:moveHeaderLen])
	if err != nil {
		return Move{}, err
	}
	nonce, sealed := raw[moveHeaderLen:moveHeaderLen+aead.NonceSize()], raw[moveHeaderLen+aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, sealed, raw[:moveHeaderLen])
	if err != nil {
		return Move{}, ErrWrongPassword
	}
	defer clear(plain)
	var m Move
	dec := json.NewDecoder(bytes.NewReader(plain))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Move{}, fmt.Errorf("the package opened, but its content is not usable: %w", err)
	}
	if err := m.Check(); err != nil {
		return Move{}, fmt.Errorf("the package opened, but its content is not usable: %w", err)
	}
	return m, nil
}

// moveCipher derives the key from the password and the header (iterations and salt) and returns the AEAD.
func moveCipher(password, header []byte) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, string(password), header[5:moveHeaderLen], int(binary.BigEndian.Uint32(header[1:5])), 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
