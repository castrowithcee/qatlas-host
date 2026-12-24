package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(22, helptopics.Topic{Name: "areas", Short: "Purpose areas: showing and hiding the deploy area, the default, and the file that holds the choice", Text: areasShort, Full: areasTopic})
}

const areasShort = `A purpose area is a part of qhost that only some hosts need. There are two: deploy, with the stacks, runs, containers, proposals and the settings of the deploy service instances, and control, the control station that shows the hosts this host is coupled to.

- sudo qhost area off deploy only hides the area. No service is stopped and nothing is removed: a deploy service that stays set up keeps deploying on its schedule.
- sudo qhost area on deploy shows it again. On a host without a deploy service it names the setup, sudo qhost deploy-service setup.
- Without a choice deploy is on when a deploy service or an instance for a rootless engine is set up, else off. Control is never detected: it is on only after sudo qhost area on control. Switching it on only shows the area.
- The terminal interface switches it in Settings > Areas; hidden, the main point Deployment is gone, with its stacks, runs, containers, proposals and settings of the instances.
- qhost area show needs no sudo for an administrator in the group qhost.

Examples:
- qhost area show
- sudo qhost area off deploy
- sudo qhost area on control

The complete text is in the manual: man qhost.`

const areasTopic = `A purpose area is a part of qhost that only some hosts need, so the interface shows it only where it is wanted. There are two areas. Deploy is the stacks, runs, containers, proposals and the settings of the deploy service instances, and the deploy part of the overview. Control is the control station: the hosts this host is coupled to, with their state and their stacks. A control station asks its hosts read-only questions over SSH with the key of this instance, and an administrator can send a host that gave the role propose a proposal with qhost control propose, also to restart, update or deploy one of its stacks, which changes nothing until an administrator of that host applies it. With qhost control handover it leads the move of a stack from one coupled host to another, with qhost control move that of several, each step approved on these hosts. The coupled hosts see nothing of it or of each other, but for such a move, for which each of the two learns the name this host has for the other. The choice is a display choice. Switching an area off stops no service, removes no stack, state or file and changes no schedule: a deploy service that stays set up keeps deploying on its schedule, and sudo qhost uninstall stays a step of its own.

Where it is kept:
- The choice is the file /etc/qhost/areas.json in the configuration folder of the host service (owned by root and the group qhost, mode 0750), mode 0644, so the host service and the administrators in the group qhost read it; it holds no secret. It holds the format number (schema) and, per area, true or false. Only the client running under sudo writes it, never through a link, and not into a folder that is not owned by root or that group or others can write. A file that cannot be read or has a format number this version does not read is never overwritten (see qhost help troubleshooting); until it is fixed or moved aside, show names the cause and the default applies. Choices for areas of a newer version stay in the file when this version changes another.
- Instances for rootless engines do not read /etc/qhost and need no choice.
- A host that was set up before the file existed has none, which is the normal state: deploy is on where a deploy service or an instance for a rootless engine is set up, off otherwise. Control is off without a choice, on every host, so no existing host changes.

In the terminal interface Settings > Areas shows the choice and switches it with e, after a question that says a deploy service keeps running; as root it writes the file itself, else it runs sudo qhost area on|off deploy. Hidden, the main point Deployment, with its Stacks, Changes, Runs, Containers and Proposals and the pages of the instances (Credentials, Maintenance window, Notifications, Webhooks, Backups, Limits), is out of the interface, and the overview shows only a line that leads to Settings > Areas. Switching on without a deploy service leads into its setup.

Commands:
- qhost area show: per area on or off and whether the file or the default decides (<area>_source is file or default), the file, and a warning for a file that cannot be used. With deploy on and no deploy service set up it adds deploy_service and next_step, which names sudo qhost deploy-service setup.
- sudo qhost area on <area> and sudo qhost area off <area> (deploy or control): write the choice and print what show prints. They are refused without root. Switching deploy on does not set the service up; the setup asks its own question (see qhost help deploy-setup).

sudo qhost uninstall --purge removes the file; without --purge it stays.
`
