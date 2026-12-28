#!/bin/sh
# The old server of restore-vm.sh: what it carries, that all of it works there, and its regular backup.
# Sourced by restore-vm.sh; defines only functions and constants.

# own_account makes the account of the old server, whose number the administrator of the new one gets, with the old key.
own_account() {
	ssh-keygen -q -t ed25519 -N '' -C "$own_user" -f "$work/keys/shop"
	need "the account $own_user" "groupadd -g $own_number $own_user && useradd -u $own_number -g $own_user -m -s /bin/bash $own_user &&
		install -d -m 700 -o $own_user -g $own_user /home/$own_user/.ssh &&
		echo '$(cat "$work/keys/shop.pub")' >/home/$own_user/.ssh/authorized_keys && echo notes >/home/$own_user/notes.txt &&
		chown $own_user:$own_user /home/$own_user/.ssh/authorized_keys /home/$own_user/notes.txt &&
		chmod 600 /home/$own_user/.ssh/authorized_keys /home/$own_user/notes.txt &&
		if command -v restorecon >/dev/null; then restorecon -R /home/$own_user; fi"
	own_pass=$(new_secret)
	keep_secret "$own_pass"
	printf '%s:%s\n' "$own_user" "$own_pass" | need "the password of $own_user" chpasswd stdin
	ssh_host old-shop "$own_user" "$work/keys/shop" "$prefix-old"
}

# own_disk gives the old server a disk that the new one does not have, by its UUID in /etc/fstab.
own_disk() {
	need 'the second disk' 'disk=/dev/disk/by-id/virtio-qhoste2edata && mkfs.ext4 -q "$disk" && mkdir -p /mnt/archive &&
		printf "UUID=%s /mnt/archive ext4 defaults 0 2\n" "$(blkid -s UUID -o value "$disk")" >>/etc/fstab &&
		systemctl daemon-reload && mount /mnt/archive && if command -v restorecon >/dev/null; then restorecon -R /mnt/archive; fi
		findmnt -n -o UUID /mnt/archive'
	own_uuid=$out
}

# own_service makes the own service of the old server with its program below /usr/local, its data below /srv, a job of
# cron, a kernel value, a line in /etc/hosts and a setting of SSH. The service answers HTTPS with a certificate that the
# own authority signed, for a name that only the line in /etc/hosts leads to.
own_service() {
	mkdir "$work/own"
	make_certificate "$work/own" "$work/own" 'Example Own CA' "DNS:$own_name"
	case $os in
	rocky*) need 'the own package, git and cron' 'dnf -y -q install tree git-core cronie && systemctl enable --now crond' ;;
	*) need 'the own package, git and cron' 'DEBIAN_FRONTEND=noninteractive apt-get install -y -q tree git cron' ;;
	esac
	need 'the folders of the own service' "mkdir -p /srv/e2e-own/www /srv/e2e-own/tls && echo '$own_page' >/srv/e2e-own/www/index.html"
	need 'the certificate of the own service' 'cat >/srv/e2e-own/tls/server.crt' stdin <"$work/own/server.crt"
	need 'the key of the own service' 'umask 077; cat >/srv/e2e-own/tls/server.key' stdin <"$work/own/server.key"
	need 'the own authority' "cat >$ca_folder/e2e-own-ca.crt && $ca_update" stdin <"$work/own/ca.crt"
	need 'the files of the own service' 'sh -s' stdin <<EOF
set -eu
umask 022
cat >/usr/local/bin/e2e-own-serve <<'PROGRAM'
#!/usr/bin/python3
import functools
import http.server
import ssl

handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory="/srv/e2e-own/www")
server = http.server.ThreadingHTTPServer(("0.0.0.0", $own_port), handler)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain("/srv/e2e-own/tls/server.crt", "/srv/e2e-own/tls/server.key")
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
PROGRAM
printf '#!/bin/sh\ndate +%%s >/srv/e2e-own/tick\n' >/usr/local/bin/e2e-own-tick
chmod 755 /usr/local/bin/e2e-own-serve /usr/local/bin/e2e-own-tick
chown -R $own_user:$own_user /srv/e2e-own
printf '[Unit]\nDescription=e2e own service\n[Service]\nUser=$own_user\nExecStart=/usr/local/bin/e2e-own-serve\nRestart=on-failure\n[Install]\nWantedBy=multi-user.target\n' >/etc/systemd/system/e2e-own.service
printf '* * * * * $own_user /usr/local/bin/e2e-own-tick\n' >/etc/cron.d/e2e-own
printf 'net.ipv4.ip_default_ttl = $own_ttl\n' >/etc/sysctl.d/90-e2e-own.conf
printf '127.0.0.1 $own_name\n' >>/etc/hosts
printf 'MaxSessions 12\n' >/etc/ssh/sshd_config.d/40-e2e-own.conf
sysctl -q -p /etc/sysctl.d/90-e2e-own.conf
systemctl daemon-reload
systemctl enable --now e2e-own.service
sshd -t
systemctl reload $ssh_unit
EOF
	ssh_reloaded
}

