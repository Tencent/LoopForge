# Use an isolated build context containing just the statically linked Linux runner.
FROM node:22-bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates git openssh-client bash bubblewrap python3 ripgrep curl \
    && rm -rf /var/lib/apt/lists/*
COPY --chmod=0755 agentflow-runner /usr/local/bin/agentflow-runner
USER node
WORKDIR /home/node
ENTRYPOINT ["/usr/local/bin/agentflow-runner"]
