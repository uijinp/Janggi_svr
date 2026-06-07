// janggi-relay — 장기 2인 온라인 대국용 경량 중계서버.
//
// 클라이언트 둘이 WebSocket으로 접속해 "방"을 만들고/입장한 뒤,
// 서버는 두 소켓 사이에서 수(move)·항복·채팅을 중계한다.
// 상태는 모두 메모리(방 맵)에 있고 DB가 없다. 단일 바이너리로 실행.
//
//   go run .            # 기본 :8080
//   PORT=9000 go run .  # 포트 지정
//
// 프로토콜(JSON, WebSocket text):
//   클라→서버:  {"type":"create"}                                  방 생성
//               {"type":"join","code":"ABCD"}                      방 입장
//               {"type":"move","from":{"row":6,"col":0},"to":{"row":5,"col":0}}
//               {"type":"resign"} / {"type":"chat","text":"…"} / {"type":"rematch"}
//   서버→클라:  {"type":"created","code":"ABCD","side":"cho"}      방장 = 초(아래, 선)
//               {"type":"joined","side":"han"}                     입장자 = 한(위)
//               {"type":"start"}                                   둘 다 모임 → 시작
//               {"type":"move",…} / {"type":"resign"} / {"type":"chat",…}
//               {"type":"opponent_left"} / {"type":"error","message":"…"}

package main

import (
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// MARK: 메시지

type Pos struct {
	Row int `json:"row"`
	Col int `json:"col"`
}

type Msg struct {
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	Side    string `json:"side,omitempty"`
	From    *Pos   `json:"from,omitempty"`
	To      *Pos   `json:"to,omitempty"`
	Text    string `json:"text,omitempty"`
	Message string `json:"message,omitempty"`
}

// MARK: 클라이언트 / 방

type Client struct {
	conn      *websocket.Conn
	send      chan Msg
	hub       *Hub
	side      string // "cho" | "han"
	closeOnce sync.Once
}

type Room struct {
	code    string
	host    *Client // 초(cho), 선수
	guest   *Client // 한(han)
	created time.Time
}

type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
	rng   *rand.Rand
}

func newHub() *Hub {
	return &Hub{
		rooms: make(map[string]*Room),
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

var upgrader = websocket.Upgrader{
	// 데모/사설용 — 모든 오리진 허용. 공개 배포 시 화이트리스트로 제한할 것.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// MARK: 연결 수명주기

func (h *Hub) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &Client{conn: conn, send: make(chan Msg, 16), hub: h}
	go c.writePump()
	c.readPump()
}

func (c *Client) writePump() {
	for m := range c.send {
		if err := c.conn.WriteJSON(m); err != nil {
			break
		}
	}
	c.conn.Close()
}

func (c *Client) readPump() {
	defer c.cleanup()
	for {
		var m Msg
		if err := c.conn.ReadJSON(&m); err != nil {
			return
		}
		c.hub.handle(c, m)
	}
}

func (c *Client) cleanup() {
	c.hub.leave(c)
	c.closeOnce.Do(func() { close(c.send) })
}

// trySend: 닫힌 채널/가득 찬 채널에도 안전하게 비차단 전송.
func (c *Client) trySend(m Msg) {
	defer func() { _ = recover() }()
	select {
	case c.send <- m:
	default:
	}
}

// MARK: 메시지 처리

func (h *Hub) handle(c *Client, m Msg) {
	switch m.Type {
	case "create":
		h.create(c)
	case "join":
		h.join(c, m.Code)
	case "move", "resign", "chat", "rematch":
		h.relay(c, m)
	default:
		c.trySend(Msg{Type: "error", Message: "알 수 없는 메시지: " + m.Type})
	}
}

func (h *Hub) create(c *Client) {
	h.mu.Lock()
	if c.roomLocked(h) != nil {
		h.mu.Unlock()
		c.trySend(Msg{Type: "error", Message: "이미 방에 있습니다"})
		return
	}
	code := h.newCodeLocked()
	h.rooms[code] = &Room{code: code, host: c, created: time.Now()}
	c.side = "cho"
	h.mu.Unlock()
	c.trySend(Msg{Type: "created", Code: code, Side: "cho"})
}

func (h *Hub) join(c *Client, code string) {
	h.mu.Lock()
	room := h.rooms[code]
	if room == nil {
		h.mu.Unlock()
		c.trySend(Msg{Type: "error", Message: "방을 찾을 수 없습니다: " + code})
		return
	}
	if room.guest != nil || room.host == nil {
		h.mu.Unlock()
		c.trySend(Msg{Type: "error", Message: "이미 꽉 찬 방입니다"})
		return
	}
	room.guest = c
	c.side = "han"
	host := room.host
	h.mu.Unlock()

	c.trySend(Msg{Type: "joined", Side: "han"})
	host.trySend(Msg{Type: "opponent_joined"})
	// 양쪽에 시작 신호
	host.trySend(Msg{Type: "start"})
	c.trySend(Msg{Type: "start"})
}

// relay: 같은 방 상대에게 그대로 전달.
func (h *Hub) relay(c *Client, m Msg) {
	h.mu.Lock()
	opp := c.opponentLocked(h)
	h.mu.Unlock()
	if opp == nil {
		c.trySend(Msg{Type: "error", Message: "상대가 없습니다"})
		return
	}
	opp.trySend(m)
}

func (h *Hub) leave(c *Client) {
	h.mu.Lock()
	room := c.roomLocked(h)
	if room == nil {
		h.mu.Unlock()
		return
	}
	var opp *Client
	if room.host == c {
		opp = room.guest
		room.host = nil
	} else if room.guest == c {
		opp = room.host
		room.guest = nil
	}
	// 방이 비면 삭제
	if room.host == nil && room.guest == nil {
		delete(h.rooms, room.code)
	}
	h.mu.Unlock()

	if opp != nil {
		opp.trySend(Msg{Type: "opponent_left"})
	}
}

// roomLocked / opponentLocked: h.mu 보유 상태에서 호출.
func (c *Client) roomLocked(h *Hub) *Room {
	for _, r := range h.rooms {
		if r.host == c || r.guest == c {
			return r
		}
	}
	return nil
}

func (c *Client) opponentLocked(h *Hub) *Client {
	r := c.roomLocked(h)
	if r == nil {
		return nil
	}
	if r.host == c {
		return r.guest
	}
	return r.host
}

func (h *Hub) newCodeLocked() string {
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 헷갈리는 0/O/1/I 제외
	for {
		b := make([]byte, 4)
		for i := range b {
			b[i] = letters[h.rng.Intn(len(letters))]
		}
		code := string(b)
		if _, ok := h.rooms[code]; !ok {
			return code
		}
	}
}

// 오래된 빈 방 정리(안전망).
func (h *Hub) reap() {
	for range time.Tick(5 * time.Minute) {
		h.mu.Lock()
		for code, r := range h.rooms {
			if r.host == nil && r.guest == nil && time.Since(r.created) > 10*time.Minute {
				delete(h.rooms, code)
			}
		}
		h.mu.Unlock()
	}
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	hub := newHub()
	go hub.reap()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.handleWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("장기 중계서버 (janggi-relay) — /ws 로 접속"))
	})

	log.Printf("janggi-relay 서버 시작: http://localhost:%s  (WebSocket: /ws)", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
