// Package botclient is the client side of Drift's API for programs that act
// as people: the simulator and the load tester. It signs guests and members
// up, sets their settings, uploads images and finds the socket address, the
// way the web app does.
package botclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/v3danth/free-chat/internal/pow"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// Guest is the card a bot signs up with.
type Guest struct {
	Name     string   `json:"name"`
	Gender   string   `json:"gender"`
	Age      int      `json:"age"`
	Tags     []string `json:"tags"`
	About    string   `json:"about"`
	Location string   `json:"location"`
}

// SignUp makes a guest card and returns its session token.
func SignUp(ctx context.Context, server string, g Guest) (string, error) {
	return SignUpFrom(ctx, server, "", g)
}

// SignUpFrom signs up as if from clientIP, sent as X-Forwarded-For. Only
// a server started with BEHIND_PROXY=true believes it; load tests use it to
// stand in for many people without tripping the per-IP sign-up limit.
func SignUpFrom(ctx context.Context, server, clientIP string, g Guest) (string, error) {
	proof, err := solvedChallenge(ctx, server, clientIP)
	if err != nil {
		return "", fmt.Errorf("sign up %s: %w", g.Name, err)
	}
	body := struct {
		Guest
		AcceptTerms bool      `json:"accept_terms"`
		Proof       pow.Proof `json:"proof"`
	}{g, true, proof}
	var out struct {
		Token string `json:"token"`
	}
	if err := call(ctx, http.MethodPost, server+"/auth/guest", clientIP, "", body, http.StatusCreated, &out); err != nil {
		return "", fmt.Errorf("sign up %s: %w", g.Name, err)
	}
	return out.Token, nil
}

