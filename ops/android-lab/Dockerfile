# The machine Android runs on. Ubuntu 22.04 has the compiler Fly builds its kernel with.
FROM ubuntu:22.04
ENV DEBIAN_FRONTEND=noninteractive ANDROID_SERIAL=127.0.0.1:5555
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends \
      build-essential flex bison bc libssl-dev libelf-dev kmod dwarves \
      docker.io docker-compose-v2 docker-buildx iptables iproute2 \
      adb apksigner zipalign default-jre-headless \
      curl xz-utils ca-certificates git python3 python3-pip socat procps ffmpeg \
 && pip install -q --no-cache-dir uiautomator2==3.2.9 \
 && curl -fsSL https://nodejs.org/dist/v22.12.0/node-v22.12.0-linux-x64.tar.xz | tar xJ -C /usr/local --strip-components=1 \
 && curl -fsSL -o /opt/apktool.jar https://github.com/iBotPeaches/Apktool/releases/download/v2.12.1/apktool_2.12.1.jar \
 && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /etc/docker && echo '{"data-root":"/data/docker","mtu":1420,"dns":["8.8.8.8"],"default-network-opts":{"bridge":{"com.docker.network.driver.mtu":"1420"}}}' > /etc/docker/daemon.json
COPY . /lab
RUN chmod +x /lab/*.sh
CMD ["/lab/boot.sh"]