# own_stack installs Docker with settings of its own and fail2ban with a setting through their recipes, and binds a
# source with a stack: a database in a volume and an app that keeps writing into a bound folder.
own_stack() {
	case $os in
	rocky*) daemon='{"log-driver": "local", "selinux-enabled": true}' ;;
	*) daemon='{"log-driver": "local"}' ;;
	esac
	need 'the settings of Docker' "mkdir -p /etc/docker && echo '$daemon' >/etc/docker/daemon.json"
	log 'installing Docker, restic and fail2ban on the old server with their recipes'
	need 'installing Docker' 'qhost --output json software install docker --confirm'
	pull_images "$db_image" "$app_image"
	need 'installing restic' 'qhost --output json software install restic --confirm'
	need 'installing fail2ban' 'qhost --output json software install fail2ban maxretry=7 --confirm'
	need 'the setup of the deploy service' 'qhost --output json deploy-service setup --confirm --yes'
	wait_vm 'the deploy service' 60 'qhost --output json status 2>&1 | grep -q "\"deploy_service\": *\"running\""'

	database_pass=$(new_secret)
	keep_secret "$database_pass"
	need 'the folder of the stack' "mkdir -p $stacks/$stack/data"
	need 'the compose file' "cat >$stacks/$stack/compose.yaml" stdin <<EOF
services:
  db:
    image: $db_image
    pull_policy: missing
    restart: unless-stopped
    environment:
      POSTGRES_PASSWORD: \${PG_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U postgres"]
      interval: 2s
      timeout: 3s
      retries: 60
  app:
    image: $app_image
    pull_policy: missing
    restart: unless-stopped
    command: ["sh", "-c", "while :; do date +%s >/data/beat; sleep 2; done"]
    stop_grace_period: 1s
    volumes:
      - ./data:/data
volumes:
  pgdata: {}
EOF
	printf 'PG_PASSWORD=%s\n' "$database_pass" | need 'the secrets of the stack' "umask 077; cat >$stacks/$stack/secrets.env" stdin
	need 'the repository of the source' "cd $stacks && printf 'data/\nsecrets.env\n' >$stack/.gitignore && echo 'kept in the folder' >$stack/data/note.txt &&
		git init -q -b main && git add -A && git -c user.name='E2E Root' -c user.email=root.example.test commit -q -m 'Add the stack $stack'"
	need 'binding the source' "qhost --output json source add $stacks --yes"
	wait_vm "the first run of $stack" 300 "qhost stack runs $stack | grep -q ' succeeded'"
	sql "create table ledger (note text); insert into ledger values ('kept in the database')" >/dev/null || fail 'cannot write the row of the database'
}

# sql runs the statement $1 in the database of the stack and prints the plain result.
sql() {
	vm "docker exec \$(docker ps -q --filter label=com.docker.compose.project=$stack --filter label=com.docker.compose.service=db) psql -h 127.0.0.1 -U postgres -tAc \"$1\""
}

# own_qhost turns the firewall on, opens the port of the own service with its reason, and gives qhost a vault with a
# channel and a control station.
own_qhost() {
	change firewall.enable
	confirm "$change_id"
	change firewall.open "$own_port" tcp "'$own_reason'"
	vault_pass=$(new_secret)
	keep_secret "$vault_pass"
	asked 'qhost --output json vault setup' "$(printf 'New vault passphrase\t%s\nRepeat it\t%s' "$vault_pass" "$vault_pass")"
	keep_secret "$(printf '%s' "$out" | jq -r '.recovery_key // empty')"
	signing=$(new_secret)
	keep_secret "$signing"
	printf 'https://hooks.example.test/e2e\n%s\n' "$signing" |
		need 'the channel' "qhost notify add $channel --type webhook --events backup-failed" stdin
	couple_station
}

# old_works fails unless all of it works on the old server, so that a failure on the new one comes from the restore.
old_works() {
	check 'the own service answers over HTTPS on the old server' soon 30 "curl -fsS https://$own_name:$own_port/ | grep -qx '$own_page'"
	check 'the port of the own service is open on the old server' own_outside
	check 'the job of cron runs on the old server' soon 90 'test -s /srv/e2e-own/tick'
	check 'the vault of the old server is open' vault_open
	check 'the old key logs in on the old server' env ssh -n -F "$work/ssh_config" old-shop true
	[ "$wrong" = 0 ] || fail 'the old server does not work as the scenario needs it'
}

# old_backup connects the target, switches the regular backup on and runs its unit, which also lists the packages and
# describes the host.
old_backup() {
	add_target '' "$(printf 'Type the last group of the key\t@last-group')"
	shown_key
	[ -n "$repository_key" ] || fail 'backup target add shows no key'
	need 'switching the regular backup on' "qhost backup enable $target --confirm"
	run_backup
	need 'reading the package list and the description' 'cd /var/cache/qhost-backup/host && test -s packages.txt && cat host.json'
	log "the description of the old server lacks: $(printf '%s' "$out" | jq -c '.unavailable // []')"
	printf '%s' "$out" | jq -e '.software.chosen_packages | index("tree") != null' >/dev/null ||
		fail 'the description does not name the own package'
}

# old_off ends the old server for good, after its audit log was read.
old_off() {
	old_machine_id=$(vm 'cat /etc/machine-id')
	case $os in rocky*) labels >"$work/old-labels" ;; esac
	read_denials
	old_pid=$(cat "$work/old.pid")
	vm 'systemctl poweroff' 2>/dev/null || true
	i=0
	while kill -0 "$old_pid" 2>/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 90 ] || fail 'the old server does not switch off'
		sleep 1
	done
	rm -f "$work/old.pid"
	log 'the old server is off'
}

scenario_old() {
	port=$ssh_port vm_mac=52:54:00:e2:e0:0a
	qemu-img create -q -f qcow2 "$work/data.qcow2" 1G || fail 'cannot create the second disk'
	boot old 4096 "hostfwd=tcp:127.0.0.1:$own_forward-:$own_port" -drive "file=$work/data.qcow2,if=none,id=data,format=qcow2" \
		-device virtio-blk-pci,drive=data,serial=qhoste2edata
	prepare_server
	install_qhost
	own_account
	own_disk
	own_service
	own_stack
	own_qhost
	old_works
	old_backup
	old_off
}
