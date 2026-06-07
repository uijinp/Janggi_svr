package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// 테스트 서버를 띄우고 ws:// URL 반환.
func newTestServer(t *testing.T) (string, func()) {
	hub := newHub()
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.handleWS)
	srv := httptest.NewServer(mux)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	return url, srv.Close
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial 실패: %v", err)
	}
	return c
}

func read(t *testing.T, c *websocket.Conn) Msg {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var m Msg
	if err := c.ReadJSON(&m); err != nil {
		t.Fatalf("read 실패: %v", err)
	}
	return m
}

func TestCreateJoinRelay(t *testing.T) {
	url, stop := newTestServer(t)
	defer stop()

	host := dial(t, url)
	defer host.Close()
	guest := dial(t, url)
	defer guest.Close()

	// 1) 방 생성 → created{code, side:cho}
	host.WriteJSON(Msg{Type: "create"})
	created := read(t, host)
	if created.Type != "created" || created.Side != "cho" || created.Code == "" {
		t.Fatalf("created 응답 이상: %+v", created)
	}
	code := created.Code

	// 2) 입장 → joiner: joined{han}, 그리고 양쪽 start
	guest.WriteJSON(Msg{Type: "join", Code: code})
	if j := read(t, guest); j.Type != "joined" || j.Side != "han" {
		t.Fatalf("joined 응답 이상: %+v", j)
	}
	// host는 opponent_joined 후 start
	if m := read(t, host); m.Type != "opponent_joined" {
		t.Fatalf("host opponent_joined 기대, got %+v", m)
	}
	if m := read(t, host); m.Type != "start" {
		t.Fatalf("host start 기대, got %+v", m)
	}
	if m := read(t, guest); m.Type != "start" {
		t.Fatalf("guest start 기대, got %+v", m)
	}

	// 3) host(초)가 수를 두면 guest(한)에게 중계
	host.WriteJSON(Msg{Type: "move", From: &Pos{6, 0}, To: &Pos{5, 0}})
	mv := read(t, guest)
	if mv.Type != "move" || mv.From == nil || mv.To == nil ||
		*mv.From != (Pos{6, 0}) || *mv.To != (Pos{5, 0}) {
		t.Fatalf("move 중계 이상: %+v", mv)
	}

	// 4) guest(한)가 응수 → host에게 중계
	guest.WriteJSON(Msg{Type: "move", From: &Pos{3, 0}, To: &Pos{4, 0}})
	mv2 := read(t, host)
	if mv2.Type != "move" || *mv2.To != (Pos{4, 0}) {
		t.Fatalf("응수 중계 이상: %+v", mv2)
	}

	// 5) guest 퇴장 → host는 opponent_left
	guest.Close()
	if m := read(t, host); m.Type != "opponent_left" {
		t.Fatalf("opponent_left 기대, got %+v", m)
	}
}

func TestJoinUnknownRoom(t *testing.T) {
	url, stop := newTestServer(t)
	defer stop()
	c := dial(t, url)
	defer c.Close()
	c.WriteJSON(Msg{Type: "join", Code: "ZZZZ"})
	if m := read(t, c); m.Type != "error" {
		t.Fatalf("없는 방 입장 시 error 기대, got %+v", m)
	}
}

func TestRoomFull(t *testing.T) {
	url, stop := newTestServer(t)
	defer stop()
	host := dial(t, url); defer host.Close()
	g1 := dial(t, url); defer g1.Close()
	g2 := dial(t, url); defer g2.Close()

	host.WriteJSON(Msg{Type: "create"})
	code := read(t, host).Code
	g1.WriteJSON(Msg{Type: "join", Code: code})
	read(t, g1) // joined
	g2.WriteJSON(Msg{Type: "join", Code: code})
	if m := read(t, g2); m.Type != "error" {
		t.Fatalf("꽉 찬 방 입장 시 error 기대, got %+v", m)
	}
}
