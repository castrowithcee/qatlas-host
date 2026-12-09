# Git platform of one environment: the base image from deps with the SSH settings and three seeded demo stacks
# repositories. It also serves as the SFTP server of the backup targets: the account e2e-backup is a third name for
# git with a plain shell, which the SFTP subsystem of sshd needs, and the same authorized keys.
ARG BASE
FROM ${BASE}

RUN useradd -o -u "$(id -u git)" -g git --home-dir /srv/git --no-create-home --shell /bin/sh e2e-backup \
	&& usermod -p '*' e2e-backup

COPY git-sshd.conf /etc/ssh/sshd_config.d/qhoste2e.conf
COPY demo-stacks /usr/local/share/demo-stacks
COPY demo-stacks-second /usr/local/share/demo-stacks-second
COPY demo-stacks-root /usr/local/share/demo-stacks-root
COPY git-entrypoint.sh /usr/local/bin/git-entrypoint.sh

ENTRYPOINT ["/usr/local/bin/git-entrypoint.sh"]
