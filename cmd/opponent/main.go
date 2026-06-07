// 테스트용 가짜 상대 — 방 코드로 입장해 한(漢)을 둔다.
// 사용: go run ./cmd/opponent CODE [serverURL]
// 동작: 입장 → start 대기 → 상대(초)의 수를 받으면 한 수로 응수, 모든 메시지 출력.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

type Pos struct {
	Row int `json:"row"`
	Col int `json:"col"`
}
type Msg struct {
	Type string `json:"type"`
	Code string `json:"code,omitempty"`
	Side string `json:"side,omitempty"`
	From *Pos   `json:"from,omitempty"`
	To   *Pos   `json:"to,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("사용: go run ./cmd/opponent CODE [serverURL]")
		os.Exit(1)
	}
	code := os.Args[1]
	url := "ws://localhost:8080/ws"
	if len(os.Args) >= 3 {
		url = os.Args[2]
	}

	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		fmt.Println("dial 실패:", err)
		os.Exit(1)
	}
	defer c.Close()

	c.WriteJSON(Msg{Type: "join", Code: code})
	fmt.Printf("[opp] 입장 요청: %s\n", code)

	responded := false
	for {
		var m Msg
		c.SetReadDeadline(time.Now().Add(60 * time.Second))
		if err := c.ReadJSON(&m); err != nil {
			fmt.Println("[opp] 연결 종료:", err)
			return
		}
		fmt.Printf("[opp] 수신: %+v\n", m)

		switch m.Type {
		case "start":
			fmt.Println("[opp] 대국 시작 — 상대(초)의 첫 수를 기다립니다")
		case "move":
			// 상대(초)의 수를 받으면 한 졸을 한 칸 전진시켜 응수 (한 번만)
			if !responded {
				responded = true
				time.Sleep(700 * time.Millisecond)
				mv := Msg{Type: "move", From: &Pos{Row: 3, Col: 2}, To: &Pos{Row: 4, Col: 2}}
				c.WriteJSON(mv)
				fmt.Printf("[opp] 응수 전송: 한 졸 (3,2)→(4,2)\n")
			}
		}
	}
}
