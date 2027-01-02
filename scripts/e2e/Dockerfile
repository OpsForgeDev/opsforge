# Throwaway Linux machine for the end-to-end test: real sudo, real terraform.
FROM hashicorp/terraform:1.17.3 AS terraform
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends sudo expect openssh-server openssh-client python3-venv && rm -rf /var/lib/apt/lists/*
COPY --from=terraform /bin/terraform /usr/local/bin/terraform
# An Ansible that root owns, and this machine itself over ssh as the disposable host.
# 2.19 is the last version for the Python of this image.
RUN python3 -m venv /usr/local/opsforge-tools/ansible && \
    /usr/local/opsforge-tools/ansible/bin/pip install -q --no-cache-dir 'ansible-core>=2.19,<2.20' && mkdir -p /run/sshd
# A password that exists only inside this test image.
RUN useradd -m -s /bin/sh dev && echo 'dev:throwaway-test-only' | chpasswd && usermod -aG sudo dev
RUN useradd -m -s /bin/sh ops && su dev -c "ssh-keygen -q -t ed25519 -N '' -f /home/dev/.ssh/id_ed25519" && \
    install -d -m 700 -o ops /home/ops/.ssh && install -m 600 -o ops /home/dev/.ssh/id_ed25519.pub /home/ops/.ssh/authorized_keys && \
    su dev -c "echo 127.0.0.1 $(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub) >/home/dev/.ssh/known_hosts"
