# The image workline's CI templates run in: the engine, and the tools its
# roles use, at fixed versions, so a job starts at once instead of building
# them (https://github.com/JN0V/workline/blob/6048ae72ad325c3821041bdb7b542509d32bb9b4/docs/BACKLOG.md, "Install without Go in CI"). No AI agent inside:
# Claude Code is installed by the job that needs it, with its token.
# No gh: only GitLab jobs run in this image, and workline calls
# GitLab's API itself; the GitHub templates use the runner's gh
# (docs/install/github.md#what-the-templates-need).
# Built by .github/workflows/release.yml from the release's linux binary.
# openssh-client: ssh-keygen, with which git signs the bot's commits when
# a project gives it an SSH key (docs/gitlab/signed-commits.md); GnuPG is
# left out, an SSH key signing for every forge.
# bubblewrap, socat: Claude Code's shell boxes each command with them on
# Linux; either missing, the engine does not ask the agent (#900, #906).
FROM node:22-bookworm-slim
ARG GITLEAKS=8.30.1
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git jq openssh-client bubblewrap socat \
 && rm -rf /var/lib/apt/lists/* \
 && cd /tmp \
 && curl -fsSLO "https://github.com/gitleaks/gitleaks/releases/download/v${GITLEAKS}/gitleaks_${GITLEAKS}_linux_x64.tar.gz" \
 && curl -fsSLO "https://github.com/gitleaks/gitleaks/releases/download/v${GITLEAKS}/gitleaks_${GITLEAKS}_checksums.txt" \
 && grep " gitleaks_${GITLEAKS}_linux_x64.tar.gz\$" "gitleaks_${GITLEAKS}_checksums.txt" | sha256sum -c - \
 && tar -xzf "gitleaks_${GITLEAKS}_linux_x64.tar.gz" -C /usr/local/bin gitleaks \
 && rm -f /tmp/*
COPY workline /usr/local/bin/workline
RUN workline version && gitleaks version && command -v ssh-keygen && bwrap --version && socat -V >/dev/null
