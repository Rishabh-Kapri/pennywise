#!/bin/bash
# Points 10.0.2.2:5151 at the demo API, if it's there.
pkill socat
docker start lab-postgres-1 lab-redis-1 >/dev/null 2>&1 && sleep 2 && docker start lab-api-1 >/dev/null 2>&1 || exit 0
ip=$(docker inspect lab-api-1 -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
setsid socat TCP-LISTEN:5151,bind=10.0.2.2,fork,reuseaddr "TCP:$ip:5151" >/dev/null 2>&1 &
