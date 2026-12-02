package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(80, helptopics.Topic{Name: "stack-settings", Short: "Stack settings", Text: stackSettingsTopic})
}

const stackSettingsTopic = `The settings of a stack say how qhost updates, backs up and checks it. They live in the stacks repository as .qatlas/qhost/<stack>.yaml in its root, one file per stack, named by the stack's Compose project name. A stack without settings is deployed but never updated.

The settings are shown and changed only in the terminal interface or with qhost stack settings <stack>, qhost stack settings set <stack> and qhost stack settings remove <stack>; nobody edits the file by hand. The stack detail of the terminal interface has the form Update rules (key e): mode, ceiling, major jump, the observation time in minutes (0 off), the trigger (maintenance window, polling or webhook only) with the interval in seconds for polling, and, per image version variable, a tag filter and a changelog repository. The form Backup (key b) sets the data directories, the volumes ticked from the named volumes of the stack's compose files (a saved volume the files no longer have stays and is marked), the command as a list of arguments, and the retention (keep, maximum age in days). The form Compose files (key I) sets the compose files as a list that can be reordered, at most 16; an empty list removes the entry and leaves the files to the stack's own detection. The form Check (key k) sets the container check on or off and the HTTP check: with it on, the address, the expected status (100 to 599, 200 by default) and how long a run waits after the start for the stack to be ready (ready_within, 1s to 60m, 5m by default); with it off the three fields are ignored and the section holds no probe. The same form sets whether promotions into the stack compare the image fingerprints (promote.compare_images). Each form saves its own section only: saving asks first, commits, and in a remote stack folder pushes, and leaves the other sections as they are. Remove deletes the settings file by a commit, with all its sections, and leaves the stack deployed but never updated; the stack detail offers it as the action Remove settings (key E) after a question marked as far-reaching, and cancelling changes nothing. A stack without settings is reported and nothing is committed. qhost checks them against the stack, writes the file, commits it and pushes the commit. A settings commit does not touch the stack folder and starts no run; the settings act on the next update or deploy. The file is read as data only: unknown fields, a missing version, or a path that is absolute or leaves the stack folder are rejected.

Fields (all optional except version):
- version: 2; format 1 is still read: its check.http.timeout becomes check.http.ready_within as the larger of that value and 5m, and the next save writes format 2 (format 2 refuses timeout)
- compose.files: the compose files of the stack as a list of relative paths inside the stack folder, in merge order like COMPOSE_FILE; it takes precedence over COMPOSE_FILE in .env and over the default names
- update.mode: manual (default) or automatic
- update.trigger: window (default, the maintenance window checks the stack), interval (qhost queries the registries of the stack regularly, also outside the window) or webhook (an external call starts the check); the maintenance window handles only stacks with the trigger window. With interval or webhook, a check that finds an update updates a stack in automatic mode at once, outside the window and kept back by the same marks as in it, and reports a stack in manual mode once per newly available version. A registry that limits requests or cannot be reached doubles the wait of its stacks after each such check, up to 30 minutes (a longer interval stays as it is), until a check of it succeeds. Whatever the trigger, the service asks the registries of a stack once right after its first successful run when nothing is stored about its versions yet, so they show without waiting; that check only stores them, updates nothing and sends no notice, and while a registry limits requests or cannot be reached it is asked again with a doubled wait up to 30 minutes, until the service stops
- update.interval: seconds between two registry queries, from 30 to 86400 (default 60); allowed only with update.trigger: interval and refused otherwise
- update.ceiling: patch, minor (default) or major; the largest version step taken; versions are MAJOR.MINOR.PATCH (SemVer or CalVer), and with CalVer the first part, for example the year, counts as major. A tag is an optional prefix (v, apache-, version-v), the version, an optional variant (-alpine) and an optional build (-ls<n> or -r<n>, the only build markers). Only tags with exactly the prefix, variant and build marker of the running tag are candidates, so a tag without a build never moves to one with a build. A higher build of the same version is an update and counts as a patch; a higher version beats any build of a lower one. Pre-releases such as -rc1 and floating tags such as latest are never taken
- update.major: stepwise (default, one major version at a time) or direct
- update.observe: observation time in minutes after an update by qhost (default 60, 0 off, at most 1440); a failure of the stack in it rolls the update back, and so does a stack that is still not ready (check.http) when it ends, with the cause not-ready (see qhost help containers); an update run that ended not-ready (see qhost help runs) starts it like a succeeded one; a commit that did not come from qhost starts none; qhost status shows a running one as observe with its end and the update commit, plus observe_run, observe_since, observe_variable, observe_from_version and observe_to_version as far as known (observe_from_version is read from the update's run log and is missing once that is gone); a version whose update failed or was rolled back in it is locked for its variable and automatic updates skip it (qhost status shows failed_versions) until a higher version succeeds or qhost stack update <stack> --version <that version> succeeds
- update.tags.<VARIABLE>: optional regular expression a candidate tag must also match; VARIABLE is the image version variable in .env; an entry for a variable no image uses is saved with a warning and has no effect, so renaming a variable takes three steps: add the entry for the new variable, commit the compose files and .env, remove the entry of the old one. Without a filter qhost already takes only complete versions MAJOR.MINOR.PATCH (after any prefix), never a pre-release such as 1.4.0-rc.1 and never a moving tag such as latest or 2, and only tags with the same prefix (the text before the version, such as v, version-v or none), the same variant (the text after the version, such as -alpine) and the same build marker (-ls<n>, -r<n> or none) as the running version. A filter narrows that further and is not anchored: it matches anywhere in the tag, so write ^ and $ yourself, for example ^1\.[0-9]+\.[0-9]+$ to stay on major version 1
- update.changelog.<VARIABLE>: optional GitHub repository (owner/name or a github.com address) whose releases are shown as changelog; it takes precedence over the image label org.opencontainers.image.source, which qhost uses when the variable has no entry
- backup.paths: data folders of the stack (data/ and mounted folders that are no configuration and not tracked by git) or paths below them, for example data/db; other paths are refused when the settings are saved
- backup.volumes: volume keys of the Compose file (the top-level volumes: names), not Docker volume names
- backup.command: a command as a list of arguments, never a shell line (see qhost help backups)
- backup.enabled: true (default) or false; false switches the automatic backups of the stack off, also with a backup section; older qhost versions reject this field as unknown
- backup.retention.keep: number of newest backups to keep (default 7 when no retention is set; the default backup without a backup section keeps 3)
- backup.retention.max_age_days: age limit in days; a backup is kept only while it satisfies every limit that is set
- check.containers: require all containers to be running (default true)
- check.http.url: http or https URL to probe; give either it or service with port
- check.http.service, check.http.port, check.http.path (default /), check.http.scheme (http by default; https does not check the certificate): instead of a URL, a service of the compose files and the port it listens on in its container; every check resolves it anew to the container, independent of any reverse proxy and DNS. A system engine asks the container's address in one of its networks (127.0.0.1 with network_mode: host), a rootless engine the published host port, so saving refuses a service that publishes no such port. Of several containers of a service each must pass; none running, or no address, is red with the reason. Saving also refuses a service the compose files lack
- check.http.status: expected status code (default 200)
- check.http.ready_within: how long a run waits after the start for the stack to be ready, from 1s to 60m (default 5m); a probe that does not get the expected answer in that time, while the containers run, ends the run as not-ready and does not roll it back (see qhost help runs)
- check.http.request_timeout: time of one request, from 1s to ready_within (default 10s); set in the file or with qhost stack settings set, the form keeps it
- check.http.contains: fixed text (1 to 1024 bytes, case matters) the first 64 KiB of the response must contain
- check.http.excludes: fixed text (1 to 1024 bytes, case matters) the first 64 KiB of the response must not contain; the check is green only when status and both texts match, and its messages never quote the response
- promote.compare_images: true or false (default false); a promotion into the stack compares the image fingerprints with the source (see qhost help promote)
- backup needs at least one of paths, volumes, command, unless the section holds only enabled (and no retention)

Example:
version: 2
update:
  mode: automatic
  ceiling: minor
  tags:
    DEMO_APP_VERSION: '^[0-9]+\.[0-9]+\.[0-9]+$'
backup:
  paths: [data/db]
  retention: {keep: 5}
check:
  http: {service: app, port: 8080, path: /health, status: 200, ready_within: 5m}

Image versions stand as variables in the stack's .env, for example image: registry.example.test/demo/app:${DEMO_APP_VERSION}. A fixed or floating tag such as latest leaves the image deploy only; qhost stack check names it (see qhost help stack-capabilities).`
