# The disposable machine of check-ansible.sh: an ssh server to change, and an Ansible
# that root owns to change it with.
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server python3-venv && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /run/sshd && useradd -m -s /bin/sh ops
ARG ANSIBLE_CORE
RUN python3 -m venv /usr/local/opsforge-tools/ansible \
    && /usr/local/opsforge-tools/ansible/bin/pip install -q --no-cache-dir "ansible-core==$ANSIBLE_CORE"
CMD ["/usr/sbin/sshd", "-D", "-e", "-o", "PasswordAuthentication=no"]
