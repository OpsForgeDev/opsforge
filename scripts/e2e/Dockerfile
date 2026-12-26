# Throwaway Linux machine for the end-to-end test: real sudo, real terraform.
FROM hashicorp/terraform:1.17.3 AS terraform
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends sudo expect && rm -rf /var/lib/apt/lists/*
COPY --from=terraform /bin/terraform /usr/local/bin/terraform
# A password that exists only inside this test image.
RUN useradd -m -s /bin/sh dev && echo 'dev:throwaway-test-only' | chpasswd && usermod -aG sudo dev