// solvedChallenge does the sign-up proof of work, as the browser's worker
// does. A server with POW_DIFFICULTY=0 hands out none and needs none.
func solvedChallenge(ctx context.Context, server, clientIP string) (pow.Proof, error) {
	var c pow.Challenge
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/auth/challenge", nil)
	if err != nil {
		return pow.Proof{}, err
	}
	if clientIP != "" {
		req.Header.Set("X-Forwarded-For", clientIP)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return pow.Proof{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if err := json.NewDecoder(res.Body).Decode(&c); err != nil {
		return pow.Proof{}, fmt.Errorf("challenge: %w", err)
	}
	if c.Token == "" {
		return pow.Proof{}, nil
	}
	for n := 0; ; n++ {
		if nonce := strconv.Itoa(n); pow.Solves(c.Token, nonce, c.Difficulty) {
			return pow.Proof{Challenge: c.Token, Nonce: nonce}, nil
		}
	}
}

// Member is a guest card plus the login that makes it an account.
type Member struct {
	Guest
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Register makes a member account, as the "join" form does. It returns no
// session: the web app signs in right after, and so must callers (Login).
func Register(ctx context.Context, server string, m Member) error {
	proof, err := solvedChallenge(ctx, server, "")
	if err != nil {
		return fmt.Errorf("register %s: %w", m.Name, err)
	}
	body := struct {
		Member
		AcceptTerms bool      `json:"accept_terms"`
		Proof       pow.Proof `json:"proof"`
	}{m, true, proof}
	if err := call(ctx, http.MethodPost, server+"/auth/register", "", "", body, http.StatusCreated, nil); err != nil {
		return fmt.Errorf("register %s: %w", m.Name, err)
	}
	return nil
}

// Login signs a member in and returns the session token.
func Login(ctx context.Context, server, email, password string) (string, error) {
	body := map[string]any{"email": email, "password": password, "accept_terms": true}
	var out struct {
		Token string `json:"token"`
	}
	if err := call(ctx, http.MethodPost, server+"/auth/login", "", "", body, http.StatusOK, &out); err != nil {
		return "", fmt.Errorf("login: %w", err)
	}
	return out.Token, nil
}

// Uploaded is the server's answer to an image upload.
type Uploaded struct {
	ID       uint64 `json:"id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Animated bool   `json:"animated"`
}

// UploadImage sends one file as the web app's uploadPhoto does: a
// multipart form with a single "image" part carrying the file's name and
// type. A refusal comes back as an *HTTPError.
func UploadImage(ctx context.Context, server, token, filename, contentType string, data []byte) (Uploaded, error) {
	var body bytes.Buffer
	body.Grow(len(data) + 512)
	form := multipart.NewWriter(&body)
	head := textproto.MIMEHeader{}
	head.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "image", "filename": filename}))
	head.Set("Content-Type", contentType)
	part, err := form.CreatePart(head)
	if err != nil {
		return Uploaded{}, err
	}
	if _, err := part.Write(data); err != nil {
		return Uploaded{}, err
	}
	if err := form.Close(); err != nil {
		return Uploaded{}, err
	}
	var out Uploaded
	if err := send(ctx, http.MethodPost, server+"/media/upload", "", token, form.FormDataContentType(), &body, http.StatusCreated, &out); err != nil {
		return Uploaded{}, fmt.Errorf("upload %s: %w", filename, err)
	}
	return out, nil
}

// SetPhoto makes an uploaded image a member's profile photo.
func SetPhoto(ctx context.Context, server, token string, mediaID uint64) error {
	if err := call(ctx, http.MethodPatch, server+"/me", "", token, map[string]uint64{"photo_id": mediaID}, http.StatusOK, nil); err != nil {
		return fmt.Errorf("set photo %d: %w", mediaID, err)
	}
	return nil
}

// Report is what the flag button sends: what is reported and why.
type Report struct {
	TargetType string `json:"target_type"` // message, media or user
	TargetID   uint64 `json:"target_id"`
	Reason     string `json:"reason"`
	Note       string `json:"note,omitempty"`
}

// SendReport files r, as a person does from the report sheet.
func SendReport(ctx context.Context, server, token string, r Report) error {
	if err := call(ctx, http.MethodPost, server+"/reports", "", token, r, http.StatusNoContent, nil); err != nil {
		return fmt.Errorf("report %s %d: %w", r.TargetType, r.TargetID, err)
	}
	return nil
}

// SocketURL is where a session's websocket connects.
func SocketURL(server, token string) (string, error) {
	u, err := url.Parse(server)
	if err != nil {
		return "", err
	}
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	u.Path = "/ws"
	u.RawQuery = url.Values{"token": {token}}.Encode()
	return u.String(), nil
}

// HTTPError is an answer with a status other than the one asked for,
// with the server's message for people.
type HTTPError struct {
	Status  int
	Message string
}

func (e *HTTPError) Error() string {
	return strconv.Itoa(e.Status) + " " + http.StatusText(e.Status) + ": " + e.Message
}

func call(ctx context.Context, method, target, clientIP, token string, in any, want int, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return send(ctx, method, target, clientIP, token, "application/json", bytes.NewReader(body), want, out)
}

// send makes one request and decodes the answer into out; any status but
// want is an *HTTPError.
func send(ctx context.Context, method, target, clientIP, token, contentType string, body io.Reader, want int, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if clientIP != "" {
		req.Header.Set("X-Forwarded-For", clientIP)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != want {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(res.Body).Decode(&e)
		return &HTTPError{Status: res.StatusCode, Message: e.Error}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// ReadFrames reads one websocket message and returns the frames in it. The
// server joins frames that queued up for a client into one message, one
// per line, so a message holds one or more.
func ReadFrames(conn *websocket.Conn) ([][]byte, error) {
	_, msg, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	frames := bytes.Split(msg, []byte{'\n'})
	for i, f := range frames {
		frames[i] = ExpandLine(f)
	}
	return frames, nil
}

// ExpandLine turns a room line in its short form, ["c", id, room_id,
// sender_id, name, content, image, filtered] (see SPEC.md, chat), back
// into the chat object, so bots read every frame the same way. Any other
// frame is returned as it is.
func ExpandLine(frame []byte) []byte {
	if !bytes.HasPrefix(frame, []byte(`["c",`)) {
		return frame
	}
	var a []json.RawMessage
	if json.Unmarshal(frame, &a) != nil || len(a) < 5 {
		return frame
	}
	line := map[string]json.RawMessage{"type": json.RawMessage(`"chat"`), "id": a[1], "room_id": a[2], "sender_id": a[3], "name": a[4]}
	for i, key := range []string{5: "content", 6: "image", 7: "filtered"} {
		if key != "" && i < len(a) {
			line[key] = a[i]
		}
	}
	out, err := json.Marshal(line)
	if err != nil {
		return frame
	}
	return out
}

// ReadHello reads messages until the hello frame and returns it. A server
// sends the people list (and possibly more) before it, so the first
// message is not always the hello. limit bounds how many messages it reads.
func ReadHello(conn *websocket.Conn, limit int) ([]byte, error) {
	for range limit {
		frames, err := ReadFrames(conn)
		if err != nil {
			return nil, err
		}
		for _, f := range frames {
			if bytes.Contains(f, []byte(`"type":"hello"`)) {
				return f, nil
			}
		}
	}
	return nil, errors.New("no hello")
}
