#!/bin/bash
# Starts Android and stays up while the lab is in use. Everything kept is on /data.
set -uo pipefail
touch /data/used; rm -f /data/ready
/lab/binder.sh || exit 1
rm -f /var/run/docker.pid; dockerd > /data/dockerd.log 2>&1 &
until docker info >/dev/null 2>&1; do sleep 0.5; done
docker rm -f android >/dev/null 2>&1
docker run -d --name android --privileged -v /data/android:/data -p 127.0.0.1:5555:5555 \
  redroid/redroid:14.0.0_64only-latest androidboot.redroid_width=1080 androidboot.redroid_height=2280 \
  androidboot.redroid_dpi=420 androidboot.redroid_fps=30 androidboot.redroid_gpu_mode=guest androidboot.use_memfd=true
until [ "$(docker exec android getprop sys.boot_completed 2>/dev/null)" = 1 ]; do sleep 0.5; done
adb connect 127.0.0.1:5555
# 10.0.2.2 is "this computer" on Google's emulator, so the app's default address works here too.
ip addr add 10.0.2.2/32 dev lo
/lab/api-link.sh
touch /data/ready; echo ready
# Exiting stops the machine, and with it the bill.
while [ $(( $(date +%s) - $(stat -c %Y /data/used) )) -lt $(( ${IDLE_MINUTES:-30} * 60 )) ]; do sleep 20; done
echo "idle, stopping"
