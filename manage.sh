#!/bin/bash
# volcproxy 管理脚本

DIR="$(cd "$(dirname "$0")" && pwd)"
PID_FILE="$DIR/data/volcproxy.pid"
LOG_FILE="$DIR/volcproxy.log"
BIN="$DIR/volcproxy"

case "$1" in
  start)
    if [ -f "$PID_FILE" ] && kill -0 "$(cat $PID_FILE)" 2>/dev/null; then
      echo "volcproxy 已在运行 (PID: $(cat $PID_FILE))"
      exit 0
    fi
    cd "$DIR"
    nohup "$BIN" start > "$LOG_FILE" 2>&1 &
    sleep 1
    if curl -s http://localhost:9088/health > /dev/null 2>&1; then
      echo "volcproxy 启动成功"
    else
      echo "volcproxy 启动失败，查看日志: $LOG_FILE"
    fi
    ;;
  stop)
    if [ -f "$PID_FILE" ]; then
      kill "$(cat $PID_FILE)" 2>/dev/null
      rm -f "$PID_FILE"
      echo "volcproxy 已停止"
    else
      pkill -f "$BIN" 2>/dev/null
      echo "volcproxy 已停止"
    fi
    ;;
  restart)
    $0 stop
    sleep 1
    $0 start
    ;;
  status)
    if curl -s http://localhost:9088/health > /dev/null 2>&1; then
      echo "volcproxy 运行中"
      curl -s http://localhost:9089/api/stats/summary
      echo ""
    else
      echo "volcproxy 未运行"
    fi
    ;;
  log)
    tail -f "$LOG_FILE"
    ;;
  *)
    echo "用法: $0 {start|stop|restart|status|log}"
    ;;
esac
