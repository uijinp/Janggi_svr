#!/bin/bash
#
# deploy.sh — janggi-relay 를 /opt/janggi_svr 에 빌드·설치하고 systemd 서비스로 실행.
# 서버(원격 호스트)에서 실행한다. systemd 단계는 sudo가 필요하다.
#
#   최초:   sudo git clone https://github.com/uijinp/Janggi_svr.git /opt/janggi_svr
#           cd /opt/janggi_svr && sudo chown -R "$USER" . && ./deploy.sh
#   갱신:   cd /opt/janggi_svr && git pull && ./deploy.sh
#
set -euo pipefail
DIR=/opt/janggi_svr
cd "$DIR"

echo "▸ Go 빌드"
go build -o janggi-relay .

echo "▸ systemd 유닛 설치"
sudo cp janggi-relay.service /etc/systemd/system/janggi-relay.service
sudo systemctl daemon-reload
sudo systemctl enable janggi-relay
sudo systemctl restart janggi-relay

echo "▸ 상태"
sudo systemctl --no-pager status janggi-relay | head -12
PORT_IN_USE="$(grep -oE 'PORT=[0-9]+' janggi-relay.service | cut -d= -f2)"
echo "✓ 배포 완료 — ws://<서버주소>:${PORT_IN_USE}/ws  (헬스체크: curl localhost:${PORT_IN_USE}/healthz)"
