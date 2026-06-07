# janggi-relay — 장기 온라인 2인 대국 중계서버 (Go)

WebSocket으로 두 클라이언트를 연결해 **방 생성/입장**과 **수(move) 중계**를 처리하는
경량 서버입니다. 상태는 전부 메모리(방 맵)에 있고 DB가 없습니다. 단일 바이너리.

## 실행

```bash
cd server
go run .            # 기본 :8080
PORT=9000 go run .  # 포트 지정
```

빌드해서 배포하려면:

```bash
go build -o janggi-relay .
./janggi-relay
```

- `GET /`        — 안내 텍스트
- `GET /healthz` — `ok`
- `GET /ws`      — WebSocket 엔드포인트 (클라이언트가 접속)

## 프로토콜 (JSON over WebSocket)

| 방향 | 메시지 |
|---|---|
| 클라→서버 | `{"type":"create"}` 방 생성 |
| | `{"type":"join","code":"ABCD"}` 입장 |
| | `{"type":"move","from":{"row":6,"col":0},"to":{"row":5,"col":0}}` |
| | `{"type":"resign"}` · `{"type":"chat","text":"…"}` |
| 서버→클라 | `{"type":"created","code":"ABCD","side":"cho"}` 방장=초(선) |
| | `{"type":"joined","side":"han"}` 입장자=한 |
| | `{"type":"opponent_joined"}` · `{"type":"start"}` |
| | `{"type":"move",…}` 상대 수 중계 · `{"type":"resign"}` |
| | `{"type":"opponent_left"}` · `{"type":"error","message":"…"}` |

방장(host)이 **초(楚)**로 선수, 입장자(guest)가 **한(漢)**입니다. 서버는 두 클라이언트가
같은 `Rules` 엔진을 로컬에서 돌린다는 전제로 수를 그대로 중계합니다(순수 relay).
원하면 서버에도 엔진을 두고 합법수 검증(안티치트)을 추가할 수 있습니다.

## 테스트

```bash
go test ./...                       # 방 생성/입장/중계 통합 테스트
go run ./cmd/opponent ABCD          # 가짜 상대(한)로 ABCD 방에 입장 (개발용)
```

## macOS 앱에서 접속

앱에서 **온라인** 모드 선택 → 서버 주소(기본 `ws://localhost:8080/ws`) →
**방 만들기**(코드 발급) 또는 **입장**(코드 입력). 같은 서버에 붙은 두 클라이언트가
대국합니다. LAN/원격이면 서버 주소를 해당 호스트로 바꾸면 됩니다.

> 추후 Windows(Flutter) 클라이언트도 **같은 서버·같은 프로토콜**로 접속하면 됩니다.
