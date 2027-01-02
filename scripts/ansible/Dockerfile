# The disposable machine of check-ansible.sh: an ssh server to change, and an Ansible
# that root owns to change it with. ANSIBLE_CORE=debian takes the package of Debian.
ARG DEBIAN=trixie
FROM debian:${DEBIAN}-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates openssh-server python3-venv sudo \
    && mkdir -p /run/sshd && useradd -m -s /bin/sh ops \
    && echo 'ops ALL=(ALL) NOPASSWD: ALL' >/etc/sudoers.d/ops && chmod 440 /etc/sudoers.d/ops
ARG ANSIBLE_CORE
RUN if [ "$ANSIBLE_CORE" = debian ]; then apt-get install -y --no-install-recommends ansible-core; \
    else python3 -m venv /usr/local/opsforge-tools/ansible \
    && /usr/local/opsforge-tools/ansible/bin/pip install -q --no-cache-dir "ansible-core==$ANSIBLE_CORE"; fi
ENV PATH=/usr/local/opsforge-tools/ansible/bin:/usr/sbin:/usr/bin:/sbin:/bin
RUN ansible-galaxy collection install ansible.posix:2.0.0 -p /usr/share/ansible/collections && rm -rf /root/.ansible
CMD ["/usr/sbin/sshd", "-D", "-e", "-o", "PasswordAuthentication=no"]
